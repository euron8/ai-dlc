package update

import "ai-dlc/internal/base"

// replacedU2 lists what replaces each old self-update program, form by form.
func replacedU2() []base.Replacement {
	const program = "ai-dlc-update "
	old := func(name string) string {
		return "core/skills/ai-dlc-update/reconcile/self-update-" + name + "." + "sh"
	}
	return []base.Replacement{
		{Old: old("gate"), Form: "", Verb: program + SelfupGateVerb},
		{Old: old("gate"), Form: "--safe-stop", Note: "inside " + program + SelfupGateVerb},
		{Old: old("push"), Form: "", Verb: program + SelfupPushVerb},
		{Old: old("fixtures"), Form: "", Note: "inside " + program + SelfupPushVerb},
	}
}

func init() {
	for _, r := range replacedU2() {
		base.AddReplaced(r)
	}
}
