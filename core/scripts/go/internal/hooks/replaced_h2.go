package hooks

import "ai-dlc/internal/base"

// The rows of unit H2: the hook files whose checks are rows of the one hook program. The dispatch guard's and the
// in-flight row's files get theirs when their checks are built.

const agentReplacedNote = "now inside " + shcmdEntry + "-hook"

// agentReplacedOld are the old files, from the distribution's root.
func agentReplacedOld() []string {
	const dir = "core/hooks/" + shcmdEntry + "-"
	return []string{
		dir + "listagents-poll" + shcmdExt,
		dir + "subagent-probe" + shcmdExt,
		dir + "escalation-delivery" + shcmdExt,
	}
}

func init() {
	for _, old := range agentReplacedOld() {
		base.AddReplaced(base.Replacement{Old: old, Note: agentReplacedNote})
	}
}
