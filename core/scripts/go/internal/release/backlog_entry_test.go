package release

import (
	"strings"
	"testing"
)

const dash = "\u2014"

func stateOf(t *testing.T, doc, label string) backlogEntry {
	t.Helper()
	for _, e := range backlogParse([]byte(doc), "1.5.0").Entries {
		if e.Label == label {
			return e
		}
	}
	t.Fatalf("no entry %s in the parse", label)
	return backlogEntry{}
}

func TestBacklogParseStates(t *testing.T) {
	head := "## BL-1 " + dash + " a thing\n"
	cases := []struct {
		name, body string
		want       backlogState
	}{
		{"no close line", "text\nverify: manual\n", backlogOpen},
		{"partial line", "**PARTIAL (v1.4.0).** half\n", backlogPartial},
		{"close with a sha", "**LANDED (v1.4.0, verified abcdef1).** done\n", backlogClosed},
		{"close with a sha above the tree's version", "**LANDED (v9.0.0, verified abcdef1).** done\n", backlogClosed},
		{"close with no sha at the tree's version", "**LANDED (v1.5.0).** done\n", backlogClosed},
		{"close with no sha one field above", "**LANDED (v1.5.1).** done\n", backlogPending},
		{"close with no sha, a longer number above", "**LANDED (v1.10.0).** done\n", backlogPending},
		{"close with no sha, two fields, the second above", "**LANDED (v1.9).** done\n", backlogPending},
		{"close with no sha below", "**LANDED (v1.04.9).** done\n", backlogClosed},
		{"placeholder close", "**LANDED (v" + backlogPlaceholder + ").** done\n", backlogPending},
		{"br before the close", "<br>**LANDED (v1.0.0, verified abcdef1).**\n", backlogClosed},
		{"partial then close", "**PARTIAL (v1.0.0).**\n**LANDED (v1.2.0).**\n", backlogClosed},
		{"near miss: close words mid-line", "it reads **LANDED (v1.0.0).** here\n", backlogOpen},
		{"near miss: a letter where the version starts", "**LANDED (vX.Y.Z).**\n", backlogOpen},
		{"near miss: lower-case word", "**landed (v1.0.0).**\n", backlogOpen},
		{"near miss: a no-break space before the paren", "**LANDED\u00a0(v1.0.0).**\n", backlogOpen},
		{"near miss: an indented close line", " **LANDED (v1.0.0).**\n", backlogOpen},
		{"a close line inside a fence", "```\n**LANDED (v1.0.0).**\n```\n", backlogOpen},
		{"a partial line inside a fence", "~~~\n**PARTIAL (v1.0.0).**\n~~~\n", backlogOpen},
		{"near miss: a fullwidth digit version", "**LANDED (v\uff11.0.0).**\n", backlogOpen},
	}
	for _, c := range cases {
		if got := stateOf(t, head+c.body, "BL-1").State; got != c.want {
			t.Errorf("%s: state %d, want %d", c.name, got, c.want)
		}
	}
}

func TestBacklogParseEntryEnds(t *testing.T) {
	doc := strings.Join([]string{
		"# Backlog",                       // 0
		"preamble",                        // 1
		"## BL-1 " + dash + " first",      // 2
		"- **not a label** a body bullet", // 3
		"- **BL-9 is done** prose",        // 4
		"### a deeper heading",            // 5
		"verify: manual",                  // 6
		"- **BL-2** " + dash + " second",  // 7
		"body",                            // 8
		"## A section",                    // 9
		"section prose",                   // 10
		"**BL-3**",                        // 11
		"tail",                            // 12
	}, "\n") + "\n"
	d := backlogParse([]byte(doc), "1.0.0")
	want := []struct {
		label      string
		start, end int
	}{{"BL-1", 2, 7}, {"BL-2", 7, 9}, {"BL-3", 11, 13}}
	if len(d.Entries) != len(want) {
		t.Fatalf("entries: %d, want %d: %+v", len(d.Entries), len(want), d.Entries)
	}
	for i, w := range want {
		e := d.Entries[i]
		if e.Label != w.label || e.Start != w.start || e.End != w.end {
			t.Errorf("entry %d: %s %d-%d, want %s %d-%d", i, e.Label, e.Start, e.End, w.label, w.start, w.end)
		}
	}
	if !d.Entries[0].HasReceipt || d.Entries[0].Receipt != "manual" {
		t.Errorf("BL-1 keeps the receipt below its unlabelled bullets and deeper heading: %+v", d.Entries[0])
	}
}

