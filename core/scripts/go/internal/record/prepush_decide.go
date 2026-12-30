package record

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// PrepushState says what the push record holds for one commit. The words are what callers print and compare.
type PrepushState string

const (
	PrepushBlocked      PrepushState = "BLOCKED"    // the newest push of the commit was blocked
	PrepushRefusedTwice PrepushState = "REFUSED2"   // its newest two were both refused
	PrepushRefusedOnce  PrepushState = "REFUSED1"   // its newest was refused, the one before was not
	PrepushGreen        PrepushState = "GREEN"      // its newest went through
	PrepushNone         PrepushState = "NONE"       // no push of it is recorded
	PrepushUnreadable   PrepushState = "UNREADABLE" // no repository, no commit, or a record that cannot be read
)

// PrepushKind is how one push ended.
type PrepushKind string

const (
	PrepushKindGreen   PrepushKind = "GREEN"
	PrepushKindBlocked PrepushKind = "BLOCKED"
	PrepushKindRefused PrepushKind = "REFUSED"
)

// PrepushAnswer is what the record says about one commit. Record and Head are filled in whenever they could be
// found, whatever the state; Line is the newest line of the commit, or "".
type PrepushAnswer struct {
	State              PrepushState
	Record, Head, Line string
}

// Refused says whether the commit's push stands refused. An unreadable record is not an answer to this: ask
// Unreadable first.
func (a PrepushAnswer) Refused() bool {
	return a.State == PrepushBlocked || a.State == PrepushRefusedTwice
}

// Unreadable says that the record gave no answer.
func (a PrepushAnswer) Unreadable() bool { return a.State == PrepushUnreadable }

// prepushKeep is how many lines the record holds.
const prepushKeep = 20

// prepushJudge gives the state of head and its newest line. Lines are in the order they were written.
func prepushJudge(record []byte, head string) (PrepushState, string) {
	var last, before PrepushKind
	newest := ""
	for _, line := range strings.Split(string(record), "\n") {
		f := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(f) < 3 || f[2] != head || !prepushKnown(PrepushKind(f[1])) {
			continue
		}
		before, last, newest = last, PrepushKind(f[1]), line
	}
	switch {
	case last == PrepushKindBlocked:
		return PrepushBlocked, newest
	case last == PrepushKindRefused && before == PrepushKindRefused:
		return PrepushRefusedTwice, newest
	case last == PrepushKindRefused:
		return PrepushRefusedOnce, newest
	case last == PrepushKindGreen:
		return PrepushGreen, newest
	}
	return PrepushNone, ""
}

func prepushKnown(k PrepushKind) bool {
	return k == PrepushKindGreen || k == PrepushKindBlocked || k == PrepushKindRefused
}

var prepushSha = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// prepushCheck refuses a line that a reader could not credit to a commit.
func prepushCheck(kind PrepushKind, head string) error {
	if !prepushKnown(kind) {
		return fmt.Errorf("push record: %q is not GREEN, BLOCKED or REFUSED", kind)
	}
	if !prepushSha.MatchString(head) {
		return fmt.Errorf("push record: %q is not a commit's full name", head)
	}
	return nil
}

// prepushAppended is the record with one more line, and only its newest prepushKeep lines.
func prepushAppended(old []byte, epoch int64, kind PrepushKind, head string) []byte {
	return prepushTail(old, fmt.Sprintf("%d %s %s", epoch, kind, head), prepushKeep)
}

// prepushTail is a file of lines with one more line at its end, cut to its newest keep lines.
func prepushTail(old []byte, line string, keep int) []byte {
	var lines []string
	if text := strings.TrimSuffix(string(old), "\n"); text != "" {
		lines = strings.Split(text, "\n")
	}
	lines = append(lines, line)
	if len(lines) > keep {
		lines = lines[len(lines)-keep:]
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}
