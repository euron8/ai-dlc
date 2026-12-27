package update

// The buckets of ClassifyBuckets and ClassifyUntangle: ClassifyFile.Bucket is one of these and nothing else. A
// moved file's new place is in ClassifyFile.Now, never in the word.
const (
	ClassifyUpstreamOnly        = "UPSTREAM-ONLY"
	ClassifyUpstreamAdd         = "UPSTREAM-ONLY-ADD"
	ClassifyUpstreamAddTokens   = "UPSTREAM-ONLY-ADD+SETUP-TOKENS->SUBSTITUTE"
	ClassifyBothChanged         = "BOTH-CHANGED->CLASSIFY"
	ClassifyBothAdded           = "BOTH-ADDED->CLASSIFY"
	ClassifyUpstreamDeleted     = "UPSTREAM-DELETED"
	ClassifyUpstreamDeletedMine = "UPSTREAM-DELETED+consumer-modified->CLASSIFY"
	ClassifyUpstreamDeletedNoop = "UPSTREAM-DELETED-NOOP"
	ClassifyConsumerDeleted     = "UPSTREAM-MOD+consumer-deleted->CLASSIFY"
	ClassifyOrphanedRelocated   = "ORPHANED-RELOCATED"
	ClassifyOrphanedMine        = "ORPHANED-RELOCATED+consumer-modified->CLASSIFY"
	ClassifyOrphanedUnknown     = "ORPHANED-UNKNOWN->CLASSIFY"
	ClassifyRelocateMove        = "RELOCATE-MOVE"
	ClassifyRelocateMoveMine    = "RELOCATE-MOVE+consumer-edited"
	ClassifyAtTheirs            = "ALREADY-AT-THEIRS"
	ClassifyAlreadyPresent      = "ALREADY-PRESENT"
	ClassifyPreRelocationNoop   = "PRE-RELOCATION-NOOP"
	ClassifyDistOnly            = "DIST-ONLY-SKIP"
	// ClassifyNotPlaced is a core file under a directory the install map does not know. The shell engine has no such
	// word: it writes the file below .claude/ unasked.
	ClassifyNotPlaced = "NOT-PLACED->CLASSIFY"
)

// ClassifyConsumerMissing is a bucket of both ClassifyFile and ClassifyTemplate.
const ClassifyConsumerMissing = "CONSUMER-MISSING-NOOP"

// The other buckets of ClassifyTemplates.
const (
	ClassifyTemplateUnchanged = "TEMPLATE-UNCHANGED-NOOP"
	ClassifyTemplateJSON      = "TEMPLATE-JSON-MERGE"
	ClassifyTemplateProse     = "TEMPLATE-PROSE-MERGE"
)
