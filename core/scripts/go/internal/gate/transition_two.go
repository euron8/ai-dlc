package gate

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/shard"
)

// two is gate 2, the QA validation of the go-signal commit.
func (t *transitionRun) two() {
	var prior, sha string
	if t.listCaptures(); t.stopped() {
		return
	}
	if t.pass > 1 {
		var ok bool
		if prior, sha, ok = t.prior("prior-validation", transitionQA); !ok {
			return
		}
		if t.twoRuleA(prior, sha); t.stopped() {
			return
		}
	}
	t.recordCopied()
	t.handoff("handoff-gate2", checks.HandoffEvidenceVerb, checks.HandoffEvidence, "--gate2", t.ask.Story, t.ask.Base, t.sha)
	t.handoff("handoff-smoke", checks.HandoffSmokeVerb, checks.HandoffSmoke, t.ask.Story, t.ask.Base, t.sha)
	if t.stopped() {
		return
	}
	if t.pass > 1 && (t.twoAfterThree(prior, sha) || t.stopped() || t.recordOnly(prior)) {
		return
	}
	if dir, parted := t.partition(transitionQA, nil, transitionTry{Base: t.ask.Base}); parted {
		// Before any QA seat: the partition's manifest is trusted only while no seat has touched it.
		r := runRule(t.w, round.MergeRecordPartition, []string{dir})
		if exit := transitionExit(r); exit != 0 {
			t.fail(exit, "record-partition", "run it from the lead checkout, with the worktree added from it: "+t.again(),
				"%s %s:\n%s", round.MergeRecordPartitionVerb, base.ShownName(dir), transitionSaid(r))
		}
	}
	if t.pass > 1 {
		t.carried(prior)
	}
}

// twoRuleA decides whether gate 1 runs together with this gate 2: when the rework since the last review that
// stands changes code. That review is the prior QA pass, or a later gate-1 re-review that approved the rework.
func (t *transitionRun) twoRuleA(qa, qaSha string) {
	const check = "gate1-review"
	g, file, err := t.gate1Reviews()
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
		return
	}
	if len(g.Forms) > 1 {
		t.refuse(check, "keep the story's gate-1 reviews under the one form gate 1 ran under, then "+t.again(),
			"gate-1 reviews of %s stand under %d forms of its index (%s) in %s of %s or %s", t.ask.Index, len(g.Forms), strings.Join(g.Forms, " "), base.ShownName(transitionReviewDir(t.ask.Sprint)), base.ShownName(t.tree), base.ShownName(t.w.Root))
		return
	}
	kind, base1, rests := "qa", qaSha, qa
	if g.Pass == 0 {
		t.log("Rule A: no gate-1 review of %s in %s or %s; the base is the QA reviewed-sha", g.Index, base.ShownName(t.tree), base.ShownName(t.w.Root))
	} else if sha, newer := t.gate1Newer(check, g.Index, file, qa, qaSha); newer {
		kind, base1, rests = "gate1", sha, file
	}
	if t.stopped() {
		return
	}
	t.plan.Add(record.GatePlanRuleABase, kind+" "+base1+" "+rests)
	a := t.route(func(w base.World) shard.PartRouteAnswer {
		return shard.PartGate1Rerun(w, t.tree, base1, t.sha, t.captures)
	})
	if a.Word == shard.PartRouteSkip {
		t.log("%s", a.Line)
		return
	}
	t.log("Rule A: %s; gate 1 re-runs together with this gate 2 on the frozen sha %s", a.Line, transitionShort(t.sha))
	args := []string{g.Index, transitionOne, "--pass", strconv.Itoa(g.Pass + 1), "-C", t.tree, "--base", t.ask.Base, "--sprint", t.ask.Sprint, "--story-file", t.ask.Story}
	o := transitionRunGate(t.w, args)
	if o.Exit != 0 {
		t.fail(o.Exit, "gate1-together", "mend what that gate 1 names, then "+t.again(), "the gate 1 that runs with this gate 2 (%s, pass %d) ended with exit %d:\n%s",
			g.Index, g.Pass+1, o.Exit, strings.Join(o.Said, "\n"))
		return
	}
	t.said = append(t.said, o.Said...)
	t.plan.Add(record.GatePlanGate1, o.Plan)
}

