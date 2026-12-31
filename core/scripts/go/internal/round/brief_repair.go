package round

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// briefDeriveCheck is the check a cross note sends its reader to before applying a cross finding.
const briefDeriveCheck = derive.CheckVerb

// BriefRepair writes the briefs of one repair round, one a part that has findings, and the command that
// waits on them, and routes the round's cross findings through the repair directory's route file. Every
// refusal is judged before the first write.
func BriefRepair(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefRepairFlags, nil)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefRepairVerb, why)
		return base.Usage(w, BriefRepairVerb)
	}
	r, no := briefRoundOpen(w, BriefRepairVerb, "repair", false, a)
	if no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	finds, cross, no := r.findings()
	if no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	if no := briefOwnerNo(cross, r.partFinds(finds), "delete it from the part's file"); no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	if no := r.strays(); no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	in := briefRepIn{Axis: r.axis, Sprint: r.sprint, Artifact: r.artifact, Pass: r.pass, ShardDir: r.shardDir,
		Step: WaitStepWord(r.shardDir), K: len(r.rows), SubjectDir: r.subjDir, Doc: r.doc, RoleFile: r.roleFile,
		RoleName: r.roleName, Sent: r.sent, Engine: record.EngineDir(w)}
	switch r.axis {
	case briefAxisSubject:
		no = r.subjectParts(a, finds, &in)
	case briefAxisSections:
		no = r.sectionParts(finds, &in)
	default:
		for _, row := range r.rows {
			if f := finds[row.F[0]]; f != "" {
				in.Parts = append(in.Parts, briefRepPart{Ordinal: row.F[0], Find: f, Key: row.F[1]})
			}
		}
	}
	if no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	if len(in.Parts) == 0 {
		return briefEnd(w, BriefRepairVerb, briefRefuse(BriefRefusedEmpty, "no shard has a findings file under %s; write <ordinal>.txt for each shard with findings, then rerun", base.ShownName(r.findArg)))
	}
	names, texts, no := briefRepBriefs(in)
	if no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	var route []record.JoinPartitionRow
	if cross != "" {
		if route, no = r.route(cross); no != nil {
			return briefEnd(w, BriefRepairVerb, no)
		}
	}
	words := []string{WaitCompleteFlag}
	var files []briefFile
	for i, n := range names {
		words = append(words, r.shardDir+"/"+n+".md")
		files = append(files, briefFile{n + ".brief", texts[i] + "\n"})
	}
	join := WaitCommand(WaitVerb, words...)
	files = append(files, briefFile{briefJoinFile, join + "\n"})
	if err := record.JoinPartitionAppend(w, r.shardArg, route); err != nil {
		return briefEnd(w, BriefRepairVerb, briefCannot("the route file was not written: %v", err))
	}
	if no := r.write(files); no != nil {
		return briefEnd(w, BriefRepairVerb, no)
	}
	if cross != "" {
		fmt.Fprintf(w.Stdout, "cross: %s/cross.txt is routed through %s (%d row(s) added, files %s); after this join prints %s run `%s %s` with these arguments and --plan-file %s\n",
			base.ShownName(r.findDir), base.ShownName(record.JoinPartitionPath(r.shardDir)), len(route), record.JoinPartitionNoFiles, strings.TrimSuffix(record.JoinPlanFileWord, " "), briefProgram, BriefCrossVerb, base.ShownName(record.JoinPlanPath(r.shardDir)))
	}
	r.report(names, texts, join)
	return briefDone(len(names), "")
}

// findings reads the round's findings files: each map row's `<ordinal>.txt`, by the ordinal as the map
// spells it, and `cross.txt`. An absent file and an empty one hold no finding.
func (r *briefRound) findings() (parts map[string]string, cross string, no *briefNo) {
	parts = map[string]string{}
	for _, row := range r.rows {
		text, no := briefReadIfAny(r.w, r.findArg+"/"+row.F[0]+".txt", "the findings file")
		if no != nil {
			return nil, "", no
		}
		parts[row.F[0]] = text
	}
	cross, no = briefReadIfAny(r.w, r.findArg+"/cross.txt", "the findings file")
	return parts, cross, no
}

