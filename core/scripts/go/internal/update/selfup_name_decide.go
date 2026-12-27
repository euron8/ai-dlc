package update

import "strings"

const (
	selfupGateRecordHead = "self-update-gate-"
	selfupGateRecordTail = ".md"
)

// selfupGateRecordName: self-update-gate-*.md, as wide as the old programs read it. The gate writes a time
// there (20060102T150405Z), but a record under any other such name is still judged, never passed over.
func selfupGateRecordName(name string) bool {
	rest, ok := strings.CutPrefix(name, selfupGateRecordHead)
	return ok && strings.HasSuffix(rest, selfupGateRecordTail) && !strings.Contains(name, "/")
}

// selfupFullCommit: a commit's whole id, 40 or 64 lower-case hex digits.
func selfupFullCommit(id string) bool {
	return (len(id) == 40 || len(id) == 64) && strings.Trim(id, "0123456789abcdef") == ""
}
