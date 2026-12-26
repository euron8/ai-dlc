package record

import (
	"strings"

	"ai-dlc/internal/base"
)

// CloseBacklog is the carry-over backlog as read: its lines and the entries found in them.
type CloseBacklog struct {
	// Lines is the file split on newline alone, terminators removed, bytes exactly as read: nothing is
	// replaced and a carriage return stays in its line. Lines[i] is line i+1. A final line with no
	// terminator is a line; a file ending in a newline yields no empty last element.
	Lines []string
	// Entries are the entry headings found over those same lines, in file order.
	Entries []CloseBacklogEntry
}

// CloseBacklogEntry is one carry-over entry.
type CloseBacklogEntry struct {
	ID      string // CO- and what follows it in the heading, as the heading grammar takes it
	Line    int    // the heading's line, counted from 1: Lines[Line-1] is Heading
	Level   int    // how many # open the heading: 2, 3 or 4
	Token   string // the heading's second field between spaces and tabs, as written; "" when it has one field
	Heading string // the heading line as written
	Body    string // every line after the heading up to the next entry heading, joined with newlines
}

// closeBacklogIDByte reports whether b may open an entry id after "CO-": an upper-case ASCII letter or a digit.
func closeBacklogIDByte(b byte) bool { return b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' }

// closeBacklogHead reads one line as an entry heading: two to four # at the start of the line, one or more
// separators of the wide set, an optional [, then CO- followed by an upper-case letter or digit and any run
// of upper-case letters, digits, dots and hyphens. Whatever follows the id is not looked at.
func closeBacklogHead(line string) (id string, level int, ok bool) {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n < 2 || n > 4 {
		return "", 0, false
	}
	rest := CloseTextLStrip(line[n:])
	if len(rest) == len(line[n:]) {
		return "", 0, false
	}
	rest = strings.TrimPrefix(rest, "[")
	if !strings.HasPrefix(rest, "CO-") || len(rest) < 4 || !closeBacklogIDByte(rest[3]) {
		return "", 0, false
	}
	j := 4
	for j < len(rest) && (closeBacklogIDByte(rest[j]) || rest[j] == '.' || rest[j] == '-') {
		j++
	}
	return rest[:j], n, true
}

// CloseBacklogParse reads the backlog's text.
func CloseBacklogParse(data []byte) CloseBacklog {
	b := CloseBacklog{Lines: CloseTextLines(string(data))}
	for i, line := range b.Lines {
		id, level, ok := closeBacklogHead(line)
		if !ok {
			continue
		}
		e := CloseBacklogEntry{ID: id, Line: i + 1, Level: level, Heading: line}
		if f := base.FieldsAwk(line); len(f) > 1 {
			e.Token = f[1]
		}
		b.Entries = append(b.Entries, e)
	}
	for k := range b.Entries {
		end := len(b.Lines)
		if k+1 < len(b.Entries) {
			end = b.Entries[k+1].Line - 1
		}
		b.Entries[k].Body = strings.Join(b.Lines[b.Entries[k].Line:end], "\n")
	}
	return b
}
