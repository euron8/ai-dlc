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
// to is before from.
func (h RequirementsHistoryLines) Block(from, to int) (lines []string, ok bool) {
	all := h.Lines()
	if from < 1 || from > len(all) || to < from {
		return nil, false
	}
	start := from
	for !h.places.Heads(start) {
		if start == 1 {
			return nil, false
		}
		start--
	}
	end := min(to, len(all))
	for end < len(all) && !h.places.Heads(end+1) {
		end++
	}
	return all[start-1 : end], true
}
