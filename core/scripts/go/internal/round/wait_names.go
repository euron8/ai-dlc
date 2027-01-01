package round

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The verbs of the wait and of the mark (unit D4). The briefs print these words and the hooks match them.
const (
	WaitVerb           = "round wait"
	WaitStatusVerb     = "round wait-status"
	WaitDispatchTsVerb = "round wait-dispatch-ts"
	WaitMarkVerb       = seal.MarkVerb
	// WaitMarkRepairVerb is the words that close a serial repair record. It is text and no registered verb:
	// the registered verb is WaitMarkVerb, and WaitMarkRepairFlag as its first argument selects this form.
	WaitMarkRepairVerb = WaitMarkVerb + " " + WaitMarkRepairFlag
)

// The flags, as a command line spells them.
const (
	WaitResetFlag          = "--reset"
	WaitSinceFlag          = "--since"
	WaitDispatchFlag       = "--dispatch"
	WaitProgressPathFlag   = "--progress-path"
	WaitOwnJobFlag         = "--own-job"
	WaitCompleteFlag       = "--complete"
	WaitCompleteRepairFlag = "--complete-repair"
	WaitShardHeaderFlag    = "--shard-header"
	WaitLedgerFlag         = "--ledger"
	WaitMarkRepairFlag     = "--repair"
)

// The two values WaitShardHeaderFlag takes.
const (
	WaitHeaderConvergence = "convergence"
	WaitHeaderElicitation = "elicitation"
)

// WaitFindingsField opens the last word of a seat's mark: findings=<n>.
const WaitFindingsField = "findings="

// WaitRemediatorSeat is the seat word of a remediator's part.
const WaitRemediatorSeat = "remediator"

// The line a finished file ends in. A seat's is record.MergeMarkerPrefix; a serial repair record's is this.
const (
	WaitSeatToken   = record.MergeMarkerPrefix
	WaitRepairToken = "repair-complete: serial "
)

// The names a verb's Result.Values carries. The path lists are joined with newlines.
const (
	WaitValueDelivered  = "delivered"
	WaitValueWaiting    = "waiting"
	WaitValueUnfinished = "unfinished"
	WaitValueUnsettled  = "unsettled"
	WaitValueSpent      = "spent"
	WaitValueTS         = "ts"
	WaitValueLine       = "line"
	WaitValueRefused    = "refused"
)

// The words a line of the wait opens with. The lead and the look verbs act on them.
const (
	WaitWordDelivered  = "DELIVERED"
	WaitWordWaiting    = "WAITING"
	WaitWordUnfinished = "UNFINISHED"
	WaitWordUnsettled  = "UNSETTLED"
	WaitWordUnchanged  = "UNCHANGED"
	WaitWordStatus     = "STATUS"
	WaitWordMarked     = "MARKED"
	WaitWordRevised    = "REVISED-AFTER-MARKER"
)

// waitProgram is how a printed command names the program: the entry file's installed place.
const waitProgram = mergeProgram

// WaitCommand is a command line for one of this unit's verbs as a brief or a remedy prints it: the program,
// the verb, then the words.
func WaitCommand(verb string, words ...string) string {
	return base.Command(verb, words...)
}

func init() {
	base.Register(base.Verb{
		Name: WaitVerb,
		Usage: "<path>... [" + WaitResetFlag + "] [" + WaitSinceFlag + " T] [" + WaitDispatchFlag + " ID]... [" +
			WaitProgressPathFlag + " P]... [" + WaitOwnJobFlag + "] [" + WaitCompleteFlag + " | " +
			WaitCompleteRepairFlag + "] [" + WaitShardHeaderFlag + " " + WaitHeaderConvergence + "|" +
			WaitHeaderElicitation + "]",
		Run: waitRun,
	})
	base.Register(base.Verb{
		Name: WaitStatusVerb,
		Usage: "<path>... [" + WaitSinceFlag + " T] [" + WaitDispatchFlag + " ID]... [" + WaitCompleteFlag + " | " +
			WaitCompleteRepairFlag + "] [" + WaitShardHeaderFlag + " " + WaitHeaderConvergence + "|" +
			WaitHeaderElicitation + "]",
		Run: waitStatusRun,
	})
	base.Register(base.Verb{
		Name:  WaitDispatchTsVerb,
		Usage: "<ID> [" + WaitLedgerFlag + " F]",
		Run:   waitDispatchTsRun,
	})
	base.Register(base.Verb{
		Name: WaitMarkVerb,
		Usage: "[--story <f>] [--range <base> <sha> | --lead-range <base> <sha>] <file> <step> <seat> <shard>... " + WaitFindingsField + "<n> | " + WaitMarkRepairFlag +
			" <record> <pass>",
		Run: waitMarkRun,
	})
}
