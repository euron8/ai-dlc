package round

import (
	"bytes"
	"strconv"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// What the wait and the mark read in a file's own bytes. Letters and separators are matched as bytes: a blank
// is a space or a tab and nothing else.

// waitHasPrefix says whether s opens with head.
func waitHasPrefix(s, head string) bool { return len(s) >= len(head) && s[:len(head)] == head }

// waitIndex is where sub first stands in s; -1 when it does not.
func waitIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// waitWords splits a line at runs of spaces and tabs. A line that opens with a blank gives an empty first word.
func waitWords(line string) []string {
	var out []string
	start, in := 0, true
	for i := 0; i < len(line); i++ {
		blank := line[i] == ' ' || line[i] == '\t'
		switch {
		case blank && in:
			out = append(out, line[start:i])
			in = false
		case !blank && !in:
			start, in = i, true
		}
	}
	if in {
		out = append(out, line[start:])
	}
	return out
}

// waitPlain says whether bytes are text: valid UTF-8 with no NUL in it. Readers part ways on anything else.
func waitPlain(data []byte) bool { return utf8.Valid(data) && bytes.IndexByte(data, 0) < 0 }

// waitMarked reads a file's closing line. line is its last line that is not blank. ok says that line closes the
// file as a marker of token: it opens with the token, holds no carriage return, no fence is open above it, and the
// whole file is waitPlain.
func waitMarked(data []byte, token string) (line string, ok bool) {
	line, seat := record.MergeMarkerLast(data)
	if !waitPlain(data) {
		return line, false
	}
	if token == WaitSeatToken {
		return line, seat
	}
	// Whether a fence is open at the file's end is asked of the seat marker's own reader, on the same bytes
	// with one seat line under them: that line opens and closes no fence.
	probe := make([]byte, 0, len(data)+len(WaitSeatToken)+2)
	probe = append(probe, data...)
	probe = append(probe, '\n')
	probe = append(probe, WaitSeatToken...)
	probe = append(probe, '\n')
	_, closed := record.MergeMarkerLast(probe)
	return line, closed && waitIndex(line, "\r") < 0 && waitHasPrefix(line, token)
}

// The three things a marker's seal can be.
const (
	waitSealSealed = "sealed" // the marker carries sha=<hex> and it is the hash of the body above it
	waitSealBroken = "broken" // it carries sha= and it is not: the file changed after it was marked
	waitSealLegacy = "legacy" // it carries no sha= word: the settle window judges it
)

// waitSealOf judges the seal of a file whose closing line waitMarked accepted. The sha is the LAST word of
// that line that opens with sha=.
func waitSealOf(data []byte) string {
	sha, has := "", false
	for _, word := range waitWords(seal.LastLine(data)) {
		if waitHasPrefix(word, "sha=") {
			sha, has = word[len("sha="):], true
		}
	}
	if !has {
		return waitSealLegacy
	}
	if sha != "" && sha == seal.BodyHash(data, false) {
		return waitSealSealed
	}
	return waitSealBroken
}

// WaitSeatFinished says whether a seat's bytes are a finished file as the wait takes one: they are text, the last line that
// is not blank closes them as the seat marker, and the seal on that line, when it has one, is the hash of the body above
// it. It does not ask the seal ledger, nor when the file was written.
func WaitSeatFinished(data []byte) bool {
	_, ok := waitMarked(data, WaitSeatToken)
	return ok && waitSealOf(data) != waitSealBroken
}

// waitHumanAge writes seconds as days, hours or minutes, whole and rounded down.
func waitHumanAge(seconds int64) string {
	switch {
	case seconds >= 86400:
		return strconv.FormatInt(seconds/86400, 10) + "d"
	case seconds >= 3600:
		return strconv.FormatInt(seconds/3600, 10) + "h"
	}
	return strconv.FormatInt(seconds/60, 10) + "m"
}

// waitEpoch reads an instant as a caller gives it: a run of ASCII digits is seconds since 1970; otherwise
// the one stamp form `2006-01-02T15:04:05Z`, twenty bytes with every digit and separator in its place. ok is
// false for anything else: the empty text, a fraction of a second, a one-digit field, another zone.
func waitEpoch(s string) (epoch int64, ok bool) {
	if waitDigits(s) {
		n, err := strconv.ParseInt(s, 10, 64)
		return n, err == nil
	}
	const form = "2006-01-02T15:04:05Z"
	if len(s) != len(form) {
		return 0, false
	}
	for i := 0; i < len(form); i++ {
		if digit := form[i] >= '0' && form[i] <= '9'; digit && (s[i] < '0' || s[i] > '9') || !digit && s[i] != form[i] {
			return 0, false
		}
	}
	t, err := time.Parse(form, s)
	if err != nil {
		return 0, false
	}
	return t.Unix(), true
}
