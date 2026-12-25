package seal

import "ai-dlc/internal/base"

// The rows of unit L1: the content seal's script. Two of its forms are verbs here; the others are Go
// functions of this package, called by the units that replace its callers. The recording hook's row is
// the hook unit's.

const (
	replacedLibraryNote = "library; no command"
	replacedGoneNote    = "deleted; nothing replaces it"
)

// replacedOld is the script these rows are for, from the distribution's root.
const replacedOld = "core/scripts/" + "content-seal" + ".sh"

func init() {
	const prog = "ai-dlc "
	base.AddReplaced(base.Replacement{Old: replacedOld, Form: "--check", Verb: prog + CheckVerb})
	base.AddReplaced(base.Replacement{Old: replacedOld, Form: "--record-expect", Verb: prog + RecordVerb})
	for _, form := range []string{
		"--row", "--last-tool-row", "--record", "--program-row", "--first-tool-ts", "--review-shard",
		"--admit-marker", "--agent-ere",
	} {
		base.AddReplaced(base.Replacement{Old: replacedOld, Form: form, Note: replacedLibraryNote})
	}
	base.AddReplaced(base.Replacement{Old: replacedOld, Form: "--batch", Note: replacedGoneNote})
}
