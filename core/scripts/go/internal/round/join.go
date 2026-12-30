package round

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func init() {
	base.Register(base.Verb{Name: JoinVerb, Run: Join,
		Usage: "[--document <doc> [--keep-sections] | --subject <N> [--base <sha>]] [--sprint <N>] [--artifact <name>] [--pass <M>|party|elicitation] [--artifact-path <path>] --since <ISO> --until <ISO> [--rerun <part>.md@<ISO>]... [<repair dir>]"})
}

// joinRound is one join in flight: what was asked, where the round lies, and what has been said so far.
type joinRound struct {
	w    base.World
	a    joinArgs
	tree joinTree
	mode joinWrMode

	rootPhysical  string // the project root with no link in it, by the names it was asked for; "" when it cannot be resolved
	rootStored    string // the same by its stored names, as the splitter records a document
	statePhysical string // the state directory with no link in it, by the names it was asked for
	stateStored   string // the same by its stored names
	sprintDir     string // <state>/planning-artifacts/s<N>
	shardDir      string // the repair directory
	out           string // the record
	shardRel      string // the sprint's shards directory as the write ledger spells it
	stories       string // the sprint's declared stories directory from the project root; see placeStories
	roundsRel     string // the rounds directory beside it
	apath         string // the round's file set as the write ledger spells it
	serial        bool   // a lane round: the artifact ends in -serial
	laneDir       string // a lane round over kept section copies: round one's repair directory
	parts         []joinFile

	// A subject round.
	split    record.PartSubjectSplit
	subject  record.PartSubjectManifest
	stateRel string // the state directory from the project root

	// A document round.
	docAbs   string
	manifest record.PartSectionManifest

	outLines []string // standard output so far
	errLines []string // standard error so far, refusals included
	refused  int
}

func (r *joinRound) refuse(text string) {
	r.errLines = append(r.errLines, "REFUSED: "+text)
	r.refused++
}

// flush prints what has been said.
func (r *joinRound) flush() {
	for _, l := range r.outLines {
		fmt.Fprintln(r.w.Stdout, l)
	}
	for _, l := range r.errLines {
		fmt.Fprintln(r.w.Stderr, joinTold(l))
	}
	r.outLines, r.errLines = nil, nil
}

// stop ends the join refused: the round's input does not allow it.
func (r *joinRound) stop(format string, v ...any) *base.Result {
	r.refuse(fmt.Sprintf(format, v...))
	r.flush()
	return &base.Result{Exit: 1}
}

// fault ends the join with no verdict: something could not be read or run.
func (r *joinRound) fault(format string, v ...any) *base.Result {
	r.refuse(fmt.Sprintf(format, v...))
	r.flush()
	return &base.Result{Exit: 2}
}

// joinRefuse ends a verb at exit 2 with one line.
func joinRefuse(w base.World, format string, v ...any) base.Result {
	return base.Refuse(w, "%s", joinTold(fmt.Sprintf(format, v...)))
}

// isFile and isDir ask what stands at a path of the round; a path the system will not look at ends the join.
func (r *joinRound) isFile(p string) (bool, *base.Result) { return r.asked(p, joinIsFile) }

func (r *joinRound) isDir(p string) (bool, *base.Result) { return r.asked(p, joinIsDir) }

func (r *joinRound) asked(p string, ask func(base.World, string) (bool, error)) (bool, *base.Result) {
	is, err := ask(r.w, p)
	if err != nil {
		return false, r.fault("%s", joinUnlooked(p, err))
	}
	return is, nil
}

// rootRel is a physical path from the physical project root, or as given when it lies outside it. It names a file
// this round already took, so either spelling of the root will do.
func (r *joinRound) rootRel(p string) string {
	for _, root := range []string{r.rootPhysical, r.rootStored} {
		if root != "" && joinHasPrefix(p, root+"/") {
			return p[len(root)+1:]
		}
	}
	return p
}

// ledgerRel is a physical path as the write ledger spells that file.
func (r *joinRound) ledgerRel(p string) string {
	for _, s := range []string{r.statePhysical, r.stateStored} {
		if joinHasPrefix(p, s+"/") {
			return r.tree.Name + "/" + p[len(s)+1:]
		}
	}
	return r.rootRel(p)
}

