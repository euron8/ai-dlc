package record

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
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
	lines        []string // the snapshot's lines, for RowOf, which reads by its own rules
	eitherFlight bool     // a row is in flight when the table is read with the spaces and letters of either locale
	eitherData   int      // how many rows name a teammate in that reading
	doubts       int      // rows whose last cell reads status to some readings of the letters and not to others
}

// inflightGrammar is the table reader's line patterns. The plain one gives the table's own reading; the
// other takes the spaces and letters of either locale and is read only for AnyInFlight and DataRows, so
// that work in flight is reported whichever locale wrote or reads the table.
type inflightGrammar struct {
	head, next, open, close, sep *regexp.Regexp
	either                       bool
	awk                          bool // a header row is one whose last cell reads status, and no other
	pick                         uint // which doubtful rows this reading takes as header rows, one bit each
}

func inflightPatterns(space string, either bool) inflightGrammar {
	return inflightGrammar{
		head:   regexp.MustCompile(`^##` + space + `+` + regexp.QuoteMeta(InflightSection)),
		next:   regexp.MustCompile(`^##` + space),
		open:   regexp.MustCompile(`^` + space + `*\|`),
		close:  regexp.MustCompile(`\|` + space + `*$`),
		sep:    regexp.MustCompile(`^(?:[-:|]|` + space + `)+$`),
		either: either,
	}
}

var (
	inflightPlain  = inflightPatterns(`[[:space:]]`, false)
	inflightEither = inflightAwk(inflightPatterns(base.SpaceEitherClass, true))
	// inflightNarrow is the UTF-8 reading of a shell whose wide space is U+00A0 alone.
	inflightNarrow = inflightAwk(inflightPatterns(`[\t\n\v\f\r \x{A0}]`, true))
	inflightBytes  = inflightAwk(inflightPlain)
)

func inflightAwk(g inflightGrammar) inflightGrammar {
	g.awk = true
	return g
}

// inflightDoubtMax is how many doubtful rows are read each way; a table with more reads as in flight and
// as holding no row.
const inflightDoubtMax = 6

// inflightHeader says whether a row is a header row to a grammar. The last cell is read with the spaces and
// letters of either locale where the grammar is.
func inflightHeader(g inflightGrammar, cells []string, last string) (header, named, doubt bool) {
	status := base.LowerASCII(last) == InflightStatusCell
	if g.either && !status {
		doubt = inflightASCII(base.FoldEither(last)) == InflightStatusCell
	}
	if g.awk {
		return status, false, doubt
	}
	named = inflightHasCell(cells, InflightDispatchedCell) >= 0
	return named || status, named, false
}

// inflightASCII is a cell's text as the either reading compares it.
func inflightASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x80 {
			return -1
		}
		return r
	}, s)
}

func inflightTrim(s string) string { return strings.Trim(s, " \t") }

// inflightCells cuts one table line into its cells: the bar that opens the line and the bar that closes it
// are not cells. body is the line between those two bars.
func inflightCells(g inflightGrammar, line string) (cells []string, piped bool, body string) {
	piped = g.open.MatchString(line)
	body = g.open.ReplaceAllString(line, "")
	body = g.close.ReplaceAllString(body, "")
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
	s := base.LowerASCII(status)
	if i := strings.IndexAny(s, base.SpacesC+",;"); i >= 0 {
		s = s[:i]
	}
	return s
}

// inflightLeadEither says whether a status cell's first word is the in-flight token when read with the
// spaces and letters of either locale.
func inflightLeadEither(status string) bool {
	s := base.FoldEither(status)
	word := func(end func(rune) bool) string {
		w := s
		if i := strings.IndexFunc(w, end); i >= 0 {
			w = w[:i]
		}
		return strings.Map(func(r rune) rune {
			if r >= 0x80 {
				return -1
			}
			return r
		}, w)
	}
	mark := func(r rune) bool { return r == 0x2C || r == 0x3B }
	if word(func(r rune) bool { return mark(r) || r == 0xA0 || (r < 0x80 && base.IsSpaceC(byte(r))) }) == InflightToken {
		return true
	}
	return word(func(r rune) bool { return mark(r) || base.IsSpaceEither(r) }) == InflightToken ||
		word(func(r rune) bool { return mark(r) || (r < 0x80 && base.IsSpaceC(byte(r))) }) == InflightToken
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
	t := inflightParse(lines, inflightPlain)
	b := inflightParse(lines, inflightBytes)
	t.eitherFlight, t.eitherData = len(b.InFlightRows()) > 0, b.plainDataRows()
	if bytes.IndexByte(snapshot, 0) >= 0 {
		t.eitherFlight, t.eitherData = true, 0 // the shell reader cuts a line at such a byte
		return t
	}
	if !utf8.Valid(snapshot) {
		t.eitherData = 0 // the shell reader dies on such a line in a UTF-8 locale and its caller reads no row
	}
	for _, g := range []inflightGrammar{inflightEither, inflightNarrow} {
		e := inflightParse(lines, g)
		if e.doubts > inflightDoubtMax {
			t.eitherFlight, t.eitherData = true, 0
			return t
		}
		for pick := uint(0); pick < 1<<uint(e.doubts); pick++ {
			g.pick = pick
			x := inflightParse(lines, g)
			t.eitherFlight = t.eitherFlight || len(x.InFlightRows()) > 0
			t.eitherData = min(t.eitherData, x.plainDataRows())
		}
	}
	return t
}

