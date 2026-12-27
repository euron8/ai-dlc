package update

import "ai-dlc/internal/base"

// The rows of unit U7: the pull driver. The verbs no longer take the project path, which the program finds; a row
// with a verb carries no note to say so.
func init() {
	const dir, prog = "core/skills/ai-dlc-update/reconcile/", "ai-dlc-update "
	pull := dir + "pull" + ".sh"
	for _, r := range []base.Replacement{
		{Old: pull, Form: "cut-from", Verb: prog + PullCutFromVerb},
		{Old: pull, Form: "merge-approval", Verb: prog + PullMergeApprovalVerb},
		{Old: pull, Form: "pr-body", Verb: prog + PullPRBodyVerb},
		{Old: pull, Form: "resolve", Verb: prog + PullResolveVerb},
		{Old: pull, Form: "gate", Verb: prog + PullGateVerb},
		{Old: pull, Form: "dry-run", Verb: prog + PullDryRunVerb},
		{Old: pull, Form: "apply", Verb: prog + PullApplyVerb},
		{Old: pull, Form: "finish", Verb: prog + PullFinishVerb},
		{Old: pull, Form: "merge", Verb: prog + PullMergeVerb},
		{Old: pull, Form: "record", Verb: prog + PullRecordVerb},
		{Old: pull, Form: "register-drift", Verb: prog + PullRegisterDriftVerb},
		{Old: pull, Form: "deliver", Verb: prog + PullDeliverVerb},
	} {
		base.AddReplaced(r)
	}
}