func TestBacklogParseHeadingWithUnreadableID(t *testing.T) {
	// A heading whose id is written in a way the label rule does not read ends the entry above it and
	// stays out of it, so it can never leave with that entry.
	for _, h := range []string{"## `BL-7` " + dash + " x", "## **BL-7** x", "## BL\u2011" + "7 x"} {
		doc := "## BL-1 " + dash + " a\n**LANDED (v1.0.0).**\n" + h + "\nbody\n"
		d := backlogParse([]byte(doc), "1.0.0")
		if len(d.Entries) != 1 || d.Entries[0].End != 2 {
			t.Errorf("%q: the entry above must end at the heading: %+v", h, d.Entries)
		}
	}
}

func TestBacklogParseReceiptAndFlags(t *testing.T) {
	head := "## BL-1 " + dash + " a\n"
	e := stateOf(t, head+"  verify: sh true\nverify: manual\n", "BL-1")
	if !e.HasReceipt || e.Receipt != "sh true" || e.ReceiptShadowed {
		t.Errorf("first verify line wins, indent allowed: %+v", e)
	}
	e = stateOf(t, head+"```\nverify: sh false\n```\nverify: manual\n", "BL-1")
	if !e.ReceiptShadowed {
		t.Errorf("a fenced verify line before the receipt must shadow it: %+v", e)
	}
	e = stateOf(t, head+"verify: manual\n```\nverify: sh false\n```\n", "BL-1")
	if e.ReceiptShadowed || e.Receipt != "manual" {
		t.Errorf("a fenced verify line after the receipt changes nothing: %+v", e)
	}
	e = stateOf(t, head+"Verify: manual\n\u00a0verify: manual\n", "BL-1")
	if e.HasReceipt {
		t.Errorf("near misses (capital, no-break space indent) are no receipt: %+v", e)
	}
	e = stateOf(t, head+"**DEFECT (efficiency).** x\nOutcome measured: y\n", "BL-1")
	if !e.Tagged || !e.Outcome {
		t.Errorf("tag and outcome: %+v", e)
	}
	e = stateOf(t, head+"```\n**DEFECT (efficiency).** x\nOutcome measured: y\n```\n", "BL-1")
	if !e.Tagged || e.Outcome {
		t.Errorf("a fenced tag counts and a fenced outcome line does not: %+v", e)
	}
	e = stateOf(t, head+"<br>**Outcome measured: y\n", "BL-1")
	if !e.Outcome {
		t.Errorf("br and bold before the outcome words: %+v", e)
	}
	e = stateOf(t, head+"the Outcome measured: y\noutcome measured: z\n", "BL-1")
	if e.Outcome {
		t.Errorf("near misses (mid-line, lower case) are no outcome line: %+v", e)
	}
}

func TestBacklogLandedForm(t *testing.T) {
	cases := []struct {
		line, sha, version string
		ok                 bool
	}{
		{"**LANDED (v1.2.3, verified abcdef1).** x", "abcdef1", "", true},
		{"<br>**LANDED (v1.2.3, verified 0123456789abcdef).**", "0123456789abcdef", "", true},
		{"**LANDED (v1.2.3).** x", "", "1.2.3", true},
		{"**LANDED (v1.2.3).**", "", "1.2.3", true},
		{"**LANDED (v1.2.3, verified abcdef).**", "", "", false},              // six hex digits
		{"**LANDED (v1.2.3, verified abcdef1", "", "", false},                 // nothing after the sha
		{"**LANDED (v1.2.3, verified ABCDEF1).**", "", "", false},             // capitals are not hex here
		{"**LANDED (v1.2.3, verified 2026-01-02).**", "", "", false},          // a date
		{"**LANDED (v1.2.3; batch 9).**", "", "", false},                      // words inside the parens
		{"**LANDED (v1.2.3) .**", "", "", false},                              // a space before the dot
		{"**LANDED (v1.2.3, see x, verified abcdef1).**", "", "", false},      // a second comma first
		{" **LANDED (v1.2.3).**", "", "", false},                              // indented
		{"**LANDED (v1.2.3,\tverified abcdef1).**", "", "", false},            // a tab for the space
		{"**LANDED (v1.2.3, verified abcdef1\u00e9).**", "abcdef1", "", true}, // any byte that is not hex ends it
		{"**LANDED (v" + backlogPlaceholder + ").**", "", "", false},          // the placeholder is no version
		{"**LANDED (v1.2.3, verified abcdef1).** later verified 1234567x", "abcdef1", "", true},
	}
	for _, c := range cases {
		sha, version, ok := BacklogLandedForm(c.line)
		if sha != c.sha || version != c.version || ok != c.ok {
			t.Errorf("%q: (%q, %q, %v), want (%q, %q, %v)", c.line, sha, version, ok, c.sha, c.version, c.ok)
		}
	}
}

