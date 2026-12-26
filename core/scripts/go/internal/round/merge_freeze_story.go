package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

type mergeFreezeFound int

const (
	mergeFreezeFoundAll        mergeFreezeFound = iota
	mergeFreezeFoundNoDir                       // the sprint has no plan directory
	mergeFreezeFoundNoPlan                      // the story has no gate-2 plan
	mergeFreezeFoundNoWorktree                  // that plan names no worktree
)

// mergeFreezePlanText is a listed plan's bytes. A plan that is gone by now has none; one that is there and cannot
// be read, or that holds a zero byte, is an error, for its values are not known.
func mergeFreezePlanText(w base.World, p record.MergePlan) ([]byte, error) {
	data, err := w.FS.ReadFile(p.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the plan %s cannot be read: %w", p.Path, err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("the plan %s holds a zero byte", p.Path)
	}
	return data, nil
}

func mergeFreezeGate1Read(w base.World, plans []record.MergePlan, idx string) (g mergeFreezeGate1, err error) {
	g = mergeFreezeGate1Of(plans, idx)
	if g.Forms == 1 {
		g.Text, err = mergeFreezePlanText(w, g.Plan)
	}
	return g, err
}

// mergeFreezePlansOf finds a story's plans: the one resolution, of the persist and of MergeFreezeStory. The
// error says the plan directory, or a plan the answer rests on, could not be read.
func mergeFreezePlansOf(w base.World, sprint, story string) (p mergeFreezePlans, found mergeFreezeFound, err error) {
	p = mergeFreezePlans{Sprint: sprint, Story: story}
	dir := record.MergePlanDir(w, sprint)
	if st, err := w.FS.Stat(dir); errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir {
		return p, mergeFreezeFoundNoDir, nil
	}
	plans, err := record.MergePlanList(w, sprint)
	if err != nil {
		return p, mergeFreezeFoundNoPlan, fmt.Errorf("the plan directory %s cannot be read: %w", dir, err)
	}
	for i, next := range mergeFreezeTop(plans, story) {
		text, err := mergeFreezePlanText(w, next)
		if err != nil {
			return p, mergeFreezeFoundNoPlan, err
		}
		if i > 0 {
			wins, err := mergeFreezeTieAsk(w, p, next, text)
			if err != nil {
				return p, mergeFreezeFoundNoPlan, err
			}
			if !wins {
				continue
			}
		}
		p.Two, p.TwoText = next, text
	}
	if p.Two.Pass == 0 {
		return p, mergeFreezeFoundNoPlan, nil
	}
	if p.One, err = mergeFreezeGate1Read(w, plans, p.Two.Index); err != nil {
		return p, mergeFreezeFoundNoPlan, err
	}
	p.Tree = mergeFreezeTreeAt(w, w.Cwd, p.get(record.MergePlanWorktree))
	if p.Tree.Err != nil {
		return p, mergeFreezeFoundNoPlan, p.Tree.Err
	}
	if p.Tree.Given == "" {
		return p, mergeFreezeFoundNoWorktree, nil
	}
	return p, mergeFreezeFoundAll, nil
}

func mergeFreezeTieAsk(w base.World, p mergeFreezePlans, next record.MergePlan, text []byte) (wins bool, err error) {
	a, b := p.get(record.MergePlanSha), record.MergePlanGet(text, record.MergePlanSha)
	ahead, behind := false, false
	if a != "" && b != "" && a != b {
		if ahead, _, err = mergeGitPast(w, w.Root, a, b); err == nil && !ahead {
			behind, _, err = mergeGitPast(w, w.Root, b, a)
		}
		if err != nil {
			return false, err
		}
	}
	return mergeFreezeTieWins(next, p.Story, ahead, behind), nil
}

// mergeFreezeRecord is the QA review file the freeze reads: its path below a tree, as printed, and the path it
// is opened at, "" when there is none.
type mergeFreezeRecord struct{ Rel, Shown, Path string }

// mergeFreezeAsk is the freeze over one story's plans: held, or deferred or void with the reason. It prints
// and writes nothing. The error: something it rests on could not be read, or git did not answer.
func mergeFreezeAsk(w base.World, p mergeFreezePlans, rec mergeFreezeRecord) (class, why string, err error) {
	pin := p.pin()
	if sha := p.One.Get(record.MergePlanSha); pin != "" && sha != "" && sha != pin && p.Tree.At != "" {
		// A later gate-1 pass over records alone leaves QA's answer standing.
		past, _, err := mergeGitPast(w, p.Tree.At, pin, sha)
		if err == nil && past {
			why, err = mergeFreezeDiff(w, p.Tree, sha, pin, p.Sprint, "", p.Two.Index)
		}
		if err != nil {
			return "", "", err
		}
		if why != "" {
			return mergeFreezeDeferred, mergeFreezeDeferredText(p.One.Plan.Pass, sha, pin), nil
		}
	}
	if why, err = mergeFreezeHeadAsk(w, p, rec, pin); err != nil {
		return "", "", err
	}
	if why == "" {
		return mergeFreezeHeld, "", nil
	}
	return mergeFreezeVoid, why + " (" + p.pinned(pin) + ")", nil
}

