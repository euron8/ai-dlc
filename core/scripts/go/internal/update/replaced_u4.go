package update

import "ai-dlc/internal/base"

// The rows of unit U4: the script that rendered and verified the report's region.
func init() {
	const prog = "ai-dlc-update "
	old := "core/skills/ai-dlc-update/reconcile/emit-report" + ".sh"
	inApply := "inside " + prog + "pull apply"
	for _, r := range []base.Replacement{
		{Old: old, Verb: prog + ReportRenderVerb},
		{Old: old, Form: "--verify", Verb: prog + ReportVerifyVerb},
		{Old: old, Form: "--for-apply", Note: inApply},
		{Old: old, Form: "--pull-record", Note: inApply},
	} {
		base.AddReplaced(r)
	}
}