// gate1Newer says whether the newest gate-1 review stands for the rework: it approves a commit past the one QA
// validated and in the frozen history. One that approves the same commit or an earlier one is older than the
// rework; any other place in history is a refusal.
func (t *transitionRun) gate1Newer(check, index, file, qa, qaSha string) (sha string, newer bool) {
	mend := fmt.Sprintf("repair the gate-1 review record of story %s (a full re-review names a sha in the frozen history), then %s", index, t.again())
	sha, ok := t.reviewed(check, file)
	if !ok {
		return "", false
	}
	word, exit, said := t.verdict(file, transitionCode)
	if exit != 0 {
		t.fail(exit, check, mend, "the verdict of %s cannot be read: %s", base.ShownName(file), said)
		return "", false
	}
	if word != "APPROVED" {
		t.log("Rule A: the newest gate-1 review %s reads %s, not APPROVED, so it does not count; the base is the QA reviewed-sha", base.ShownName(file), word)
		return "", false
	}
	ends, ok := t.commits(check, qa, qaSha, file, sha)
	if ok && ends == nil {
		t.refuse(check, mend, "the reviewed-sha %s of %s names no commit in %s", sha, base.ShownName(file), base.ShownName(t.tree))
	}
	if ends == nil {
		return "", false
	}
	was, is := ends[0], ends[1]
	var before, after, frozen bool
	for _, q := range []struct {
		to   *bool
		a, b string
	}{{&before, is, was}, {&after, was, is}, {&frozen, is, t.sha}} {
		var err error
		if *q.to, err = t.ancestor(q.a, q.b); err != nil {
			t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
			return "", false
		}
	}
	switch {
	case before:
		t.log("Rule A: the newest gate-1 review %s approves %s, the QA reviewed-sha or one before it, so it is older than the rework; the base is the QA reviewed-sha", base.ShownName(file), is)
	case after && frozen:
		return is, true
	case after:
		t.refuse(check, mend, "%s approves %s, which is past the QA reviewed-sha %s and not in the history of the frozen sha %s", base.ShownName(file), is, was, t.sha)
	default:
		t.refuse(check, mend, "%s approves %s, and the QA reviewed-sha %s (%s) is neither before nor after it", base.ShownName(file), is, was, base.ShownName(qa))
	}
	return "", false
}

// recordCopied holds the story file in the project's root to the frozen commit's: its Dev Agent Record is there,
// is not empty and is the same, byte for byte but for carriage returns at line ends. Nothing is copied here.
func (t *transitionRun) recordCopied() {
	const check = "dar-fold"
	fold := "copy the story branch's Dev Agent Record into the story file of the sprint branch, then " + t.again()
	path := t.w.Root + "/" + t.ask.Story
	there, err := transitionFile(t.w, path)
	var root []byte
	if err == nil && there {
		root, err = t.w.FS.ReadFile(path)
	}
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "the sprint branch's story file: %v", err)
		return
	}
	if !there {
		t.refuse(check, fold, "the sprint branch's story file %s is not there", base.ShownName(path))
		return
	}
	list := t.git("ls-tree", "-z", t.sha, "--", t.ask.Story)
	if list.Err == nil && list.Exit == 0 && len(list.Stdout) == 0 {
		t.refuse(check, "commit the story file on the story branch, then "+t.again(), "%s is not committed at %s in %s", base.ShownName(t.ask.Story), transitionShort(t.sha), base.ShownName(t.tree))
		return
	}
	frozen := list
	if list.Err == nil && list.Exit == 0 {
		frozen = t.git("cat-file", "blob", t.sha+":"+t.ask.Story)
	}
	if frozen.Err != nil || frozen.Exit != 0 {
		t.cannotRun(check, "mend what it names, then "+t.again(), "git cannot read %s at %s%s", base.ShownName(t.ask.Story), transitionShort(t.sha), transitionGitSaid(frozen))
		return
	}
	const noText = "%s holds a NUL or bytes that are not UTF-8, so its Dev Agent Record cannot be told"
	switch read := transitionRecords(root); {
	case transitionNoText(frozen.Stdout):
		t.refuse(check, "take those bytes out of the story file on the story branch and commit it, then "+t.again(), noText, base.ShownName(t.ask.Story)+" at "+transitionShort(t.sha))
	case transitionNoText(root):
		t.refuse(check, "take those bytes out of "+base.ShownName(path)+", then "+fold, noText, base.ShownName(path))
	case transitionNoRecord(read):
		t.refuse(check, fold, "%s has no Dev Agent Record, or an empty one", base.ShownName(path))
	case read != transitionRecords(frozen.Stdout):
		t.refuse(check, fold, "the Dev Agent Record of %s is not the story branch's at %s", base.ShownName(path), transitionShort(t.sha))
	}
}

// twoAfterThree decides, after a rework gate 3 asked for, whether gate 2 has anything to validate: not when the
// prior QA pass reads PASS and the rework since gate 3 judged is records alone. It then makes the plan of a
// skipped gate and says true.
func (t *transitionRun) twoAfterThree(prior, sha string) (skipped bool) {
	j, err := t.judged()
	if err != nil {
		t.cannotRun("rule-a", "mend what it names, then "+t.again(), "the gate-3 plans of %s: %v", t.ask.Index, err)
		return false
	}
	if j.Pass == 0 {
		return false
	}
	if word, exit, said := t.verdict(prior, "qa"); exit != 0 || word != "PASS" {
		t.log("Rule A at gate 2: the prior QA file %s is not read as PASS (%s), so the pass is a full validation", base.ShownName(prior), said)
		return false
	}
	a := t.route(func(w base.World) shard.PartRouteAnswer {
		return shard.PartRouteG3(w, t.tree, sha, j.Sha, t.sha, t.ask.Story, t.captures)
	})
	if a.Word != shard.PartRouteRoute {
		t.log("Rule A at gate 2: from the QA reviewed-sha %s through the gate-3 plan p%d: %s; the pass is a full validation", transitionShort(sha), j.Pass, a.Line)
		return false
	}
	t.skip("GATE2-SKIP: "+a.Line, record.GatePlanG3Base, fmt.Sprintf("gate2 go=%s g3=%s p%d", sha, j.Sha, j.Pass), transitionThree, j.next())
	return true
}
