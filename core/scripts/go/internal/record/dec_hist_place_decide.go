package record

import (
	"slices"
	"strings"
)

// DecHistPlace says where a line of an operator history stands.
type DecHistPlace byte

const (
	DecHistOutside   DecHistPlace = iota // in no text: a heading, a field line, a fence, a line between entries
	DecHistInSound                       // in a sound entry, the operator's words or what decHistEarlyText takes: no field line and no heading
	DecHistInDamaged                     // in the text of a damaged entry or after it, which can hold a real one
)

// DecHistPlaces is one operator history as its numbered lines, each with its place, for a reader that is given a
// line or looks for one. DecHistPlacesOf makes it; the zero value is a history with no line.
type DecHistPlaces struct {
	lines   []string
	in      []DecHistPlace // in[n-1] is the place of line n
	entries []decHistPlaced
}

// decHistPlaced is one entry by its lines. A line has the number it has in the file, from 1.
type decHistPlaced struct {
	head    int
	before  []string // the field lines: those above the first body, or up to the next entry, less decHistEarlyText
	damaged bool     // DecHistEntry's Malformed, or a hash line that is not its text's
}

// decHistByPlace is the reading of a caller that asks by line: a line is taken whole, and no entry is left out as the
// repeat of another, for the line asked for can stand in either.
var decHistByPlace = decHistReading{decHistAsBytes.seen, func(string, string) bool { return false }}

// DecHistPlacesOf reads one history. A line ends at LF alone; a last line without one counts.
//
// An entry is damaged when the scan finds it malformed or when the hash line it carries is not that of its text. From
// the first line of its first body to the line before the next entry's heading, every line of a damaged entry is
// DecHistInDamaged.
func DecHistPlacesOf(history []byte) DecHistPlaces {
	s := decHistScanBy(decHistByPlace, nil, nil, history, nil)
	lines := s.raw[1:] // the history is all the scan was given: its line n is the file's
	p := DecHistPlaces{lines: lines, in: make([]DecHistPlace, len(lines))}
	// mark gives the lines from to to, numbered from 1, a place.
	mark := func(from, to int, place DecHistPlace) {
		for n := from; n <= to; n++ {
			p.in[n-1] = place
		}
	}
	for i, at := range s.spans {
		next := len(lines) + 1
		if i+1 < len(s.spans) {
			next = s.spans[i+1].head
		}
		end := at.open
		if end == 0 {
			end = next
		}
		before := lines[at.head : end-1]
		damaged := at.bad || decHistMisHashed(lines, before, at.bodies)
		place := DecHistInSound
		if damaged {
			place = DecHistInDamaged
		}
		for _, b := range at.bodies {
			mark(b[0], b[1], place)
		}
		if damaged && len(at.bodies) > 0 {
			mark(at.bodies[0][0], next-1, DecHistInDamaged)
		}
		if from, to := decHistEarlyText(before); to > from {
			mark(at.head+1+from, at.head+to, place)
			before = append(slices.Clone(before[:from]), before[to:]...)
		}
		p.entries = append(p.entries, decHistPlaced{head: at.head, before: before, damaged: damaged})
	}
	return p
}

// decHistMisHashed says whether an entry's hash line, the first after its count that holds a value, is that of
// neither its counted body nor that body with each line cut at a NUL. before is the entry's lines above its first
// body. An entry with no count, no hash or no body has nothing to compare.
func decHistMisHashed(lines, before []string, bodies [][2]int) bool {
	if len(bodies) == 0 {
		return false
	}
	counted, sum := false, ""
	for _, l := range before {
		if !counted {
			_, counted = decHistCountOf(l)
		} else if h, ok := strings.CutPrefix(l, decHistHash); ok && h != "" {
			sum = h
			break
		}
	}
	if sum == "" {
		return false
	}
	body := lines[bodies[0][0]-1 : bodies[0][1]]
	cut := make([]string, len(body))
	for i, l := range body {
		cut[i] = decSeen(l)
	}
	return decRulingSHA(strings.Join(body, "\n")) != sum && decRulingSHA(strings.Join(cut, "\n")) != sum
}

// decHistEarlyText is the lines of before that are text and no field lines: from its first opening-fence line up to,
// not including, the count line that follows it, as indexes into before. from equals to where there are none.
func decHistEarlyText(before []string) (from, to int) {
	from = slices.Index(before, decHistFenceOpen)
	if from < 0 {
		return 0, 0
	}
	for to = from + 1; to < len(before); to++ {
		if _, ok := decHistCountOf(before[to]); ok {
			return from, to
		}
	}
	return 0, 0
}

// Lines is every line of the history; Lines()[0] is line 1.
func (p DecHistPlaces) Lines() []string { return p.lines }

// Place is where line n stands. n must be a line of the history.
func (p DecHistPlaces) Place(n int) DecHistPlace { return p.in[n-1] }

// Heads says whether line n is a heading to a reader that cuts the history at its `## ` lines: one in the body of a
// sound entry is the operator's words and no heading. n must be a line of the history.
func (p DecHistPlaces) Heads(n int) bool {
	return strings.HasPrefix(p.lines[n-1], "## ") && p.in[n-1] != DecHistInSound
}

// Stray says whether line n is a `## ` line with no date in the text of a damaged entry or after it. It still ends the
// block above it (Heads), and a cite that lands on it is no record. n must be a line of the history.
func (p DecHistPlaces) Stray(n int) bool {
	return strings.HasPrefix(p.lines[n-1], "## ") && p.in[n-1] == DecHistInDamaged && !decHistDated(p.lines[n-1])
}

// entryAt is the entry whose heading is line n.
func (p DecHistPlaces) entryAt(n int) (e decHistPlaced, ok bool) {
	for _, e := range p.entries {
		if e.head == n {
			return e, true
		}
	}
	return decHistPlaced{}, false
}

// holder is the last entry headed above line n. It holds a line of its body and, when it is damaged, a line after it or
// one above its count that is no field line.
func (p DecHistPlaces) holder(n int) (e decHistPlaced) {
	for _, x := range p.entries {
		if x.head < n {
			e = x
		}
	}
	return e
}
