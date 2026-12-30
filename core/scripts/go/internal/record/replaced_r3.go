package record

import "ai-dlc/internal/base"

// decReplaced lists what replaces each form of the two old programs this unit's verbs stand in for. The
// history readers have no command: a later unit calls the exported functions.
func decReplaced() []base.Replacement {
	const program = "ai-dlc "
	timed := "core/scripts/" + "timed-decision" + ".sh"
	rulings := "core/scripts/" + "standing-rulings" + ".sh"
	return []base.Replacement{
		{Old: timed, Form: "proceed", Verb: program + DecProceedVerb},
		{Old: timed, Form: "verify", Verb: program + DecVerifyVerb},
		{Old: timed, Form: "pre-act", Verb: program + DecPreActVerb},
		{Old: timed, Form: "arm", Verb: program + DecArmVerb},
		{Old: timed, Form: "entry filed by hand", Verb: program + DecFileVerb},
		{Old: timed, Form: "entries", Note: replacedLibraryNote},
		{Old: timed, Form: "own-words", Note: replacedLibraryNote},
		{Old: rulings, Form: "lookup", Verb: program + DecRulingLookupVerb},
		{Old: rulings, Form: "check", Note: "no command; " + DecRulingLookupVerb + " reports the same findings"},
		{Old: rulings, Form: "grammar", Note: "nothing replaces it"},
	}
}

func init() {
	for _, r := range decReplaced() {
		base.AddReplaced(r)
	}
}
