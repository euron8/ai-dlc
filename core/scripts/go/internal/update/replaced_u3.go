package update

import "ai-dlc/internal/base"

// The rows of unit U3: the scripts that classify what a pull may do, each a detector of one verb here.

func replacedOnly(detector string) string {
	return "ai-dlc-update " + ClassifyVerb + " --only " + detector
}

var replacedU3 = []base.Replacement{
	{Old: replacedReconcile + "preclassify" + ".sh", Verb: replacedOnly("buckets")},
	{Old: replacedReconcile + "preclassify" + ".sh", Form: "--templates", Verb: replacedOnly("templates")},
	{Old: replacedReconcile + "preclassify" + ".sh", Form: "--untangle", Verb: replacedOnly("untangle")},
	{Old: replacedReconcile + "unregistered-drift" + ".sh", Verb: replacedOnly("core-drift")},
	{Old: replacedReconcile + "setup-site-drift" + ".sh", Verb: replacedOnly("setup-sites")},
	{Old: replacedReconcile + "setup-site-drift" + ".sh", Form: "--file", Note: replacedInPull + " apply"},
	{Old: replacedReconcile + "setup-site-drift" + ".sh", Form: "--ours", Note: replacedInPull + " apply"},
	{Old: replacedReconcile + "setup-site-drift" + ".sh", Form: "--span-text", Note: replacedInPull + " apply"},
	{Old: replacedReconcile + "layer-drift" + ".sh", Verb: replacedOnly("layers")},
	{Old: replacedReconcile + "layer-drift" + ".sh", Form: "--list-adjudications", Verb: replacedOnly("adjudicable")},
	{Old: replacedReconcile + "layer-drift" + ".sh", Form: "--adjudicated-codes", Note: replacedInside + ": the clause codes a layer row can carry"},
	{Old: replacedReconcile + "retired-tokens" + ".sh", Verb: replacedOnly("retired-names")},
	{Old: replacedReconcile + "retired-layer-token" + ".sh", Verb: replacedOnly("retired-names")},
	{Old: replacedReconcile + "retired-fixtures" + ".sh", Verb: replacedOnly("retired-tests")},
	{Old: replacedReconcile + "retired-layer-contract" + ".sh", Verb: replacedOnly("retired-contract")},
	{Old: replacedReconcile + "retired-layer-passage" + ".sh", Verb: replacedOnly("retired-passage")},
	{Old: replacedReconcile + "predicate-differential" + ".sh", Verb: replacedOnly("predicates")},
	{Old: replacedReconcile + "hard-blockers" + ".sh", Verb: "ai-dlc-update " + ClassifyBlockersVerb},
	{Old: replacedReconcile + "hard-blockers" + ".sh", Form: "--check", Verb: "ai-dlc-update " + ClassifyBlockersVerb + " --check"},
	{Old: replacedReconcile + "hard-blockers" + ".sh", Form: "--post-apply", Note: replacedInPull + " apply"},
	{Old: replacedReconcile + "register-drift" + ".sh", Verb: "ai-dlc-update " + ClassifyRegisterVerb},
	{Old: replacedReconcile + "register-drift" + ".sh", Form: "--apply", Note: replacedInPull + " register-drift"},
	{Old: replacedReconcile + "derivation-differential" + ".sh", Verb: "ai-dlc-update " + ClassifyDiffVerb},
	{Old: replacedReconcile + "warn-shadowed-local-validators" + ".sh", Note: "nothing: no check of core is a script any more"},
}

func init() {
	for _, r := range replacedU3 {
		base.AddReplaced(r)
	}
}
