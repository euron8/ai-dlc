package update

import (
	"fmt"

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
	a.refs.Proj, err = applyProj(w, r.proj)
	return a, err
}

// applyProj opens the project the call is about, as projShared does, and refuses a caller whose GIT_DIR names another.
func applyProj(w base.World, had Proj) (Proj, error) {
	p, err := projShared(w, had, w.Root)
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

// region asks whether the report that was approved is this pull's. An outcome other than "" stops the pull.
func (a *applyPull) region() (outcome string, err error) {
	refs := ReportRefs{Dist: a.req.Dist.Dir(), Base: a.req.Base, Theirs: a.req.Theirs, rel: a.req.Dist, proj: a.refs.Proj}
	report, err := a.refs.Proj.Path(ReportRel)
	if err != nil {
		return "", err
	}
	v, err := ReportVerify(a.w, refs, ReportVerifyOptions{Report: report, ForApply: true})
	if err != nil {
		return "", err
	}
	out, err := applyRegion(v)
	if err != nil {
		return "", err
	}
	a.rep.Rows = append(a.rep.Rows, out.Rows...)
	a.rep.Decisions = append(a.rep.Decisions, out.Decisions...)
	if out.Outcome != "" {
		a.rep.Cause = v.Cause
	}
	return out.Outcome, nil
}

// stamped is the commit the stamp names.
func (a *applyPull) stamped(s Stamp) (string, error) {
	at, err := a.refs.Dist.Commit(s.Commit.Value)
	if err != nil {
		return "", fmt.Errorf("%s names the release %s, and this clone does not give it: fetch it into %s, then run this again: %w", StampRel, base.ShownName(s.Commit.Value), base.ShownName(a.refs.Dist.Dir()), err)
	}
	return at, nil
}
