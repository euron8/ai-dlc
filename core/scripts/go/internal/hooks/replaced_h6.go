package hooks

import "ai-dlc/internal/base"

// The rows of unit H6: the three hook files whose checks are rows of the one hook program.

const shcmdReplacedNote = "now inside " + shcmdEntry + "-hook"

// shcmdReplacedOld are the three old files, from the distribution's root.
func shcmdReplacedOld() []string {
	const dir = "core/hooks/" + shcmdEntry + "-"
	return []string{
		dir + "foreground-budget" + shcmdExt,
		dir + "commit-inflight-guard" + shcmdExt,
		dir + "advisor-gate" + shcmdExt,
	}
}

func init() {
	for _, old := range shcmdReplacedOld() {
		base.AddReplaced(base.Replacement{Old: old, Note: shcmdReplacedNote})
	}
}