func TestBacklogVersion(t *testing.T) {
	for _, c := range []struct {
		file, v string
		ok      bool
	}{
		{"1.2.3\n", "1.2.3", true},
		{" 1.2.3 \r\nsecond\n", "1.2.3", true},
		{"1.2.3", "1.2.3", true},
		{"", "", false},
		{"v1.2.3\n", "v1.2.3", false},
		{"1..2\n", "1..2", false},
		{"1.2.\n", "1.2.", false},
	} {
		v, ok := backlogVersionOf([]byte(c.file))
		if v != c.v || ok != c.ok {
			t.Errorf("%q: (%q, %v), want (%q, %v)", c.file, v, ok, c.v, c.ok)
		}
	}
	for _, c := range []struct {
		a, b  string
		above bool
	}{
		{"0.1000.0", "0.995.0", true},
		{"0.995.0", "0.1000.0", false},
		{"1.2.3", "1.2.3", false},
		{"1.2.3.1", "1.2.3", true},
		{"1.2", "1.2.0", false},
		{"1.02", "1.2", false},
		{"2", "1.99", true},
		{"1..5", "1.0.4", true},
		{"99999999999999999999999.0", "99999999999999999999998.0", true},
	} {
		if got := backlogVersionAbove(c.a, c.b); got != c.above {
			t.Errorf("%s above %s: %v, want %v", c.a, c.b, got, c.above)
		}
	}
}

func TestBacklogMarker(t *testing.T) {
	m := BacklogEmptyMarker
	if !strings.HasPrefix(m, "**EMPTY "+dash+" ") || !strings.HasSuffix(m, ".**") {
		t.Fatalf("marker text: %q", m)
	}
	cases := []struct {
		name, doc      string
		last, declared bool
	}{
		{"marker last", "# Backlog\n\n" + m + "\n", true, true},
		{"marker last, blank lines after", "# Backlog\n" + m + "\n\n \t\n", true, true},
		{"marker last, no final newline", "# Backlog\n" + m, true, true},
		{"marker not last", m + "\ntext\n", false, false},
		{"marker with a carriage return", "# Backlog\n" + m + "\r\n", false, false},
		{"marker with a trailing space", "# Backlog\n" + m + " \n", false, false},
		{"marker indented", "# Backlog\n " + m + "\n", false, false},
		{"marker last but an entry stays", "## BL-1 " + dash + " x\n" + m + "\n", true, false},
		{"marker last but an id is written in the preamble", "see BL-12\n" + m + "\n", true, false},
		{"marker last, an id with no digit", "see BL-x\n" + m + "\n", true, true},
		{"no marker, no entry", "# Backlog\n", false, false},
		{"empty document", "", false, false},
		{"marker last, bytes that are not text before it", "\xff\n" + m + "\n", true, false},
	}
	for _, c := range cases {
		if got := BacklogMarkerLast([]byte(c.doc)); got != c.last {
			t.Errorf("%s: marker last %v, want %v", c.name, got, c.last)
		}
		if got := BacklogDeclaredEmpty([]byte(c.doc)); got != c.declared {
			t.Errorf("%s: declared empty %v, want %v", c.name, got, c.declared)
		}
	}
}