// partFinds is the parts that have findings, in map order.
func (r *briefRound) partFinds(finds map[string]string) (out []briefPartFind) {
	for _, row := range r.rows {
		if f := finds[row.F[0]]; f != "" {
			out = append(out, briefPartFind{row.F[0], f})
		}
	}
	return out
}

// briefOwnerNo refuses a cross finding that a part's findings file lists too: one finding has one owner.
func briefOwnerNo(cross string, parts []briefPartFind, fix string) *briefNo {
	if cross == "" {
		return nil
	}
	if dup := briefCrossOwned(cross, parts); len(dup) > 0 {
		return briefRefuse(BriefRefusedOwner, "a cross.txt finding is also listed in a part's findings file: %s; a cross finding is routed to one lane or the fan-in, never to a part: %s", base.ShownName(strings.Join(dup, "; ")), fix)
	}
	return nil
}

// strays refuses a findings file that no map ordinal names, on every axis: its findings would reach no
// remediator.
func (r *briefRound) strays() *briefNo {
	names, err := r.w.FS.ReadDir(r.findArg)
	if err != nil {
		return briefCannot("cannot list --findings-dir %s: %v", base.ShownName(r.findArg), err)
	}
	ords := briefOrdinals(r.rows)
	var bad []string
	for _, n := range names {
		stem, txt := strings.CutSuffix(n, ".txt")
		if !txt || strings.HasPrefix(n, ".") || stem == "cross" || briefHas(ords, stem) {
			continue
		}
		bad = append(bad, base.ShownName(n))
	}
	if len(bad) > 0 {
		return briefRefuse(BriefRefusedFindings, "%s holds %s, named by no map ordinal (%s, spelled as the map pads them); rename each to its part's <ordinal>.txt, or move a cross-part finding to cross.txt", base.ShownName(r.findArg), strings.Join(bad, ", "), strings.Join(ords, ", "))
	}
	return nil
}

// briefEnded: a record the briefs join rows to ends with a line end, so that its last row is a whole one.
func briefEnded(text string) bool { return text == "" || strings.HasSuffix(text, "\n") }

