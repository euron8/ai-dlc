package checks

import "ai-dlc/internal/base"

// SuppressAside is an expired suppression of a core check that was set aside, and the failing row of the gate
// metrics behind it: its time and the type of the gate that wrote it.
type SuppressAside struct{ Check, At, Gate string }

// SuppressRepaired is the rule of SuppressVerb on the same words, with the finding SuppressRuleExpired of these
// core checks set aside and returned. Every other finding stands, that of a check not named too. No verb reaches
// it with a check named: the gate's first half does, for a check it has judged again.
func SuppressRepaired(w base.World, args, checks []string) (base.Result, []SuppressAside) {
	return suppressRuleRun(w, args, checks)
}
