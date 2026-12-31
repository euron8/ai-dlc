package round

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/shard"
)

const (
	// joinPairSep stands between a subject file's stem and its hash in the record's two hash lists.
	joinPairSep = "@"
	// joinReplayLimit is how long the replay of a lane round's derivations may take before it is no verdict.
	joinReplayLimit = 10 * time.Minute
	// joinRecordWriter is the command the record's header says joined it, and the name a subject's assembled-file
	// lines stand under; no reader of a repair record finds anything by it. joinRecordDocument is the name the assembled
	// document's line stands under: the reader of repair records finds the document's hash by it.
	joinRecordWriter    = "`" + JoinVerb + "`"
	joinRecordDocument  = "partition-document" + ".s" + "h"
	joinSubjectManifest = "requirements-subject.md"
)

// joinSubjectStems is the order the record lists a subject's files in.
var joinSubjectStems = []string{"product-brief", "SPEC", "prd", "architecture-impact"}

// sameRepairDir refuses a repair directory named on the command line that is not the round's own, or that is asked
// for by other names than it.
func (r *joinRound) sameRepairDir(named string) *base.Result {
	if r.a.RepDir == "" {
		return nil
	}
	_, given, err := base.PhysicalPathAsked(r.w.FS, r.w.Cwd, r.a.RepDir)
	if err != nil && !record.JoinNotThere(r.w, r.a.RepDir, err) {
		return r.fault("the repair dir %s cannot be resolved: %v", r.a.RepDir, err)
	}
	if err != nil {
		return r.stop("the repair dir %s does not exist; pass the shard dir the repair round was split into", r.a.RepDir)
	}
	_, own, err := base.PhysicalPathAsked(r.w.FS, r.w.Cwd, r.shardDir)
	if err != nil && !record.JoinNotThere(r.w, r.shardDir, err) {
		return r.fault("the repair dir %s cannot be resolved: %v", r.shardDir, err)
	}
	if err != nil {
		return r.stop("the repair dir %s does not exist; check --sprint, --artifact and --pass name the round that was split", r.shardDir)
	}
	if given != own {
		return r.stop("the repair dir %s is not %s, the one %s name", r.a.RepDir, r.shardDir, named)
	}
	return nil
}

