package shard

import (
	"reflect"
	"strings"
	"testing"
)

// Must-not 15: the slice is one finding, whole, and only that one.
func TestCiteSlice(t *testing.T) {
	text := []string{
		"# Findings",
		"### F-10 ten",
		"ten `a/ten.py:1`",
		"### F-1 one",
		"one `a/one.py:1`",
		"#### a deeper heading stays inside",
		"still one",
		"## Next part",
		"### **F-2** bold",
		"two",
		"### F-3",
		"three",
		"# End",
		"###F-4 no blank after the marks",
	}
	for _, c := range []struct {
		id   string
		want []string
	}{
		{"F-1", text[3:7]},
		{"F-10", text[1:3]},
		{"F-2", text[8:10]},
		{"F-3", text[10:12]},
		{"F-4", nil},
		{"F-5", nil},
	} {
		if got := citeSlice(text, c.id); !reflect.DeepEqual(got, c.want) {
			t.Errorf("citeSlice(%s) = %q, want %q", c.id, got, c.want)
		}
	}
	// the three heading depths each end a finding
	for _, end := range []string{"# x", "## x", "### x", "#\tx"} {
		if got := citeSlice([]string{"### F-1", "body", end, "after"}, "F-1"); len(got) != 2 {
			t.Errorf("a finding followed by %q: %q", end, got)
		}
	}
	if got := citeSlice([]string{"### F-1", "#no blank, no heading", "#### deeper"}, "F-1"); len(got) != 3 {
		t.Errorf("lines that are no heading ended the finding: %q", got)
	}
}

func TestCiteShowCheck(t *testing.T) {
	for _, c := range []struct {
		in CiteShowInput
		ok bool
	}{
		{CiteShowInput{FindingsPath: "f.md"}, true},
		{CiteShowInput{Cites: []string{"a.py:1"}}, true},
		{CiteShowInput{FindingsPath: "f.md", Finding: "F-12"}, true},
		{CiteShowInput{}, false},
		{CiteShowInput{Cites: []string{"", ",", " \n "}}, false},
		{CiteShowInput{Cites: []string{"", " a.py:1 "}}, true},
		{CiteShowInput{FindingsPath: "f.md", Cites: []string{"a.py:1"}}, false},
		{CiteShowInput{FindingsPath: "f.md", Finding: "F-1x"}, false},
		{CiteShowInput{FindingsPath: "f.md", Finding: "F-"}, false},
		{CiteShowInput{FindingsPath: "f.md", Finding: "G-1"}, false},
		{CiteShowInput{Cites: []string{"a.py:1"}, Finding: "F-1"}, false},
		{CiteShowInput{FindingsPath: "f.md", Context: -1}, false},
		{CiteShowInput{FindingsPath: "f.md", Context: 0}, true},
	} {
		if err := citeShowCheck(c.in); (err == nil) != c.ok {
			t.Errorf("citeShowCheck(%+v) = %v, want ok %v", c.in, err, c.ok)
		}
	}
}

func TestCiteShowSplitAndCiteLines(t *testing.T) {
	lines := []string{
		"Evidence: a/b.py:3 and `c.md`",
		"quote: plan: the words",
		"  - quote: plan: more words with a/x.py:9 inside",
		"quote:no blank after the colon is prose, d/e.py:1",
		"a quote: f/g.py:2 in mid-line is prose",
	}
	spans, stems := citeShowSplit(lines)
	wantSpans := []CiteSpan{
		{Path: "c.md", Line: 1, Ticked: true},
		{Path: "a/b.py", Span: "3", Line: 1},
		{Path: "d/e.py", Span: "1", Line: 4},
		{Path: "f/g.py", Span: "2", Line: 5},
	}
	if !reflect.DeepEqual(spans, wantSpans) || !reflect.DeepEqual(stems, lines[1:3]) {
		t.Errorf("split:\n spans %+v\n stems %q", spans, stems)
	}
	got := citeShowEntries([]string{"a.py:1,b/c.py:2-3", "", "d.md:4,", "e.py:1, f.py:2\ng.py:3\r\n", "two words"})
	if want := []string{"a.py:1", "b/c.py:2-3", "d.md:4", "e.py:1", "f.py:2", "g.py:3", "two words"}; !reflect.DeepEqual(got, want) {
		t.Errorf("entries: %q", got)
	}
	for entry, n := range map[string]int{"a.py:1": 1, "src/x": 1, "`a.py:1`": 1, "two words": 0, "a.py:1 b.py:2": 0, "a.py:1; b.py:2": 0, "a.py:1`b.py:2": 0, "src/two words.py:1": 0, "src/tick`.py:1": 0, "Makefile:3": 0, "/etc/hosts:1": 0, "../x.py:1": 0} {
		if got := citeShowEntrySpans(entry); len(got) != n {
			t.Errorf("citeShowEntrySpans(%q) = %+v, want %d", entry, got, n)
		}
	}
	for in, want := range map[string]string{"a/b.py": "a/b.py", "a//b.py": "a/b.py", "a/./b.py": "a/b.py", "a/b/": "a/b"} {
		if got, dirOnly := citeClean(in); got != want || dirOnly != strings.HasSuffix(in, "/") {
			t.Errorf("citeClean(%q) = %q, %v", in, got, dirOnly)
		}
	}
}

