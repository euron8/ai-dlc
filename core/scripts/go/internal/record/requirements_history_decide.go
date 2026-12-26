package record

import (
	"strings"

	"ai-dlc/internal/base"
)

// requirementsHistoryEmpty says whether a history holds nothing but blanks.
func requirementsHistoryEmpty(text string) bool {
	return base.TrimSpaceC(text) == ""
}

// Block is the lines from the `## ` heading at or above line from to the line before the first heading below
// line to. A to past the end is the end. ok is false when the lines name no block: from is no line of the
// file or stands above its first heading, or to is before from.
func (h RequirementsHistoryLines) Block(from, to int) (lines []string, ok bool) {
	if from < 1 || from > len(h.Lines) || to < from {
		return nil, false
	}
	start := from - 1
	for !strings.HasPrefix(h.Lines[start], "## ") {
		if start == 0 {
			return nil, false
		}
		start--
	}
	end := min(to, len(h.Lines))
	for end < len(h.Lines) && !strings.HasPrefix(h.Lines[end], "## ") {
		end++
	}
	return h.Lines[start:end], true
}
