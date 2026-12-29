package update

import "ai-dlc/internal/base"

// The steps of a pull, and what is asked about one. The project is the one the program runs in. <base> and <theirs> are the two commits
// `pull resolve` prints; every later form takes <theirs> as that whole commit id.
const (
	PullResolveVerb       = "pull resolve"
	PullGateVerb          = "pull gate"
	PullDryRunVerb        = "pull dry-run"
	PullApplyVerb         = "pull apply"
	PullFinishVerb        = "pull finish"
	PullMergeVerb         = "pull merge"
	PullRegisterDriftVerb = "pull register-drift"
	PullRecordVerb        = "pull record"
	PullDeliverVerb       = "pull deliver"
	PullPRBodyVerb        = "pull pr-body"
	PullCutFromVerb       = "pull cut-from"
	PullMergeApprovalVerb = "pull merge-approval"
	PullUncommittedVerb   = "pull uncommitted"
)

func init() {
	for _, v := range []struct {
		name, usage string
		run         func(base.World, []string) base.Result
	}{
		{PullResolveVerb, "[<ref>]", PullResolve},
		{PullGateVerb, "<base> <theirs>", PullGate},
		{PullDryRunVerb, "<base> <theirs>", PullDryRun},
		{PullApplyVerb, "[--carried-machinery-slice] <base> <theirs>", PullApply},
		{PullFinishVerb, "[--carried-machinery-slice] <base> <theirs>", PullFinish},
		{PullMergeVerb, "<base> <theirs> <override>", PullMerge},
		{PullRegisterDriftVerb, "<base> <theirs> <core-rel-path>", PullRegisterDrift},
		{PullRecordVerb, "<base> <theirs> [-- <path>...]", PullRecord},
		{PullDeliverVerb, "[--whole <path>]... <base> <theirs>", PullDeliver},
		{PullPRBodyVerb, "", PullPRBody},
		{PullCutFromVerb, "<branch>", PullCutFrom},
		{PullMergeApprovalVerb, "", PullMergeApproval},
		{PullUncommittedVerb, "", PullUncommitted},
	} {
		base.Register(base.Verb{Name: v.name, Usage: v.usage, Run: v.run})
	}
}
