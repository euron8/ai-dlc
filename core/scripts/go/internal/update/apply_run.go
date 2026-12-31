package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// run is ApplyRun once both commits are known.
func (a *applyPull) run() (ApplyReport, error) {
	if stands, err := a.flight(); err != nil {
		return a.fail(err)
	} else if stands.arrived != "" {
		a.rep.Cause = stands.arrived
		return a.stop(ApplyAlreadyApplied)
	}
	if outcome, err := a.region(); err != nil {
		return a.fail(err)
	} else if outcome != "" {
		return a.stop(outcome)
	}
	return a.bring()
}

// bring writes the release into the project. Everything is read, and every target looked at, before the
// first write, but for the repair of a run that was stopped.
func (a *applyPull) bring() (ApplyReport, error) {
	stands, err := a.flight()
	if err != nil {
		return a.fail(err)
	}
	stamp := stands.stamp
	files, err := applyRelease(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	if conflict, err := a.goBefore(stamp, files); err != nil {
		return a.fail(err)
	} else if conflict {
		return a.stop(ApplyGoTreeConflict)
	}
	facts, err := a.facts(files)
	if err != nil {
		return a.fail(err)
	}
	facts.Kept, facts.Same = stands.marker, stands.same
	plan, err := applyPlanOf(facts)
	if err != nil {
		return a.fail(err)
	}
	if err := a.ready(plan.Steps); err != nil {
		return a.fail(err)
	}
	joined, err := ClassifyJoin(a.w, a.refs)
	if err != nil {
		return a.fail(err)
	}
	a.rep.Rows = append(a.rep.Rows, plan.Rows...)

	// The marker stands from here until the finish.
	a.rep.Wrote = true
	if err := applyMarkerWrite(a.w, plan.Marker); err != nil {
		return a.fail(err)
	}
	steps, err := a.respell(applyShips(files), plan.Steps)
	if err != nil {
		return a.fail(err)
	}
	if err := a.write(steps); err != nil {
		return a.fail(err)
	}
	if done, err := a.goStep(applyGoSwap(a.w, a.refs.Dist, a.refs.Proj, stamp, a.refs.Theirs)); err != nil {
		return a.fail(err)
	} else if !done {
		return a.stop(ApplyGoTreeConflict)
	}
	if err := a.placed(files); err != nil {
		return a.fail(err)
	}
	if err := a.ignored(facts.Scaffolds); err != nil {
		return a.fail(err)
	}
	in, err := IncomingBuild(a.w, a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	rows, decisions, err := applyDeriveRun(a.w, a.refs, in, joined, a.req.Carried)
	a.rep.Rows, a.rep.Decisions = append(a.rep.Rows, rows...), append(a.rep.Decisions, decisions...)
	if err != nil {
		return a.fail(err)
	}
	a.rep.Outcome = ApplyApplied
	if applyOutstanding(a.rep.Rows, ApplyWorklist, ApplyDecide) {
		a.rep.Outcome = ApplyWithheld
	}
	plan.Marker.Open = applyOpenOf(append(plan.Left, a.left...), rows)
	if err := applyMarkerWrite(a.w, plan.Marker); err != nil {
		return a.fail(err)
	}
	if err := a.after(in); err != nil {
		return a.fail(err)
	}
	return a.rep, nil
}

// applyOpenOf is what an apply that reached its end leaves open: each dropped file that stays, and a comparison of
// derivations that asks for a decision.
func applyOpenOf(left []string, derived []ApplyRow) (open []applyMarkerOpen) {
	slices.Sort(left)
	for _, rel := range slices.Compact(left) {
		open = append(open, applyMarkerOpen{applyOpenDeletion, rel})
	}
	if applyOutstanding(derived, ApplyDecide) {
		open = append(open, applyMarkerOpen{Word: applyOpenDerive})
	}
	return open
}

// applyOutstanding says whether a row of one of these kinds holds the stamp.
func applyOutstanding(rows []ApplyRow, kinds ...string) bool {
	return slices.ContainsFunc(rows, func(r ApplyRow) bool { return !r.Advisory && slices.Contains(kinds, r.Kind) })
}

// goBefore ends a stopped exchange of the Go tree and asks whether the tree may be replaced.
func (a *applyPull) goBefore(stamp Stamp, files map[string]DistFile) (conflict bool, err error) {
	d, p, theirs := a.refs.Dist, a.refs.Proj, a.refs.Theirs
	if done, err := a.goStep(applyGoRepair(a.w, d, p, stamp, theirs)); err != nil || !done {
		return true, err
	}
	if err := a.strays(files); err != nil {
		return false, err
	}
	v, err := IncomingSafe(a.w, d, p, stamp, theirs)
	if err != nil {
		return false, err
	}
	switch v.Outcome {
	case IncomingOK:
		return false, nil
	case IncomingEdited:
		done, err := a.goStep(applyGoCheck(a.w, d, p, stamp, theirs))
		if err == nil && done {
			err = fmt.Errorf("whether %s was edited is not agreed: %s", applyGoTreeRel, applyShownList(v.Paths))
		}
		return true, err
	case IncomingAbsent:
		return false, errors.New("the release has no Go tree, so nothing of it could look at the project once it is written")
	}
	return false, fmt.Errorf("the release's own program does not work here (%s): %s", v.Outcome, v.Detail)
}

// goStep takes over what a step on the Go tree did. It is true when the pull may go on.
func (a *applyPull) goStep(done applyGoDone, err error) (bool, error) {
	a.rep.Wrote = a.rep.Wrote || done.Wrote
	a.rep.Rows = append(a.rep.Rows, done.Rows...)
	return len(done.Rows) == 0, err
}

// placed looks at the tree as it stands after the writes: no declared file is missing and each has theirs' mode.
func (a *applyPull) placed(files map[string]DistFile) error {
	missing, err := a.missing(files)
	if err != nil {
		return err
	}
	for _, f := range missing {
		if slices.ContainsFunc(a.rep.Rows, func(r ApplyRow) bool {
			return r.Kind != ApplyResolved && (r.Subject == base.ShownName(f.Core) || r.Subject == base.ShownName(f.Project))
		}) {
			continue // its own row says what is to be done
		}
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, "declared-missing", f.Project, "the release has this core file and the project does not. %s", a.restore(f)))
	}
	modes, err := a.modes(files)
	if err != nil {
		return err
	}
	for _, f := range modes {
		code := "not-executable"
		if f.Theirs.Mode != "755" {
			code = "extra-executable"
		}
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, code, f.Project, "%s", applyModeStep(f)))
	}
	return nil
}

