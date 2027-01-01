package round

// The words of the convergence rule that other units read: the three verbs, the states a series can be in, the
// names of the values an answer carries, and the numbers the rule counts against.

// The three verbs. Each takes `(--series <prefix> | <pass file>...) [--transcript F] [--transcript-dir D]`.
const (
	ConvergeVerb      = "round converge"       // the gate's full verdict on a series
	ConvergeStateVerb = "round converge-state" // whether another pass is permitted
	ConvergeKindsVerb = "round converge-kinds" // which resolution kinds a record could use
)

const convergeUsage = "(--series <prefix> | <pass file>...) [--transcript <file>] [--transcript-dir <dir>]"

// The states of a series. The first three permit another step; the six after them are stops.
const (
	ConvStateContinue  = "CONTINUE"
	ConvStateConverged = "CONVERGED"
	ConvStateResolved  = "RESOLVED"
	ConvStateUnfilled  = "UNFILLED"
	ConvStateDivergent = "DIVERGENT"
	ConvStateStalled   = "STALLED"
	ConvStateCapped    = "CAPPED"
	ConvStateReopened  = "REOPENED"
	ConvStateCeiling   = "CEILING"
)

// ConvStopStates are the six stops, in no order that means anything.
func ConvStopStates() []string {
	return []string{ConvStateUnfilled, ConvStateDivergent, ConvStateStalled, ConvStateCapped, ConvStateReopened, ConvStateCeiling}
}

// ConvStateIsStop says whether a state word names a stop. An empty or unknown word is not one.
func ConvStateIsStop(state string) bool {
	for _, s := range ConvStopStates() {
		if s == state {
			return true
		}
	}
	return false
}

// The names of the values in an answer's Result.Values.
const (
	ConvValueState        = "state"        // one of the nine state words; absent when the series could not be judged
	ConvValuePass         = "pass"         // the terminal pass file
	ConvValueEarlier      = "earlier"      // with DIVERGENT, REOPENED or CAPPED: the first pass at that stop a later pass ran past without a standing record; with CEILING: the pass of the newest release, when a later one ran past it
	ConvValueAfter        = "after"        // with ConvValueEarlier: the pass right after that one, which declares its record
	ConvValueWay          = "way"          // with ConvValueEarlier: one of the ConvWay words
	ConvValueRecord       = "record"       // with ConvValueEarlier: the record that way, or the ceiling, is about
	ConvValueFix          = "fix"          // with UNFILLED, and with any other stop beside ConvValueOwes: the instruction that is to be followed first
	ConvValueOutcome      = "outcome"      // why there is no state
	ConvValueUnjudged     = "unjudged"     // lines `<arm>\t<reason word>`: arms that could not judge
	ConvValueKinds        = "kinds"        // lines `<KIND>\tRUNNABLE` or `<KIND>\tREFUSED\t<arm>\t<reason>`
	ConvValueUnverifiable = "unverifiable" // lines `<record>\t<why>`: citations or timers nothing could check
	ConvValueLate         = "late"         // a timed decision's late operator record
	ConvValueUnbounded    = "unbounded"    // times a citation was verified with no time bound
)

// What stands between a stop that a later pass ran past and its release.
const (
	ConvWayWrite   = "write"   // no record: write it and declare it
	ConvWayMend    = "mend"    // its record is there and does not stand, and is not declared
	ConvWayDeclare = "declare" // its record is there and stands, and is not declared
	ConvWayNamed   = "named"   // the later pass declares a record already, which is not there or does not stand
	ConvWayOther   = "other"   // the later pass declares the record of another pass
	ConvWayAside   = "aside"   // the later pass read the same bytes, so that no record can stand
)

// The outcome words.
const (
	ConvOutcomeNoSeries      = "no-series"
	ConvOutcomeUnadjudicable = "unadjudicable"
	ConvOutcomeCouldNotRun   = "could-not-run"
)

// ConvStallThreshold is how many passes in a row may hold one blocking count above the ceiling before the
// series is stalled.
const ConvStallThreshold = 2

// ConvReleaseCeilingDefault is how many releasing records one series may carry when the environment names no
// other number.
const ConvReleaseCeilingDefault = 1

// ConvReleaseCeilingEnv names the environment variable that replaces ConvReleaseCeilingDefault.
const ConvReleaseCeilingEnv = "AI_DLC_RESOLUTION_CEILING"