// setup reads what the round's mode rests on: a subject's split record and manifest, a document's split
// manifest, or, for a files round, that it is not one of the other two.
func (r *joinRound) setup() *base.Result {
	w, a := r.w, r.a
	manifest := r.shardDir + "/sections/.manifest"
	switch {
	case a.SubjMode:
		at := r.shardDir + "/.subject"
		if res := r.sameRepairDir("--subject/--pass"); res != nil {
			return res
		}
		if is, res := r.isFile(at); res != nil {
			return res
		} else if !is {
			return r.stop("no subject split record at %s; run %s before dispatching the remediators", at, base.Command(shard.PartSubjectSplitVerb, base.ShellWord(a.Sprint), base.ShellWord(r.shardDir)))
		}
		data, err := w.FS.ReadFile(at)
		if err != nil {
			return r.fault("%s cannot be read: %v", at, err)
		}
		if r.split, err = record.PartSubjectSplitParse(data); err != nil {
			return r.fault("%s cannot be read as a subject split record: %v", at, err)
		}
		spell, _, err := joinWrSpellings(w, "")
		if err != nil {
			return r.fault("the state directory cannot be resolved: %v", err)
		}
		if spell.Rel == "" {
			return r.stop("the state dir %s is not under the project root %s", r.tree.State, w.Root)
		}
		r.stateRel = spell.Rel
		want := r.stateRel + "/planning-artifacts/s" + a.Sprint + "/" + joinSubjectManifest
		if r.split.Manifest != want {
			got := r.split.Manifest
			if got == "" {
				got = "no manifest"
			}
			return r.stop("%s was split against %s, not sprint %s's subject manifest %s", at, got, a.Sprint, want)
		}
		// The split spells a section copy with no link in its path; every other path here has the state
		// directory as named.
		for i, p := range r.split.Parts {
			r.split.Parts[i].Section = joinLaneStateSpelling(p.Section, r.rootRel(r.statePhysical), r.stateRel)
		}
		if odd := joinSplitOddPath(r.split.Parts); odd != "" {
			return r.stop("the subject split names %s, a path no line can hold", base.ShownName(odd))
		}
		mf := w.Root + "/" + r.split.Manifest
		if is, res := r.isFile(mf); res != nil {
			return res
		} else if !is {
			return r.stop("the subject manifest %s is gone", mf)
		}
		if data, err = w.FS.ReadFile(mf); err != nil {
			return r.fault("the subject manifest %s cannot be read: %v", mf, err)
		}
		r.subject = record.PartSubjectManifestParse(data)
		if r.split.Base != r.subject.Base {
			was := r.subject.Base
			if was == "" {
				was = "none"
			}
			return r.stop("%s was split under a base other than the manifest's (%s); the base is read, never re-chosen", at, was)
		}
		if a.SubjBase != "" {
			own, err := base.OwnGitWorld(w, w.Root)
			if err != nil {
				return r.fault("--base %s cannot be read: %v", a.SubjBase, err)
			}
			got := base.Git(own, w.Root, "rev-parse", "--verify", "--quiet", a.SubjBase+"^{commit}")
			if got.Err != nil {
				return r.fault("git could not be started to read --base %s: %v", a.SubjBase, got.Err)
			}
			// Exit 1 is git's own "no such commit".
			if _, fault := joinGitTold(got, w.Root); fault != "" && got.Exit != 1 {
				return r.fault("--base %s cannot be read: %s", a.SubjBase, fault)
			}
			if sha := joinTrimEnd(string(got.Stdout)); got.Exit != 0 || sha == "" || sha != r.subject.Base {
				return r.stop("--base %s is not the subject manifest's base %s", a.SubjBase, r.subject.Base)
			}
		}
	case a.DocMode:
		if is, res := r.isFile(manifest); res != nil {
			return res
		} else if !is {
			return r.stop("no split manifest at %s; run %s before dispatching the section remediators", manifest, base.Command(shard.PartSplitVerb, "<doc>", base.ShellWord(r.shardDir)))
		}
		doc := a.Document
		if !joinHasPrefix(doc, "/") {
			doc = w.Root + "/" + doc
		}
		if is, res := r.isFile(doc); res != nil {
			return res
		} else if !is {
			return r.stop("--document %s is not a file; pass the document the split was given", doc)
		}
		// The document as it was asked for: its directory with no link in it, its last name not followed.
		_, up, err := base.PhysicalPathAsked(w.FS, w.Cwd, joinPathDir(doc))
		if err != nil {
			return r.fault("cannot resolve --document %s: %v", doc, err)
		}
		r.docAbs = joinDropSlash(up) + "/" + joinPathBase(doc)
		if joinOdd(r.docAbs) {
			return r.stop("--document %s is a path no line can hold", r.docAbs)
		}
		data, err := w.FS.ReadFile(manifest)
		if err != nil {
			return r.fault("the split manifest %s cannot be read: %v", manifest, err)
		}
		if r.manifest, err = record.PartSectionManifestParse(data); err != nil {
			return r.fault("the split manifest %s cannot be read: %v", manifest, err)
		}
		if r.docAbs != r.manifest.Document {
			was := r.manifest.Document
			if was == "" {
				was = "none recorded"
			}
			return r.stop("--document %s is not the document %s was split from (%s)", r.docAbs, manifest, was)
		}
		if res := r.sameRepairDir("--sprint/--artifact/--pass"); res != nil {
			return res
		}
	default:
		if _, there, err := record.JoinLstat(w, manifest); err != nil {
			return r.fault("%s", joinUnlooked(manifest, err))
		} else if there {
			return r.stop("%s was split by section (%s); join it with --document, or its document is never assembled", r.shardDir, manifest)
		}
		if !r.serial {
			return nil
		}
		// The lane round of a round that kept its section copies: the file set is those copies.
		one := a.Artifact[:len(a.Artifact)-len("-serial")] + "-repair-p" + a.Pass
		oneDir := r.sprintDir + "/shards/" + one
		if r.apath == r.shardRel+"/"+one+"/sections" {
			if is, res := r.isFile(oneDir + "/sections/.manifest"); res != nil {
				return res
			} else if !is {
				return r.stop("no split manifest at %s/sections/.manifest; --artifact-path %s names the section copies of round %s, which only its own join (--document <doc> --keep-sections) keeps", oneDir, r.apath, one)
			}
			r.mode, r.laneDir = joinWrSections, oneDir
			return nil
		}
		kept, res := r.isDir(oneDir + "/sections")
		if res != nil || !kept {
			return res
		}
		names, err := w.FS.ReadDir(oneDir + "/sections")
		if err != nil {
			return r.fault("%s/sections cannot be read: %v", oneDir, err)
		}
		for _, n := range names {
			if !joinHasSuffix(n, ".md") || !joinDigits(n[:len(n)-len(".md")]) {
				continue
			}
			if is, res := r.isFile(oneDir + "/sections/" + n); res != nil {
				return res
			} else if is {
				return r.stop("round %s kept its section copies (%s/sections/%s) for this lane round, and a join under %s would never write them into the document; run it again with --artifact-path %s/%s/sections", one, oneDir, n, r.apath, r.shardRel, one)
			}
		}
	}
	return nil
}

