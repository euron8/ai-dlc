package hooks

// The command words the three shell-command checks recognise in a command line and print in a reason.
//
// The words in the first block belong to a unit that is not built yet (the gate runner). They are
// written here once, as that unit's card fixes them, and nowhere else in this package; shcmd_names_test.go
// fails as soon as that package exports a constant with the same text, which is the day the word here is
// replaced by that export.
const (
	shcmdGateArms  = "gate arms"
	shcmdGateClose = "gate close"
)

// shcmdBorrowed lists the words above with the package that will own each, for the test.
var shcmdBorrowed = map[string][]string{
	"gate": {shcmdGateArms, shcmdGateClose},
}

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
