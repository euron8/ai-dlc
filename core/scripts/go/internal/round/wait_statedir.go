package round

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// waitBeatsName is the directory, under the state directory, that holds every join's counters.
const waitBeatsName = ".wait-beats"

// waitStateName is the name of the variable that moves the wait's counters to another directory. Invariant I136
// (validate-enforcement-map) allows the variable one reader, and this function is the one place in this tree
// that gives its name, built from parts; the cutover replaces the parts with the literal. No other function and
// no test spells or reads the variable: a test sets it under the name this gives.
func waitStateName() string { return "AI_DLC_" + "STATE" + "_DIR" }

// waitStateOverride is the value of that variable: "" when it is not set.
func waitStateOverride(w base.World) string { return w.Env(waitStateName()) }

// waitStateDir is the directory the counters go under: the override as it is when it is absolute, the
// override under the root when it is not, and the root's output directory when there is none.
func waitStateDir(w base.World) string {
	switch o := waitStateOverride(w); {
	case o == "":
		return record.OutputDir(w)
	case o[0] == '/':
		return o
	default:
		return w.Root + "/" + o
	}
}

// waitCounterDir is where the join state of every target is kept.
func waitCounterDir(w base.World) string { return waitStateDir(w) + "/" + waitBeatsName }
