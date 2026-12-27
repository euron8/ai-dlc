package update

import "ai-dlc/internal/base"

// The rows of unit U5: the scripts that wrote a pull into the project, and those that kept its settings, its
// overrides and its extensions in step.
func init() {
	const prog = "ai-dlc-update "
	apply := replacedReconcile + "apply" + ".sh"
	gates := replacedReconcile + "post-write-gates" + ".sh"
	settings := replacedReconcile + "settings-merge" + ".sh"
	readopt := replacedReconcile + "readopt-override" + ".sh"
	adopt := replacedReconcile + "adopt-extension-checks" + ".sh"
	relabel := replacedReconcile + "relabel-extension-checks" + ".sh"
	for _, r := range []base.Replacement{
		{Old: apply, Note: replacedInPull + " apply and pull finish; one run that writes and moves the stamp is gone"},
		{Old: apply, Form: "--classify-check", Note: replacedInPull + " dry-run"},
		{Old: apply, Form: "--stamp-at-finish", Note: replacedInPull + " apply"},
		{Old: apply, Form: "--finish", Note: replacedInPull + " finish"},
		{Old: gates, Verb: prog + ApplyGatesVerb},
		{Old: gates, Form: "--leftover-tokens", Verb: prog + ApplyTokensVerb},
		{Old: settings, Verb: prog + SettingsMergeVerb},
		{Old: settings, Form: "--check", Verb: prog + SettingsCheckVerb},
		{Old: readopt, Verb: prog + ApplyReadoptVerb},
		{Old: readopt, Form: "--check", Verb: prog + ApplyReadoptCheckVerb},
		{Old: readopt, Form: "--stamp", Verb: prog + ApplyReadoptStampVerb},
		{Old: readopt, Form: "--merge", Note: replacedInPull + " merge"},
		{Old: adopt, Verb: prog + ApplyAdoptVerb},
		{Old: adopt, Form: "--apply", Verb: prog + ApplyAdoptVerb + " --write"},
		{Old: relabel, Verb: prog + ApplyRelabelVerb},
		{Old: relabel, Form: "--apply", Verb: prog + ApplyRelabelVerb + " --write"},
		{Old: replacedReconcile + "scaffold-ignore" + ".sh", Note: replacedInPull + " apply"},
		{Old: "scripts/install-scaffold-ignore" + ".sh", Verb: prog + IgnoreCheckVerb},
	} {
		base.AddReplaced(r)
	}
}
