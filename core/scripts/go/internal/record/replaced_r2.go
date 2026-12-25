package record

import "ai-dlc/internal/base"

// The rows of unit R2: the two scripts whose work the snapshot verbs took over.
func init() {
	const scripts = "core/scripts/"
	base.AddReplaced(base.Replacement{Old: scripts + "snapshot-update" + ".sh", Verb: "ai-dlc " + SnapshotUpdateVerb})
	base.AddReplaced(base.Replacement{Old: scripts + "rotate-snapshot-archive" + ".sh", Verb: "ai-dlc " + SnapshotRotateVerb})
}
