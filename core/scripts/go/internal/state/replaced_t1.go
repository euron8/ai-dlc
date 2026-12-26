package state

import "ai-dlc/internal/base"

// The rows of unit T1: the six scripts whose work the story, review and requirements verbs took over. Every
// form has a command.

// storyReplacedRows is every row of the unit: the old file, the form, the command after the program.
func storyReplacedRows() [][3]string {
	const scripts, sh = "core/scripts/", ".sh"
	ledger := scripts + "requirements-bookkeeping" + sh
	return [][3]string{
		{scripts + "story-transition" + sh, "", StoryTransitionVerb},
		{scripts + "dispatch-story" + sh, "", StoryDispatchVerb},
		{scripts + "sprint-integration-check" + sh, "", StoryIntegrateVerb},
		{scripts + "sprint-review-seats" + sh, "", ReviewSeatsVerb},
		{scripts + "check-sprint-review-verdicts" + sh, "", ReviewVerdictsVerb},
		{ledger, "--precheck", RequirementsPrecheckVerb},
		{ledger, "--rederive", RequirementsRederiveVerb},
		{ledger, "--mirror-lr", RequirementsMirrorLRVerb},
		{ledger, "--seal", RequirementsSealVerb},
	}
}

func init() {
	for _, r := range storyReplacedRows() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Verb: "ai-dlc " + r[2]})
	}
}
