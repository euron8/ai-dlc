package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// Where a gap fill landed: the section its edit stands in, and the decision that section cites. It is part of
// a note and refuses nothing.

// joinGapEnd is the last line of a file read whole.
const joinGapEnd = 999999999

var joinGapTokenRe = regexp.MustCompilePOSIX("[^[:alnum:]_-](D-[0-9]+|LRC?-[[:alnum:]][[:alnum:]-]*)[^[:alnum:]_]")

// joinGapCite splits an edit cite into its file and line. ok is false for a cite with no line.
func joinGapCite(cite string) (file, line string, ok bool) {
	at := strings.LastIndexByte(cite, ':')
	if at < 0 || at+1 == len(cite) || !base.IsDigitC(cite[at+1]) {
		return "", "", false
	}
	return cite[:at], cite[at+1:], true
}

// joinGapOrdinal is the part number of a section copy's path, `<dir>/sections/<n>.md`, and the directory.
func joinGapOrdinal(file string) (dir string, part int, ok bool) {
	at := strings.LastIndexByte(file, '/')
	if at < 0 || !strings.HasSuffix(file[:at], "/sections") {
		return "", 0, false
	}
	name, md := strings.CutSuffix(file[at+1:], ".md")
	n, ok := joinGapNumber(name)
	return file[:at], n, md && ok
}

// joinGapNumber reads a number written in digits alone.
func joinGapNumber(s string) (int, bool) {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// joinGapSection finds the section line stands in, among the lines lo to hi: from the nearest heading at or
// above it to the next heading of the same or a higher level. With no heading above, the section is every line
// of the range. token is the first D-, LR- or LRC- decision in it, outside fences. ok is false when the line is
// outside the range or the file.
func joinGapSection(data []byte, line, lo, hi int) (heading, token string, ok bool) {
	lines := joinFieldLines(data)
	if line < 1 || line < lo || line > hi || line > len(lines) {
		return "", "", false
	}
	if hi > len(lines) {
		hi = len(lines)
	}
	if lo < 1 {
		lo = 1
	}
	level := func(s string) int { return len(s) - len(strings.TrimLeft(s, "#")) }
	var fence mergeReviewFence
	first, last := 0, 0
	open := make([]bool, hi+1) // the lines outside fences
	for nr := lo; nr <= hi; nr++ {
		l := lines[nr-1]
		if fence.Skip(l) {
			continue
		}
		open[nr] = true
		if joinContractHeadingRe.FindString(l) == "" {
			continue
		}
		if nr <= line {
			first = nr
		} else if first > 0 && last == 0 && level(l) <= level(lines[first-1]) {
			last = nr - 1
		}
	}
	heading = joinContractNoHeading
	if first > 0 {
		h := lines[first-1]
		heading = strings.TrimRight(joinContractOneLine(h[len(joinContractHeadingRe.FindString(h)):]), " ")
	} else {
		first = lo
	}
	if last == 0 {
		last = hi
	}
	for nr := first; nr <= last; nr++ {
		if !open[nr] {
			continue
		}
		if m := joinGapTokenRe.FindStringSubmatch(" " + lines[nr-1] + " "); m != nil {
			return heading, m[1], true
		}
	}
	return heading, "", true
}

// joinGapLands is the suffix for an edit that was found.
func joinGapLands(where, heading, token string) string {
	s := " -- lands in " + where + " under '" + base.ShownLine(heading) + "', which cites "
	if token == "" {
		return s + "no D-, LR- or LRC- decision"
	}
	return s + token
}
