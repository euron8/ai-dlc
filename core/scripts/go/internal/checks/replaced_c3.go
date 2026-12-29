package checks

import "ai-dlc/internal/base"

// The rows of unit C3: nine check scripts, one row per form.

// specReplaced is every form: the old file's short name, the form, the command after the program, and the
// note of a form with no command.
func specReplaced() [][4]string {
	return [][4]string{
		{"spec-join", "", SpecJoinVerb, ""},
		{"spec-shape", "", SpecShapeFileVerb, ""},
		{"spec-shape", "--sprint", SpecShapeSprintVerb, ""},
		{"spec-adoption", "--verdict", AdoptVerdictVerb, ""},
		{"spec-adoption", "--declare", AdoptDeclareVerb, ""},
		{"spec-adoption", "--report", "", "nothing replaces it"},
		{"locked-anchor", "", AnchorVerb, ""},
		{"locked-anchor", "--emit-blocks", "", "Go function AnchorBlocks; no command"},
		{"ac-falsifiability", "", FalsifyVerb, ""},
		{"request-coverage", "", CoverageVerb, ""},
		{"request-coverage", "vrc_opening_steps", "", "Go function CoverageOpeningSteps; no command"},
		{"scope-confirmation", "", ScopeVerb, ""},
		{"draft-stamps", "", DraftsVerb, ""},
		{"mutation-red", "", MutateVerb, ""},
	}
}

func init() {
	for _, r := range specReplaced() {
		row := base.Replacement{Old: replacedOld(r[0]), Form: r[1], Note: r[3]}
		if r[2] != "" {
			row.Verb = "ai-dlc " + r[2]
		}
		base.AddReplaced(row)
	}
}