// Join checks the parts a repair round's writers left and writes the round's one record from them.
// Exit 0: the record is written and the plan for the serial work is printed and filed. Exit 1: the round is
// refused, every reason on Stderr, nothing written. Exit 2: the arguments cannot be taken, or something
// could not be read, run or written.
func Join(w base.World, args []string) base.Result {
	a, refusal := joinArgsRead(args)
	if refusal == "" {
		a, refusal = joinArgsJudge(a, w.Now())
	}
	if refusal != "" {
		return joinRefuse(w, "REFUSED: %s", refusal)
	}
	r := &joinRound{w: w, a: a, tree: joinTreeOf(w, "")}
	for _, step := range []func() *base.Result{r.place, r.roundCommit, r.setup, r.readParts, r.sealed} {
		if res := step(); res != nil {
			return *res
		}
	}
	if is, res := r.isFile(r.tree.Ledger); res != nil {
		return *res
	} else if !is {
		return *r.stop("no write ledger at %s; disjointness cannot be proven", r.tree.Ledger)
	}

	// Who wrote what, and what each part says it edited.
	deferOK := r.mode != joinWrFiles
	in := joinWrIn{Mode: r.mode, Sprint: a.Sprint, Path: r.apath, Repair: joinBase(r.shardDir), RepairDir: r.shardDir,
		Since: a.Since, Until: a.Until, Reruns: a.Rerun, Parts: r.parts, Edits: map[string][]string{}}
	var fields []string
	for _, p := range r.parts {
		fields = append(fields, joinPartFields(p.Name, p.Path, p.Data, deferOK, ConvRepairField)...)
		in.Edits[p.Name] = JoinChecksField(p.Data, false, deferOK).Edits
	}
	for _, c := range joinCiteParts(r.parts, joinCitePlace{}) {
		in.Cites = append(in.Cites, joinWrPartCites{Part: c.Part, Tokens: c.Tokens})
	}
	if r.mode == joinWrSubject {
		in.Subject = r.subjectSet()
		if len(in.Subject.Set) == 0 {
			return *r.stop("%s lists no part; run %s again before dispatching the remediators", r.shardDir+"/.subject", base.Command("part subject split", base.ShellWord(a.Sprint), base.ShellWord(r.shardDir)))
		}
	}
	wr := joinWrJudge(w, in)
	if wr.Fault != "" {
		return *r.fault("%s", wr.Fault)
	}
	if wr.Untimed != "" {
		r.outLines = append(r.outLines, wr.Untimed)
	}
	for _, l := range joinOddLines(wr) {
		r.refuse("the write ledger or a transcript gives the record text no line can hold: " + l)
	}
	for i, t := range wr.Refusals {
		if i == wr.BeforeParts {
			for _, f := range fields {
				r.refuse(f)
			}
		}
		r.refuse(t)
	}
	if wr.BeforeParts >= len(wr.Refusals) {
		for _, f := range fields {
			r.refuse(f)
		}
	}

	if res := r.sources(); res != nil {
		return *res
	}

	// The entry contract over every part.
	rep := joinContractTell(joinContractCheck(r.parts, false, JoinDispositionKey), false, func(cite string) string {
		return joinGapWhere(w, r.tree.Parent[:len(r.tree.Parent)-1], cite)
	})
	for _, t := range rep.Refusals {
		r.refuse(t)
	}
	// A timed decision is asked about by the repair directory as it was named, a link or not.
	ruled, notes, fault := joinRulingCheck(w, rep.Rulings, r.shardDir, a.Sprint)
	if fault != "" {
		return *r.fault("%s", fault)
	}
	for _, t := range ruled {
		r.refuse(t)
	}
	r.outLines = append(r.outLines, notes...)

	// The spec's render, when this round repaired the spec or wrote its memlog.
	sprintN, err := strconv.Atoi(a.Sprint)
	if err != nil {
		return *r.fault("the sprint %s is no number this program can hold", a.Sprint)
	}
	var spec joinSpecOut
	switch {
	case r.mode == joinWrSubject:
		var set []string
		for _, p := range in.Subject.Set {
			set = append(set, joinLaneStateSpelling(p, r.stateRel, r.tree.Name))
		}
		spec = joinSpecCheck(w, joinSpecIn{Sprint: sprintN, Join: true, Stale: true, Write: true, Since: a.Since, Until: a.Until, Paths: set})
	case r.mode == joinWrFiles && r.serial:
		var written []string
		for _, o := range wr.Owns {
			written = append(written, o.Path)
		}
		spec = joinSpecCheck(w, joinSpecIn{Sprint: sprintN, Join: true, Write: true, Since: a.Since, Until: a.Until, Paths: written})
	}
	if spec.Fault != "" {
		return *r.fault("%s", spec.Fault)
	}
	for _, t := range spec.Refusals {
		r.refuse(t)
	}

	if text, res := r.recordThere(); res != nil {
		return *res
	} else if text != "" {
		r.refuse(text)
	}

	// The route file: read by round one's join only, and before anything is written.
	var route []record.JoinPartitionRow
	routed := false
	rows, faults, there, err := record.JoinPartitionRead(w, r.shardDir)
	switch {
	case err != nil:
		return *r.fault("the route file %s cannot be read: %v", record.JoinPartitionPath(r.shardDir), err)
	case there && r.serial:
		r.refuse(record.JoinPartitionPath(r.shardDir) + " exists in a lane round's shard dir: the route file belongs to round one's dir and is never read by a lane join; delete it here")
	case there:
		routed, route = true, rows
		for _, f := range faults {
			r.refuse(f.Text)
		}
	}

	if res := r.placeStories(); res != nil {
		return *res
	}

	if r.refused > 0 {
		r.flush()
		return base.Result{Exit: 1}
	}
	return r.finish(wr, rep, spec, routed, route)
}