// subjectParts joins the map to the split record of the subject's repair directory, row for row, and reads
// each part that has findings from that record.
func (r *briefRound) subjectParts(a briefArgs, finds map[string]string, in *briefRepIn) *briefNo {
	w := r.w
	rec := r.shardArg + "/" + briefSubjectFile
	shownRec := r.shardDir + "/" + briefSubjectFile
	fix := fmt.Sprintf("run `%s %s %s %s --base <base sha> --expect-sha \"<stem>=<sha> ...\"`, then rerun", briefProgram, shard.PartSubjectSplitVerb, r.sprint, base.ShownName(r.shardDir))
	if there, no := briefLook(w, rec); no != nil {
		return no
	} else if !there {
		return briefRefuse(BriefRefusedSplit, "no subject split record at %s; %s", base.ShownName(shownRec), fix)
	}
	text, no := briefReadText(w, rec, "the subject split record")
	if no != nil {
		return no
	}
	split, err := record.PartSubjectSplitParse([]byte(text))
	var raw [][]string
	ok := err == nil && briefEnded(text)
	for _, l := range briefLines(text) {
		if !strings.HasPrefix(l, "part\t") {
			continue
		}
		f := strings.Split(l, "\t")
		ok = ok && len(f) == 8
		for _, v := range f {
			ok = ok && v != ""
		}
		raw = append(raw, f)
	}
	ok = ok && len(raw) == len(split.Parts)
	for i := 0; ok && i < len(raw); i++ {
		p, f := split.Parts[i], raw[i]
		ok = p.Ordinal == f[1] && p.Stem == f[2] && p.File == f[3] && strconv.Itoa(p.First) == f[4] && strconv.Itoa(p.Last) == f[5] && p.Section == f[6] && p.Heading == f[7]
	}
	if !ok {
		return briefRefuse(BriefRefusedSplit, "%s is not a split record as the subject's split writes it (every part row eight tab-separated fields, none empty, the file closed by a line end); %s", base.ShownName(shownRec), fix)
	}
	same := len(raw) == len(r.rows)
	for i := 0; same && i < len(raw); i++ {
		m, f := r.rows[i].F, raw[i]
		same = m[0] == f[1] && m[1] == f[3] && m[2] == f[4] && m[3] == f[5]
	}
	if !same {
		return briefRefuse(BriefRefusedSplit, "--map %s and %s disagree on the parts (ordinal, file, first line, last line, row for row); the map is not of the split bytes: pass the map `%s %s %s` printed for the pass being repaired, or re-split", base.ShownName(r.mapName), base.ShownName(shownRec), briefProgram, shard.PartSubjectMapVerb, r.sprint)
	}
	if g := a.get("--gated"); g != "" {
		gated, no := briefReadText(w, g, "--gated")
		if no != nil {
			return no
		}
		in.Gated = briefTrimEnd(gated)
	}
	for _, f := range raw {
		o, stem, file, sec := f[1], f[2], f[3], f[6]
		if sec != "-" {
			if there, no := briefLook(w, r.place.fromRoot(sec)); no != nil {
				return no
			} else if !there {
				return briefRefuse(BriefRefusedSplit, "part %s's section copy %s (%s column 7) is not on disk; the split is incomplete or was moved: %s", o, base.ShownName(sec), base.ShownName(shownRec), fix)
			}
		}
		if finds[o] == "" {
			continue
		}
		p := briefRepPart{Ordinal: o, Find: finds[o], Stem: stem, File: file, First: f[4], Last: f[5], Copy: sec, Heading: f[7]}
		if stem == "SPEC" {
			p.SpecDir = "."
			if at := strings.LastIndexByte(file, '/'); at >= 0 {
				p.SpecDir = file[:at]
			}
			if there, no := briefLook(w, r.place.fromRoot(p.SpecDir+"/"+record.JoinMemlogName)); no != nil {
				return no
			} else if !there {
				return briefRefuse(BriefRefusedSubject, "the SPEC part %s (%s) has no %s/%s beside it; a SPEC part repairs through its memlog and re-renders, so restore the memlog, or repair the SPEC through one serial remediator", o, base.ShownName(file), base.ShownName(p.SpecDir), record.JoinMemlogName)
			}
		}
		in.Parts = append(in.Parts, p)
	}
	return nil
}

// sectionParts joins each map row that has findings to the section split of the repair directory, by the
// ordinal as written.
func (r *briefRound) sectionParts(finds map[string]string, in *briefRepIn) *briefNo {
	w := r.w
	man := r.shardArg + "/" + briefSectionsMap
	shownMan := r.shardDir + "/" + briefSectionsMap
	fix := fmt.Sprintf("run `%s %s %s %s --expect-sha <artifact_sha>` (the sha the pass being repaired reviewed), then rerun", briefProgram, shard.PartSplitVerb, base.ShownName(r.doc), base.ShownName(r.shardDir))
	if there, no := briefLook(w, man); no != nil {
		return no
	} else if !there {
		return briefRefuse(BriefRefusedSplit, "no section split at %s; %s", base.ShownName(shownMan), fix)
	}
	text, no := briefReadText(w, man, "the section split's manifest")
	if no != nil {
		return no
	}
	parsed, err := record.PartSectionManifestParse([]byte(text))
	ok := err == nil && briefEnded(text)
	var raw [][]string
	for _, l := range briefLines(text) {
		if !strings.HasPrefix(l, "part\t") {
			continue
		}
		f := strings.Split(l, "\t")
		ok = ok && len(f) == 5
		for _, v := range f {
			ok = ok && v != ""
		}
		if ok {
			found := false
			for _, t := range parsed.Tiles {
				found = found || (t.Ordinal == f[1] && strconv.Itoa(t.First) == f[2] && strconv.Itoa(t.Last) == f[3])
			}
			ok = found
		}
		raw = append(raw, f)
	}
	if !ok {
		return briefRefuse(BriefRefusedSplit, "%s is not a section split's manifest as the split writes it (every part row five tab-separated fields, none empty, the file closed by a line end); %s", base.ShownName(shownMan), fix)
	}
	for _, row := range r.rows {
		o := row.F[0]
		if finds[o] == "" {
			continue
		}
		var hit []string
		for _, f := range raw {
			if f[1] == o {
				hit = f
				break
			}
		}
		if hit == nil {
			return briefRefuse(BriefRefusedSplit, "%s has no part row for map ordinal %s (joined by the exact ordinal string); the map and the split differ: %s", base.ShownName(shownMan), o, fix)
		}
		if hit[2] != row.F[1] || hit[3] != row.F[2] {
			return briefRefuse(BriefRefusedSplit, "map ordinal %s spans lines %s-%s but %s records %s-%s; the map and the split are not of the same bytes: %s", o, row.F[1], row.F[2], base.ShownName(shownMan), hit[2], hit[3], fix)
		}
		if there, no := briefLook(w, r.shardArg+"/"+briefSectionsDir+"/"+o+".md"); no != nil {
			return no
		} else if !there {
			return briefRefuse(BriefRefusedSplit, "the section file %s/%s/%s.md of map ordinal %s is not on disk: %s", base.ShownName(r.shardDir), briefSectionsDir, o, o, fix)
		}
		in.Parts = append(in.Parts, briefRepPart{Ordinal: o, Find: finds[o], Key: row.F[3], First: hit[2], Last: hit[3]})
	}
	return nil
}

