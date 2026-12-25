package record

import "ai-dlc/internal/base"

// The rows of unit R4: the two scripts whose verbs are in this package, and the libraries whose work is now
// Go functions here.

const (
	replacedLibraryNote = "library; no command"
	replacedGoneNote    = "deleted; nothing replaces it"
)

func init() {
	const scripts, hooks, prog = "core/scripts/", "core/hooks/ai-dlc-", "ai-dlc "
	base.AddReplaced(base.Replacement{Old: scripts + "gate-slice" + ".sh", Verb: prog + GatesliceVerb})
	cp := scripts + "gate-checkpoint" + ".sh"
	for _, r := range [][2]string{
		{"open", CheckpointOpenVerb},
		{"record", CheckpointPutVerb},
		{"done", CheckpointDoneVerb},
		{"list", CheckpointListVerb},
		{"close", CheckpointCloseVerb},
		{"current", CheckpointCurrentVerb},
	} {
		base.AddReplaced(base.Replacement{Old: cp, Form: r[0], Verb: prog + r[1]})
	}
	for _, form := range []string{"busy", "ledger-dir"} {
		base.AddReplaced(base.Replacement{Old: cp, Form: form, Note: replacedLibraryNote})
	}
	for _, form := range []string{"clear", "--self-probe"} {
		base.AddReplaced(base.Replacement{Old: cp, Form: form, Note: replacedGoneNote})
	}
	base.AddReplaced(base.Replacement{Old: scripts + "wfd-start-of" + ".sh", Note: replacedLibraryNote})
	for _, lib := range []string{
		"handoff-pending", "protected-set", "prepush-refusal", "window", "gate-pending", "usage-tokens",
		"context-provenance", "advisor-detect",
	} {
		base.AddReplaced(base.Replacement{Old: hooks + lib + ".sh", Note: replacedLibraryNote})
	}
}
