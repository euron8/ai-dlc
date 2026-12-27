package update

import "strings"

// applyAct is what the apply does with one changed core file.
type applyAct int

const (
	applyActUnknown  applyAct = iota // a word this release does not know: a decision, and the stamp is withheld
	applyActNone                     // nothing to do here
	applyActWrite                    // place theirs
	applyActTokens                   // place theirs, its setup tokens left for setup to fill
	applyActMerge                    // both sides changed it, or one deleted what the other changed
	applyActDelete                   // theirs dropped it, or the project holds it at an old place
	applyActGoTree                   // a file of the Go tree, which is written whole and never by itself
	applyActUnplaced                 // the install map has no place for it: a decision, and the stamp is withheld
)

// applyBuckets holds every word the classifier has for a core file. The words are matched whole: one that only
// contains a known word is unknown.
var applyBuckets = map[string]applyAct{
	ClassifyUpstreamOnly:        applyActWrite,
	ClassifyUpstreamAdd:         applyActWrite,
	ClassifyUpstreamAddTokens:   applyActTokens,
	ClassifyBothChanged:         applyActMerge,
	ClassifyBothAdded:           applyActMerge,
	ClassifyUpstreamDeletedMine: applyActMerge,
	ClassifyConsumerDeleted:     applyActMerge,
	ClassifyOrphanedMine:        applyActMerge,
	ClassifyOrphanedUnknown:     applyActMerge,
	ClassifyUpstreamDeleted:     applyActDelete,
	ClassifyOrphanedRelocated:   applyActDelete,
	ClassifyRelocateMove:        applyActNone, // theirs is placed with the scripts the project lacks; the old copy stays
	ClassifyRelocateMoveMine:    applyActNone,
	ClassifyAtTheirs:            applyActNone,
	ClassifyAlreadyPresent:      applyActNone,
	ClassifyUpstreamDeletedNoop: applyActNone,
	ClassifyConsumerMissing:     applyActNone,
	ClassifyPreRelocationNoop:   applyActNone,
	ClassifyDistOnly:            applyActNone,
	ClassifyNotPlaced:           applyActUnplaced,
}

// applyActOf says what to do with a core file, by its path in the distribution and the classifier's word.
func applyActOf(core, bucket string) applyAct {
	if strings.HasPrefix(core, applyGoTreeCore) {
		return applyActGoTree
	}
	return applyBuckets[bucket]
}

// applyLate says whether a core file is written after every other: the tests, so that a run cut short never
// leaves a new test beside the old program it judges.
func applyLate(core string) bool { return strings.HasPrefix(core, "core/fixtures/") }

// applyMayDelete says whether the project's copy is the engine's to remove: a plain file whose bytes are those
// the engine once wrote. now is the blob of the file as it stands, read just before the removal. An empty blob
// is a side that has no such file, and it never matches.
func applyMayDelete(bucket, now, base, theirs string) bool {
	if now == "" {
		return false
	}
	switch bucket {
	case "UPSTREAM-DELETED":
		return now == base
	case "ORPHANED-RELOCATED":
		return now == base || now == theirs
	}
	return false
}
