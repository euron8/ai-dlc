package round

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
)

const (
	joinWlTestFloor = "The floor is a hardcoded literal of one hundred raw units."
	joinWlTestDefer = "Section C states the rebind is deferred to sprint ten for review."
)

func joinWlTestLorem(tag string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%s line %d of the section, carrying enough prose to weigh something real.\n", tag, i+1)
	}
	return b.String()
}

// joinWlTestDoc is a document of four sections; the second and third arguments are what stands in section A in
// place of the floor sentence, and all of section C.
func joinWlTestDoc(floor, c string) string {
	return "## A\n\n" + joinWlTestLorem("a", 4) + floor + "\n" + joinWlTestLorem("a2", 5) +
		"\n## B\n\n" + joinWlTestLorem("b", 10) + "\n## C\n\n" + c +
		"\n## D\n\n" + joinWlTestLorem("d", 4) + joinWlTestFloor + "\n" + joinWlTestLorem("d2", 5)
}

var (
	joinWlTestOldC = joinWlTestLorem("c", 4) + joinWlTestDefer + "\n" + joinWlTestLorem("c2", 5)
	joinWlTestNewC = joinWlTestLorem("cc", 4) + "Section C now ships the rebind this sprint.\n" + joinWlTestLorem("cc2", 5)
	joinWlTestOld  = joinWlTestDoc(joinWlTestFloor, joinWlTestOldC)
	joinWlTestNew  = joinWlTestDoc("The floor is an operator setting read from config.\nIt is compared in USD.", joinWlTestNewC)
)

const joinWlTestOther = "Sibling copy: " + joinWlTestFloor + "\nAlso: " + joinWlTestDefer +
	"\nSee `d.md:18` for B.\nSee d.md:19 bare.\nSee `d.md:3` for the opening lines.\n"

func joinWlTestFile(name, old, now string, parts ...joinWlPart) joinWlFile {
	return joinWlFile{joinWlText{name, joinWlLines([]byte(now))}, joinWlLines([]byte(old)), parts}
}

// Must-not 43: a section edited, another rewritten whole, the replaced sentences standing in two files, cites
// below and above the added line, and the record's entries on the range they cite.
func TestJoinWlDecideDocument(t *testing.T) {
	res := joinWlDecide(joinWlRound{
		Files: []joinWlFile{
			joinWlTestFile("d.md", joinWlTestOld, joinWlTestNew, joinWlPart{1, 13, "r/sections/1.md"}, joinWlPart{14, 26, "r/sections/2.md"},
				joinWlPart{27, 39, "r/sections/3.md"}, joinWlPart{40, 51, "r/sections/4.md"}),
			joinWlTestFile("other.md", joinWlTestOther, joinWlTestOther),
		},
		Citations: joinWlCitations("rec.md", []byte("<!-- shard: 1.md -->\n### F-1 — MAJOR\n- edit: r/sections/1.md:7-8\n### F-9 — MINOR\n- edit: r/sections/1.md:1-2\n")),
	})
	want := []string{
		"REPLACED d.md:7-7 -> 7-8  entries: 1.md#F-1 — MAJOR",
		"  text: " + joinWlTestFloor,
		"    HIT d.md:47",
		"    HIT other.md:1",
		"REPLACED d.md:29-38 -> 30-39",
		"  text: " + joinWlTestDefer,
		"    HIT other.md:2",
		"MOVED-CITE other.md:3  d.md:18 -> 19",
		"MOVED-CITE other.md:4  d.md:19 -> 20",
		"SUMMARY files 2 replaced 2 hits 3 moved-cites 2 unassessable 0",
	}
	if !slices.Equal(res.Lines, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(res.Lines, "\n"), strings.Join(want, "\n"))
	}
	if r := res.Replaced[0]; !reflect.DeepEqual(r, JoinWorklistReplaced{"d.md", 7, 7, 7, 8, []JoinWorklistEntry{{"1.md", "F-1 — MAJOR"}},
		[]JoinWorklistText{{joinWlTestFloor, []JoinWorklistHit{{"d.md", 47}, {"other.md", 1}}}}}) {
		t.Errorf("%+v", r)
	}
	if m := res.Moved[0]; m != (JoinWorklistMoved{File: "other.md", Line: 3, Text: "See `d.md:18` for B.", Path: "d.md", Target: "d.md", OldLine: 18, NewLine: 19}) {
		t.Errorf("%+v", m)
	}
}

