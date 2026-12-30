package round

import "ai-dlc/internal/base"

// convGateArms is every arm only the gate's verdict asks, in the order they are asked. Neither of the two
// other verbs reaches one of them.
func (r *convRun) convGateArms() []func() *base.Result {
	return []func() *base.Result{
		r.convArmTwice,
		r.convArmK, r.convArmK2, r.convArmK3,
		r.convArmN, r.convArmR, r.convArmL,
		r.convArmH, r.convArmJ2,
		r.convArmJ3, r.convArmP1J, r.convArmJ3Deferral,
	}
}

// convWire hands the gate's arms what the parts before them learned: the era the cap was judged by, and the
// reader of the project's install history. Arm L dates by the project the last pass's directory physically
// stands in, every other arm by the one above the first pass as its path is spelled.
func (r *convRun) convWire() {
	if r.core.Era.State != "" {
		r.n.era, r.n.eraDone = r.core.Era, true
	}
	r.h.stamp, r.j2.stamp = r.convKSeriesStamp, r.convKSeriesStamp
	r.elic.stamp = func(release string) (string, string) {
		dir, err := base.PhysicalPath(r.w.FS, r.w.Cwd, convDir(r.passes[r.convLast()].File))
		if err == nil {
			dir, err = convKAbove(r.w, dir)
		}
		if err != nil {
			return "", convKStampUnread
		}
		return r.convKStampAt(dir, release)
	}
}

// convGate is the gate's verdict once the series is judged: every gate arm, the terminal arm, and the answer.
func (r *convRun) convGate() base.Result {
	r.convWire()
	return r.convGateRun(r.convGateArms())
}

// convGateRun asks the arms in order and stops at the first that could not run; then the terminal arm and the
// answer.
func (r *convRun) convGateRun(arms []func() *base.Result) base.Result {
	for _, arm := range arms {
		res := arm()
		if res == nil {
			res = r.k.fault
		}
		if res != nil {
			if res.Values == nil {
				res.Values = map[string]string{}
			}
			res.Values[ConvValueOutcome] = ConvOutcomeCouldNotRun
			return *res
		}
	}
	c, last := &r.core, r.passes[r.convLast()]
	if text := convTerminal(convTerminalFacts{
		File: last.File, Verdict: last.Verdict, StallLive: c.StallLive, CeilingLive: c.CeilingLive, ScopeGrew: c.ScopeGrew,
	}); text != "" {
		r.fail("D", last.File, text)
	}
	r.set(ConvValuePass, last.File)
	r.set(ConvValueUnbounded, convItoa(c.Unbounded))
	r.convSetLists()
	if r.unadjudicable {
		r.set(ConvValueOutcome, ConvOutcomeUnadjudicable)
	}
	if len(r.findings) > 0 {
		r.say("FAIL: %d convergence violation(s).", len(r.findings))
		return r.result(1)
	}
	r.say("PASS: the cycle converged -- last pass stamps %s, no divergent pass left unresolved, every verdict adjudicable, the series in chronological order.", convVerdictMet)
	r.say("      unbounded-citation: %d verified with no timestamp bound.", c.Unbounded)
	return r.result(0)
}
