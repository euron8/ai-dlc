package steer

import "ai-dlc/internal/base"

// replaced lists what replaces each form of the old steering check. The batch form has no command: a
// program calls CiteBatch.
func replaced() []base.Replacement {
	const program = "ai-dlc "
	old := "core/scripts/" + oldSteeringName
	return []base.Replacement{
		{Old: old, Form: "", Verb: program + VerbAudit},
		{Old: old, Form: "--count", Verb: program + VerbAudit},
		{Old: old, Form: "--cite", Verb: program + VerbCite},
		{Old: old, Form: "--timed-proceed", Verb: program + VerbTimed},
		{Old: old, Form: "--cite-batch", Note: "library; no command"},
	}
}

func init() {
	for _, r := range replaced() {
		base.AddReplaced(r)
	}
}
