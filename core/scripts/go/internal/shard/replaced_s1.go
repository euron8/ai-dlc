package shard

import "ai-dlc/internal/base"

// The rows of unit S1: the three partitioners, each form of theirs, and the record-only library. A form only
// programs ran is now a Go function of this package and has no command.

const partReplacedNote = "library; no command"

func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	doc := scripts + "partition-document" + ".sh"
	subject := scripts + "partition-subject" + ".sh"
	diff := scripts + "partition-review-diff" + ".sh"
	for _, r := range [][3]string{
		{doc, "--map", PartMapVerb},
		{doc, "--split", PartSplitVerb},
		{doc, "--shard-dir", PartDirVerb},
		{doc, "--cross-groups", PartCrossGroupsVerb},
		{doc, "--cross-owner", PartCrossOwnerVerb},
		{subject, "--map", PartSubjectMapVerb},
		{subject, "--split", PartSubjectSplitVerb},
		{diff, "--map", PartDiffMapVerb},
	} {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Verb: prog + r[2]})
	}
	for _, r := range partReplacedNoCommand() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Note: partReplacedNote})
	}
}

// partReplacedNoCommand is every form with no command: the old file and the form.
func partReplacedNoCommand() [][2]string {
	const scripts = "core/scripts/"
	doc := scripts + "partition-document" + ".sh"
	subject := scripts + "partition-subject" + ".sh"
	diff := scripts + "partition-review-diff" + ".sh"
	return [][2]string{
		{doc, "--assemble"},
		{doc, "--reassemble"},
		{doc, "--part-sha"},
		{subject, "--assemble"},
		{diff, "--route"},
		{diff, "--narrow"},
		{diff, "--gate1-rerun"},
		{diff, "--route-g3"},
		{scripts + "record-only-diff" + ".sh", ""},
	}
}
