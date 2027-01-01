package record

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// A bare update command, typed with no word after it, has no body and so no entry in the requests history. The record
// of it is one line, `<time><TAB><session>`, in a file of its own. Nothing takes a line out.

// updateBareTime is the form of a line's time: that of an entry's heading.
const updateBareTime = "2006-01-02T15:04:05Z"

// updateBareLine is the line of one command, "" for a session no entry can be found by: a reader takes an entry's
// session as one word.
func updateBareLine(at, session string) string {
	if strings.IndexByte(session, 0) >= 0 || len(base.FieldsAwk(session)) != 1 || base.FieldsAwk(session)[0] != session {
		return ""
	}
	return at + "\t" + session + "\n"
}

// UpdateBareSince is the time of the session's first bare command on record at the second of since or after it, "" with
// none. since is a time as a heading gives it; its first 19 bytes count. Every line must be whole.
func UpdateBareSince(text []byte, session, since string) (string, error) {
	s := string(text)
	if s == "" {
		return "", nil
	}
	if strings.IndexByte(s, 0) >= 0 {
		return "", errors.New("the record holds a NUL byte")
	}
	if !strings.HasSuffix(s, "\n") {
		return "", errors.New("the record's last line is cut short")
	}
	found := ""
	for i, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		at, who, ok := strings.Cut(l, "\t")
		if _, err := time.Parse(updateBareTime, at); err != nil || !ok || updateBareLine(at, who) == "" {
			return "", fmt.Errorf("line %d is no record of a command", i+1)
		}
		if found == "" && who == session && at[:19] >= since[:min(len(since), 19)] {
			found = at
		}
	}
	return found, nil
}
