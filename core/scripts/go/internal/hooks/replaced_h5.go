package hooks

import "ai-dlc/internal/base"

// The rows of unit H5: the nine hook files whose checks are rows of the one hook program.

const lifeReplacedNote = "now inside ai-dlc-hook"

// lifeReplacedChecks are the nine checks, by the names the table gives them.
func lifeReplacedChecks() []string {
	return []string{"continue", "driver-signal", "context-sensor", "precompact", "postcompact", "recover",
		"recover-gate", "rules-floor", "handoff-entry"}
}

// lifeReplacedOld is a check's old file, from the distribution's root.
func lifeReplacedOld(check string) string { return "core/hooks/ai-dlc-" + check + ".s" + "h" }

func init() {
	for _, c := range lifeReplacedChecks() {
		base.AddReplaced(base.Replacement{Old: lifeReplacedOld(c), Note: lifeReplacedNote})
	}
}
