package round

import "ai-dlc/internal/base"

// The rows of unit D5: the round-brief generator, one row a round kind, and the dispatch-brief renderer.

// briefReplacedRounds and briefReplacedDispatch are the old files, their names built from parts.
func briefReplacedRounds() string {
	return "core/scripts/" + "gen-round-briefs" + ".sh"
}

func briefReplacedDispatch() string {
	return "core/scripts/" + "render-brief" + ".sh"
}

// briefReplacedHelp is the note of the old generator's help form: each verb prints its own usage.
const briefReplacedHelp = "no command: each `round brief` verb prints its own usage when its arguments cannot be taken"

// briefReplacedRows is every form of the generator: the form, the command after the program.
func briefReplacedRows() [][2]string {
	return [][2]string{
		{"--round review", BriefAdversaryVerb + " --round review"},
		{"--round elicitation", BriefAdversaryVerb + " --round elicitation"},
		{"--round repair", BriefRepairVerb},
		{"--round repair --plan-file", BriefCrossVerb},
		{"--round repair-single", BriefSingleVerb},
		{"--round party", BriefPartyVerb},
	}
}

func init() {
	for _, r := range briefReplacedRows() {
		base.AddReplaced(base.Replacement{Old: briefReplacedRounds(), Form: r[0], Verb: "ai-dlc " + r[1]})
	}
	base.AddReplaced(base.Replacement{Old: briefReplacedRounds(), Form: "--help", Note: briefReplacedHelp})
	base.AddReplaced(base.Replacement{Old: briefReplacedDispatch(), Verb: "ai-dlc " + BriefDispatchVerb})
}
