package hooks

import "ai-dlc/internal/gate"

// The command words the three shell-command checks recognise in a command line and print in a reason: the gate
// runner's own.
const (
	shcmdGateArms  = gate.ArmsVerb
	shcmdGateClose = gate.CloseVerb
)

// shcmdEntry is the file name of the program every verb is run through, in whatever directory it stands.
const shcmdEntry = "ai-" + "dlc"

// The file names commands had before the verbs. A command line already in a transcript, or typed from an
// old habit, names one of these; each is matched by its file name behind any directory.
const (
	shcmdExt             = ".s" + "h"
	shcmdOldWait         = "wait-for-deliverable" + shcmdExt
	shcmdOldGateRun      = "gate-run" + shcmdExt
	shcmdOldCheckpoint   = "gate-checkpoint" + shcmdExt
	shcmdOldSnapUpdate   = "snapshot-update" + shcmdExt
	shcmdOldSnapRotate   = "rotate-snapshot-archive" + shcmdExt
	shcmdOldHandoffRun   = "handoff-run" + shcmdExt
	shcmdOldSteerAudit   = "validate-steering-budget" + shcmdExt
	shcmdOldFlagMark     = "--mark"
	shcmdOldFlagRepair   = "--mark-repair"
	shcmdOldFlagStatus   = "--status"
	shcmdOldFlagDispatch = "--dispatch-ts"
)