// place names the round's directories.
func (r *joinRound) place() *base.Result {
	a, t := r.a, r.tree
	if t.Err != nil {
		return r.fault("%s", t.Unresolved())
	}
	var err error
	if r.rootStored, r.rootPhysical, err = base.PhysicalPathAsked(r.w.FS, r.w.Cwd, r.w.Root); err != nil {
		return r.fault("the project root %s cannot be resolved: %v", r.w.Root, err)
	}
	if r.statePhysical, err = joinPhysical(r.w, t.State); err != nil {
		return r.fault("the state directory %s cannot be resolved: %v", t.State, err)
	}
	if r.stateStored, err = base.PhysicalPath(r.w.FS, r.w.Cwd, r.statePhysical); err != nil {
		if !record.JoinNotThere(r.w, r.statePhysical, err) {
			return r.fault("the state directory %s cannot be resolved: %v", t.State, err)
		}
		r.stateStored = r.statePhysical
	}
	r.sprintDir = t.Planning + "/s" + a.Sprint
	name := a.Artifact + "-repair-p" + a.Pass
	r.shardDir = r.sprintDir + "/shards/" + name
	r.out = r.sprintDir + "/" + name + ".md"
	r.mode, r.apath = joinWrFiles, a.APath
	if joinOdd(r.out) {
		return r.fault("the round's record would be %s, a path no line can hold", r.out)
	}
	if joinOdd(a.APath) {
		return r.fault("--artifact-path %s is a path no line can hold", a.APath)
	}
	if a.SubjMode {
		r.shardDir = r.sprintDir + "/shards/" + a.SubjDirName
		r.out = r.sprintDir + "/" + a.SubjRecName
		r.mode, r.apath = joinWrSubject, t.Name
	}
	r.shardRel = t.Name + "/planning-artifacts/s" + a.Sprint + "/shards"
	r.roundsRel = t.Name + "/planning-artifacts/s" + a.Sprint + "/rounds"
	if a.DocMode {
		r.mode, r.apath = joinWrDocument, r.shardRel+"/"+name+"/sections"
	}
	r.serial = joinHasSuffix(a.Artifact, "-serial")
	return nil
}

// roundCommit refuses round M while round M-1's accepted record is not committed: one commit a round, so a
// later round's diff is its own. A round before the present rules is not judged, and neither is a tree that lies
// in no repository or a record its repository ignores.
//
// The status is asked here, some way before this round's record is written, and not again: the question is whether round
// M-1 was committed when round M joined. Another process that edits that record later does not change this answer.
func (r *joinRound) roundCommit() *base.Result {
	if !joinDigits(r.a.Pass) || !joinHasSuffix(r.out, "-p"+r.a.Pass+".md") {
		return nil
	}
	pass, err := strconv.Atoi(r.a.Pass)
	if err != nil {
		return r.fault("the pass %s is no number this program can hold", r.a.Pass)
	}
	if pass < 2 {
		return nil
	}
	before := strconv.Itoa(pass - 1)
	prev := r.out[:len(r.out)-len("-p"+r.a.Pass+".md")] + "-p" + before + ".md"
	if prev == r.out {
		return nil
	}
	if is, res := r.isFile(prev); res != nil || !is {
		return res
	}
	if _, ok, err := base.EraOpenRead(r.w, r.sprintDir, r.a.Artifact, before); err != nil {
		return r.fault("whether round %s of %s is of the present rules cannot be told: %v", before, r.a.Artifact, err)
	} else if !ok {
		r.errLines = append(r.errLines, "ROUND-COMMIT: SKIP pre-era "+r.a.Artifact)
		return nil
	}
	// By its own name in its directory: a path that leads there through a link lies outside a repository the link
	// points into.
	got := mergeGitPlain(r.w, joinPathDir(prev), "status", "--porcelain", "--untracked-files=all", "--", "./"+joinBase(prev))
	if got.Err != nil {
		return r.fault("git could not be started for round %s's record %s: %v", before, prev, got.Err)
	}
	if _, fault := joinGitTold(got, joinPathDir(prev)); fault != "" {
		none, why := joinNoRepository(r.w, joinPathDir(prev))
		if why != "" {
			fault = why
		}
		if !none {
			return r.fault("whether round %s's record %s is committed cannot be told: %s", before, prev, fault)
		}
		return nil
	}
	if dirty := joinTrimEnd(string(got.Stdout)); dirty != "" {
		r.refuse("round " + r.a.Pass + " cannot join: round " + before + "'s accepted repair record " + joinBase(prev) + " is uncommitted (" + dirty + "); commit the round first (one commit per round)")
	}
	return nil
}

