package shard

import "ai-dlc/internal/base"

// The rows of unit S2: the script whose verb is in this package, and the one whose work is now a Go function
// here (CiteShow), called by the unit that shows a finding's cited lines.
func init() {
	const scripts, end = "core/scripts/", "." + "sh"
	base.AddReplaced(base.Replacement{Old: scripts + "resolve-cited-paths" + end, Verb: "ai-dlc " + CiteResolveVerb})
	base.AddReplaced(base.Replacement{Old: scripts + "show-cites" + end, Note: "library; no command"})
}
