package checks

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// SuppressInForceRow is one suppression in force: well formed, for a check of the catalog, and within its
// lifetime. Auth is the operator-authorization text as written: whether that citation is genuine is not decided
// here.
type SuppressInForceRow struct {
	Catalog string // as written in the entry's bracket; "" reads as core
	Check   string
	Expires string // gates the suppression lasts, as written
	Elapsed string // gates that recorded the check since the authorization
	Auth    string
	Short   string // the heading cut to 92 characters, its marker kept
	Key     string // the whole heading without its marker and trailing blanks
	At      string // the authorization time; of a timed decision, the time it proceeds at
}

// SuppressWaiverRow is one entry that may stand behind a waived failure: every OVERRIDDEN entry, with no
// catalog, check or lifetime, and every SUPPRESSED entry that is in force.
type SuppressWaiverRow struct {
	Status, Catalog, Check, Expires, Auth string
	Key                                   string // the whole heading without its marker and trailing blanks
	At                                    string // the authorization time, as in SuppressInForceRow; "" of an OVERRIDDEN entry
}

const (
	suppressStatus     = "SUPPRESSED"
	suppressOverridden = "OVERRIDDEN"
	suppressResolved   = "RESOLVED"
	suppressFail       = "FAIL"
	suppressWaived     = "FAIL_WAIVED"
	suppressPass       = "PASS"
	suppressCore       = "core" // the catalog an entry or a metrics row with no catalog means

	suppressShortLen = 92
	suppressMinGates = 1
	suppressMaxGates = 3

	// suppressClockTolerance is how far ahead of the clock a hand-typed authorization time may run.
	suppressClockTolerance = 7200 * time.Second
	suppressStamp          = "2006-01-02T15:04:05"
)

const suppressBlanks = " \t\n\v\f\r"

// suppressRow is one entry as this rule reads it. Auth is the authorization time, "" when there is none.
type suppressRow struct {
	Header, Short, Key string
	Status             string
	Check, Catalog     string
	Expires            string
	Auth, AuthLine     string
	Named              []string
	Line               int
	Archived, Inline   bool
	Malformed          []string // an inline entry only
	timed              string   // the decision whose time stands in for Auth, until it is resolved
}

// suppressCut is the first 92 characters of a text; a byte that is not UTF-8 counts as one.
func suppressCut(s string) string {
	n := 0
	for i := range s {
		if n == suppressShortLen {
			return s[:i]
		}
		n++
	}
	return s
}

func suppressCatalog(c string) string {
	if c == "" {
		return suppressCore
	}
	return c
}

// suppressTable is every entry of one file: the headed ones in file order, then the inline ones.
func suppressTable(d record.SuppressEntryDoc, archived bool) []suppressRow {
	var out []suppressRow
	for _, e := range d.Group(record.SuppressGroupField) {
		r := suppressRow{
			Header: e.Header, Short: suppressCut(e.Header), Key: e.Key, Status: e.Status,
			Check: e.Suppresses, Catalog: e.SuppressCatalog, Expires: e.Expires,
			Auth: e.AuthTime, AuthLine: e.AuthLine, Named: e.Named, Line: e.Line, Archived: archived,
		}
		if e.AuthLineNo == 0 && e.TimedID != "" {
			// A timed decision stands in for an absent quote; its time is the one its own entry proceeds at.
			r.timed, r.Auth, r.AuthLine = e.TimedID, "", "Timed decision: "+e.TimedID
		}
		out = append(out, r)
	}
	for _, e := range d.Group(record.SuppressGroupInline) {
		out = append(out, suppressRow{
			Header: e.Header, Short: suppressCut(e.Header), Status: e.Status, Named: e.Named, Line: e.Line,
			Archived: archived, Inline: true, Malformed: e.Malformed,
		})
	}
	return out
}

// suppressResolveTimed gives each row waiting on a timed decision its time, from the first document that dates
// it. A decision no document dates leaves the row with no authorization time.
func suppressResolveTimed(rows []suppressRow, docs ...record.SuppressEntryDoc) {
	for i := range rows {
		if rows[i].timed == "" {
			continue
		}
		for _, d := range docs {
			if at, ok := d.TimedAt(rows[i].timed); ok {
				rows[i].Auth, rows[i].timed = at, ""
				break
			}
		}
	}
}

func suppressUndated(rows []suppressRow) bool {
	for _, r := range rows {
		if r.timed != "" {
			return true
		}
	}
	return false
}