// route judges the rows the round's cross findings add to the repair directory's route file: one for each
// token no row of the file names yet, compared without the directory, files unknown. Nothing is written.
func (r *briefRound) route(cross string) (rows []record.JoinPartitionRow, no *briefNo) {
	w := r.w
	path := record.JoinPartitionPath(r.shardArg)
	shown := record.JoinPartitionPath(r.shardDir)
	var old []byte
	there := false
	if _, err := w.FS.Lstat(path); err == nil {
		there = true
		if old, err = w.FS.ReadFile(path); err != nil {
			return nil, briefCannot("%s is there and cannot be read: %v", base.ShownName(shown), err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, briefCannot("%s cannot be looked at: %v", base.ShownName(shown), err)
	}
	var have []string
	if there {
		held, faults := record.JoinPartitionValidate(shown, old)
		if len(faults) > 0 {
			return nil, briefRouteNo(shown, faults)
		}
		for _, h := range held {
			have = append(have, briefBase(h.Key))
		}
	}
	for _, tok := range briefTokens(cross) {
		if tb := briefBase(tok); !briefHas(have, tb) {
			have = append(have, tb)
			rows = append(rows, record.JoinPartitionRow{Key: tok, Files: record.JoinPartitionNoFiles})
		}
	}
	if _, faults := record.JoinPartitionAdd(shown, there, old, rows); len(faults) > 0 {
		return nil, briefRouteNo(shown, faults)
	}
	return rows, nil
}

func briefRouteNo(shown string, faults []record.JoinPartitionFault) *briefNo {
	var texts []string
	for _, f := range faults {
		texts = append(texts, joinTold(f.Text))
	}
	return briefRefuse(BriefRefusedRouteFile, "the route file %s would not be one the join deals from; fix it or the cross.txt token, or move it aside, and rerun:\n%s", base.ShownName(shown), strings.Join(texts, "\n"))
}

// BriefCross is a repair round's second run, after its parallel join printed a plan: it writes the note the
// lane and fan-in briefs carry for the round's cross findings, and prints the lane round's join. It writes
// no part brief and no route file.
func BriefCross(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefCrossFlags, nil)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefCrossVerb, why)
		return base.Usage(w, BriefCrossVerb)
	}
	planFile := a.get("--plan-file")
	if planFile == "" {
		fmt.Fprintf(w.Stderr, "%s: --plan-file is required\n", BriefCrossVerb)
		return base.Usage(w, BriefCrossVerb)
	}
	r, no := briefRoundOpen(w, BriefCrossVerb, "repair", true, a)
	if no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	finds, cross, no := r.findings()
	if no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	if no := briefOwnerNo(cross, r.partFinds(finds), "delete the token from the part's file, or from cross.txt if the part already repaired it"); no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	if no := r.strays(); no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	if !briefIsFile(w, planFile) {
		return briefEnd(w, BriefCrossVerb, briefCannot("--plan-file '%s' is not a file; pass the %s path the parallel join printed (<shard dir>/%s)", base.ShownName(planFile), record.JoinPlanFileWord, record.JoinPlanName))
	}
	text, no := briefReadText(w, planFile, "--plan-file")
	if no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	name, pass, path, item, owners := briefPlanLane(text)
	plan := record.JoinPlanParse([]byte(text))
	var theirs []string
	for _, it := range append(append([]record.JoinPlanItem{}, plan.LaneItems...), plan.Fanin...) {
		if it.Cross {
			theirs = append(theirs, briefBase(it.Token))
		}
	}
	mine := append([]string{}, owners...)
	sort.Strings(mine)
	sort.Strings(theirs)
	switch {
	case name == "":
		no = briefRefuse(BriefRefusedPlan, "--plan-file %s has no 'LANE-ARTIFACT: <name> --pass <M>' line (a lane round's own join or a record-mode join opens no lane round)", base.ShownName(planFile))
	case !briefDigits(pass):
		no = briefRefuse(BriefRefusedPlan, "--plan-file %s: LANE-ARTIFACT pass '%s' is not numeric; pass the %s the parallel join wrote, unedited", base.ShownName(planFile), base.ShownName(pass), record.JoinPlanName)
	case len(plan.Unread) > 0:
		no = briefRefuse(BriefRefusedPlan, "--plan-file %s holds a lane line whose number or form cannot be read (%s); pass the %s the join wrote, unedited", base.ShownName(planFile), base.ShownName(plan.Unread[0]), record.JoinPlanName)
	case plan.Artifact != name || plan.Pass != pass || plan.ArtifactPath != path || (len(plan.LaneItems) > 0) != item || strings.Join(mine, "\n") != strings.Join(theirs, "\n"):
		no = briefRefuse(BriefRefusedPlan, "--plan-file %s does not read as a plan the parallel join wrote (its lane round, the round's path and its items are each one space-separated line); pass the %s the join wrote, unedited", base.ShownName(planFile), record.JoinPlanName)
	case cross == "":
		no = briefRefuse(BriefRefusedEmpty, "no cross shard findings: %s/cross.txt is absent or empty; a round with no cross findings needs no %s run", base.ShownName(r.findArg), BriefCrossVerb)
	}
	if no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	var bad []string
	for _, tok := range briefTokens(cross) {
		c := 0
		for _, o := range owners {
			if o == briefBase(tok) {
				c++
			}
		}
		if c != 1 {
			bad = append(bad, fmt.Sprintf("%s has %d owner line(s)", base.ShownName(tok), c))
		}
	}
	if len(bad) > 0 {
		return briefEnd(w, BriefCrossVerb, briefRefuse(BriefRefusedPlan, "--plan-file %s: a cross finding needs exactly one CROSS item in the plan (a LANE-ITEM or FANIN line): %s; the route file the first run wrote was overwritten or deleted before the join: re-run `%s %s <the arguments of this round's first run>` and `%s`, or brief each cross finding by hand", base.ShownName(planFile), strings.Join(bad, "; "), briefProgram, BriefRepairVerb, base.Command(JoinVerb, "<the arguments of this round's join>")))
	}
	note := briefCrossNote(r.artifact, r.sprint, r.axis, pass, r.findDir, cross, item)
	if no := r.write([]briefFile{{"cross.brief", note}}); no != nil {
		return briefEnd(w, BriefCrossVerb, no)
	}
	fmt.Fprintf(w.Stdout, "%s: wrote cross.brief (the CROSS NOTE for the lane and fan-in briefs of the round %s --pass %s) under %s\n", BriefCrossVerb, base.ShownName(name), pass, base.ShownName(r.out))
	if item {
		if path == "" {
			path = "<LANE-ARTIFACT-PATH>"
		}
		fmt.Fprintf(w.Stdout, "lane join: %s %s -- --sprint %s --artifact %s --pass %s --artifact-path %s --since <ISO> --until <ISO>\n", briefProgram, BriefDriveJoinCommand, r.sprint, base.ShownName(name), pass, base.ShownName(path))
	}
	return briefDone(1, "")
}
