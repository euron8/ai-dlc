package round

import (
	"strconv"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const joinGapTestDoc = "# Doc\n\n## A\nThe rule per D-5.\nedited here\n\n## B\nedited there\n```text\nD-7\n```\nnot D-50x\n\n### B.1\nD-9 is a child of B\n"

func TestJoinGapSection(t *testing.T) {
	for _, c := range []struct {
		label          string
		text           string
		line, lo, hi   int
		heading, token string
		ok             bool
	}{
		{"the section cites a decision", joinGapTestDoc, 5, 1, 999, "A", "D-5", true},
		{"the next section, cut before its child", joinGapTestDoc, 8, 1, 13, "B", "", true},
		{"the next section with its child", joinGapTestDoc, 8, 1, 999, "B", "D-9", true},
		{"a line above the range", joinGapTestDoc, 5, 6, 999, "", "", false},
		{"the next section's decision is not this one's", "## A\nx\n### A.1\ny\n## B\nper D-7\n", 2, 1, 999, "A", "", true},
		{"a line past the range", joinGapTestDoc, 14, 1, 13, "", "", false},
		{"a line past the file", joinGapTestDoc, 16, 1, 999, "", "", false},
		{"no heading above", "x per LRC-a-1.\n## A\n", 1, 1, 999, joinContractNoHeading, "LRC-a-1", true},
		{"a word that ends in a token", "## A\nXD-5 LR_1 and é LR-S3é\n", 2, 1, 999, "A", "LR-S3", true},
	} {
		h, tok, ok := joinGapSection([]byte(c.text), c.line, c.lo, c.hi)
		if h != c.heading || tok != c.token || ok != c.ok {
			t.Errorf("%s: %q %q %v", c.label, h, tok, ok)
		}
	}
}

func TestJoinGapWhere(t *testing.T) {
	w, _ := basetest.World(t)
	doc := w.Root + "/art/prd.md"
	joinRulingTestPut(t, doc, joinGapTestDoc)
	joinRulingTestPut(t, w.Root+"/up/only.md", joinGapTestDoc)
	manifest := record.PartSectionManifestEncode(record.PartSectionManifest{Document: doc, SHA256: "0", Tiles: []record.PartSectionTile{
		{PartSectionRow: record.PartSectionRow{Ordinal: "01", First: 1, Last: 6, Heading: "A"}},
		{PartSectionRow: record.PartSectionRow{Ordinal: "02", First: 7, Last: 15, Heading: "B"}},
	}})
	joinRulingTestPut(t, w.Root+"/r/sections/.manifest", string(manifest))
	joinRulingTestPut(t, w.Root+"/r/sections/01.md", "## Copy\nper LR-9\n")
	for _, c := range []struct{ label, cite, want string }{
		{"no cite", "", ""},
		{"no line", "art/prd.md", " -- location unresolved (art/prd.md, no line)"},
		{"under the root", "art/prd.md:5", " -- lands in art/prd.md:5 under 'A', which cites D-5"},
		{"absolute", doc + ":5", " -- lands in " + doc + ":5 under 'A', which cites D-5"},
		{"beside the state directory", "only.md:5", " -- lands in only.md:5 under 'A', which cites D-5"},
		{"a parent section holds its children", "art/prd.md:2", " -- lands in art/prd.md:2 under 'Doc', which cites D-5"},
		{"past the end", "art/prd.md:99", " -- location unresolved (art/prd.md:99, line 99 is outside the file)"},
		{"no such file", "art/none.md:5", " -- location unresolved (art/none.md:5)"},
		{"a copy still there, named by its number", "r/sections/1.md:2", " -- lands in r/sections/1.md:2 under 'Copy', which cites LR-9"},
		{"a copy that is gone", "r/sections/2.md:2", " -- lands in " + doc + ":8 (span of r/sections/2.md:2, lines may have moved) under 'B', which cites D-9"},
		{"past the part's span", "r/sections/2.md:12", " -- location unresolved (r/sections/2.md:12, line 18 is outside the file)"},
		{"no such part", "r/sections/3.md:2", " -- location unresolved (r/sections/3.md:2)"},
		{"no manifest", "q/sections/2.md:2", " -- location unresolved (q/sections/2.md:2)"},
	} {
		if got := joinGapWhere(w, w.Root+"/up", c.cite); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
	}
	joinRulingTestPut(t, doc, "## A\ntext\n")
	if got, want := joinGapWhere(w, "", "art/prd.md:2"), " -- lands in art/prd.md:2 under 'A', which cites no D-, LR- or LRC- decision"; got != want {
		t.Errorf("no decision in the section: %q", got)
	}
}

// A place that cannot be looked at is named in the line, and no other place is given for it.
func TestJoinGapWhereUnread(t *testing.T) {
	w, _ := basetest.World(t)
	doc := w.Root + "/art/prd.md"
	joinRulingTestPut(t, doc, joinGapTestDoc)
	joinRulingTestPut(t, w.Root+"/r/sections/.manifest", string(record.PartSectionManifestEncode(record.PartSectionManifest{Document: doc, SHA256: "0",
		Tiles: []record.PartSectionTile{{PartSectionRow: record.PartSectionRow{Ordinal: "02", First: 1, Last: 15, Heading: "A"}}}})))
	f := &joinUnlookedFS{FS: w.FS, spell: func(p string) string { return p }}
	w.FS = f
	const cite = "r/sections/02.md:5"
	if got := joinGapWhere(w, "", cite); got != " -- lands in "+doc+":5 (span of "+cite+", lines may have moved) under 'A', which cites D-5" {
		t.Errorf("found: %s", got)
	}
	asked := f.asked
	if len(asked) != 5 { // the copy, the manifest and the document, the last two read as well
		t.Fatalf("asked %q", asked)
	}
	for _, q := range asked {
		f.fail = q
		at := q[len("stat "):]
		if got, want := joinGapWhere(w, "", cite), " -- location unresolved ("+cite+", "+at+" cannot be read)"; got != want {
			t.Errorf("%s: %s", q, got)
		}
	}
}

// Each piece of the line that is a file's name, or is cut from one, is quoted when it would end the line.
func TestJoinGapWhereShown(t *testing.T) {
	w, _ := basetest.World(t)
	joinRulingTestPut(t, w.Root+"/art/o\u2028.md", joinGapTestDoc)
	joinRulingTestPut(t, w.Root+"/art/prd.md", joinGapTestDoc)
	doc := w.Root + "/art/p\u2028.md"
	joinRulingTestPut(t, doc, joinGapTestDoc)
	manifest := string(record.PartSectionManifestEncode(record.PartSectionManifest{Document: doc, SHA256: "0",
		Tiles: []record.PartSectionTile{{PartSectionRow: record.PartSectionRow{Ordinal: "02", First: 7, Last: 15, Heading: "B"}}}}))
	joinRulingTestPut(t, w.Root+"/r/sections/.manifest", manifest)
	joinRulingTestPut(t, w.Root+"/q\r/sections/.manifest", manifest)
	for _, c := range []struct{ label, cite, want string }{
		{"a cite with no line", "art/a\u2028b", ` -- location unresolved ("art/a\u2028b", no line)`},
		{"a cite that lands", "art/o\u2028.md:5", ` -- lands in "art/o\u2028.md:5" under 'A', which cites D-5`},
		{"a cite of no file", "art/n\u0085.md:5", ` -- location unresolved ("art/n\u0085.md:5")`},
		{"a line number with more after it", "art/prd.md:5\rx", ` -- location unresolved ("art/prd.md:5\rx", line "5\rx" is outside the file)`},
		{"the document of a span", "r/sections/2.md:2", " -- lands in " + strconv.Quote(doc) + ":8 (span of r/sections/2.md:2, lines may have moved) under 'B', which cites D-9"},
		{"the cite of a span", "q\r/sections/2.md:2", " -- lands in " + strconv.Quote(doc) + `:8 (span of "q\r/sections/2.md:2", lines may have moved) under 'B', which cites D-9`},
	} {
		if got := joinGapWhere(w, "", c.cite); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
	}
	f := &joinUnlookedFS{FS: w.FS, spell: func(p string) string { return p }}
	w.FS = f
	const cite = "r/sections/02.md:5"
	joinGapWhere(w, "", cite)
	asked := f.asked
	if len(asked) != 5 {
		t.Fatalf("asked %q", asked)
	}
	f.fail = asked[len(asked)-1] // the document
	if got, want := joinGapWhere(w, "", cite), " -- location unresolved ("+cite+", "+strconv.Quote(doc)+" cannot be read)"; got != want {
		t.Errorf("an unread document:\n got %q\nwant %q", got, want)
	}
	f.fail = "stat " + w.Root + "/q\r/sections/02.md"
	if got, want := joinGapWhere(w, "", "q\r/sections/02.md:5"), ` -- location unresolved ("q\r/sections/02.md:5", `+strconv.Quote(w.Root+"/q\r/sections/02.md")+" cannot be read)"; got != want {
		t.Errorf("an unread place:\n got %q\nwant %q", got, want)
	}
}
