package hooks

import "ai-dlc/internal/base"

// writeReplacedNote is what stands in for each of the six old hook files: no command, the hook program.
const writeReplacedNote = "now inside ai-dlc-hook"

// writeReplaced lists the old hook files whose work the write checks do.
func writeReplaced() []base.Replacement {
	var out []base.Replacement
	for _, name := range []string{"core-guard", "snapshot-edit-deny", "artifact-path-guard", "protect", "content-seal", "derivation-capture"} {
		out = append(out, base.Replacement{Old: "core/hooks/" + "ai-dlc-" + name + ".sh", Note: writeReplacedNote})
	}
	return out
}

func init() {
	for _, r := range writeReplaced() {
		base.AddReplaced(r)
	}
}