func inflightParse(lines []string, g inflightGrammar) InflightTable {
	t := InflightTable{SectionLine: -1, HeaderLine: -1, StatusColumn: -1, SectionEnd: len(lines), lines: lines}
	width := 0
	afterHead := false
	in := false
	for i, l := range lines {
		// EVERY section of this name is read, not the first alone: a snapshot that carries the heading
		// twice has its live rows in either.
		if g.head.MatchString(l) {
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
		if g.next.MatchString(l) {
			if t.SectionEnd == len(lines) {
				t.SectionEnd = i
			}
			in = false
			continue
		}
		if !strings.Contains(l, "|") {
			continue
		}
		cells, piped, body := inflightCells(g, l)
		last := inflightLast(cells)
		header, named, doubt := inflightHeader(g, cells, last)
		if doubt {
			header = g.pick>>uint(t.doubts)&1 == 1
			t.doubts++
		}
		if header {
			width = len(cells)
			if named {
				afterHead = true
			}
			if t.HeaderLine < 0 || (named && inflightHasCell(t.Header, InflightDispatchedCell) < 0) {
				t.HeaderLine, t.HeaderPiped, t.Header, t.Columns = i, piped, cells, len(cells)
				t.StatusColumn = -1
				for j, c := range cells {
					if c == InflightStatusCell {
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
			InFlight:  inflightLeadToken(last) == InflightToken || (g.either && inflightLeadEither(last)),
			Separator: g.sep.MatchString(body),
			AfterHead: afterHead,
		}
		row.Status = last
		t.Rows = append(t.Rows, row)
	}
	return t
}

// DataRows is how many rows name a teammate: every row but the separator. Where the reading of either
// locale finds fewer, it is that count, so a table that is empty to one of them is empty.
func (t InflightTable) DataRows() int {
	if n := t.plainDataRows(); n < t.eitherData {
		return n
	}
	return t.eitherData
}

func (t InflightTable) plainDataRows() int {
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

// AnyInFlight says whether a teammate is still recorded as in flight, in the table's own reading or in
// the reading of either locale.
func (t InflightTable) AnyInFlight() bool { return len(t.InFlightRows()) > 0 || t.eitherFlight }

// Cell is a row's cell under the header cell of that name; ok is false when the header has no such cell or
// the row is shorter.
func (t InflightTable) Cell(r InflightRow, name string) (string, bool) {
	j := inflightHasCell(t.Header, name)
	if j < 0 || j >= len(r.Cells) {
		return "", false
	}
	return r.Cells[j], true
}

// RowOf finds the row of one agent by header name, by the rules of the dispatch hook, which differ from the
// table reader's: the section's heading is "## " and its name with nothing else between, any line that opens
// "## " ends it, blanks round a bar are spaces and tabs alone, the header is the first line with a cell named
// dispatched-at, and every later line of the section with a bar in it is a row. It answers the first row whose
// first cell's first word is the agent; ok is false when there is none, or when no line up to the header names
// a status cell and a deliverable cell.
func (t InflightTable) RowOf(agent string) (row InflightRow, status, deliverable string, ok bool) {
	if agent == "" {
		return InflightRow{}, "", "", false
	}
	in, head, sc, dc := false, false, -1, -1
	for i, l := range t.lines {
		if strings.HasPrefix(l, "## ") {
			in = strings.HasPrefix(l, "## "+InflightSection)
			continue
		}
		if !in || !strings.Contains(l, "|") {
			continue
		}
		body, piped := strings.CutPrefix(strings.TrimLeft(l, base.Blanks), "|")
		if !piped {
			body = l
		}
		if b, closed := strings.CutSuffix(strings.TrimRight(body, base.Blanks), "|"); closed {
			body = b
		}
		cells := strings.Split(body, "|")
		for j, c := range cells {
			cells[j] = inflightTrim(c)
		}
		if !head {
			for j, c := range cells {
				switch c {
				case InflightStatusCell:
					sc = j
				case InflightDeliverableCell:
					dc = j
				case InflightDispatchedCell:
					head = true
				}
			}
			continue
		}
		if f := base.FieldsBlank(cells[0]); len(f) == 0 || f[0] != agent || sc < 0 || dc < 0 {
			continue
		}
		if sc < len(cells) {
			status = cells[sc]
		}
		if dc < len(cells) {
			deliverable = cells[dc]
		}
		last := inflightLast(cells)
		return InflightRow{Line: i, Piped: piped, Cells: cells, Status: last,
			InFlight: inflightLeadToken(last) == InflightToken, AfterHead: true}, status, deliverable, true
	}
	return InflightRow{}, "", "", false
}
