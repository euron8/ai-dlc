package update

import "ai-dlc/internal/base"

// The rows of unit U1: the version check, which is a verb here, and the four files the shell engine's programs
// shared, whose work is Go functions of this package.

const (
	replacedReconcile = "core/skills/ai-dlc-update/reconcile/"
	replacedInside    = "inside ai-dlc-update"
	replacedInPull    = replacedInside + " pull"
)

func init() {
	for _, r := range []base.Replacement{
		{Old: "scripts/check-version" + ".sh", Verb: "ai-dlc-update " + LatestVerb},
		{Old: replacedReconcile + "dist-clone" + ".sh", Note: replacedInPull},
		{Old: replacedReconcile + "pull-key" + ".sh", Note: replacedInPull + "; the kept detector answers and their fingerprint are gone"},
		{Old: replacedReconcile + "consumer-read" + ".sh", Note: replacedInside},
		{Old: replacedReconcile + "lib" + ".sh", Note: replacedInside},
	} {
		base.AddReplaced(r)
	}
}
