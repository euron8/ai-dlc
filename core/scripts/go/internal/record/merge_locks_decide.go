package record

import "ai-dlc/internal/base"

// MergeGate3Lock is held by the one process that starts gate 3, from before it asks whether a gate is in flight
// until the gate transition has returned. Nobody waits for it: a second starter is told a start is in progress.
func MergeGate3Lock(ledgerDir string) base.LockSpec {
	return base.LockSpec{Dir: ledgerDir + "/gate3-start.lockdir"}
}