func applyModeStep(f applyFile) string {
	sign := "+x"
	if f.Theirs.Mode != "755" {
		sign = "-x"
	}
	return "its mode is not the release's: run `chmod " + sign + " " + nextQuote(f.Project) + "`"
}

// restore is the command that writes theirs' copy of a file, to be run from the project's root.
func (a *applyPull) restore(f applyFile) string {
	at := nextQuote(f.Project)
	cmd := nextShowTo("git -C "+nextQuote(a.refs.Dist.Dir()), nextQuote(a.refs.Theirs+":"+f.Core), at)
	if cut := strings.LastIndex(f.Project, "/"); cut > 0 {
		cmd = "mkdir -p -- " + nextQuote(f.Project[:cut]) + " && " + cmd
	}
	// A file that is there keeps its mode when it is written over.
	mode := " && chmod -x "
	if f.Theirs.Mode == "755" {
		mode = " && chmod +x "
	}
	cmd += mode + at
	if !slices.Contains(ClassifySited(), f.Core) {
		return "Restore it from the project's root: `" + cmd + "`"
	}
	then := "read the restored file for a {token} left in a place that setup fills in"
	if strings.HasPrefix(f.Project, ".claude/team-roles/") {
		then = "run `" + NextStep(ApplyTokensVerb) + "`, which must find none"
	}
	return "Restore the project's own copy from its history if there is one, for it holds values that setup filled in. Otherwise write the release's: `" +
		cmd + "`, fill in each {token} of setup, and " + then
}