// subjectSet is a subject split's files, from the project root: the section copies and the files with a
// whole-file part (the spec's memlog beside a whole spec); the files that were sectioned; and the files of the
// manifest that have no part at all.
func (r *joinRound) subjectSet() (s joinWrSubjectSet) {
	seen := map[string]bool{}
	add := func(to *[]string, p string) {
		if !seen[p] {
			seen[p] = true
			*to = append(*to, p)
		}
	}
	parted := map[string]bool{}
	for _, p := range r.split.Parts {
		parted[p.File] = true
		if p.Section != "-" {
			add(&s.Set, p.Section)
			continue
		}
		add(&s.Set, p.File)
		if p.Stem == "SPEC" && joinHasSuffix(p.File, "SPEC.md") {
			add(&s.Set, p.File[:len(p.File)-len("SPEC.md")]+"."+"memlog.md")
		}
	}
	seen = map[string]bool{}
	for _, p := range r.split.Parts {
		if p.Section != "-" {
			add(&s.Sectioned, p.File)
		}
	}
	for _, f := range r.subject.Files {
		if !parted[f.Path] {
			s.Outside = append(s.Outside, f.Path)
		}
	}
	return s
}

// assembled says why an assembly did not happen: a refusal of the round's state, or a fault.
func (r *joinRound) assembled(err error, what string) *base.Result {
	r.errLines = append(r.errLines, joinLines([]byte(err.Error()))...)
	var ref *shard.PartDocRefusal
	if errors.As(err, &ref) && ref.Exit == 1 {
		return r.stop("%s; no repair record was written", what)
	}
	return r.fault("%s; no repair record was written", what)
}

// joinSplitOddPath is the first path of a subject split that no line can hold, its section copy before its file; ""
// when every one can.
func joinSplitOddPath(parts []record.PartSubjectPart) string {
	for _, p := range parts {
		for _, path := range []string{p.Section, p.File} {
			if joinOdd(path) {
				return path
			}
		}
	}
	return ""
}