func mergeFreezeHeadAsk(w base.World, p mergeFreezePlans, rec mergeFreezeRecord, pin string) (why string, err error) {
	var out base.Out
	ok := false
	if pin != "" {
		out = p.Tree.git(w, "rev-parse", "HEAD^{commit}", pin+"^{commit}")
		ok = out.Err == nil && out.Exit == 0
	}
	if !ok && pin != "" && p.Tree.At != "" { // one of the two is no commit there, or git did not answer
		both := true
		for _, ref := range []string{"HEAD", pin} {
			sha, err := mergeGitCommit(w, p.Tree.At, ref)
			if err != nil {
				return "", err
			}
			both = both && sha != ""
		}
		if both {
			return "", mergeGitFailed(p.Tree.Given, out)
		}
	}
	head, full, why := mergeFreezeResolved(string(out.Stdout), ok, pin, p.Tree.Given)
	if why != "" {
		return why, nil
	}
	if head != full {
		if why, err = mergeFreezePast(w, p.Tree, head, full); why == "" && err == nil {
			why, err = mergeFreezeDiff(w, p.Tree, head, full, p.Sprint, p.get(record.MergePlanStoryFile), p.Two.Index)
		}
		if why != "" || err != nil {
			return why, err
		}
	}
	if rec.Path == "" {
		return "", nil
	}
	is, err := mergeAdvPlaceIsFile(w, rec.Path)
	var data []byte
	if err == nil && is {
		data, err = w.FS.ReadFile(rec.Path)
	}
	if err != nil {
		return "", fmt.Errorf("the QA record %s cannot be read: %w", rec.Rel, err)
	}
	if !is {
		return "", nil
	}
	sha := mergeReviewParse(data, "", "").ReviewedSha
	if sha.Count == 0 || sha.Word == full {
		return "", nil
	}
	return mergeFreezeRecordAsk(w, p, rec.Rel, sha.Word, head, full)
}

// mergeFreezeRecordAsk is "" when the QA record's commit, not the pinned one, is a whole object name of a
// commit past the pin, in HEAD's history, and past the pin through records alone.
func mergeFreezeRecordAsk(w base.World, p mergeFreezePlans, rel, sha, head, pin string) (string, error) {
	refused := mergeFreezeRecordText(rel, sha, pin)
	if !mergeFreezeFullSha(sha) {
		return refused, nil
	}
	full, err := mergeGitCommit(w, p.Tree.At, sha)
	if err != nil {
		return "", err
	}
	if full == "" {
		return refused, nil
	}
	pairs := [][2]string{{full, pin}}
	if full != head {
		pairs = append(pairs, [2]string{head, full})
	}
	for _, x := range pairs {
		why, err := mergeFreezePast(w, p.Tree, x[0], x[1])
		if err != nil {
			return "", err
		}
		if why != "" {
			return refused, nil
		}
	}
	why, err := mergeFreezeDiff(w, p.Tree, full, pin, p.Sprint, "", p.Two.Index)
	if why != "" {
		why = mergeFreezeRecordDiffText(rel, full, why)
	}
	return why, err
}

// mergeFreezeRepin is the re-pin line, opened by the copy gate 2 needs when it would not find the QA record by
// the plan's own form of the index.
func mergeFreezeRepin(w base.World, p mergeFreezePlans, tree mergeFreezeTree, rec mergeFreezeRecord) string {
	own := p.record()
	line := "repin: "
	if rec.Path != "" {
		inTree, err := tree.has(w, own)
		inRoot, rerr := mergeAdvPlaceIsFile(w, w.Root+"/"+own)
		if err == nil && rerr == nil && !inTree && !inRoot { // the line is advice: what cannot be told adds none
			line += fmt.Sprintf("first copy %s to %s/%s, then ", rec.Shown, tree.Given, own)
		}
	}
	return line + p.repin(tree.Given)
}

