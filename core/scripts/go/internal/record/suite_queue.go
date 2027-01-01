package record

import "ai-dlc/internal/base"

const (
	// SuiteAdmittedEnv is set on what runs with the box's suite lock held: what finds it does not queue again,
	// since the lock is its own parent's.
	SuiteAdmittedEnv = "AI_DLC_SUITE_ADMITTED"
	// SuiteProbeEnv names the project's admission probe.
	SuiteProbeEnv = "AI_DLC_SUITE_ADMISSION_PROBE"
	// SuiteLineTag opens every line the queue writes of itself.
	SuiteLineTag = "SUITE-ADMISSION: "
)

// SuiteProbeDeclared is the probe a run has to queue behind: "" with none declared, and "" inside a suite that
// an admitted run started.
func SuiteProbeDeclared(w base.World) string {
	if w.Env(SuiteAdmittedEnv) != "" {
		return ""
	}
	return w.Env(SuiteProbeEnv)
}

// SuiteOutcome is what came of asking for the box's suite lock.
type SuiteOutcome int

const (
	SuiteCannot  SuiteOutcome = iota // it could not be asked: a probe error, an unusable lock, a bad setting
	SuiteRefused                     // not admitted: the lock is held or the probe refuses
	SuiteRan                         // admitted, and run has returned
)

// SuiteAnswer is the queue's answer. Reason is why run was not called, "" when it was.
type SuiteAnswer struct {
	Outcome SuiteOutcome
	Reason  string
}

// SuiteQueue runs run with the box's suite lock held, once the project's admission probe admits it. verb is the
// verb that asks. With wait the call waits in this process, slice after slice, until it is admitted or the probe
// has refused its full count of slices; without it there is one try at the lock and one run of the probe. A
// caller asks only when SuiteProbeDeclared answers a probe.
type SuiteQueue func(w base.World, verb string, wait bool, run func()) SuiteAnswer

// SuiteQueued is the queue, which unit state provides when it is linked.
var SuiteQueued SuiteQueue = suiteQueueAbsent

func suiteQueueAbsent(base.World, string, bool, func()) SuiteAnswer {
	return SuiteAnswer{Outcome: SuiteCannot, Reason: "the box's suite queue is provided by unit state (ai-dlc/internal/state), which this program does not link"}
}