// suppressRead says whether a key is one this rule reads from a metrics row.
// The sprint and the story decide only on a row that names a story: storied says so.
func suppressRead(key string, storied bool) bool {
	switch key {
	case "ts", "catalog", "check", "verdict", "waiver_id", "evidence", "suppressed_by":
		return true
	case "sprint", "story":
		return storied
	}
	return false
}

// suppressFold is a key as the JSON decoder matches it to a field: without case, the long s and the Kelvin sign
// among the letters.
func suppressFold(key string) string {
	b := []byte(strings.NewReplacer("\u017f", "s", "\u212a", "k").Replace(key))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// suppressKeyDoubt is why the keys of one row, a line that is one JSON object, can be read two ways; "" when
// they cannot. No key of the line holds an escape; each key this rule reads stands in the row itself, once,
// spelled plainly; no other key of the row is written twice.
func suppressKeyDoubt(line string) string {
	var row record.GatelogMetric
	storied := json.Unmarshal([]byte(line), &row) == nil && row.Story != ""
	seen := map[string]bool{}
	depth := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case '"':
			from := i
			for i++; line[i] != '"'; i++ {
				if line[i] == '\\' {
					i++
				}
			}
			raw := line[from : i+1]
			if !strings.HasPrefix(strings.TrimLeft(line[i+1:], suppressBlanks), ":") {
				continue // a value
			}
			if strings.Contains(raw, `\`) {
				return "the key " + raw + " holds an escape"
			}
			key := raw[1 : len(raw)-1]
			read := suppressRead(suppressFold(key), storied)
			switch {
			case read && raw != `"`+suppressFold(key)+`"`:
				return "the key " + raw + " is another spelling of " + suppressFold(key)
			case read && depth != 1:
				return "the key " + raw + " stands inside another value"
			case depth == 1 && seen[key]:
				return "the key " + raw + " is written twice"
			case depth == 1:
				seen[key] = true
			}
		}
	}
	return ""
}

// suppressMetricsDoubt is why the gate metrics, every line of which is a metrics row, cannot be told apart; ""
// when they can.
func suppressMetricsDoubt(text string, rows []record.GatelogMetric) string {
	for i, line := range strings.Split(text, "\n") {
		if !utf8.ValidString(line) {
			return "line " + strconv.Itoa(i+1) + " is not valid UTF-8"
		}
		if why := suppressKeyDoubt(line); why != "" {
			return "line " + strconv.Itoa(i+1) + ": " + why
		}
	}
	for _, m := range rows {
		if strings.ContainsFunc(m.TS, func(r rune) bool { return r < ' ' || r == utf8.RuneError }) {
			return "a row of check " + strconv.Quote(m.Check) + " gives the time " + strconv.Quote(m.TS) + ", which has no one place among the gate times"
		}
		if strings.ContainsRune(m.Catalog+m.Check+m.Story, utf8.RuneError) {
			return "the row of check " + strconv.Quote(m.Check) + " in catalog " + strconv.Quote(m.Catalog) + " names something that is no text"
		}
	}
	return ""
}

// suppressGate is one row of the gate metrics.
type suppressGate struct {
	Catalog, Check, At, Verdict string
	Waiver                      string // without trailing spaces
	Gate                        string // the type of the gate that wrote it
	Covers                      []record.GatelogCover
	Sprint                      int
	Story                       string // the story a gate 3 judged, "" on any other row
	Adopted                     bool   // a plain FAIL whose whole evidence is the adjudicator's verdict file
}

// suppressTimeline is the gate metrics. Found is false when no metrics file is there: a lifetime cannot then
// be counted.
type suppressTimeline struct {
	Path  string
	Found bool
	Rows  []suppressGate
	Gates int // distinct gate times
}

func suppressTimelineOf(path string, rows []record.GatelogMetric) suppressTimeline {
	t := suppressTimeline{Path: path, Found: true}
	times := map[string]bool{}
	for _, m := range rows {
		g := suppressGate{Catalog: suppressCatalog(m.Catalog), Check: m.Check, At: m.TS, Gate: m.Gate, Verdict: m.Verdict, Covers: m.SuppressedBy,
			Sprint: m.Sprint, Story: m.Story}
		if m.WaiverID != nil {
			g.Waiver = strings.TrimRight(*m.WaiverID, " ")
		}
		var evidence string
		if json.Unmarshal(m.Evidence, &evidence) == nil {
			g.Adopted = m.Verdict == suppressFail && evidence == "verdict.json"
		}
		if m.TS != "" {
			times[m.TS] = true
		}
		t.Rows = append(t.Rows, g)
	}
	t.Gates = len(times)
	return t
}

// since counts the distinct gates after a time that recorded the check, whatever the verdict. A check no gate
// has ever recorded is charged every gate, so that its suppression still ends.
func (t suppressTimeline) since(at, catalog, check string) int {
	all, own, recorded := map[string]bool{}, map[string]bool{}, false
	for _, g := range t.Rows {
		if g.At > at {
			all[g.At] = true
		}
		if g.Check != check || g.Catalog != suppressCatalog(catalog) {
			continue
		}
		recorded = true
		if g.At > at {
			own[g.At] = true
		}
	}
	if recorded {
		return len(own)
	}
	return len(all)
}

// suppressCase is everything one judgement reads.
type suppressCase struct {
	Table    []suppressRow   // the escalation file's entries, then the archive's
	Catalog  map[string]bool // the check ids of the enforcement map
	Timeline suppressTimeline
	Limit    string   // the clock and its tolerance: a later authorization is in the future
	Repaired []string // the core checks whose expired suppression is set aside
	Own      suppressOwn
}

// targetDoubt is why the target of a suppression cannot be held to the gate rows: its catalog, or the check of
// the map it names, holds a backslash. "" when every target can.
func (c suppressCase) targetDoubt() string {
	for _, r := range c.Table {
		if r.Status != suppressStatus {
			continue
		}
		if strings.Contains(r.Catalog, `\`) || c.Catalog[r.Check] && strings.Contains(r.Check, `\`) {
			return "the entry " + strconv.Quote(r.Short) + " suppresses check " + strconv.Quote(r.Check) + " in catalog " + strconv.Quote(r.Catalog) + ": a target holds no backslash"
		}
	}
	return ""
}

// wideHead is the line of the escalation file's first OVERRIDDEN or SUPPRESSED entry whose heading ends in a wide
// blank, 0 for none.
func (c suppressCase) wideHead() int {
	for _, r := range c.Table {
		if !r.Archived && !r.Inline && (r.Status == suppressOverridden || r.Status == suppressStatus) && suppressWideEnd(r.Key) {
			return r.Line
		}
	}
	return 0
}

func suppressLimit(now time.Time) string {
	return now.UTC().Add(suppressClockTolerance).Format(suppressStamp)
}

// suppressWindow is a lifetime written in the permitted range, 1 to 3 gates.
func suppressWindow(expires string) (int, bool) {
	s := strings.TrimLeft(expires, "0")
	if len(s) != 1 {
		return 0, false
	}
	n := int(s[0]) - '0'
	return n, n >= suppressMinGates && n <= suppressMaxGates
}

// inForce says whether a suppression with these fields holds now, and how many gates have been counted
// against it. An authorization later than the clock is not in force.
func (c suppressCase) inForce(r suppressRow) (elapsed int, ok bool) {
	n, ok := suppressWindow(r.Expires)
	if !ok || r.Auth == "" || r.Auth > c.Limit {
		return 0, false
	}
	elapsed = c.Timeline.since(r.Auth, r.Catalog, r.Check)
	return elapsed, elapsed <= n
}

// listed is the escalation file's own entries that may be leaned on: every OVERRIDDEN entry, and every
// SUPPRESSED one in force. With no metrics file no suppression is listed: a lifetime that cannot be counted is
// no licence.
func (c suppressCase) listed() (rows []suppressRow, elapsed []int) {
	for _, r := range c.Table {
		if r.Archived || r.Inline {
			continue
		}
		n := 0
		switch r.Status {
		case suppressOverridden:
		case suppressStatus:
			if !c.Timeline.Found || r.Check == "" || !c.Catalog[r.Check] {
				continue
			}
			var ok bool
			if n, ok = c.inForce(r); !ok {
				continue
			}
		default:
			continue
		}
		rows, elapsed = append(rows, r), append(elapsed, n)
	}
	return rows, elapsed
}

// suppressWideEnd says whether a text ends in a wide blank: U+1680, U+2000 to U+200A, U+2028, U+2029, U+202F,
// U+205F or U+3000. Such a text names no entry, and the two lists refuse an OVERRIDDEN or
// SUPPRESSED entry with such a heading.
func suppressWideEnd(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	switch r {
	case 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// suppressJoinable says whether a waiver id can name a heading: text with no control character and nothing
// that could not be decoded, not ending in a wide blank.
func suppressJoinable(id string) bool {
	for _, r := range id {
		if r < ' ' || r == utf8.RuneError {
			return false
		}
	}
	return id != "" && !suppressWideEnd(id)
}
