package record

import "strings"

// DecHistPlace says where a line of an operator history stands.
type DecHistPlace byte

const (
	DecHistOutside   DecHistPlace = iota // in no body: a heading, a field line, a fence, a line between entries
	DecHistInSound                       // in the body of a sound entry: the operator's words and nothing else
	DecHistInDamaged                     // in what is read as the body of a malformed entry, which can hold a real one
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
	before  []string // the lines after the heading and before the fence that opens the body, or up to the next entry
	damaged bool     // DecHistEntry's Malformed
}

// decHistByPlace is the reading of a caller that asks by line: a line is taken whole, and no entry is left out as the
// repeat of another, for the line asked for can stand in either.
var decHistByPlace = decHistReading{decHistAsBytes.seen, func(string, string) bool { return false }}

// DecHistPlacesOf reads one history. A line ends at LF alone; a last line without one counts.
func DecHistPlacesOf(history []byte) DecHistPlaces {
	s := decHistScanBy(decHistByPlace, nil, nil, history, nil)
	lines := s.raw[1:] // the history is all the scan was given: its line n is the file's
	p := DecHistPlaces{lines: lines, in: make([]DecHistPlace, len(lines))}
	for i, at := range s.spans {
		place := DecHistInSound
		if at.bad {
			place = DecHistInDamaged
		}
		for _, b := range at.bodies {
			for n := b[0]; n <= b[1]; n++ {
				p.in[n-1] = place
			}
		}
		end := at.open
		if end == 0 {
			end = len(lines) + 1
			if i+1 < len(s.spans) {
				end = s.spans[i+1].head
			}
		}
		p.entries = append(p.entries, decHistPlaced{head: at.head, before: lines[at.head : end-1], damaged: at.bad})
	}
	return p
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

// entryAt is the entry whose heading is line n.
func (p DecHistPlaces) entryAt(n int) (e decHistPlaced, ok bool) {
	for _, e := range p.entries {
		if e.head == n {
			return e, true
		}
	}
	return decHistPlaced{}, false
}

// holder is the entry that line n, a line of a body, belongs to.
func (p DecHistPlaces) holder(n int) (e decHistPlaced) {
	for _, x := range p.entries {
		if x.head < n {
			e = x
		}
	}
	return e
}
