package hooks

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const (
	remedUnreadable = "(unreadable)"        // a record nobody can check: it counts as a failing check
	remedBadID      = "(malformed-id)"      // a check id no catalog can hold
	remedBadCatalog = "(malformed-catalog)" // a catalog no entry can name
)

// remedPlainNumberRE is a number whose text every reader gives alike.
var remedPlainNumberRE = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

// remedFails is what one record says is failing: the ids of its FAIL rows and of its FAIL_WAIVED rows, in
// order, a repeated id repeated.
type remedFails struct{ Plain, Waived []string }

func (f remedFails) none() bool { return len(f.Plain)+len(f.Waived) == 0 }

func (f remedFails) all() []string { return append(append([]string{}, f.Plain...), f.Waived...) }

// remedID is a check id as it is matched and shown. One that is empty, holds a blank or a control character, or is a
// number two readers write differently is remedBadID, which nothing covers: its failure stays.
func remedID(d json.RawMessage) string {
	s := remedText(d)
	if s == "" || remedHoldsBlank(s) || base.ShownName(s) != s {
		return remedBadID
	}
	if c := s[0]; len(d) > 0 && d[0] != '"' && (c == '-' || c >= '0' && c <= '9') && !remedPlainNumberRE.MatchString(s) {
		return remedBadID
	}
	return s
}

func remedHoldsBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] <= 0x20 {
			return true
		}
	}
	return false
}

// remedDocFails reads one JSON value of a verdict file. ok is false for a value that is not a verdict: neither an
// object nor null, or an object with a row that is neither. A list of rows may be written as an object, whose
// values are then the rows.
func remedDocFails(d json.RawMessage) (f remedFails, ok bool) {
	if remedNull(d) {
		return f, true
	}
	m, isObject := remedObject(d)
	if !isObject {
		return f, false
	}
	for _, r := range remedRows(m["verdicts"]) {
		if remedNull(r) {
			continue
		}
		row, isObject := remedObject(r)
		if !isObject {
			return remedFails{}, false
		}
		f.add(row)
	}
	return f, true
}

func (f *remedFails) add(row map[string]json.RawMessage) {
	if v := row["verdict"]; len(v) > 0 && v[0] == '"' {
		switch remedText(v) {
		case record.AdjudFail:
			f.Plain = append(f.Plain, remedID(row["check_id"]))
		case record.AdjudWaived:
			f.Waived = append(f.Waived, remedID(row["check_id"]))
		}
	}
}

func remedRows(d json.RawMessage) []json.RawMessage {
	var rows []json.RawMessage
	if len(d) > 0 && d[0] == '[' {
		json.Unmarshal(d, &rows)
		return rows
	}
	m, _ := remedObject(d)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		rows = append(rows, m[k])
	}
	return rows
}

// remedLiveRead is the newest record, read to learn whether the gate is failing.
type remedLiveRead struct {
	Fails   remedFails
	Catalog string
	Verdict record.AdjudVerdict // for the waiver decision; the zero value when the file is not one plain verdict
}

// remedLive reads the newest verdict file. What fails is what its first value that is a verdict says. ok is false
// for a file that does not read to its end as verdicts: whether the gate fails cannot be told from it.
func remedLive(data []byte) (l remedLiveRead, ok bool) {
	docs, whole, _ := remedStream(data)
	if !whole {
		return l, false
	}
	found := false
	for i, d := range docs {
		f, isVerdict := remedDocFails(d)
		if isVerdict && !found {
			l.Fails, found = f, true
		}
		if i == len(docs)-1 && !isVerdict {
			return remedLiveRead{}, false
		}
	}
	l.Catalog = remedBadCatalog
	if len(docs) == 1 {
		l.Catalog = remedCatalogOf(docs)
		if v, err := record.AdjudVerdictParse(docs[0]); err == nil {
			l.Verdict = v
		}
	}
	return l, true
}

// acquits says whether the record would, by itself or by its own waivers, clear the lead: it holds no plain
// failure. Such a record must be bound to a dispatch before it is taken at its word.
func (l remedLiveRead) acquits() bool { return len(l.Fails.Plain) == 0 }

