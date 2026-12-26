package checks

import "ai-dlc/internal/base"

// replacedC5 lists what replaces each form of the five old rules on budgets and held state. The gate log's
// evidence rule has no command: the gate calls ArtifactBudgetEvidence.
func replacedC5() []base.Replacement {
	const program = "ai-dlc "
	old := func(rule string) string { return "core/scripts/validate-" + rule + "." + "sh" }
	const only, retro = "--only pipeline-snapshot.md", "--warn-only --fail-on pipeline-snapshot.md"
	return []base.Replacement{
		{Old: old("artifact-budget"), Form: "", Verb: program + ArtifactBudgetVerb},
		{Old: old("artifact-budget"), Form: "--stamps-only", Verb: program + ArtifactBudgetVerb},
		{Old: old("artifact-budget"), Form: "--measure", Verb: program + ArtifactBudgetVerb},
		{Old: old("artifact-budget"), Form: "--check-evidence", Note: "now inside ai-dlc gate"},
		{Old: old("artifact-budget"), Form: only, Verb: program + ArtifactBudgetVerb + " " + only},
		{Old: old("artifact-budget"), Form: retro, Verb: program + ArtifactBudgetVerb + " " + retro},
		{Old: old("held-stories"), Form: "", Verb: program + HeldStoriesVerb},
		{Old: old("held-stories"), Form: "--gate-population", Verb: program + HeldPopulationVerb},
		{Old: old("snapshot-conservation"), Form: "", Verb: program + ConserveVerb},
		{Old: old("reattach-budget"), Form: "", Verb: program + ReattachVerb},
		{Old: old("compact-window"), Form: "", Verb: program + WindowVerb},
	}
}

func init() {
	for _, r := range replacedC5() {
		base.AddReplaced(r)
	}
}
