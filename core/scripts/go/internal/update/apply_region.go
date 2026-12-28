package update

import (
	"fmt"
	"maps"
	"strings"

	"ai-dlc/internal/base"
)

// applyPull is one pull at work: its commits resolved, its project open, and the report it fills.
type applyPull struct {
	w       base.World
	req     ApplyRequest
	refs    ClassifyRefs
	answers applyAnswers
	rep     ApplyReport
	left    []string // dropped files that git would not remove
}

// applyOpen resolves both refs before anything else. A full id the clone does not hold is an error here.
func applyOpen(w base.World, r ApplyRequest) (*applyPull, error) {
	if r.Dist == nil {
		return nil, fmt.Errorf("no clone of the releases was given")
	}
	a := &applyPull{w: w, req: r, answers: applyAnswers{w: w}, refs: ClassifyRefs{Dist: r.Dist}}
	var err error
	if a.refs.Base, err = r.Dist.Commit(r.Base); err != nil {
		return nil, err
	}
	if a.refs.Theirs, err = r.Dist.Commit(r.Theirs); err != nil {
		return nil, err
	}
	a.refs.Proj, err = applyProj(w)
	return a, err
}

// applyProj opens the project the call is about, and refuses a caller whose GIT_DIR names another.
func applyProj(w base.World) (Proj, error) {
	p, err := ProjOpen(w, w.Root)
	if err == nil {
		_, err = p.OwnGit()
	}
	return p, err
}

// stop ends a pull that has something to be fixed first.
func (a *applyPull) stop(outcome string) (ApplyReport, error) {
	a.rep.Outcome, a.rep.Exit = outcome, 1
	return a.rep, nil
}

// fail ends a pull that could not tell. The report keeps what was done until then.
func (a *applyPull) fail(err error) (ApplyReport, error) {
	a.rep.Exit = 2
	return a.rep, err
}

// asked looks the asks up and keeps what was found. It is true when none is open.
func (a *applyPull) asked(asks []ApplyAsk) (bool, error) {
	found, err := a.answers.all(asks)
	if err != nil {
		return false, err
	}
	for _, d := range found.Decisions {
		if !applyHolds(a.rep.Decisions, d) {
			a.rep.Decisions = append(a.rep.Decisions, d)
		}
	}
	a.rep.Asks = append(a.rep.Asks, found.Open...)
	a.rep.Short = append(a.rep.Short, found.Short...)
	if a.rep.Untaken == nil {
		a.rep.Untaken = map[ApplyAsk]string{}
	}
	maps.Copy(a.rep.Untaken, found.Untaken)
	return len(found.Open) == 0, nil
}

// ledger asks whether every question the pull raised was answered.
func (a *applyPull) ledger() (bool, error) {
	asks, err := applyLedgerAsks(a.refs.Proj)
	if err != nil {
		return false, err
	}
	return a.asked(asks)
}

// region asks whether the operator approved what is about to be written. An outcome other than "" stops the pull.
func (a *applyPull) region() (outcome string, err error) {
	refs := ReportRefs{Dist: a.req.Dist.Dir(), Base: a.req.Base, Theirs: a.req.Theirs, rel: a.req.Dist}
	report, err := a.refs.Proj.Path(ReportRel)
	if err != nil {
		return "", err
	}
	in := applyRegionIn{}
	if in.Verdict, err = ReportVerify(a.w, refs, ReportVerifyOptions{Report: report, ForApply: true}); err != nil {
		return "", err
	}
	v := in.Verdict
	open := v.Outcome == ReportBlockersResolved || v.Outcome == ReportRerendered
	if open && len(v.UnseenRows) > 0 {
		var text strings.Builder
		for _, r := range v.UnseenRows {
			text.WriteString(r.Text + "\n")
		}
		asks, err := KeyRegionAsks(a.req.Dist, a.refs.Theirs, a.refs.Proj, []byte(text.String()))
		if err != nil {
			return "", err
		}
		in.Asking = len(asks)
		if in.Answered, err = a.answers.by(ApplyAsk{Digest: v.Digest}, v.Label); err != nil {
			return "", err
		}
	}
	out, err := applyRegion(in)
	if err != nil {
		return "", err
	}
	a.rep.Rows = append(a.rep.Rows, out.Rows...)
	a.rep.Decisions = append(a.rep.Decisions, out.Decisions...)
	if out.Outcome != "" {
		a.rep.Cause, a.rep.Question, a.rep.Label = v.Cause, out.Question, ""
		if out.Question != "" {
			a.rep.Label = v.Label
			a.rep.Asks = append(a.rep.Asks, ApplyAsk{Family: ApplyReapprovalOwed, Path: ReportRel, Digest: v.Digest})
		}
		return out.Outcome, nil
	}
	if !open {
		return "", nil // the approved region is what renders now, so every ask in it still stands
	}
	return a.regionAsks(refs)
}

// regionAsks holds every ask of the approved region that does not render any more against the answers.
func (a *applyPull) regionAsks(refs ReportRefs) (outcome string, err error) {
	rec, found, err := ReportRecordRead(a.w)
	if err != nil || !found {
		return "", err
	}
	now, err := ReportRender(a.w, refs)
	if err != nil {
		return "", err
	}
	ask := func(region string) ([]KeyAsk, error) {
		return KeyRegionAsks(a.req.Dist, a.refs.Theirs, a.refs.Proj, []byte(region))
	}
	was, err := ask(rec.Region)
	if err != nil {
		return "", err
	}
	is, err := ask(now.Text)
	if err != nil {
		return "", err
	}
	clear, err := a.asked(applyRegionGone(was, is))
	if err != nil || clear {
		return "", err
	}
	return ApplyAskOpen, nil
}

// stamped is the commit the stamp names.
func (a *applyPull) stamped(s Stamp) (string, error) {
	at, err := a.refs.Dist.Commit(s.Commit.Value)
	if err != nil {
		return "", fmt.Errorf("%s names the release %s, and this clone does not give it: fetch it into %s, then run this again: %w", StampRel, base.ShownName(s.Commit.Value), base.ShownName(a.refs.Dist.Dir()), err)
	}
	return at, nil
}

func applyHolds(all []ApplyDecision, d ApplyDecision) bool {
	for _, x := range all {
		if x == d {
			return true
		}
	}
	return false
}
