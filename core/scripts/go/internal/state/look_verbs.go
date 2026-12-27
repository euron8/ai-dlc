package state

import "ai-dlc/internal/base"

// The look-up verbs: a keyed answer from the pipeline's records in one call. None of them changes anything.
const (
	LookStoryVerb  = "look story"
	LookRoundVerb  = "look round"
	LookScriptVerb = "look script"
	LookGateVerb   = "look gate"
	LookTaskVerb   = "look task"
	LookCitesVerb  = "look cites"
	LookRuleVerb   = "look rule"
)

// The verbs that merge or join a round and report it.
const (
	DriveMergeVerb = "drive merge"
	DriveJoinVerb  = "drive join"
)

const lookProgram = "ai-dlc"

// lookCommon is the end of every look-up's usage.
const lookCommon = " [--root <dir>] [--sprint <n>]"

func init() {
	for _, v := range []base.Verb{
		{Name: LookStoryVerb, Usage: "<story id>" + lookCommon, Run: LookStory},
		{Name: LookRoundVerb, Usage: "<step> [--pass <n>] | --dir <shard dir>, [--from <row>] [--no-plan]" + lookCommon, Run: LookRound},
		{Name: LookScriptVerb, Usage: "<verb>" + lookCommon, Run: LookScript},
		{Name: LookGateVerb, Usage: "<story id | gate type> [--gate <n>] [--tasks-dir <dir>]" + lookCommon, Run: LookGate},
		{Name: LookTaskVerb, Usage: "<id | newest> [--tasks-dir <dir>]" + lookCommon, Run: LookTask},
		{Name: LookCitesVerb, Usage: "<findings file> [--finding F-<n>] | --cite <path>:<a>-<b>[,...]..., [--context <n>] [--subject-dir <dir>]" + lookCommon, Run: LookCites},
		{Name: LookRuleVerb, Usage: "<step> | check <id> | gate <type> | <phrase>" + lookCommon, Run: LookRule},
		{Name: DriveMergeVerb, Usage: driveUsage + "<arguments of round merge adversarial>", Run: DriveMerge},
		{Name: DriveJoinVerb, Usage: driveUsage + "<arguments of round join>", Run: DriveJoin},
	} {
		base.Register(v)
	}
}