// finish assembles what the round's mode assembles, writes the record, seals it, and prints and files the plan.
func (r *joinRound) finish(wr joinWrOut, rep joinContractReport, spec joinSpecOut, routed bool, route []record.JoinPartitionRow) base.Result {
	w, a := r.w, r.a
	lines := func(l []string) string {
		s := ""
		for _, x := range l {
			s += x + "\n"
		}
		return s
	}
	shardShown := r.shardDir
	if joinHasPrefix(shardShown, w.Root+"/") {
		shardShown = shardShown[len(w.Root)+1:]
	}
	rec := record.JoinRecord{Artifact: a.Artifact, Sprint: a.Sprint, Pass: a.Pass, Program: joinRecordWriter,
		AssemblerName: joinRecordDocument, ShardDir: shardShown, Since: a.Since, Until: a.Until,
		RerunLines: lines(wr.RerunLines), AliasLines: lines(wr.AliasLines), NestLines: lines(wr.NestLines),
		NoLaneLine: wr.NoLane, APath: r.apath, ShardRel: r.shardRel, RoundsRel: r.roundsRel}
	for _, p := range r.parts {
		rec.Parts = append(rec.Parts, record.JoinRecordPart{Name: p.Name, Data: p.Data})
	}
	docRel := ""
	switch r.mode {
	case joinWrSubject:
		rec.Mode, rec.AssemblerName, rec.ArtifactPath = record.JoinRecordSubject, joinRecordWriter, r.split.Manifest
		for _, s := range r.split.SHAs {
			rec.ShaBefore += " " + s.Stem + joinPairSep + s.SHA256
		}
		for _, f := range r.subject.Files {
			if is, res := r.isFile(w.Root + "/" + f.Path); res != nil {
				return *res
			} else if !is {
				return *r.stop("the subject file %s is gone; nothing was assembled and no repair record was written", f.Path)
			}
		}
		done, err := shard.PartSubjectAssemble(w, r.shardDir)
		if err != nil {
			return *r.assembled(err, "the sections of the sprint "+a.Sprint+" subject did not assemble")
		}
		for i, d := range done {
			if i > 0 {
				rec.AssemblerLine += "\n"
			}
			rec.AssemblerLine += d.Line()
		}
		for _, stem := range joinSubjectStems {
			for _, f := range r.subject.Files {
				if f.Stem != stem {
					continue
				}
				data, err := w.FS.ReadFile(w.Root + "/" + f.Path)
				if err != nil {
					return *r.fault("the subject file %s cannot be read after the assembly: %v; no repair record was written", f.Path, err)
				}
				rec.ShaAfter += " " + stem + joinPairSep + seal.Sha(data)
			}
		}
	case joinWrDocument:
		rec.Mode, rec.ShaBefore = record.JoinRecordDocument, r.manifest.SHA256
		done, err := shard.PartAssemble(w, r.shardDir, a.KeepSec)
		if err != nil {
			return *r.assembled(err, "the sections of "+r.docAbs+" did not assemble")
		}
		data, err := w.FS.ReadFile(r.docAbs)
		if err != nil {
			return *r.fault("%s cannot be read after the assembly: %v; no repair record was written", r.docAbs, err)
		}
		docRel = r.rootRel(r.docAbs)
		rec.AssemblerLine, rec.ShaAfter, rec.ArtifactPath = done.Line(), seal.Sha(data), docRel
	case joinWrSections:
		rec.Mode = record.JoinRecordSectionLane
		// The replay below asks git and refuses such a caller: it is asked before the document is written.
		if _, err := base.OwnGitWorld(w, w.Root); err != nil {
			return *r.fault("%v; the document was not reassembled", err)
		}
		done, err := shard.PartReassemble(w, r.laneDir)
		if err != nil {
			return *r.assembled(err, "the section copies under "+r.apath+" did not reassemble")
		}
		if len(done.From) != 64 || len(done.SHA256) != 64 {
			return *r.fault("the reassembly answered without both hashes (%s); no repair record was written", done.Line())
		}
		docRel = r.rootRel(done.Document)
		rec.AssemblerLine, rec.ShaBefore, rec.ShaAfter, rec.ArtifactPath = done.Line(), done.From, done.SHA256, docRel
		if res := r.replay(docRel); res != nil {
			return *res
		}
	}

	// The record, written once. Nothing takes a lock, so the check for a record already there is made again here.
	if text, res := r.recordThere(); res != nil {
		return *res
	} else if text != "" {
		return *r.stop("%s", text)
	}
	body := record.JoinRecordRender(rec)
	if err := w.FS.WriteFile(r.out, body, 0o644); err != nil {
		return *r.fault("could not write the joined record %s: %v", r.out, err)
	}
	if got, err := seal.Record(w, r.tree.State, joinProgram, seal.Sha(body), r.out); err != nil || got.Status != seal.RecordAppended {
		r.errLines = append(r.errLines, "NOTE: the program seal row for "+r.out+" was not appended")
	}

	// The plan: printed, and filed beside the parts so that a reader whose copy of this output was cut short
	// reads it back from the file.
	plan := []string{fmt.Sprintf("JOINED: %s (%d parts, %d writers%s)", r.out, len(r.parts), wr.Writers, wr.Tail(len(a.Rerun) > 0))}
	plan = append(plan, wr.NestLines...)
	plan = append(plan, rep.Escalated...)
	plan = append(plan, "ESCALATED-COUNT: "+strconv.Itoa(rep.EscN))
	plan = append(plan, rep.Gaps...)
	values := map[string]string{"record": r.out, "parts": strconv.Itoa(len(r.parts)), "writers": strconv.Itoa(wr.Writers),
		"escalated": strconv.Itoa(rep.EscN)}
	if routed {
		plan = append(plan, "CROSS-COUNT: "+strconv.Itoa(len(route)))
		values["cross"] = strconv.Itoa(len(route))
	}
	if !r.serial {
		lanes := r.lanes(wr, rep, routed, route, docRel)
		plan = append(plan, lanes.Lines...)
		for k, v := range lanes.Values {
			values[k] = v
		}
	}
	plan = append(plan, spec.Lines...)
	if spec.State != "" {
		values["spec"] = spec.State
	}
	r.outLines = append(r.outLines, plan...)
	if err := record.JoinPlanWrite(w, r.shardDir, plan); err == nil {
		r.outLines = append(r.outLines, record.JoinPlanFileLine(r.shardDir))
		values["plan_file"] = record.JoinPlanPath(r.shardDir)
	} else {
		r.errLines = append(r.errLines, "NOTE: the plan file "+record.JoinPlanPath(r.shardDir)+" was not written; the lines above are the only copy of the plan")
	}
	r.flush()
	return base.Result{Values: values}
}

