package derive

import "ai-dlc/internal/base"

// The rows of unit L3: the two scripts whose work is in this package.

// replacedProgramNote is the note of a form no person runs: only programs called it, and each of those
// calls a function of this package instead.
const replacedProgramNote = "called by programs only; now a function in derive"

func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	check := scripts + "validate-artifact-derivations" + ".sh"
	for _, form := range []string{"", "--all"} {
		base.AddReplaced(base.Replacement{Old: check, Form: form, Verb: prog + CheckVerb})
	}
	for _, form := range []string{"--list", "--run-cmd", "--explain-cmd", "--shift-text"} {
		base.AddReplaced(base.Replacement{Old: check, Form: form, Note: replacedProgramNote})
	}
	owed := scripts + "check-owed-derivations" + ".sh"
	for _, form := range []string{"", "--summary"} {
		base.AddReplaced(base.Replacement{Old: owed, Form: form, Verb: prog + OwedVerb})
	}
	for _, form := range []string{"--scope", "--scope-batch"} {
		base.AddReplaced(base.Replacement{Old: owed, Form: form, Note: replacedProgramNote})
	}
}
