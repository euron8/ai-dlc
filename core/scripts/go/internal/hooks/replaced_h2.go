package hooks

import "ai-dlc/internal/base"

// The rows of unit H2: the hook files whose checks are rows of the one hook program.

const agentReplacedNote = "now inside " + shcmdEntry + "-hook"

// agentReplaced are the old files, from the distribution's root, and the one mode that nothing replaces.
func agentReplaced() []base.Replacement {
	const dir = "core/hooks/" + shcmdEntry + "-"
	const guard = dir + "dispatch-guard" + shcmdExt
	return []base.Replacement{
		{Old: guard, Note: agentReplacedNote},
		{Old: guard, Form: "--hold-status", Note: "deleted; nothing replaces it"},
		{Old: dir + "inflight-row" + shcmdExt, Note: agentReplacedNote},
		{Old: dir + "listagents-poll" + shcmdExt, Note: agentReplacedNote},
		{Old: dir + "subagent-probe" + shcmdExt, Note: agentReplacedNote},
		{Old: dir + "escalation-delivery" + shcmdExt, Note: agentReplacedNote},
	}
}

func init() {
	for _, r := range agentReplaced() {
		base.AddReplaced(r)
	}
}
