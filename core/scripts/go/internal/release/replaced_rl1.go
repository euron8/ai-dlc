package release

import "ai-dlc/internal/base"

// replacedRL1 lists what replaces each old release program, form by form.
func replacedRL1() []base.Replacement {
	const program = "ai-dlc-release "
	old := func(name string) string { return "scripts/" + name + "." + "sh" }
	lead, claim := old("lead-release"), old("validate-release-version")
	const gone = "not built: a release whose base has not landed is not stamped, so no push has a stacked base to find"
	return []base.Replacement{
		{Old: lead, Form: "stamp", Verb: program + LeadStampVerb},
		{Old: lead, Form: "precheck", Note: "no command: the push runs the hook, once; " + program + LeadPushVerb + " prints its line"},
		{Old: lead, Form: "push", Verb: program + LeadPushVerb},
		{Old: lead, Form: "verify-push", Verb: program + LeadVerifyPushVerb},
		{Old: lead, Form: "merge", Verb: program + LeadMergeVerb},
		{Old: lead, Form: "landed", Verb: program + LeadLandedVerb},
		{Old: lead, Form: "restack", Verb: program + LeadRestackVerb},
		{Old: lead, Form: "void", Verb: program + LeadVoidVerb},
		{Old: lead, Form: "status", Verb: program + LeadStatusVerb},
		{Old: lead, Form: "window", Note: "three commands: " + program + LeadWindowOpenVerb + ", " + program + LeadWindowCloseVerb + ", " + program + LeadWindowStatusVerb},
		{Old: claim, Form: "", Verb: program + ClaimVerb},
		{Old: claim, Form: "--push-remote", Note: gone},
		{Old: claim, Form: "--push-refs", Note: gone},
		{Old: old("gate-wait"), Form: "", Note: "library; no command: the window's commands read a push gate's marker themselves; " + program + GoTestVerb + " and " + program + GoGateVerb + " run the Go tests and wait for none"},
	}
}

func init() {
	for _, r := range replacedRL1() {
		base.AddReplaced(r)
	}
}