func TestCiteStemParse(t *testing.T) {
	for _, c := range []struct {
		line, stem, span, body string
		ok                     bool
	}{
		{"quote: plan: the words", "plan", "the words", "plan: the words", true},
		{"   quote:\tplan: the words", "plan", "the words", "plan: the words", true},
		{"- quote: plan: a span: with a colon", "plan", "a span: with a colon", "plan: a span: with a colon", true},
		{"quote: just a span", "", "", "just a span", false},
		{"quote: plan:no-blank", "", "", "plan:no-blank", false},
		{"quote: : span with no stem", "", "", ": span with no stem", false},
		{"quote: plan: ", "", "", "plan: ", false},
	} {
		stem, span, body, ok := citeStemParse(c.line)
		if stem != c.stem || span != c.span || body != c.body || ok != c.ok {
			t.Errorf("citeStemParse(%q) = %q, %q, %q, %v", c.line, stem, span, body, ok)
		}
	}
}

// Must-not 11 and 13: the span decision at each edge.
func TestCiteSpanDecision(t *testing.T) {
	for _, c := range []struct {
		span string
		a, b int
		ok   bool
	}{
		{"12", 12, 12, true},
		{"3-9", 3, 9, true},
		{"0", 0, 0, true},
		{"99999999999999999999", 0, 0, false},
		{"1-99999999999999999999", 1, 0, false},
	} {
		a, b, ok := citeSpanBounds(c.span)
		if ok != c.ok || (ok && (a != c.a || b != c.b)) {
			t.Errorf("citeSpanBounds(%q) = %d, %d, %v", c.span, a, b, ok)
		}
	}
	for _, c := range []struct {
		a, b, total int
		in          bool
	}{
		{1, 1, 5, true},
		{1, 5, 5, true},
		{5, 5, 5, true},
		{1, 6, 5, false},
		{6, 6, 5, false},
		{0, 1, 5, false},
		{4, 3, 5, false},
		{1, 1, 0, false},
	} {
		if got := citeSpanIn(c.a, c.b, c.total); got != c.in {
			t.Errorf("citeSpanIn(%d, %d, %d) = %v", c.a, c.b, c.total, got)
		}
	}
	file := []string{"one", "two", "three", "four", "five"}
	for _, c := range []struct {
		a, b, ctx int
		want      []CiteLine
	}{
		{2, 3, 0, []CiteLine{{2, "two"}, {3, "three"}}},
		{2, 2, 1, []CiteLine{{1, "one"}, {2, "two"}, {3, "three"}}},
		{1, 1, 3, []CiteLine{{1, "one"}, {2, "two"}, {3, "three"}, {4, "four"}}},
		{5, 5, 2, []CiteLine{{3, "three"}, {4, "four"}, {5, "five"}}},
		{3, 3, int(^uint(0) >> 1), []CiteLine{{1, "one"}, {2, "two"}, {3, "three"}, {4, "four"}, {5, "five"}}},
	} {
		if got := citeNumbered(file, c.a, c.b, c.ctx); !reflect.DeepEqual(got, c.want) {
			t.Errorf("citeNumbered(%d, %d, ctx %d) = %+v", c.a, c.b, c.ctx, got)
		}
	}
}

// Must-not 14: a quote is counted by occurrence, not by line.
func TestCiteOccurs(t *testing.T) {
	file := []string{"alpha", "the words here", "beta the words and the words", "gamma"}
	for _, c := range []struct {
		span         string
		count, first int
	}{
		{"alpha", 1, 1},
		{"gamma", 1, 4},
		{"the words here", 1, 2},
		{"the words", 3, 2},
		{"words and the words", 1, 3},
		{"delta", 0, 0},
		{"aa", 0, 0},
	} {
		if count, first := citeOccurs(file, c.span); count != c.count || first != c.first {
			t.Errorf("citeOccurs(%q) = %d, %d; want %d, %d", c.span, count, first, c.count, c.first)
		}
	}
	if count, _ := citeOccurs([]string{"abab abab"}, "abab"); count != 2 {
		t.Errorf("two occurrences on one line counted as %d", count)
	}
	// an occurrence that overlaps the one before it is an occurrence; the nearest one that does not overlap
	if count, first := citeOccurs([]string{"x", "say the the the end"}, "the the"); count != 2 || first != 2 {
		t.Errorf("overlapping occurrences counted as %d, first on %d", count, first)
	}
	if count, _ := citeOccurs([]string{"say the the end"}, "the the"); count != 1 {
		t.Errorf("one occurrence counted as %d", count)
	}
	if count, first := citeOccurs([]string{"abc"}, ""); count != 0 || first != 0 {
		t.Errorf("an empty span counted as %d", count)
	}
}

