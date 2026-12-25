package record

import (
	"regexp"
	"strings"
)

// InflightSection is the snapshot section that holds the table of dispatched teammates.
const InflightSection = "In-Flight Teammates"

// InflightHeader is the header row the snapshot's writer puts on a new table. Both header rules below accept it.
const InflightHeader = "agent | role | deliverable | dispatched-at | status"

// The names of the header cells the readers key on.
const (
	InflightStatusCell      = "status"
	InflightDeliverableCell = "deliverable"
	InflightDispatchedCell  = "dispatched-at"
	InflightToken           = "in-flight"
)

// InflightRow is one table row, with where it is.
type InflightRow struct {
	Line      int      // index of the row's line in the snapshot, from 0
	Piped     bool     // the line opens with a bar
	Cells     []string // every cell, trimmed of blanks and tabs
	Status    string   // the last cell that is not empty: the status as the stop guard reads it
	InFlight  bool     // Status opens with the in-flight token
	Separator bool     // a row of dashes, colons and bars: no teammate
	AfterHead bool     // the row comes after the header that names dispatched-at
}

// InflightTable is the In-Flight Teammates table of a snapshot: values and positions.
type InflightTable struct {
	Found        bool     // the section's heading is there
	SectionLine  int      // index of the heading's line; -1 when not found
	SectionEnd   int      // index of the first line after the section (the next heading, or the line count)
	HeaderLine   int      // index of the header row's line; -1 when the section has none
	HeaderPiped  bool     // the header row opens with a bar
	Header       []string // the header's cells, trimmed
	Columns      int      // how many cells the header has
	StatusColumn int      // index, from 0, of the header cell named status; -1 for none
	Rows         []InflightRow
}

var (
	inflightHeadRE  = regexp.MustCompile(`^##[[:space:]]+` + regexp.QuoteMeta(InflightSection))
	inflightNextRE  = regexp.MustCompile(`^##[[:space:]]`)
	inflightOpenRE  = regexp.MustCompile(`^[[:space:]]*\|`)
	inflightCloseRE = regexp.MustCompile(`\|[[:space:]]*$`)
	inflightSepRE   = regexp.MustCompile(`^[-:|[:space:]]+$`)
)

func inflightTrim(s string) string { return strings.Trim(s, " \t") }

// inflightCells cuts one table line into its cells: the bar that opens the line and the bar that closes it
// are not cells. body is the line between those two bars.
func inflightCells(line string) (cells []string, piped bool, body string) {
	piped = inflightOpenRE.MatchString(line)
	body = inflightOpenRE.ReplaceAllString(line, "")
	body = inflightCloseRE.ReplaceAllString(body, "")
	if body == "" {
		return nil, piped, body
	}
	for _, c := range strings.Split(body, "|") {
		cells = append(cells, inflightTrim(c))
	}
	return cells, piped, body
}

func inflightLast(cells []string) string {
	for i := len(cells) - 1; i >= 0; i-- {
		if cells[i] != "" {
			return cells[i]
		}
	}
	return ""
}

// inflightLeadToken is a status cell's first word, lower-cased: the cell up to a blank, a comma or a semicolon.
func inflightLeadToken(status string) string {
	s := strings.ToLower(status)
	if i := strings.IndexAny(s, " \t\n\v\f\r,;"); i >= 0 {
		s = s[:i]
	}
	return s
}

func inflightHasCell(cells []string, name string) int {
	for i, c := range cells {
		if c == name {
			return i
		}
	}
	return -1
}

