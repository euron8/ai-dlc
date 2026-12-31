package record

import "ai-dlc/internal/base"

// RequirementsHistoryLines is an operator history as its numbered lines, for a reader that is given a line
// number and needs the block that line stands in. RequirementsHistoryOf makes one; the zero value is a history
// that is not there. Entries as such are DecHistRead's.
type RequirementsHistoryLines struct {
	Present bool // the file is there; false is an answer, not an error

	places DecHistPlaces
}

// RequirementsHistoryOf is the history that holds text.
func RequirementsHistoryOf(text string) RequirementsHistoryLines {
	return RequirementsHistoryLines{Present: true, places: DecHistPlacesOf([]byte(text))}
}

// Lines is every line of the history: Lines()[0] is line 1. A line ends at LF alone.
func (h RequirementsHistoryLines) Lines() []string { return h.places.Lines() }

// requirementsHistoryEmpty says whether a history holds nothing but blanks.
func requirementsHistoryEmpty(text string) bool {
	return base.TrimSpaceC(text) == ""
}

// Block is the lines from the `## ` heading at or above line from to the line before the first heading below
// line to. A `## ` line in the body of a sound entry is no heading (DecHistPlaces.Heads). A to past the end is the
// end. ok is false when the lines name no block: from is no line of the file or stands above its first heading, or
// to is before from, or the heading the block would start at is no record (UnderStray). A stray section in the block,
// from a stray line to the line before the next heading that is not stray, is left out, and one line holding a single
// NUL stands in its place, so that no quote is matched across it.
func (h RequirementsHistoryLines) Block(from, to int) (lines []string, ok bool) {
	all := h.Lines()
	start, ok := h.heading(from, to)
	if !ok || h.places.Stray(start) {
		return nil, false
	}
	end := min(to, len(all))
	for end < len(all) && !h.places.Heads(end+1) {
		end++
	}
	lines, out := make([]string, 0, end-start+1), false
	for n := start; n <= end; n++ {
		switch {
		case h.places.Stray(n):
			if !out {
				lines = append(lines, "\x00")
			}
			out = true
		case h.places.Heads(n):
			out = false
		}
		if !out {
			lines = append(lines, all[n-1])
		}
	}
	return lines, true
}

// UnderStray says whether Block names no block because the heading at or above from is a stray one
// (DecHistPlaces.Stray).
func (h RequirementsHistoryLines) UnderStray(from, to int) bool {
	start, ok := h.heading(from, to)
	return ok && h.places.Stray(start)
}

// heading is the line of the heading at or above from; ok is false as in Block, stray headings apart.
func (h RequirementsHistoryLines) heading(from, to int) (start int, ok bool) {
	if from < 1 || from > len(h.Lines()) || to < from {
		return 0, false
	}
	for start = from; !h.places.Heads(start); start-- {
		if start == 1 {
			return 0, false
		}
	}
	return start, true
}
