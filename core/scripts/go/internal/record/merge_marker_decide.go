package record

import (
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// MergeMarkerPrefix opens the line a finished shard ends in.
const MergeMarkerPrefix = "seat-complete: "

// MergeMarker is that line:
//
//	seat-complete: <step> <seat> <shard> [key=<key>] [sha=<hex>] findings=<n>
type MergeMarker struct {
	Step, Seat, Shard string
	Keys              []string // the value of every key= word, in order: a sound marker has one, an old one none
	Sha               string   // the last sha= word's value
	HasSha            bool     // a sha= word is there, with or without a value
	Findings          int
	FindingsText      string // the count as the line spells it; MergeMarkerFormat does not read it
	HasFindings       bool
}

var mergeMarkerFindings = regexp.MustCompile(`findings=([0-9]+)[ \t]*$`)

// MergeMarkerParse reads a marker line. ok is false for a line that does not open as one; a word the line lacks
// is left empty.
func MergeMarkerParse(line string) (m MergeMarker, ok bool) {
	if !strings.HasPrefix(line, MergeMarkerPrefix) {
		return m, false
	}
	words := base.FieldsBlank(line)[1:]
	for i, to := range []*string{&m.Step, &m.Seat, &m.Shard} {
		if i < len(words) {
			*to = words[i]
		}
	}
	for _, word := range words {
		if v, is := strings.CutPrefix(word, "key="); is {
			m.Keys = append(m.Keys, v)
		}
		if v, is := strings.CutPrefix(word, "sha="); is {
			m.Sha, m.HasSha = v, true
		}
	}
	if f := mergeMarkerFindings.FindStringSubmatch(line); f != nil {
		m.HasFindings, m.FindingsText = true, f[1]
		n, err := strconv.Atoi(f[1])
		if err != nil {
			n = math.MaxInt // more digits than an int holds
		}
		m.Findings = n
	}
	return m, true
}

// MergeMarkerFormat is the marker's line, without a newline.
func MergeMarkerFormat(m MergeMarker) string {
	out := MergeMarkerPrefix + m.Step + " " + m.Seat + " " + m.Shard
	for _, k := range m.Keys {
		out += " key=" + k
	}
	if m.HasSha {
		out += " sha=" + m.Sha
	}
	if m.HasFindings {
		out += " findings=" + strconv.Itoa(m.Findings)
	}
	return out
}

// MergeMarkerLast is a file's last line that is not blank. ok says it closes the file as a marker: it opens as
// one, holds no carriage return, and no fence is open, as Fence follows them. A line ends at its first zero byte.
func MergeMarkerLast(data []byte) (line string, ok bool) {
	var fence Fence
	for _, l := range mergeLines(data) {
		l, _, _ = strings.Cut(l, "\x00")
		if strings.Trim(l, " \t") != "" {
			line = l
		}
		fence.Skip(l)
	}
	return line, !fence.In() && !strings.Contains(line, "\r") && strings.HasPrefix(line, MergeMarkerPrefix)
}
