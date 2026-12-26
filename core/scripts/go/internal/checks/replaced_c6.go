package checks

import "ai-dlc/internal/base"

// The rows of unit C6: six check scripts on the installed layout.

// replacedC6 is every use of the six: the old file's name less its ending, the form, the command after the
// program, and where there is none, why.
func replacedC6() [][4]string {
	const audit = "audit-rule-files"
	return [][4]string{
		{audit, "", RulefileVerb},
		{audit, "--fail-on=local", RulefileVerb + " --fail-on local"},
		{audit, "--fail-on=local-deterministic", RulefileVerb + " --fail-on local-deterministic"},
		{audit, "--fail-on=deterministic", RulefileVerb + " --fail-on deterministic"},
		{audit, "--list", "", "the Go function checks.RulefileCorpus answers it; no command does"},
		{"validate-layer-entries", "", LayerVerb},
		{"validate-hook-registration", "", HookregVerb},
		{"validate-artifact-paths", "", ArtpathVerb},
		{"validate-fixture-drivability", "", DrivableVerb},
		{"validate-write-format-steering", "", WritefmtVerb},
	}
}

func init() {
	for _, r := range replacedC6() {
		verb := r[2]
		if verb != "" {
			verb = "ai-dlc " + verb
		}
		base.AddReplaced(base.Replacement{Old: "core/scripts/" + r[0] + "." + "sh", Form: r[1], Verb: verb, Note: r[3]})
	}
}