// Must-not 43: a cite whose line moved, is gone or never was is listed for each number; one that holds is not.
func TestJoinWlDecideCites(t *testing.T) {
	const gone = "this line is taken out by the repair"
	old := "one\n" + gone + "\nthree\nfour\n"
	cites := strings.Join([]string{"x notes/a.md:1", "`notes/a.md:2`", "./a.md:3-4", "b/a.md:3", "a.md:1,3,9", "a.md:0", "da.md:3", "a.mdx:3", "../notes/a.md:4"}, "\n")
	res := joinWlDecide(joinWlRound{
		Files:        []joinWlFile{joinWlTestFile("notes/a.md", old, "one\nthree\nfour\n"), joinWlTestFile("notes/xa.md", "k\none\n", "one\n")},
		Others:       []joinWlText{{"c.md", joinWlLines([]byte(cites))}},
		Unassessable: []JoinWorklistUnassessable{{"c.md", "why"}},
	})
	want := []string{
		"REPLACED notes/a.md:2-2 -> 2-2", "  text: " + gone,
		"MOVED-CITE c.md:2  notes/a.md:2 -> gone",
		"MOVED-CITE c.md:3  a.md:3 -> 2", "MOVED-CITE c.md:3  a.md:4 -> 3",
		"MOVED-CITE c.md:5  a.md:3 -> 2", "MOVED-CITE c.md:5  a.md:9 -> gone",
		"MOVED-CITE c.md:6  a.md:0 -> gone",
		"MOVED-CITE c.md:9  ./notes/a.md:4 -> 3",
		"UNASSESSABLE c.md: why",
		"SUMMARY files 2 replaced 1 hits 0 moved-cites 7 unassessable 1",
	}
	if !slices.Equal(res.Lines, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(res.Lines, "\n"), strings.Join(want, "\n"))
	}
	if !res.Moved[0].Gone || res.Moved[0].NewLine != 0 || res.Moved[1].Gone {
		t.Errorf("%+v", res.Moved[:2])
	}
}

func TestJoinCites(t *testing.T) {
	for _, c := range []struct {
		text string
		want []JoinCite
	}{
		{"`notes/a.md:12` and a.json:3-9, b.toml:4,5-6.", []JoinCite{{"notes/a.md", 12, nil}, {"a.json", 3, []int{9}}, {"b.toml", 4, []int{5, 6}}}},
		{"/r/a.py:007", []JoinCite{{"r/a.py", 7, nil}}},
		{"é/a.md:3", []JoinCite{{"a.md", 3, nil}}},
		{"a.md:\u0663\u0661", []JoinCite{{"a.md", 31, nil}}},
		{"a.md:99999999999999999999999", []JoinCite{{"a.md", joinWlMaxLine, nil}}},
		{"a.md: 3, a.MD:3, a.go:3, a.md:x, .md", nil},
	} {
		if got := JoinCites(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %+v", c.text, got)
		}
	}
	for _, r := range unicode.Nd.R16 {
		if r.Stride != 1 || (r.Hi-r.Lo)%10 != 9 {
			t.Errorf("%x-%x is not whole tens", r.Lo, r.Hi)
		}
	}
	for _, r := range unicode.Nd.R32 {
		if r.Stride != 1 || (r.Hi-r.Lo)%10 != 9 {
			t.Errorf("%x-%x is not whole tens", r.Lo, r.Hi)
		}
	}
}

func TestJoinWlLines(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"", nil}, {"\n", []string{""}}, {"a", []string{"a"}}, {"a\n\nb\n", []string{"a", "", "b"}},
		{"a\r\nb\rc\n\rd", []string{"a", "b", "c", "", "d"}},
		{"a\vb\fc\x1cd\x1de\x1ef", []string{"a", "b", "c", "d", "e", "f"}},
		{"a\u0085b\u2028c\u2029d", []string{"a", "b", "c", "d"}},
		{"a\x1fb\u00a0c\u2027d\xc2", []string{"a\x1fb\u00a0c\u2027d\xc2"}},
	} {
		if got := joinWlLines([]byte(c.text)); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}

