package record

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const (
	provenanceName  = ".ai-dlc-context-nonce"
	provenanceKeep  = 40 // lines the store holds; each is still a valid answer to "is this nonce ours"
	provenanceBytes = 8  // random bytes in a nonce
	// The opening words of every marker, joined here so that they stand whole nowhere in the source.
	provenanceToken = "[AI-DLC-HOOK" + "-PROVENANCE"
)

var provenanceHex = regexp.MustCompile(`^[0-9a-f]{2,}$`)

// provenanceNewest is the nonce of the newest well-formed line, or "". A blank or half-written last line does
// not hide the one before it.
func provenanceNewest(store []byte) string {
	lines := strings.Split(string(store), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if f := base.FieldsAwk(lines[i]); len(f) > 0 && provenanceHex.MatchString(f[len(f)-1]) {
			return f[len(f)-1]
		}
	}
	return ""
}

// provenanceFrom makes a nonce from random bytes. Without them it is made from the process and the clock,
// because a marker with no nonce reads like no marker.
func provenanceFrom(random []byte, pid int, now time.Time) string {
	if len(random) == provenanceBytes {
		return hex.EncodeToString(random)
	}
	return fmt.Sprintf("%08x%08x", uint32(pid), uint32(now.UnixNano()))
}

// provenanceAdded is the store with one more nonce, cut to its newest lines.
func provenanceAdded(store []byte, now time.Time, nonce string) []byte {
	return prepushTail(store, now.UTC().Format("2006-01-02T15:04:05Z")+" "+nonce, provenanceKeep)
}

// ProvenanceMarker is the line that says which hook wrote a block. It has no newline in it or after it.
func ProvenanceMarker(hook, event, nonce string) string {
	return fmt.Sprintf("%s hook=%s event=%s nonce=%s verify=%s/%s]",
		provenanceToken, provenanceWord(hook), provenanceWord(event), nonce, OutputName, provenanceName)
}

// provenanceWord keeps a name on the marker's one line.
func provenanceWord(s string) string {
	if s == "" {
		return "unknown"
	}
	return strings.Map(func(r rune) rune {
		if r < 0x80 && (base.IsSpaceC(byte(r)) || base.IsCntrlC(byte(r))) {
			return '_'
		}
		return r
	}, s)
}

// provenanceMarked is the nonce of the marker that is the text's first line; ok is false when that line is none.
func provenanceMarked(text string) (nonce string, ok bool) {
	line, _, _ := strings.Cut(text, "\n")
	if !strings.HasPrefix(line, provenanceToken+" ") {
		return "", false
	}
	for _, f := range base.FieldsAwk(line) {
		if nonce, ok = strings.CutPrefix(f, "nonce="); ok {
			return nonce, true
		}
	}
	return "", false
}

// provenanceHolds says whether a line of the store has the nonce as its last field, which is how the lead reads it.
func provenanceHolds(store []byte, nonce string) bool {
	for _, line := range strings.Split(string(store), "\n") {
		if f := base.FieldsAwk(line); len(f) > 0 && f[len(f)-1] == nonce {
			return true
		}
	}
	return false
}