// ignored warns of a file made once that git will not commit.
func (a *applyPull) ignored(made []applyScaffold) error {
	in, err := ignoreWorkTree(a.w)
	if err != nil || !in {
		return err
	}
	for _, s := range made {
		if _, there, err := a.refs.Proj.Lstat(s.Rel); err != nil {
			return err
		} else if !there {
			continue
		}
		state, rule, err := ignoreState(a.w, s.Rel)
		if err != nil {
			return err
		}
		switch state {
		case ignoreSeen, ignoreExact:
		case ignoreHidden:
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyWorklist, "scaffold-ignored", s.Rel, "%s", ignoreRemedy(s.Rel, rule)))
		default:
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyWorklist, "scaffold-ignore-unchecked", s.Rel, "%s", ignoreUnknown(s.Rel, rule)))
		}
	}
	return nil
}

// after has the incoming release judge what was written. Its rows are advice and hold no stamp.
func (a *applyPull) after(in Incoming) error {
	out := a.w.Run(in.Command(a.refs.Proj.Root(), "ai-dlc-update", append(strings.Split(ApplyAfterVerb, " "),
		"--dist", a.refs.Dist.Dir(), "--base", a.refs.Base, "--theirs", a.refs.Theirs)...))
	a.refs.Proj.moved()
	if out.Err != nil {
		return fmt.Errorf("the incoming release's %s did not run: %w", ApplyAfterVerb, shownErr(out.Err))
	}
	rows, err := applyAfterParse(out.Stdout)
	if err != nil {
		return fmt.Errorf("%w (exit %d)%s", err, out.Exit, distSaid(out))
	}
	if out.Exit != applyAfterExit(rows) {
		return fmt.Errorf("%s of the incoming release exited %d and its rows say %d%s", ApplyAfterVerb, out.Exit, applyAfterExit(rows), distSaid(out))
	}
	a.rep.Rows = append(a.rep.Rows, rows...)
	return nil
}

// classifyCheck is ApplyClassifyCheck once both commits are known. A file whose test fails or cannot be made is one for
// the session, and so is every file without filled values.
func (a *applyPull) classifyCheck() (ApplyReport, error) {
	buckets := ClassifyBuckets(a.w, a.refs)
	if err := buckets.Err(); err != nil {
		return a.fail(fmt.Errorf("the files of the pull were not classified: %w", err))
	}
	was, err := applyRelease(a.refs.Dist, a.refs.Base)
	if err != nil {
		return a.fail(err)
	}
	now, err := applyRelease(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	for _, c := range buckets.Rows {
		if c.Bucket != ClassifyBothChanged || strings.HasPrefix(c.Core, applyGoTreeCore) {
			continue
		}
		x := applyFile{Core: c.Core, Project: c.Project, Bucket: c.Bucket, Base: applyReleaseSide(was, c.Core), Theirs: applyReleaseSide(now, c.Core)}
		x.Sited = slices.Contains(ClassifySited(), c.Core)
		if x.Ours, err = applyProjectSide(a.refs.Proj, c.Project); err != nil {
			return a.fail(err)
		}
		check := ApplyCheck{Core: c.Core, Project: c.Project}
		switch err := a.mergeFacts(&x); {
		case err != nil:
			check.Why = err.Error()
		case len(x.Retired) > 0:
			check.Why = "it still uses something a release retired: " + strings.Join(x.Retired, "; ")
		case x.Site == applySiteNo:
			check.Why = "what the project changed is more than the values filled in at setup, or theirs does not merge beside them"
		default:
			check.Clean = true
		}
		a.rep.Checks = append(a.rep.Checks, check)
	}
	a.rep.Outcome = ApplyClear
	return a.rep, nil
}

// applyShownList is the names as a message lists them, each on the message's own line.
func applyShownList(names []string) string {
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = base.ShownName(n)
	}
	return strings.Join(shown, " ")
}