// joinTrimEnd drops the line ends that close a command's output.
func joinTrimEnd(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

// readParts reads every part of the repair directory, in the order of their names. A directory with none is
// a refusal, never a join of nothing.
func (r *joinRound) readParts() *base.Result {
	is, res := r.isDir(r.shardDir)
	if res != nil {
		return res
	}
	var names []string
	if is {
		if text, err := joinNotAsHeld(r.w, r.shardDir); err != nil {
			return r.fault("the repair dir %s", joinUnlooked(r.shardDir, err))
		} else if text != "" {
			return r.stop("the repair dir %s", text)
		}
		var err error
		if names, err = r.w.FS.ReadDir(r.shardDir); err != nil {
			return r.fault("the repair dir %s cannot be read: %v", r.shardDir, err)
		}
	}
	for _, n := range names {
		at := r.shardDir + "/" + n
		if !joinHasSuffix(n, ".md") || joinHasPrefix(n, ".") {
			continue
		}
		if is, res := r.isFile(at); res != nil {
			return res
		} else if !is {
			continue
		}
		if joinOdd(n) {
			return r.stop("%s", joinOddPart(at))
		}
		data, err := r.w.FS.ReadFile(at)
		if err != nil {
			return r.fault("the part %s cannot be read: %v", at, err)
		}
		r.parts = append(r.parts, joinFile{Name: n, Path: at, Data: data})
	}
	if len(r.parts) == 0 {
		return r.stop("no shard records at %s/*.md; check --sprint, --artifact and --pass name the round the remediators wrote to", r.shardDir)
	}
	return nil
}

// sealed refuses a part or a section copy whose bytes are not those of its last sealed write.
func (r *joinRound) sealed() *base.Result {
	files, err := joinMarkdownUnder(r.w, r.shardDir)
	if err == nil && r.laneDir != "" {
		var more []string
		more, err = joinMarkdownUnder(r.w, r.laneDir+"/sections")
		files = append(files, more...)
	}
	if err != nil {
		return r.fault("the files under %s cannot be listed: %v", r.shardDir, err)
	}
	joinSortStrings(files)
	seals, err := seal.Check(r.w, r.tree.State, files)
	if err != nil {
		return r.fault("the content-seal check over %s did not run: %v", r.tree.Ledger, err)
	}
	for _, s := range seals {
		if s.Status == seal.StatusMismatch {
			r.refuse(s.File + " " + s.Text)
		}
	}
	return nil
}

// joinMarkdownUnder is every plain file named *.md under a directory, at any depth, links not followed.
func joinMarkdownUnder(w base.World, dir string) (out []string, err error) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		at := dir + "/" + n
		st, err := w.FS.Lstat(at)
		if err != nil {
			return nil, err
		}
		switch {
		case st.IsDir && !st.IsLink:
			under, err := joinMarkdownUnder(w, at)
			if err != nil {
				return nil, err
			}
			out = append(out, under...)
		case st.IsRegular && joinHasSuffix(n, ".md"):
			out = append(out, at)
		}
	}
	return out, nil
}

