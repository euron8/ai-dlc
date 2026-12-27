package state

import "ai-dlc/internal/base"

// The rows of unit T5: the two scripts of the strategy rows, one row for each way a script was run. The form
// of handoff without a story, every story of a directory at once, has no verb.
func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	for _, r := range []struct{ old, form, verb string }{
		{"strategy-rows", "", StrategyRowsVerb},
		{"strategy-rows", "--rows", StrategyRowsVerb},
		{"strategy-rows", "--bind", StrategyBindVerb},
		{"strategy-rows", "--check-strategy", StrategyCheckVerb},
		{"strategy-self-check", "", StrategySelfCheckVerb},
		{"strategy-self-check", "--handoff", StrategyHandoffCheckVerb},
	} {
		base.AddReplaced(base.Replacement{Old: scripts + r.old + ".sh", Form: r.form, Verb: prog + r.verb})
	}
}
