package round

// The verbs of the merges (unit D1). Each is registered by the file that holds its function.
const (
	MergeAdversarialVerb      = "round merge adversarial"
	MergeMapVerb              = "round merge map"
	MergeCheckKeysVerb        = "round merge check-keys"
	MergeRepairIntroducedVerb = "round merge repair-introduced"
	MergeReviewVerb           = "round merge review"
	MergeCheckShardVerb       = "round merge check-shard"
	MergeCheckSerialVerb      = "round merge check-serial"
	MergeRecordDispatchVerb   = "round merge record-dispatch"
	MergeRecordPartitionVerb  = "round merge record-partition"
	MergeRecordRunVerb        = "round merge record-run"
	MergeNextGate3Verb        = "round merge next-gate3"
	MergeFreezeCheckVerb      = "round merge freeze-check"
)

// The two verbs of higher packages the merges call or print. Their owners' verbs must equal these.
const (
	MergeGateTransitionVerb = "gate transition"
	MergeGate3ReadsVerb     = "check gate3-tables"
	MergeGate3ReadsTable    = "7-reads"
)

// mergeProgram is how a printed command names the program: the entry file's installed place.
const mergeProgram = "scripts/ai-dlc/go/ai-dlc"

// mergeCommand is a printed command line for one of our verbs: the program, the verb, then the words.
func mergeCommand(verb string, words ...string) string {
	out := mergeProgram + " " + verb
	for _, w := range words {
		out += " " + w
	}
	return out
}

// MergeBackdateTolerance is how many seconds a recorded time may stand before the time it is held against
// and still count as not earlier. The artifact budget rule holds the same figure.
const MergeBackdateTolerance = 60
