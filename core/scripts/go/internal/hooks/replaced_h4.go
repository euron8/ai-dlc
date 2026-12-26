package hooks

import "ai-dlc/internal/base"

// The rows of unit H4: the six hook files on operator questions, answers and rulings, whose checks are rows
// of the one hook program.

// operReplacedOld are the six old files, from the distribution's root.
func operReplacedOld() []string {
	const dir = "core/hooks/" + shcmdEntry + "-"
	return []string{
		dir + "standing-rulings" + shcmdExt,
		dir + "ask-shape" + shcmdExt,
		dir + "answer-capture" + shcmdExt,
		dir + "pause" + shcmdExt,
		dir + "acknowledge" + shcmdExt,
		dir + "notify" + shcmdExt,
	}
}

func init() {
	for _, old := range operReplacedOld() {
		base.AddReplaced(base.Replacement{Old: old, Note: shcmdReplacedNote})
	}
}
