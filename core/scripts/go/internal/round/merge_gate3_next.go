package round

import (
	"fmt"
	"math"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeNextGate3Verb, Usage: "<sprint number> [--transcript-dir <dir>]", Run: MergeNextGate3})
}

// The answers about a start of gate 3, and about the commit of the review records before it.
const (
	mergeGate3Started       = "started"
	mergeGate3Refused       = "refused"
	mergeGate3Queued        = "queued"
	mergeGate3None          = "none"
	mergeGate3PersistDone   = "persisted"
	mergeGate3PersistWaits  = "deferred"
	mergeGate3PersistNotRun = "refused"
)

// mergeGate3Reads says whether the review file at a path, in the worktree or else in the root, carries one
// verdict and it is the wanted one. A file that is there and cannot be read is a refusal, and so is the reader's
// own.
func mergeGate3Reads(w base.World, pat mergeReviewPattern, t mergeFreezeTree, rel, want string) (bool, *mergeReviewRefusal) {
	path := w.Root + "/" + rel
	shown := path
	is, err := t.has(w, rel)
	if is || err != nil {
		path, shown = t.At+"/"+rel, t.Given+"/"+rel
	} else if is, err = mergeAdvPlaceIsFile(w, path); err == nil && !is {
		return false, nil
	}
	var data []byte
	if err == nil {
		data, err = w.FS.ReadFile(path)
	}
	if err != nil {
		return false, mergeReviewCannot("lead", shown+" cannot be read, so it carries no verdict to read")
	}
	c, r := mergeReviewCheck1Read(pat, data, shown)
	return r == nil && c.Doubt == "" && c.Distinct == 1 && c.First == want, r
}