func TestJoinWlFragments(t *testing.T) {
	a, b := strings.Repeat("a", 30), strings.Repeat("b", 30)
	e := strings.Repeat("é", 30)
	for _, c := range []struct {
		name, old, now string
		want           []string
	}{
		{"thirty", a, "", []string{a}},
		{"one short of thirty", a[1:], "", nil},
		{"characters, not bytes", e[2:], "", nil},
		{"thirty of two bytes", e, "", []string{e}},
		{"a broken byte is one character", a[1:] + "\xff", "", []string{a[1:] + "\xff"}},
		{"marks at the ends are not counted", "  - **" + a[1:] + "** |", "", nil},
		{"marks at the ends go", "> - `" + a + "`", "", []string{a}},
		{"a sentence ends", a + ". " + b + "?\u00a0" + a + "x", "", []string{a + ".", b + "?", a + "x"}},
		{"no space after the mark", a + "." + b, "", []string{a + "." + b}},
		{"a space with no mark", a + "  " + b, "", []string{a + "  " + b}},
		{"an em dash", a + " — " + b, "", []string{a, b}},
		{"an em dash between wide spaces", a + "\u3000\x1f—\u2003" + b, "", []string{a, b}},
		{"an em dash with one space", a + " —" + b, "", []string{a + " —" + b}},
		{"an en dash", a + " – " + b, "", []string{a + " – " + b}},
		{"a mark before the em dash", a + "; — " + b, "", []string{a + ";", "— " + b}},
		{"a table row", "|" + a + "|" + b + "|", "", []string{a, b}},
		{"still in the new text", a + "| " + b, "x " + a + " y", []string{b}},
		{"each once", a + "|" + a, "", []string{a}},
	} {
		if got := joinWlFragments([]string{c.old}, []string{c.now}); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	if !joinWlHolds("x\xa9y", "\xa9") || joinWlHolds("xéy", "\xa9") || joinWlHolds("xéy\xff", "\xa9y") {
		t.Error("a broken byte is found only where it stands alone")
	}
	if s := strings.Repeat("é", 160); joinWlShown(s) != s || joinWlShown(s+"é") != strings.Repeat("é", 157)+"..." {
		t.Error("a fragment is cut above 160 characters, to 157 and three dots")
	}
}

func TestJoinWlCitations(t *testing.T) {
	head := func(shard, h string) JoinWorklistEntry { return JoinWorklistEntry{shard, h} }
	got := joinWlCitations("rec.md", []byte(strings.Join([]string{
		"- edit: a.md:1", "### \u2003E-1\u00a0", "- edit: `a.md:2-3` and b/c.sql:4", " - edit: a.md:9", "- note: a.md:9",
		"<!-- shard: two.md -->", "- edit: a.md:5", "### E-2", "<!-- shard: no\u2003 -->", "<!-- shard:  -->", "- edit: a.md:6", "### ", "- edit: a.md:7",
	}, "\n")))
	want := []joinWlCitation{{head("rec.md", "E-1"), "a.md", 2, 3}, {head("rec.md", "E-1"), "b/c.sql", 4, 4},
		{head("two.md", "E-1"), "a.md", 5, 5}, {head("two.md", "E-2"), "a.md", 6, 6}}
	if !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}

// Must-not 43: an entry is named on a range it cites, by the section copy's lines or by the file's own.
func TestJoinWlEntries(t *testing.T) {
	// Section 2 opened at line 4 and opens at line 6 now; the range is old line 5, new lines 7-8.
	to := []int{0, 1, 2, 3, 6, 0, 9}
	op := joinWlOp{joinWlReplace, 4, 5, 6, 8}
	f := joinWlFile{joinWlText: joinWlText{Name: "notes/a.md"}, Parts: []joinWlPart{{1, 3, "r/sections/1.md"}, {4, 6, "r/sections/2.md"}}}
	for _, c := range []struct {
		path        string
		first, last int
		named       bool
	}{
		{"r/sections/2.md", 2, 2, true}, {"r/sections/2.md", 3, 3, true}, {"r/sections/2.md", 1, 1, false}, {"r/sections/2.md", 4, 9, false},
		{"r/sections/2.md", 1, 9, true}, {"/root/r/sections/2.md", 2, 2, true}, {"r/sections/1.md", 2, 2, false},
		{"notes/a.md", 7, 7, true}, {"notes/a.md", 8, 8, true}, {"notes/a.md", 5, 6, false}, {"notes/a.md", 9, 9, false},
		{"a.md", 7, 7, true}, {"notes/b.md", 7, 7, false},
	} {
		got := joinWlEntries(f, op, to, []joinWlCitation{{JoinWorklistEntry{"s", "h"}, c.path, c.first, c.last}, {JoinWorklistEntry{"s", "h"}, c.path, c.first, c.last}})
		if (len(got) == 1) != c.named || len(got) > 1 {
			t.Errorf("%s:%d-%d: %v", c.path, c.first, c.last, got)
		}
	}
	f.Parts = []joinWlPart{{1, 6, "-"}}
	if got := joinWlEntries(f, op, to, []joinWlCitation{{JoinWorklistEntry{"s", "z"}, "notes/a.md", 7, 7}, {JoinWorklistEntry{"s", "b"}, "notes/a.md", 7, 7}, {JoinWorklistEntry{"s", "x"}, "file-", 7, 7}}); len(got) != 2 || got[0].Heading != "b" {
		t.Errorf("%v", got)
	}
	if at := joinWlStart(to, 5); at != 8 {
		t.Errorf("a section whose first line is gone opens at %d", at)
	}
	if at := joinWlStart([]int{0, 0, 0}, 2); at != 2 {
		t.Errorf("a section with no line left opens at %d", at)
	}
}
