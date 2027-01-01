package round

import "ai-dlc/internal/base"

// convStateFlags is everything the state of a series is decided from.
type convStateFlags struct {
	AfterWalked   bool // a record a pass followed has a wrong after-state, or rests on a pass that owes its artifact_sha
	Reopened      bool // a pass ran on other bytes after the series closed, unresolved
	Ceiling       bool // released too often, the latest by a kind no bytes can check or by a change that is not there
	AfterTerminal bool // a record for the last pass has a wrong after-state and nothing else wrong, or that pass owes its artifact_sha
	Resolved      bool // a valid record resolves the last pass
	EarlierStop   bool // a pass ran after a hard block or a rise in prior scope, unresolved
	CapUnresolved bool // a pass ran after a capped one, unresolved
	Divergent     bool // a hard block or a rise in prior scope
	Stalled       bool
	Capped        bool // the last pass caps the series
	Met           bool // the last pass closes the series
}

// convStateDecide ranks the stops above everything that permits another step, and answers the state and its
// exit: 1 for a stop, 0 otherwise.
func convStateDecide(f convStateFlags) (state string, exit int) {
	switch {
	case f.AfterWalked:
		return ConvStateUnfilled, 1
	case f.Reopened:
		return ConvStateReopened, 1
	case f.Ceiling:
		return ConvStateCeiling, 1
	case f.AfterTerminal && !f.Resolved && !f.CapUnresolved && !f.EarlierStop:
		return ConvStateUnfilled, 1
	case f.EarlierStop || (f.Divergent && !f.Resolved):
		return ConvStateDivergent, 1
	case f.Stalled && !f.Resolved:
		return ConvStateStalled, 1
	case f.CapUnresolved || (f.Capped && !f.Resolved):
		return ConvStateCapped, 1
	case f.Met:
		return ConvStateConverged, 0
	case f.Divergent || f.Stalled || f.Capped:
		return ConvStateResolved, 0
	}
	return ConvStateContinue, 0
}

// convFirst is the earlier of two passes; before is -1 when there is none yet.
func convFirst(before, i int) int {
	if before >= 0 && before < i {
		return before
	}
	return i
}

// convStatePast is the pass a state is about when a later pass ran past it, -1 when the state is about the last pass. released is
// the pass of the newest release.
func convStatePast(state string, stop, reopened, capped, released, last int) int {
	switch state {
	case ConvStateDivergent:
		return stop
	case ConvStateReopened:
		return reopened
	case ConvStateCapped:
		return capped
	case ConvStateCeiling:
		if released < last {
			return released
		}
	}
	return -1
}

// convReading is how a directory named through `..` after a link is read when the path as text and the directory
// the system opens are two directories.
type convReading int

const (
	convReadOne    convReading = iota // refuse: the two readings must name one directory
	convReadText                      // the path as it is spelled
	convReadOpened                    // the directory the system opens
)

// convHookEither picks, of the state answers under the two readings, the one a hook acts on: a stop under
// either reading, else an answer that is not a plain permission, else the permission both gave.
func convHookEither(text, opened base.Result) base.Result {
	stop := func(r base.Result) bool { return r.Exit == 1 && r.Values[ConvValueState] != "" }
	if stop(opened) || text.Exit == 0 && opened.Exit != 0 {
		return opened
	}
	return text
}
