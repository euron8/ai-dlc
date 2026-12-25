package record

import "ai-dlc/internal/base"

// sprintOldScript is the distribution path of the program these verbs replace.
const sprintOldScript = "core/scripts/" + "sprint-status" + ".sh"

// sprintReplaced lists what replaces each form of the old program. The list readers have no command: a
// later unit calls the exported functions. Two forms were never called and nothing replaces them.
func sprintReplaced() []base.Replacement {
	const program = "ai-dlc "
	const library = "library; no command"
	const nothing = "nothing replaces it"
	return []base.Replacement{
		{Old: sprintOldScript, Form: "sprint-id", Verb: program + SprintIDVerb},
		{Old: sprintOldScript, Form: "roll", Verb: program + SprintRollVerb},
		{Old: sprintOldScript, Form: "close", Verb: program + SprintCloseVerb},
		{Old: sprintOldScript, Form: "check-stories", Verb: program + SprintCheckVerb},
		{Old: sprintOldScript, Form: "derive-stories", Verb: program + SprintDeriveVerb},
		{Old: sprintOldScript, Form: "list-edges", Verb: program + SprintEdgesVerb},
		{Old: sprintOldScript, Form: "story-status", Note: library},
		{Old: sprintOldScript, Form: "list-stories", Note: library},
		{Old: sprintOldScript, Form: "view-history", Note: library},
		{Old: sprintOldScript, Form: "stem-names", Note: library},
		{Old: sprintOldScript, Form: "--render", Note: nothing},
		{Old: sprintOldScript, Form: "--check <file>", Note: nothing},
	}
}

func init() {
	for _, r := range sprintReplaced() {
		base.AddReplaced(r)
	}
}