// replay runs every derivation of the lane round's parts over the document as reassembled. A derivation
// that does not hold refuses the join and names its part; a run with no verdict is a fault.
func (r *joinRound) replay(docRel string) *base.Result {
	var targets []string
	for _, p := range r.parts {
		targets = append(targets, p.Path)
	}
	rep := derive.Run(r.w, derive.Options{Targets: targets, Root: r.w.Root, Deadline: r.w.Now().Add(joinReplayLimit)})
	if rep.Outcome == derive.OutcomeReproduce {
		return nil
	}
	named := ""
	for _, f := range rep.Findings() {
		r.errLines = append(r.errLines, base.FindingLine(f))
	}
	if rep.Outcome == derive.OutcomeStale {
		for _, p := range r.parts {
			for _, f := range rep.Findings() {
				if f.Path == p.Path {
					named += " " + p.Name
					break
				}
			}
		}
	}
	if named == "" {
		for _, d := range rep.Derivations {
			if d.Kind == derive.KindUnrun {
				r.errLines = append(r.errLines, fmt.Sprintf("%s:%d: not run: %s", d.Path, d.Line, d.Why))
			}
		}
		return r.fault("%s is reassembled, and the replay of the lanes' derivations over it gave no verdict (%d not run, what was found is above); no repair record was written. Clear the fault, then run this same join again", docRel, rep.Unrun)
	}
	shown := r.shardDir
	if joinHasPrefix(shown, r.w.Root+"/") {
		shown = shown[len(r.w.Root)+1:]
	}
	return r.stop("%s is reassembled, and these parts of %s carry a derivation that does not hold over it (each finding above names the part, the line and the command):%s. No repair record was written. In each named part correct the fence against %s as it now is, state 'derivations: replayed <n>' and run `%s`; edit neither %s nor any other part; then run this same join again", docRel, shown, named, docRel, WaitCommand(WaitMarkVerb, "<the part>", "<step>", WaitRemediatorSeat, "<shard>", WaitFindingsField+"<n>"), docRel)
}

// laneMode is the kind of round the lanes are cut for.
func (r *joinRound) laneMode() joinLaneMode {
	switch r.mode {
	case joinWrSubject:
		return joinLaneSubject
	case joinWrDocument:
		return joinLaneDocument
	}
	return joinLaneFiles
}

// escalations is the parts' escalated entries, each once, with the files they name in the ledger's spelling.
func (r *joinRound) escalations() (out []joinLaneEscalation) {
	at := map[string]int{}
	for _, p := range r.parts {
		for _, e := range joinCiteEscalated(p.Name, p.Data) {
			i, ok := at[e.Key]
			if !ok {
				i = len(out)
				at[e.Key] = i
				out = append(out, joinLaneEscalation{Entry: e.Key})
			}
			if e.Token != "-" {
				tok := joinLaneSpell(e.Token, []string{r.tree.Parent, r.tree.ParentPhysical}, r.laneMode(), r.stateRel, r.tree.Name)
				out[i].Tokens = append(out[i].Tokens, tok)
			}
		}
	}
	return out
}

// placeStories reads where the sprint's stories are declared to lie. It is asked before anything is written, and
// only where the lanes rest on it: in a files round that is no lane round, with an escalated entry that names a
// file.
func (r *joinRound) placeStories() *base.Result {
	names := func(e joinLaneEscalation) bool { return len(e.Tokens) > 0 }
	if r.serial || r.laneMode() != joinLaneFiles || !slices.ContainsFunc(r.escalations(), names) {
		return nil
	}
	p, err := record.StoriesDeclared(r.w)
	if err != nil {
		return r.fault("the declared stories directory cannot be read: %v", err)
	}
	r.stories = p.Dir(r.a.Sprint)
	return nil
}