// mergeFreezeFindRecord looks for the QA record of the plan's pass: under the plan's own form of the index
// first, then the others, each in the worktree and then in the project root.
// The error: one of them could not be asked for.
func mergeFreezeFindRecord(w base.World, p mergeFreezePlans) (rec mergeFreezeRecord, err error) {
	if p.record() == "" {
		return rec, nil
	}
	for _, form := range mergeFreezeForms(p.Two.Index) {
		rec = mergeFreezeRecord{Rel: p.recordAs(form)}
		is, err := p.Tree.has(w, rec.Rel)
		if err != nil {
			return rec, fmt.Errorf("the QA record %s/%s cannot be read: %w", p.Tree.Given, rec.Rel, err)
		}
		if is {
			rec.Shown, rec.Path = p.Tree.Given+"/"+rec.Rel, p.Tree.At+"/"+rec.Rel
			return rec, nil
		}
		at := w.Root + "/" + rec.Rel
		if is, err = mergeAdvPlaceIsFile(w, at); err != nil {
			return rec, fmt.Errorf("the QA record %s cannot be read: %w", at, err)
		}
		if is {
			rec.Shown, rec.Path = at, at
			return rec, nil
		}
	}
	return rec, nil
}

// MergeFreezeStory answers whether the worktree still holds what the story's gate-2 plan pinned: the question
// gate 3 asks before its first arm. It commits, writes and starts nothing.
//
// Values["freeze"]: held (Exit 0), unpinned (no gate-2 plan, Exit 0), void or deferred (Exit 1), with
// Values["remedy"] the line that says what to do, and Values["note"] a line about gate-1 plans that were not
// looked at. Exit 2, with no value: the question could not be asked, or a
// plan it rests on could not be read.
func MergeFreezeStory(w base.World, sprint, story, worktree string) base.Result {
	refused := func(format string, a ...any) base.Result {
		mergeSay(w.Stdout, "%s", mergeReviewRefusedLine(fmt.Sprintf(format, a...), "lead"))
		return base.Result{Exit: 2}
	}
	values := map[string]string{}
	say := func(key, format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		if key != "" {
			values[key] = line
		}
		mergeSay(w.Stdout, "%s", line)
	}
	answer := func(freeze string, exit int) base.Result {
		values["freeze"] = freeze
		return base.Result{Exit: exit, Values: values}
	}
	if !mergeFreezeDigits(sprint) {
		return refused("--freeze-story takes the sprint number, not '%s'", sprint)
	}
	if story == "" {
		return refused("--freeze-story takes a story index, not ''")
	}
	asked := mergeFreezeTreeAt(w, w.Cwd, worktree)
	if asked.At == "" {
		return refused("--freeze-story: the worktree %s is not enterable", worktree)
	}
	p, found, err := mergeFreezePlansOf(w, sprint, story)
	if err != nil {
		return refused("--freeze-story: %v", err)
	}
	if found == mergeFreezeFoundNoDir || found == mergeFreezeFoundNoPlan {
		say("", "FREEZE-UNPINNED: no gate-2 plan for %s in sprint %s", story, sprint)
		return answer(mergeFreezeUnpinned, 0)
	}
	pin := mergeFreezeOrNone(p.get(record.MergePlanSha))
	rec, err := mergeFreezeFindRecord(w, p)
	named := mergeFreezeTreeAt(w, w.Root, p.Tree.Given)
	if err == nil {
		err = named.Err
	}
	if err != nil {
		return refused("--freeze-story: %v", err)
	}
	if named.At != asked.At {
		say("", "FREEZE-VOID: %s is not the worktree the gate-2 plan names, %s (%s)", worktree, mergeFreezeOrNone(p.Tree.Given), p.pinned(pin))
		say("remedy", "%s", mergeFreezeRepin(w, p, asked, rec))
		return answer(mergeFreezeVoid, 1)
	}
	if own := p.record(); own != "" && rec.Path == "" {
		say("", "FREEZE-DEFERRED: %s waiting for qa: no %s in %s or %s", p.Two.Index, own, p.Tree.Given, w.Root)
		say("remedy", "remedy: dispatch QA from %s (its run writes that file); or, when QA already ran on %s and its record sits under another name, copy THAT record to %s/%s; then re-run gate 3",
			p.Two.Path, pin, p.Tree.Given, own)
		return answer(mergeFreezeDeferred, 1)
	}
	class, why, err := mergeFreezeAsk(w, p, rec)
	if err != nil {
		return refused("--freeze-story: %v", err)
	}
	exit := 0
	switch class {
	case mergeFreezeHeld:
		say("", "FREEZE-HELD: %s (%s)", p.Two.Index, p.pinned(pin))
	case mergeFreezeDeferred:
		say("", "FREEZE-DEFERRED: %s", why)
		exit = 1
	default:
		say("", "FREEZE-VOID: %s", why)
		exit = 1
	}
	if exit != 0 {
		say("remedy", "%s", mergeFreezeRepin(w, p, p.Tree, rec))
	}
	if p.One.Forms > 1 {
		say("note", mergeFreezeNoteText, p.Two.Index)
	}
	return answer(class, exit)
}
