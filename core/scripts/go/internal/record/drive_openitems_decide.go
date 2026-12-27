package record

import "strings"

// DriveRoundItem opens the text of the open item a fan-out round is held by.
const DriveRoundItem = "fan-out round "

// DriveOpenItems is the lines of a snapshot's Open Items section that hold a text, less those that carry on a dash
// item: what SnapshotUpdate looks through to close one. close says that there is one alone and that it is an item that
// opens with the text: a list mark, a blank and the text, bold or in code marks or neither. A line that holds it
// further on only speaks of the round. A snapshot with no such section, or with two, has none.
func DriveOpenItems(snapshot []byte, text string) (lines []string, close bool) {
	d := SnapshotParse(snapshot)
	span, n := d.Section(SnapshotSectionOpenItems)
	if n != 1 {
		return nil, false
	}
	cont := snapshotContinuations(d.Lines)
	for i := span.Line + 1; i < span.End; i++ {
		line := d.Lines[i]
		if cont[i] || !strings.Contains(line, text) {
			continue
		}
		lines = append(lines, line)
		close = len(line) > 1 && strings.IndexByte("-*+", line[0]) >= 0 && line[1] == ' ' &&
			strings.HasPrefix(strings.TrimLeft(line[2:], " \t*`"), text)
	}
	return lines, close && len(lines) == 1
}
