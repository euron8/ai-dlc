package gate

import (
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// one is gate 1, the code review of what the developer committed.
func (t *transitionRun) one() {
	span := t.ask.Base + ".." + transitionShort(t.sha)
	out := t.git("rev-list", "--no-merges", "--count", t.ask.Base+".."+t.sha)
	n := trimBlanks(oneLine(string(out.Stdout)))
	switch {
	case out.Err != nil || out.Exit != 0 || !isDigits(n):
		t.cannotRun("commit-presence", "pass the gate-1 manifest's base as --base, then "+t.again(), "git cannot read %s in %s%s", span, base.ShownName(t.tree), transitionGitSaid(out))
	case n == "0":
		t.refuse("commit-presence", "resume or re-dispatch the dev before gating, then "+t.again(), "%s has no commit but merges: the dev produced no deliverable", span)
	}
	if t.stopped() {
		return
	}
	t.handoff("handoff-evidence", checks.HandoffEvidenceVerb, checks.HandoffEvidence, t.ask.Story, t.ask.Base, t.sha)
	t.handoff("handoff-strategy", checks.HandoffStrategyVerb, checks.HandoffStrategy, t.sha, t.ask.Story)
	if t.stopped() {
		return
	}
	if t.listCaptures(); t.stopped() {
		return
	}
	if t.pass == 1 {
		t.partition(transitionCode, nil, transitionTry{Base: t.ask.Base})
		return
	}
	prior, sha, ok := t.prior("prior-review", transitionCode)
	if !ok || t.oneAfterThree(prior, sha) || t.stopped() {
		return
	}
	if !t.recordOnly(prior) {
		t.reviewAgain(prior, sha)
	}
	// Asked again of the worktree as the partition leaves it.
	t.handoff("handoff-evidence", checks.HandoffEvidenceVerb, checks.HandoffEvidence, t.ask.Story, t.ask.Base, t.sha)
}

// reviewAgain partitions a re-review: by what the prior one's findings name when that can be told, else from the
// prior's commit, else from the base.
func (t *transitionRun) reviewAgain(prior, sha string) {
	var a shard.PartNarrowAnswer
	r := t.route(func(w base.World) shard.PartRouteAnswer {
		a = shard.PartNarrow(w, t.tree, prior, t.sha, t.captures)
		return a.PartRouteAnswer
	})
	tries := []transitionTry{{Base: sha}, {Base: t.ask.Base}}
	if r.Word == shard.PartRouteNarrow {
		tries = append([]transitionTry{{Base: sha, Prior: prior}}, tries...)
	}
	t.partition(transitionCode, []string{a.Line, a.ResidueLine}, tries...)
	t.carried(prior)
}

// oneAfterThree decides, after a rework gate 3 asked for, whether gate 1 has anything to review: not when its
// prior review approved a commit at or before the one gate 3 judged, and nothing since then changes code. It then
// makes the plan of a skipped gate and says true. A gate 1 on the very commit gate 3 judged is the re-review gate
// 3 asked for, and always runs.
func (t *transitionRun) oneAfterThree(prior, sha string) (skipped bool) {
	const check = "rule-a"
	j, err := t.judged()
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "the gate-3 plans of %s: %v", t.ask.Index, err)
		return false
	}
	if j.Pass == 0 {
		return false
	}
	three := "the gate-3 plan p" + strconv.Itoa(j.Pass)
	ends, ok := t.commits(check, prior, sha, j.Path, j.Sha)
	if !ok {
		return false
	}
	past := false
	if ends != nil {
		if past, err = t.ancestor(ends[0], ends[1]); err != nil {
			t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
			return false
		}
	}
	if !past {
		t.log("Rule A at gate 1: %s judged %s, which does not descend from the prior reviewed-sha %s; no gate-3 rework, so the pass is a re-review", base.ShownName(three), j.Sha, sha)
		return false
	}
	if ends[1] == t.sha {
		t.log("Rule A at gate 1: %s judged the frozen sha %s itself: a re-review gate 3 asked for, so it runs", base.ShownName(three), transitionShort(t.sha))
		return false
	}
	if word, exit, said := t.verdict(prior, transitionCode); exit != 0 || word != "APPROVED" {
		t.log("Rule A at gate 1: the prior review %s is not read as APPROVED (%s), so the pass is a re-review", base.ShownName(prior), said)
		return false
	}
	a := t.route(func(w base.World) shard.PartRouteAnswer {
		return shard.PartGate1Rerun(w, t.tree, sha, t.sha, t.captures)
	})
	if a.Word != shard.PartRouteSkip {
		t.log("Rule A at gate 1: %s", a.Line)
		return false
	}
	t.skip(a.Line, record.GatePlanRuleABase, "gate1 "+sha+" "+prior, transitionTwo, "<next QA pass>")
	return true
}

// skip makes the plan of a gate that dispatches no seat: why, what it rests on, and the gate to run in its place.
func (t *transitionRun) skip(why, key, rests, gate, pass string) {
	t.plan.Gate, t.plan.Route = record.GatePlanSkip, "skip "+why
	t.plan.Add(key, rests)
	line := transitionNextLine(t.ask, gate, pass, t.tree)
	t.plan.Add(record.GatePlanNext, line)
	t.said = append(t.said, TransitionVerb+": gate "+t.ask.Gate+" dispatches no seat after the gate-3 rework ("+why+"). Run in its place: "+line)
}

// commits is the whole names of a review's commit and of another record's. nil with ok: the second names no
// commit here. The first naming none is a refusal: a review of what is not there.
func (t *transitionRun) commits(check, review, a, other, b string) (ends []string, ok bool) {
	for _, c := range [][2]string{{a, review}, {b, other}} {
		sha, there, err := t.commit(c[0])
		if err != nil {
			t.cannotRun(check, "mend what it names, then "+t.again(), "%s: %v", base.ShownName(c[1]), err)
			return nil, false
		}
		if !there && c[1] == other {
			return nil, true
		}
		if !there {
			t.refuse(check, "repair that record, then "+t.again(), "the reviewed-sha %s of %s names no commit in %s", c[0], base.ShownName(c[1]), base.ShownName(t.tree))
			return nil, false
		}
		ends = append(ends, sha)
	}
	return ends, true
}
