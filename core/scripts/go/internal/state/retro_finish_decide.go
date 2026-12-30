package state

import (
	"bytes"
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The logs of a finished sprint move whole to its archive, and a fresh log takes each one's place.

var retroGateSprintRe = regexp.MustCompile(`Gate Log: Sprint ([0-9]{1,9})`)

// What a rotation finds.
const (
	retroRotateAbsent  = "absent"  // there is no live log
	retroRotateDone    = "done"    // the archive holds this sprint's log already
	retroRotateMove    = "move"    // the log goes to the archive
	retroRotateRefused = "refused" // another archive is in the way
)

// retroRotated is what the archive of a log holds: the log, with a line before it that names the sprints it
// covers when it began in an earlier one. span is the sprint, "" for a log that names none.
func retroRotated(live []byte, span string) []byte {
	first := -1
	for _, m := range retroGateSprintRe.FindAllSubmatch(live, -1) {
		if n := retroAtoi(string(m[1])); first < 0 || n < first {
			first = n
		}
	}
	if span == "" || first < 0 || first >= retroAtoi(span) {
		return append([]byte{}, live...)
	}
	return append([]byte(fmt.Sprintf("<!-- covers s%d..s%s -->\n", first, span)), live...)
}

// retroRotatePlan judges one rotation. live and archive are nil for no file; fresh is what a new log holds;
// committed says that the commit that brought the archive left a fresh log, so that what the log holds was written
// after the rotation.
func retroRotatePlan(live, archive, fresh []byte, span string, committed bool) string {
	switch {
	case live == nil:
		return retroRotateAbsent
	case archive == nil:
		return retroRotateMove
	case bytes.Equal(bytes.TrimRight(live, "\n"), bytes.TrimRight(fresh, "\n")):
		return retroRotateDone
	case committed:
		return retroRotateDone
	case bytes.Equal(archive, retroRotated(live, span)):
		return retroRotateMove // the archive was written and the log was not emptied
	}
	return retroRotateRefused
}

// retroCommentary is the retro document with the operator's commentary at its end; changed is false when it is
// there already.
func retroCommentary(doc, words []byte, n string) (out []byte, changed bool) {
	mark := "<!-- retro-commentary-amendment s" + n + " -->"
	if retroHas(retroLines(string(doc)), mark) {
		return doc, false
	}
	return append(append([]byte{}, doc...), "\n"+mark+"\n## Operator Commentary\n\n"+strings.TrimRight(string(words), "\n")+"\n"...), true
}