// InflightParse reads the table out of a snapshot's bytes. The section runs from its heading to the next
// second-level heading; where the heading occurs more than once, the rows of every such section are read,
// and SectionLine, SectionEnd and the header's positions are the first one's. A line with a bar in it is a table line. A header row is one that has a cell named
// dispatched-at, or whose last cell that is not empty is "status" in any letter case; the first header row
// gives the positions. A line with no opening bar is a row only when it has as many cells as the header last
// seen above it, so prose that happens to hold a bar is not a teammate. A header row is never a row.
func InflightParse(snapshot []byte) InflightTable {
	lines := splitLines(snapshot)
	t := InflightTable{SectionLine: -1, HeaderLine: -1, StatusColumn: -1, SectionEnd: len(lines)}
	width := 0
	afterHead := false
	in := false
	for i, l := range lines {
		// EVERY section of this name is read, not the first alone: a snapshot that carries the heading
		// twice has its live rows in either.
		if inflightHeadRE.MatchString(l) {
			if !t.Found {
				t.Found, t.SectionLine = true, i
			} else if in && t.SectionEnd == len(lines) {
				t.SectionEnd = i // the first section ends where the second opens straight after it
			}
			in, width = true, 0
			continue
		}
		if !in {
			continue
		}
		if inflightNextRE.MatchString(l) {
			if t.SectionEnd == len(lines) {
				t.SectionEnd = i
			}
			in = false
			continue
		}
		if !strings.Contains(l, "|") {
			continue
		}
		cells, piped, body := inflightCells(l)
		last := inflightLast(cells)
		named := inflightHasCell(cells, InflightDispatchedCell) >= 0
		if named || strings.ToLower(last) == InflightStatusCell {
			width = len(cells)
			if named {
				afterHead = true
			}
			if t.HeaderLine < 0 || (named && inflightHasCell(t.Header, InflightDispatchedCell) < 0) {
				t.HeaderLine, t.HeaderPiped, t.Header, t.Columns = i, piped, cells, len(cells)
				t.StatusColumn = -1
				for j, c := range cells {
					if strings.ToLower(c) == InflightStatusCell {
						t.StatusColumn = j
					}
				}
			}
			continue
		}
		if !piped && len(cells) != width {
			continue
		}
		row := InflightRow{
			Line:      i,
			Piped:     piped,
			Cells:     cells,
			InFlight:  inflightLeadToken(last) == InflightToken,
			Separator: inflightSepRE.MatchString(body),
			AfterHead: afterHead,
		}
		row.Status = last
		t.Rows = append(t.Rows, row)
	}
	return t
}

// DataRows is how many rows name a teammate: every row but the separator.
func (t InflightTable) DataRows() int {
	n := 0
	for _, r := range t.Rows {
		if !r.Separator {
			n++
		}
	}
	return n
}

// InFlightRows are the rows whose status opens with the in-flight token.
func (t InflightTable) InFlightRows() []InflightRow {
	var out []InflightRow
	for _, r := range t.Rows {
		if r.InFlight {
			out = append(out, r)
		}
	}
	return out
}

// AnyInFlight says whether a teammate is still recorded as in flight.
func (t InflightTable) AnyInFlight() bool { return len(t.InFlightRows()) > 0 }

// Cell is a row's cell under the header cell of that name; ok is false when the header has no such cell or
// the row is shorter.
func (t InflightTable) Cell(r InflightRow, name string) (string, bool) {
	j := inflightHasCell(t.Header, name)
	if j < 0 || j >= len(r.Cells) {
		return "", false
	}
	return r.Cells[j], true
}

// RowOf finds the row of one agent by header name: the first row after the header that names dispatched-at
// whose first cell's first word is the agent. ok is false when there is no such row, or the header names no
// status or no deliverable cell.
func (t InflightTable) RowOf(agent string) (row InflightRow, status, deliverable string, ok bool) {
	if agent == "" || inflightHasCell(t.Header, InflightDispatchedCell) < 0 {
		return InflightRow{}, "", "", false
	}
	sc, dc := inflightHasCell(t.Header, InflightStatusCell), inflightHasCell(t.Header, InflightDeliverableCell)
	if sc < 0 || dc < 0 {
		return InflightRow{}, "", "", false
	}
	for _, r := range t.Rows {
		if !r.AfterHead || len(r.Cells) == 0 {
			continue
		}
		if f := strings.Fields(r.Cells[0]); len(f) == 0 || f[0] != agent {
			continue
		}
		if sc < len(r.Cells) {
			status = r.Cells[sc]
		}
		if dc < len(r.Cells) {
			deliverable = r.Cells[dc]
		}
		return r, status, deliverable, true
	}
	return InflightRow{}, "", "", false
}
