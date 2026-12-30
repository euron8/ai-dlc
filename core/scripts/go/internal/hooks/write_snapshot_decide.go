package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// writeSnapshotProgram is the program whose verbs the deny names.
const writeSnapshotProgram = base.ProgramPath + " "

// writeSnapshotAnswer refuses an Edit, Write, MultiEdit or NotebookEdit whose path names the pipeline
// snapshot: the bare name, or a path ending in a slash and the name, with each letter in either ASCII case.
// The history file, a backup and any other name that only holds the snapshot's name are other files. The
// snapshot need not exist: a creating write is refused too.
func writeSnapshotAnswer(p Payload) Answer {
	var path string
	switch p.ToolName {
	case "NotebookEdit":
		path = writeString(p, "notebook_path")
	case "Edit", "Write", "MultiEdit":
		path = writeString(p, "file_path")
	default:
		return Answer{}
	}
	if !writeSnapshotNamed(writeShellValue(path)) {
		return Answer{}
	}
	return Answer{Deny: writeSnapshotDenyText()}
}

// writeSnapshotNamed says whether the last component of a path is the snapshot's name. Only the ASCII
// letters of the name are matched in both cases; every other byte must be the name's own.
func writeSnapshotNamed(path string) bool {
	last := path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		last = path[i+1:]
	}
	return base.EqualFoldASCII(last, record.SnapshotName)
}

// writeSnapshotDenyText says who writes the snapshot and how to make the change.
func writeSnapshotDenyText() string {
	verb := writeSnapshotProgram + record.SnapshotUpdateVerb
	return "AI/DLC: " + record.SnapshotName + " is written only by `" + verb + "`, which judges the stamps it adds before it writes, " +
		"so a file-tool write of the snapshot is refused. Make the change as ONE Bash call of that command, nothing chained " +
		"after it; ops apply in order. `" + verb + " --help` lists the ops and `" + verb + " --help <op>` prints one op's usage lines."
}