// remedCatalogOf is the one catalog the values of a file name. Values that disagree, and a name that holds a
// blank or a control byte, give a catalog no entry can cover.
func remedCatalogOf(docs []json.RawMessage) string {
	catalog, set := "", false
	for _, d := range docs {
		m, _ := remedObject(d)
		c := ""
		if v := m["catalog"]; !remedNull(v) && string(v) != "false" {
			c = remedText(v)
		}
		if set && c != catalog || remedHoldsBlank(c) {
			return remedBadCatalog
		}
		catalog, set = c, true
	}
	return catalog
}

// remedVerdictSprint is the sprint a verdict file names in its gate series, read as a lenient reader takes it: a
// file one reader can read must not lose its sprint here, since a pass with no sprint is lifted by a record of any
// sprint. "" when the file is not one value, or names none. Of a series that is not text, the highest sprint any
// text in it names is taken: readers may meet those texts in another order, and the highest lets the fewest records
// lift.
func remedVerdictSprint(data []byte) string {
	docs, whole, _ := remedStream(data)
	if !whole || len(docs) != 1 {
		return ""
	}
	m, _ := remedObject(docs[0])
	highest := ""
	dec := json.NewDecoder(bytes.NewReader(m["gate_series_id"]))
	dec.UseNumber()
	for {
		t, err := dec.Token()
		if err != nil {
			return highest
		}
		text, _ := t.(string)
		if n, ok := checks.AdjudVerdictSprint(text); ok && (highest == "" || remedOlderSprint("s"+highest, n)) {
			highest = n
		}
	}
}

// remedPass is one pass of the convict set. Its ids are each there once.
type remedPass struct {
	Stem    string // as it is shown: a byte outside the safe class is "?"
	Stamp   string
	Catalog string
	Fails   remedFails
	Unread  bool
}

// remedConvict reads one pass's file for the convict set: every value in it counts. A file that not every reader
// can read, that holds no value, or that holds one that is not an object is a failing check of its own and is
// never dropped; so is one that could not be read (read is false) or whose name cannot be carried safely.
func remedConvict(stem string, data []byte, read bool) remedPass {
	p := remedPass{Stem: remedSafeStem(stem), Stamp: remedStamp(stem), Catalog: remedUnreadable, Unread: true,
		Fails: remedFails{Plain: []string{remedUnreadable}}}
	if !read || p.Stem != stem || strings.HasPrefix(stem, "-") {
		return p
	}
	docs, whole, odd := remedStream(data)
	if !whole || odd || len(docs) == 0 {
		return p
	}
	var f remedFails
	for _, d := range docs {
		m, isObject := remedObject(d)
		if !isObject {
			return p
		}
		for _, r := range remedRows(m["verdicts"]) {
			if row, isObject := remedObject(r); isObject {
				f.add(row)
			}
		}
	}
	p.Unread, p.Catalog = false, remedCatalogOf(docs)
	p.Fails = remedFails{Plain: remedOnce(f.Plain), Waived: remedOnce(f.Waived)}
	return p
}

// ids is every failing id of the pass, each once.
func (p remedPass) ids() []string { return remedOnce(p.Fails.all()) }

func remedOnce(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// remedStamp is the time a stem ends in: what follows its last dash.
func remedStamp(stem string) string { return stem[strings.LastIndexByte(stem, '-')+1:] }

// remedSafeStem is a stem with every byte outside letters, digits, dot, underscore and dash shown as "?".
func remedSafeStem(stem string) string {
	b := []byte(stem)
	for i, c := range b {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '.' || c == '_' || c == '-') {
			b[i] = '?'
		}
	}
	return string(b)
}

// remedNewest is the newest of the stems: the one with the greatest stamp, or each of those that share it.
func remedNewest(stems []string) []string {
	var live []string
	top := ""
	for _, s := range stems {
		t := remedStamp(s)
		if t > top {
			live, top = nil, t
		}
		if t != "" && t == top {
			live = append(live, s)
		}
	}
	return live
}

// remedSince is the stems whose stamp is not older than the bound pass's, newest first; with nothing bound,
// every stem. A pass with the bound one's own stamp is in.
func remedSince(stems []string, bound string) []string {
	from := ""
	if bound != "" {
		from = remedStamp(bound)
	}
	var out []string
	for _, s := range stems {
		if remedStamp(s) >= from {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int {
		if c := strings.Compare(remedStamp(b), remedStamp(a)); c != 0 {
			return c
		}
		return strings.Compare(b, a)
	})
	return out
}
