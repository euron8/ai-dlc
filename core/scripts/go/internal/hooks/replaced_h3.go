package hooks

import "ai-dlc/internal/base"

// The one row of unit H3: a hook has no command of its own.
func init() {
	base.AddReplaced(base.Replacement{Old: "core/hooks/" + "ai-dlc-" + "gate-remediation-guard" + ".sh",
		Note: "Go check gate-remediation-guard of ai-dlc-hook; no command"})
}
