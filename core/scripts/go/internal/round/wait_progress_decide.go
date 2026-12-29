package round

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// waitProgressMarkTail ends the name of a join's mark: the join's key, then this.
const waitProgressMarkTail = ".progress"

// waitProgressSkipped says whether a file or a directory of this name is never evidence of work, and nothing
// under it is: git's own files, a wait's counters, and a wait's
// lease with the temporary file it is written through (FS.WriteFile). They change while nobody works.
func waitProgressSkipped(name string) bool {
	leaf, _ := base.TempFileOf(name)
	return name == ".git" || name == waitBeatsName || name == waitProgressLease || leaf == waitProgressLease
}

// waitProgressLast is the last name of a path, slashes at its end aside.
func waitProgressLast(path string) string { return waitBaseName(strings.TrimRight(path, "/")) }

// waitProgressNewer says whether a file was written after the mark. One written at the same instant was not.
func waitProgressNewer(file, mark time.Time) bool { return file.After(mark) }

// waitProgressUp is an absolute path with no link in it and every directory above it, up to the root.
func waitProgressUp(path string) []string {
	out := []string{}
	for path = strings.TrimRight(path, "/"); path != ""; {
		out = append(out, path)
		path = strings.TrimRight(path[:strings.LastIndex(path, "/")+1], "/")
	}
	return append(out, "/")
}