// lanes cuts the serial work that follows the join into lanes.
func (r *joinRound) lanes(wr joinWrOut, rep joinContractReport, routed bool, route []record.JoinPartitionRow, docRel string) joinLaneOut {
	w, a := r.w, r.a
	in := joinLaneIn{Mode: r.laneMode(), KeepCopies: a.DocMode && a.KeepSec, StateName: r.tree.Name, Routed: routed, Route: route,
		DocumentRel: docRel, CopiesPath: r.apath, Escalations: r.escalations()}
	if artifact, pass, ok := JoinLaneName(joinBase(r.out)); ok {
		in.Artifact, in.Pass = artifact, pass
	}
	var written []string
	for _, o := range wr.Owns {
		written = append(written, o.Path)
	}
	switch in.Mode {
	case joinLaneSubject:
		in.Nodes = joinLaneSubjectNodes(r.split.Parts, r.stateRel, r.tree.Name)
	case joinLaneDocument:
		in.DocumentPath = r.ledgerRel(r.docAbs)
		in.Nodes = joinLaneNodes(in.Mode, in.KeepCopies, written, docRel)
	default:
		in.Slot, in.Stories = r.shardRel[:len(r.shardRel)-len("/shards")], r.stories
		in.Nodes = joinLaneNodes(in.Mode, false, written, "")
	}
	for _, c := range wr.Cites {
		in.Parts = append(in.Parts, joinLanePart{Part: c.Part, Tokens: c.Tokens})
	}
	for _, l := range rep.Escalated {
		if joinHasPrefix(l, "ESCALATED: ") {
			in.Escalated = append(in.Escalated, l[len("ESCALATED: "):])
		}
	}
	// The record is written: what cannot be read from here on is one unassessed item of the lanes, and the join
	// still files its plan.
	unread := func(p string, err error) joinLaneOut {
		in.Work = joinLaneWork{Fault: fmt.Sprintf("ERROR: %s cannot be read for the serial lanes: %v", p, err)}
		return joinLaneReport(in)
	}
	if in.Mode == joinLaneFiles {
		in.OnDisk = map[string]bool{}
		for _, tok := range joinLaneDiskAsk(in.Slot, in.Stories, in.Escalations) {
			is, err := joinIsFile(w, r.tree.Parent+tok)
			if err != nil {
				return unread(r.tree.Parent+tok, err)
			}
			in.OnDisk[tok] = is
		}
	}
	if r.mode != joinWrFiles {
		res, err := JoinWorklist(w, r.shardDir, r.out, true)
		in.Work = joinLaneWorkOf(res, err)
	}
	if in.KeepCopies {
		in.Copies = joinLaneCopies{Tiles: r.manifest.Tiles, Lines: map[string]int{}}
		for _, t := range r.manifest.Tiles {
			if t.Gap {
				continue
			}
			data, err := w.FS.ReadFile(r.shardDir + "/sections/" + t.Ordinal + ".md")
			if err != nil {
				return unread(r.shardDir+"/sections/"+t.Ordinal+".md", err)
			}
			n := 0
			for _, c := range data {
				if c == '\n' {
					n++
				}
			}
			if len(data) > 0 && data[len(data)-1] != '\n' {
				n++
			}
			in.Copies.Lines[t.Ordinal] = n
		}
		doc, err := w.FS.ReadFile(r.docAbs)
		if err != nil {
			return unread(r.docAbs, err)
		}
		in.Copies.Document = doc
	}
	return joinLaneReport(in)
}

// joinLaneWorkOf is a worklist as the lanes read it.
func joinLaneWorkOf(res JoinWorklistResult, err error) (work joinLaneWork) {
	if err != nil {
		return joinLaneWork{Fault: "ERROR: " + err.Error()}
	}
	work.Ran, work.Unassessed = true, len(res.Unassessable) > 0
	if work.Unassessed {
		work.Fault = "UNASSESSABLE " + base.ShownName(res.Unassessable[0].File) + ": " + res.Unassessable[0].Reason
	}
	for _, rp := range res.Replaced {
		for _, t := range rp.Texts {
			hit := joinLaneHit{Text: joinWlShown(t.Text)}
			for _, h := range t.Hits {
				hit.At = append(hit.At, joinLaneSpot{File: h.File, Line: h.Line})
			}
			work.Hits = append(work.Hits, hit)
		}
	}
	for _, m := range res.Moved {
		move := joinLaneMove{At: joinLaneSpot{File: m.File, Line: m.Line}, Target: m.Path, From: m.OldLine, To: m.NewLine}
		if m.Gone {
			move.To = 0
		}
		work.Moved = append(work.Moved, move)
	}
	return work
}
