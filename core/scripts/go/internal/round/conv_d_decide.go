package round

import "strings"

// convTerminalFacts is what the terminal arm reads: the last pass and what the series learned on the way.
type convTerminalFacts struct {
	File        string
	Verdict     string // the last pass's verdict, normalized; "" when it has none
	StallLive   bool
	CeilingLive bool
	ScopeGrew   int
}

// convTerminal is the terminal arm's finding: "" when the last pass says the exit condition is met, or when a
// live stall or a live release ceiling has already said what to do about a pass that does not.
func convTerminal(f convTerminalFacts) string {
	switch f.Verdict {
	case convVerdictMet:
		return ""
	case convVerdictDivergent:
		return "the series ends at " + f.File + " with " + convVerdictDivergent + ": the cycle diverged and was never brought back, and a gate cannot pass over a hard block. " +
			"Fix: run no further pass on the artifact as it stands; put the divergence to the operator, who picks the kind; change what is under review as one of " +
			strings.Join(convKinds, " ") + " and write the resolution record; then run one pass on the resolved artifact as the next pass number of this same series, declaring `resolves_divergence:`."
	case "":
		return "the series ends at " + f.File + " with no verdict at all, so the gate has nothing to read. Fix: stamp the pass's verdict."
	}
	switch {
	case f.StallLive || f.CeilingLive:
		return ""
	case f.ScopeGrew > 0:
		return "the series ends at " + f.File + " with " + f.Verdict + " after " + convItoa(f.ScopeGrew) +
			" pass(es) that found CRITICALs in scope added since the pass before them: the cycle is being asked to converge on a moving artifact, and another pass will review whatever was added since this one. " +
			"Fix: freeze the artifact under review, cut the added scope, and run the cycle to a clean pass on the frozen scope."
	}
	return "the series ends at " + f.File + " with " + f.Verdict + ": the cycle's own last pass says the exit condition is not met. " +
		"Fix: run another pass to a clean verdict, or, when the residue is already clean, stamp the verdict the residue supports."
}
