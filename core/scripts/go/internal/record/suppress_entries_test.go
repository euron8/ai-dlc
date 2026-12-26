package record

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const suppressBold = "**S" + "tatus:**"

func suppressDoc(lines ...string) SuppressEntryDoc {
	d, err := SuppressEntriesParse([]byte(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		panic(err)
	}
	return d
}

func suppressStatuses(d SuppressEntryDoc, g SuppressGrouping) []string {
	var out []string
	for _, e := range d.Group(g) {
		out = append(out, e.Header+"="+e.Status)
	}
	return out
}

// Must-not 62: one entry on which the groupings differ gives each its own answer, with the winning line.
func TestSuppressEntriesGroupingsDiffer(t *testing.T) {
	d := suppressDoc(
		"## 2026-01-02 S12 first",              // 1
		"prose says "+suppressBold+" EARLY",    // 2  mid-line, before any field
		suppressBold+" HARD_BLOCK",             // 3  the field
		"later prose "+suppressBold+" I think", // 4  mid-line, after the field
		"### sub record",                       // 5
		"body "+suppressBold+" MIDONLY",        // 6  the sub record's only status, mid-line
		"## undated section",                   // 7
		suppressBold+" RESOLVED",               // 8
		"## 2026-01-03 no status",              // 9
		"text",                                 // 10
	)
	for g, want := range map[SuppressGrouping][]string{
		SuppressGroupLineStart: {"## 2026-01-02 S12 first=HARD_BLOCK", "### sub record=", "## undated section=RESOLVED", "## 2026-01-03 no status="},
		SuppressGroupEvery:     {"## 2026-01-02 S12 first=HARD_BLOCK", "### sub record=MIDONLY", "## undated section=RESOLVED", "## 2026-01-03 no status="},
		SuppressGroupField:     {"## 2026-01-02 S12 first=HARD_BLOCK", "### sub record=MIDONLY", "## undated section=RESOLVED", "## 2026-01-03 no status="},
		SuppressGroupDated:     {"## 2026-01-02 S12 first=HARD_BLOCK", "## 2026-01-03 no status="},
	} {
		if got := suppressStatuses(d, g); !reflect.DeepEqual(got, want) {
			t.Errorf("grouping %d: %q, want %q", g, got, want)
		}
	}
	first := d.Group(SuppressGroupDated)[0]
	if first.Line != 1 || first.End != 6 || first.StatusAt != 3 || len(first.Body) != 5 {
		t.Errorf("dated entry: line %d end %d status at %d body %d", first.Line, first.End, first.StatusAt, len(first.Body))
	}
	if line, value, ok := d.Records[0].StatusLine(SuppressGroupEvery); line != 3 || value != "HARD_BLOCK" || !ok {
		t.Errorf("winning field: %d %q %v", line, value, ok)
	}
	if _, _, ok := d.Records[1].StatusLine(SuppressGroupLineStart); ok {
		t.Error("a mid-line status is read as a line-opening one")
	}
}

// A mid-line status counts only while the record has no line-opening one, in either direction; an appended
// field is the one that wins.
func TestSuppressEntriesStatusChoice(t *testing.T) {
	for _, c := range []struct {
		name      string
		body      []string
		every     string
		lineStart string
	}{
		{"appended field wins", []string{suppressBold + " HARD_BLOCK", suppressBold + " RESOLVED"}, "RESOLVED", "RESOLVED"},
		{"prose above the field", []string{"x " + suppressBold + " PROSE", suppressBold + " OPEN"}, "OPEN", "OPEN"},
		{"prose below the field", []string{suppressBold + " OPEN", "x " + suppressBold + " PROSE"}, "OPEN", "OPEN"},
		{"mid-line only, last wins", []string{"a " + suppressBold + " ONE", "b " + suppressBold + " TWO"}, "TWO", ""},
		{"a field with no token is no field", []string{suppressBold + " OPEN", suppressBold + " lower"}, "OPEN", "OPEN"},
		{"small s label", []string{"**s" + "tatus:** OPEN"}, "OPEN", "OPEN"},
		{"token after backticks", []string{suppressBold + " `OVERRIDDEN` by x"}, "OVERRIDDEN", "OVERRIDDEN"},
		{"indented label is mid-line", []string{" " + suppressBold + " OPEN"}, "OPEN", ""},
		{"plain word is no label", []string{"Status: OPEN"}, "", ""},
		{"the last label on a line gives the token", []string{suppressBold + " A_B then " + suppressBold + " C_D"}, "C_D", "C_D"},
	} {
		d := suppressDoc(append([]string{"## 2026-02-02 e"}, c.body...)...)
		if got := d.Group(SuppressGroupEvery)[0].Status; got != c.every {
			t.Errorf("%s: every %q, want %q", c.name, got, c.every)
		}
		if got := d.Group(SuppressGroupLineStart)[0].Status; got != c.lineStart {
			t.Errorf("%s: line-start %q, want %q", c.name, got, c.lineStart)
		}
	}
}

// Headings: only `## ` and `### ` at column 0 open a record; the key drops the marker and trailing blanks.
func TestSuppressEntriesHeadings(t *testing.T) {
	d := suppressDoc("# title", "#### deep", " ## indented", "##no blank", "## two \t ", "### three\r", "####", "text")
	var got []string
	for _, e := range d.Records {
		got = append(got, e.Key)
	}
	if want := []string{"two", "three"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keys %q, want %q", got, want)
	}
	if d.Records[0].Level != 2 || d.Records[1].Level != 3 || d.Records[1].End != 8 {
		t.Errorf("levels and end: %+v", d.Records)
	}
	if d, err := SuppressEntriesParse(nil); err != nil || len(d.Records) != 0 || len(d.Lines) != 0 {
		t.Errorf("empty text: %+v", d)
	}
	for line, dated := range map[string]bool{"## 2026-01-02 x": true, "## x 1999-12-31": true, "## 2026-1-02": false, "## 20260102": false} {
		if got := suppressDoc(line).Records[0].Dated; got != dated {
			t.Errorf("%q dated %v", line, got)
		}
	}
}

// The fields of a record.
func TestSuppressEntriesFields(t *testing.T) {
	d := suppressDoc(
		"## 2026-03-01 S7 suppress",
		"**Suppresses:** [ext] `Check 14` — the budget rule",
		"**Suppresses:** second is not read",
		"**Expires after:** 2 gates (max 3)",
		"**Timed decision:** DP-12-3 shown",
		"**Operator authorization:** \"yes do it\" no time here",
		"- **Operator authorization:** \"again\" 2026-03-01T10:11:12Z",
		"**Operator authorization:** \"third\" 2026-03-02T00:00:00Z",
		"this names Check 7 and check H2 and Check GM3, Check 7 again, Check 12ab",
		"**Veto window:** DP-12-3 until later",
		"**Proceeds at:** 2026-03-01 10:41 local",
		"## 2026-03-02 bare",
		"**Suppresses:** 9 - why",
		"**Suppresses:**",
	)
	e := d.Records[0]
	if e.Suppresses != "Check 14" || e.SuppressCatalog != "ext" || !e.HasSuppresses || e.Expires != "2" {
		t.Errorf("suppression fields: %q %q %v %q", e.Suppresses, e.SuppressCatalog, e.HasSuppresses, e.Expires)
	}
	if e.TimedID != "DP-12-3" || e.AuthLine != "\"yes do it\" no time here" || e.AuthLineNo != 6 || e.AuthTime != "2026-03-01T10:11:12" {
		t.Errorf("authorization: %q %q %d %q", e.TimedID, e.AuthLine, e.AuthLineNo, e.AuthTime)
	}
	if want := []string{"7", "H2", "GM3", "12a"}; !reflect.DeepEqual(e.Named, want) {
		t.Errorf("named %q, want %q", e.Named, want)
	}
	if at, ok := d.TimedAt("DP-12-3"); !ok || at != "2026-03-01T10:41:00" {
		t.Errorf("timed at %q %v", at, ok)
	}
	if _, ok := d.TimedAt("DP-12-4"); ok {
		t.Error("a decision no entry dates has a time")
	}
	if b := d.Records[1]; b.Suppresses != "9" || b.SuppressCatalog != "" {
		t.Errorf("bare id: %q %q", b.Suppresses, b.SuppressCatalog)
	}
	// Nearest misses: a label not bold, an indented timed-decision field, an entry with no field at all.
	n := suppressDoc("## 2026-03-03 none", "Suppresses: 4", " **Timed decision:** DP-1-1", "Operator authorization: \"x\"").Records[0]
	if n.Suppresses != "" || n.HasSuppresses || n.TimedID != "" || n.AuthLineNo != 0 {
		t.Errorf("unlabelled lines read as fields: %+v", n)
	}
}

// Inline entries: a line opening with the bracketed id and the status word is an entry of its own; the last
// line for an id wins; a field inside its span is not the enclosing record's.
func TestSuppressEntriesInline(t *testing.T) {
	word := "S" + "tatus:"
	d := suppressDoc(
		"## 2026-04-01 holder",                 // 1
		suppressBold+" OPEN",                   // 2
		"**[A1]** "+word+" HARD_BLOCK Check 5", // 3
		"span names Check 6",                   // 4
		suppressBold+" DEFERRED",               // 5  inside the span: stays the record's
		"",                                     // 6  closes the span
		"after names Check 8",                  // 7
		"**[B2]**  s"+"tatus: `RESOLVED`.",     // 8
		"**[A1]** "+word+" **RESOLVED** done",  // 9  A1 again: wins
		"**Suppresses:** 3",                    // 10 in A1's span: malformed there, not the record's value
		"### next",                             // 11
		"**[C3]** "+word,                       // 12 no token
		"**[D4]** "+word+" SUPPRESSED",         // 13
	)
	var got []string
	for _, e := range d.Group(SuppressGroupInline) {
		got = append(got, e.ID+"="+e.Status+"@"+strings.Join(e.Named, ",")+"!"+strings.Join(e.Malformed, ","))
	}
	want := []string{"A1=RESOLVED@!**Suppresses:**", "B2=RESOLVED@!", "C3=(none)@!", "D4=SUPPRESSED@!SUPPRESSED"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("inline entries %q, want %q", got, want)
	}
	if len(d.Inline) != 5 || d.Inline[0].End != 5 || d.Inline[0].Start != 3 || !reflect.DeepEqual(d.Inline[0].Named, []string{"5", "6"}) {
		t.Errorf("occurrences: %+v", d.Inline)
	}
	if d.Inline[1].End != 8 || d.Inline[2].End != 10 || d.Inline[4].End != 13 {
		t.Errorf("spans: %+v", d.Inline)
	}
	holder := d.Records[0]
	if holder.Suppresses != "" || !holder.HasSuppresses || !reflect.DeepEqual(holder.Named, []string{"8"}) {
		t.Errorf("the record took fields from an inline span: %q %v %q", holder.Suppresses, holder.HasSuppresses, holder.Named)
	}
	if _, v, _ := holder.StatusLine(SuppressGroupEvery); v != "DEFERRED" {
		t.Errorf("a status field inside an inline span left the record: %q", v)
	}
	if opener, inside := d.InInline(3); !opener || inside {
		t.Error("line 3 is not an opening line")
	}
	if opener, inside := d.InInline(4); opener || !inside {
		t.Error("line 4 is not inside a span")
	}
	if opener, inside := d.InInline(7); opener || inside {
		t.Error("line 7 is inside a span")
	}
	// Nearest misses: none of these opens an inline entry.
	for _, line := range []string{
		" **[A1]** " + word + " X", "**[A1]**" + word + " X", "**[A1] ** " + word + " X", "*[A1]* " + word + " X",
		"**[A1]** STATUS: X", "**[A1]** `" + word + "` X", "**A1** " + word + " X",
	} {
		if n := len(suppressDoc(line).Inline); n != 0 {
			t.Errorf("%q opens an inline entry", line)
		}
	}
}

// An ideographic space opens no inline entry; a blank authorization label leaves the text to the next one.
func TestSuppressEntriesWideBlankAndAuth(t *testing.T) {
	word := "S" + "tatus:"
	if n := len(suppressDoc("**[A]**\u3000" + word + " X").Inline); n != 0 {
		t.Error("an ideographic space opens an inline entry")
	}
	label := "**Operator authorization:**"
	e := suppressDoc("## 2026-07-01 e", label, label+" \"q\" no time", label+" third 2026-01-01T00:00:00Z").Records[0]
	if e.AuthLine != "\"q\" no time" || e.AuthLineNo != 2 || e.AuthTime != "2026-01-01T00:00:00" {
		t.Errorf("authorization: %q %d %q", e.AuthLine, e.AuthLineNo, e.AuthTime)
	}
	if e := suppressDoc("## 2026-07-01 e", label, label+"  ").Records[0]; e.AuthLine != "" || e.AuthLineNo != 2 {
		t.Errorf("two blank labels: %q %d", e.AuthLine, e.AuthLineNo)
	}
}

// A status field on an inline entry's own opening line: read under the every-record grouping, not under the
// field grouping.
func TestSuppressEntriesOpenerField(t *testing.T) {
	d := suppressDoc("## 2026-05-01 e", "**[Z9]** S"+"tatus: OPEN and "+suppressBold+" WAIVED")
	if got := d.Group(SuppressGroupEvery)[0].Status; got != "WAIVED" {
		t.Errorf("every: %q", got)
	}
	if got := d.Group(SuppressGroupField)[0].Status; got != "" {
		t.Errorf("field: %q", got)
	}
}

func TestSuppressEntriesRead(t *testing.T) {
	w, _ := basetest.World(t)
	path := w.Root + "/pending-test.md"
	if _, err := SuppressEntriesRead(w, path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a missing file: %v", err)
	}
	if err := w.FS.WriteFile(path, []byte("## 2026-06-01 x\n"+suppressBold+" OPEN\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := SuppressEntriesRead(w, path)
	if err != nil || d.Path != path || len(d.Records) != 1 || d.Group(SuppressGroupLineStart)[0].Status != "OPEN" {
		t.Fatalf("read: %+v %v", d, err)
	}
	if err := w.FS.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if d, err := SuppressEntriesRead(w, path); err != nil || len(d.Records) != 0 {
		t.Fatalf("an empty file: %+v %v", d, err)
	}
}