// mergeGate3Rows is every story of a sprint whose gate 3 is owed: gates 1 and 2 both passed, and no gate 3 ran
// at or after both their commits. A missing file or plan value leaves its story out. A plan or review file that is
// there and cannot be read is a refusal, which ends the reading: rows is what was read before it.
func mergeGate3Rows(w base.World, pat mergeReviewPattern, sprint string) (rows []mergeGate3Row, r *mergeReviewRefusal) {
	plans, err := record.MergePlanList(w, sprint)
	if err != nil {
		return nil, mergeReviewCannot("lead", fmt.Sprintf("the gate-transition plans of sprint %s cannot be read: %v", sprint, err))
	}
	for _, idx := range mergeGate3Indexes(plans) {
		row, owed, r := mergeGate3RowAsk(w, pat, sprint, plans, idx)
		if r != nil {
			return rows, r
		}
		if owed {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func mergeGate3RowAsk(w base.World, pat mergeReviewPattern, sprint string, plans []record.MergePlan, idx string) (row mergeGate3Row, owed bool, r *mergeReviewRefusal) {
	two, ok := record.MergePlanNewest(plans, idx, "2")
	if !ok {
		return row, false, nil
	}
	text, err := mergeFreezePlanText(w, two)
	if err != nil {
		return row, false, mergeReviewCannot("lead", err.Error())
	}
	row, sha2, ok := mergeGate3RowOf(sprint, two, text)
	if !ok {
		return row, false, nil
	}
	t := mergeFreezeTreeAt(w, w.Cwd, row.Worktree)
	if t.Err != nil {
		return row, false, mergeReviewCannot("lead", t.Err.Error())
	}
	if ok, r = mergeGate3Reads(w, pat, t, mergeFreezeRecordRel(sprint, idx, "qa-validation", two.Pass), "PASS"); !ok {
		return row, false, r
	}
	one, err := mergeFreezeGate1Read(w, plans, idx)
	if err != nil {
		return row, false, mergeReviewCannot("lead", err.Error())
	}
	sha1, review, ok := mergeGate3One(sprint, one)
	if !ok {
		return row, false, nil
	}
	if review != "" {
		if ok, r = mergeGate3Reads(w, pat, t, review, "APPROVED"); !ok {
			return row, false, r
		}
	}
	three, ran := record.MergePlanNewest(plans, idx, "3")
	if !ran {
		return row, true, nil
	}
	if text, err = mergeFreezePlanText(w, three); err != nil {
		return row, false, mergeReviewCannot("lead", err.Error())
	}
	sha3 := record.MergePlanGet(text, record.MergePlanSha)
	if sha3 == "" {
		return row, false, nil
	}
	var past2, past1 mergeGate3Past
	past2.Is, past2.Known, err = mergeGitPast(w, w.Root, sha2, sha3)
	if err == nil {
		past1.Is, past1.Known, err = mergeGitPast(w, w.Root, sha1, sha3)
	}
	if err != nil {
		return row, false, mergeReviewCannot("lead", err.Error())
	}
	if !mergeGate3Rerun(past2, past1) {
		return row, false, nil
	}
	if three.Pass == math.MaxInt {
		return row, false, mergeReviewCannot("lead", three.Path+" names a pass no number follows")
	}
	row.Pass = three.Pass + 1
	return row, true, nil
}

// mergeGate3Lift is Check 1's pattern, the one rule the verdicts here are read by.
func mergeGate3Lift(w base.World) (pat mergeReviewPattern, r *mergeReviewRefusal) {
	path, step, r := mergeReviewInstalled(w, mergeReviewGateFile, "lead")
	if r != nil {
		return pat, r
	}
	return mergeReviewPatternLift(step, path, "lead")
}

// mergeGate3Quiet is the rows after a merge or a serial check. What stops the reading leaves none and says so in
// one line, for the caller's own answer stands.
func mergeGate3Quiet(w base.World, sprint string) []mergeGate3Row {
	var rows []mergeGate3Row
	pat, r := mergeGate3Lift(w)
	if r == nil {
		rows, r = mergeGate3Rows(w, pat, sprint)
	}
	if r != nil {
		mergeSay(w.Stderr, "WARN: the gate-3 steps sprint %s is owed were not listed: %s", sprint, r.Reason)
		return nil
	}
	return rows
}

// mergeGate3Print prints the rows' lines, less those of one story when but is true.
func mergeGate3Print(w base.World, rows []mergeGate3Row, idx string, but bool) {
	for _, r := range rows {
		if line := r.Line(); !but || !mergeGate3IsOf(line, idx) {
			mergeSay(w.Stdout, "%s", line)
		}
	}
}

// mergeGate3NextLines prints the `next:` lines of the sprint a review file lies in.
func mergeGate3NextLines(w base.World, reviewFile string) {
	if sprint, _, ok := mergeGate3Slot(reviewFile); ok {
		mergeGate3Print(w, mergeGate3Quiet(w, sprint), "", false)
	}
}

// MergeNextGate3 prints, for every story of a sprint whose gates 1 and 2 have both passed, the gate-3 command
// that is run next. With --transcript-dir it first commits the first story's review records in its frozen
// worktree and starts its gate 3.
//
// Exit 0 with Values["persist"] and Values["gate3"], whatever became of the commit and of the gate transition.
// Exit 2: usage; the sprint is no number; no number follows the newest gate-3 pass; a rule, the plan directory, a plan or a review file could not be read, and then
// nothing is committed or started; or the start lock could not be made, and then the two values are set. Every plan is
// read before anything is printed. For a review file without --transcript-dir, the lines of the stories before it are
// printed.
func MergeNextGate3(w base.World, args []string) base.Result {
	sprint, transcriptDir, ok := mergeGate3Args(args)
	if !ok {
		return base.Usage(w, MergeNextGate3Verb)
	}
	refused := func(r *mergeReviewRefusal) base.Result {
		mergeSay(w.Stdout, "%s", r.Line())
		return base.Result{Exit: r.Exit}
	}
	if !mergeFreezeDigits(sprint) {
		return refused(mergeReviewCannot("lead", MergeNextGate3Verb+" takes the sprint number, not '"+sprint+"'"))
	}
	l, r := mergeReviewLoadVerdict(w, "code-review", "lead")
	if r != nil {
		return refused(r)
	}
	if r = mergeGate3PlansRead(w, sprint); r != nil {
		return refused(r)
	}
	rows, r := mergeGate3Rows(w, l.Pattern, sprint)
	if transcriptDir == "" {
		mergeGate3Print(w, rows, "", false)
	}
	if r != nil {
		return refused(r)
	}
	persist, gate3, exit := mergeGate3None, mergeGate3None, 0
	if transcriptDir != "" && len(rows) > 0 {
		persist, gate3, exit = mergeGate3StartFirst(w, rows, sprint, transcriptDir)
	}
	return base.Result{Exit: exit, Values: map[string]string{"persist": persist, "gate3": gate3}}
}

// mergeGate3StartFirst persists and starts the first row and prints the rest.
func mergeGate3StartFirst(w base.World, rows []mergeGate3Row, sprint, transcriptDir string) (persist, gate3 string, exit int) {
	first := rows[0]
	p := mergeGate3Persist(w, sprint, first.Index)
	persist, gate3 = p.Persist, p.Gate3
	if p.Go {
		gate3, exit = mergeGate3Run(w, first, transcriptDir)
	}
	// A void freeze is cured by the re-pin, never by this story's own line.
	if gate3 != mergeGate3Started && !p.Void {
		mergeSay(w.Stdout, "%s", first.Line())
	}
	mergeGate3Print(w, rows[1:], "", false)
	return persist, gate3, exit
}
