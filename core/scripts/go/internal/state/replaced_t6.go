package state

import "ai-dlc/internal/base"

// The rows of unit T6: the four scripts whose work is the sync verbs, one row for each way a script was
// run, because a reader passes none of the old arguments on.
func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	for _, r := range []struct{ old, form, verb string }{
		{"render-agent-definitions", "", SyncAgentsVerb},
		{"render-agent-definitions", "--check", SyncAgentsVerb + " --check"},
		{"sync-taught-schema", "", SyncTaughtSchemaVerb},
		{"sync-taught-schema", "--check", SyncTaughtSchemaVerb + " --check"},
		{"sync-transient-ignore", "", SyncIgnoreVerb},
		{"sync-transient-ignore", "--check", SyncIgnoreVerb + " --check"},
		{"migrate-artifact-paths", "", SyncArtifactPathsVerb},
		{"migrate-artifact-paths", "--apply", SyncArtifactPathsVerb + " --apply"},
	} {
		base.AddReplaced(base.Replacement{Old: scripts + r.old + ".sh", Form: r.form, Verb: prog + r.verb})
	}
}
