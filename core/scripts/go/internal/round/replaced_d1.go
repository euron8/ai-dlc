package round

import "ai-dlc/internal/base"

// The rows of unit D1: the two merge scripts, one row per form. A form only programs ran is now a Go function
// of this package and has no command; two forms are not built.

const (
	mergeReplacedLibrary  = "library; no command: "
	mergeReplacedNotBuilt = "not built: "
)

// mergeReplacedOld is the two old files, their names built from parts.
func mergeReplacedOld() (adversarial, review string) {
	const scripts, tail = "core/scripts/", "-shards" + ".sh"
	return scripts + "merge-adversarial" + tail, scripts + "merge-review" + tail
}

// mergeReplacedVerbs is every form with a command: the old file, the form, the command after the program.
func mergeReplacedVerbs() [][3]string {
	adv, review := mergeReplacedOld()
	return [][3]string{
		{adv, "<shard-dir>", MergeAdversarialVerb},
		{adv, "--map", MergeMapVerb},
		{adv, "--derived-map", MergeMapVerb + " --derived"},
		{adv, "--check-keys", MergeCheckKeysVerb},
		{adv, "--repair-introduced", MergeRepairIntroducedVerb},
		{review, "<shard-dir> --gate --out", MergeReviewVerb},
		{review, "--check-shard", MergeCheckShardVerb},
		{review, "--check-serial", MergeCheckSerialVerb},
		{review, "--record-dispatch", MergeRecordDispatchVerb},
		{review, "--record-partition", MergeRecordPartitionVerb},
		{review, "--record-run", MergeRecordRunVerb},
		{review, "--next-gate3", MergeNextGate3Verb},
		{review, "--freeze-check", MergeFreezeCheckVerb},
	}
}

// mergeReplacedNoCommand is every form with no command: the old file, the form, the note.
func mergeReplacedNoCommand() [][3]string {
	adv, review := mergeReplacedOld()
	lib, not := mergeReplacedLibrary, mergeReplacedNotBuilt
	return [][3]string{
		{adv, "--check-header", lib + "MergeAdvCheckHeader"},
		{adv, "--check-shard", lib + "MergeAdvCheckShard"},
		{adv, "--check-shard-dir", lib + "MergeAdvCheckShardDirs"},
		{adv, "--body-counts", lib + "MergeAdvBodyCounts"},
		{adv, "--derived-set", lib + "MergeAdvDerivedSet"},
		{adv, "parse_shard (sourced)", lib + "MergeAdvFindings"},
		{adv, "--batch", not + "it only saved process starts; a Go caller calls the functions"},
		{adv, "--pair-sep", not + "the separator is a constant of the part map"},
		{review, "--read-verdict", lib + "MergeReadVerdict"},
		{review, "--freeze-story", lib + "MergeFreezeStory"},
		{review, "--sprint-dispatched", lib + "MergeSprintDispatched"},
	}
}

func init() {
	for _, r := range mergeReplacedVerbs() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Verb: "ai-dlc " + r[2]})
	}
	for _, r := range mergeReplacedNoCommand() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Note: r[2]})
	}
}