// joinSortStrings sorts by bytes.
func joinSortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// recordThere is the refusal for a record that already exists: a join never overwrites one.
func (r *joinRound) recordThere() (string, *base.Result) {
	if _, there, err := record.JoinLstat(r.w, r.out); err != nil {
		return "", r.fault("whether a record is at %s cannot be told: %v", r.out, err)
	} else if !there {
		return "", nil
	}
	plan := record.JoinPlanPath(r.shardDir)
	is, res := r.isFile(plan)
	if res != nil {
		return "", res
	}
	if is {
		return r.out + " already exists; a join never overwrites a repair record. Its serial plan (every line the join printed after JOINED:, the LANE and FANIN lines included) is in " + plan + ": read the plan there and dispatch from it, never re-run the join", nil
	}
	return r.out + " already exists; a join never overwrites a repair record. No plan file is at " + plan + ", so the join that wrote this record printed its plan only to its own output", nil
}

// sources holds a party repair's entries to the seat findings they apply, and the opening pass of a
// chain-of-evidence repair to the review findings of that pass.
func (r *joinRound) sources() *base.Result {
	w, a := r.w, r.a
	resolve := func(dir string, files []joinFile, shown string) *base.Result {
		physical, err := joinPhysical(w, dir)
		if err != nil {
			return r.fault("%s cannot be resolved: %v", dir, err)
		}
		if shown != "" {
			dir, physical = shown, shown
		}
		for _, t := range joinSrcRefusals(dir, joinSrcCheck(dir, physical, files, r.parts)) {
			r.refuse(t)
		}
		return nil
	}
	if a.Party {
		seatDir := r.tree.SeatDir(a.Sprint)
		if is, res := r.isDir(seatDir); res != nil {
			return res
		} else if !is {
			r.refuse("no seat files at " + seatDir + "; a party repair's sources resolve there")
		} else {
			seats, fault := joinTreeSeats(w, seatDir)
			if fault != "" {
				return r.fault("%s", fault)
			}
			if res := resolve(seatDir, seats, ""); res != nil {
				return res
			}
			belt := joinSeatCheck(w, seatDir, r.parts, false)
			if belt.Fault != "" {
				return r.fault("%s", belt.Fault)
			}
			for _, t := range belt.Refusals {
				r.refuse(t)
			}
			r.outLines = append(r.outLines, belt.Skips...)
		}
	}
	if a.Party || a.SubjMode || a.DocMode || a.Artifact != "coe" {
		return nil
	}
	coeDir := r.sprintDir + "/shards/coe-p" + a.Pass
	era := coeDir + "/.era"
	marked, res := r.isFile(era)
	if res != nil {
		return res
	}
	if a.Pass != "1" && (joinHasPrefix(a.Pass, "0") || !marked) {
		return nil
	}
	opening, ok, err := base.EraOpenRead(w, r.sprintDir, "coe", a.Pass)
	if err != nil {
		return r.fault("whether pass %s of coe is of the present rules cannot be told: %v", a.Pass, err)
	}
	if ok = ok && strconv.Itoa(opening) == a.Pass && marked; ok && a.Pass != "1" {
		data, err := w.FS.ReadFile(era)
		if err != nil {
			return r.fault("%s cannot be read: %v", era, err)
		}
		ok = false
		for _, l := range joinLines(data) {
			ok = ok || l == base.EraRestart+" "+a.Pass
		}
	}
	if !ok {
		r.errLines = append(r.errLines, "COE-SOURCES: SKIP pre-era coe")
		return nil
	}
	names, fault := joinSeatNames(w, coeDir)
	if fault != "" {
		return r.fault("%s", fault)
	}
	if len(joinSeatShown(names)) > 0 {
		// A sharded pass: the sources resolve against its review shards and nothing else.
		shards, fault := joinTreeSeats(w, coeDir)
		if fault != "" {
			return r.fault("%s", fault)
		}
		return resolve(coeDir, shards, "")
	}
	// One reviewer wrote the pass: the sources resolve against the pass file alone, by its name.
	at := r.sprintDir + "/" + joinCoePassName(a.Pass)
	if is, res := r.isFile(at); res != nil {
		return res
	} else if !is {
		r.refuse("no serial pass-" + a.Pass + " record at " + at + "; a serial coe pass-" + a.Pass + " repair's sources resolve there")
		return nil
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return r.fault("the serial pass %s cannot be read: %v", at, err)
	}
	if res := resolve(r.sprintDir, []joinFile{{Name: joinCoePassName(a.Pass), Path: at, Data: data}}, "("+at+" alone)"); res != nil {
		return res
	}
	for _, t := range joinCoeOpen(a.Pass, data, r.parts) {
		r.refuse(t)
	}
	return nil
}