// Must-not 11, 19: one file or a reason; a directory that could not be read never reads as absent or unique.
func TestCitePick(t *testing.T) {
	files := []string{"a/x.py", "b/a/x.py", "b/y.py", "notes/plan.md", "old/notes/plan.md", "z.py", "sub/only.md"}
	for _, c := range []struct {
		cited   string
		unread  []string
		rel     string
		whyPart string
	}{
		{"b/y.py", nil, "b/y.py", ""},
		{"y.py", nil, "b/y.py", ""},
		{"z.py", nil, "z.py", ""},
		{"x.py", nil, "", "ambiguous (2 files end in it)"},
		{"a/x.py", nil, "", "ambiguous (2 files end in it)"},
		{"b/a/x.py", nil, "b/a/x.py", ""},
		{"/y.py", nil, "", "absent"},
		{"gone.py", nil, "", "absent"},
		{"y.py", []string{"locked"}, "", "cannot tell (directory locked cannot be read)"},
		{"gone.py", []string{"locked", "more"}, "", "cannot tell (directory locked and 1 more cannot be read)"},
		{"x.py", []string{"locked"}, "", "ambiguous (2 files end in it)"},
	} {
		rel, why := citePick(citeTree{Files: files, Unread: c.unread}, c.cited)
		if rel != c.rel || why != c.whyPart {
			t.Errorf("citePick(%q, unread %q) = %q, %q", c.cited, c.unread, rel, why)
		}
	}
	for _, c := range []struct {
		stem   string
		unread []string
		rel    string
		why    string
	}{
		{"only", nil, "sub/only.md", ""},
		{"plan", nil, "", "ambiguous stem (2 files named plan.md under S)"},
		{"gone", nil, "", "no stem file gone.md under S"},
		{"notes/plan", nil, "", "no stem file notes/plan.md under S"},
		{"*", nil, "", "no stem file *.md under S"},
		{"onl?", nil, "", "no stem file onl?.md under S"},
		{"only", []string{"locked"}, "", "cannot tell (directory locked cannot be read)"},
		{"notes/plan", []string{"locked"}, "", "no stem file notes/plan.md under S"},
	} {
		rel, why := citePickStem(citeTree{Files: files, Unread: c.unread}, c.stem, "S")
		if rel != c.rel || why != c.why {
			t.Errorf("citePickStem(%q, unread %q) = %q, %q", c.stem, c.unread, rel, why)
		}
	}
}

// Must-not 12: the text is the items, and the counts are the items'.
func TestCiteShowTextAndCounts(t *testing.T) {
	items := []CiteItem{
		{Cite: "a.py:2-3", Label: "a.py:2-3", File: "r/a.py", A: 2, B: 3, Lines: []CiteLine{{2, "two"}, {3, "three"}}},
		{Cite: "a.py", NoSpan: true, Label: "a.py", File: "r/a.py"},
		{Cite: "b.py:9", State: CiteUnresolved, Reason: "absent"},
		{Cite: "and/or", NoSpan: true, State: CiteNoSpanNotShown, Reason: "absent"},
		{Cite: "quote:plan", Kind: CiteKindQuote, Label: "plan.md:7", A: 7, B: 7, Lines: []CiteLine{{7, "the words"}}},
	}
	r := citeResult(items)
	if r.Examined != 4 || r.Printed != 3 || r.Unresolved != 1 || r.NoSpanNotShown != 1 {
		t.Errorf("counts: %+v", r)
	}
	want := "CITE a.py:2-3\n2: two\n3: three\nCITE a.py\nUNRESOLVED b.py:9 absent\nCITE plan.md:7\n7: the words\n" +
		"show-cites: 4 examined, 3 printed, 1 unresolved, 1 no-span not shown\n"
	if got := string(CiteShowText(r)); got != want {
		t.Errorf("text:\n got %q\nwant %q", got, want)
	}
	if got := string(CiteShowText(citeResult(nil))); got != "show-cites: 0 examined, 0 printed, 0 unresolved, 0 no-span not shown\n" {
		t.Errorf("no items: %q", got)
	}
	if strings.Contains(string(CiteShowText(r)), "and/or") {
		t.Error("a path with no line that names no file was printed")
	}
}
