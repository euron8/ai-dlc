package shard

import (
	"reflect"
	"testing"
)

// Each strip and each drop of the span rule, beside its nearest kept neighbour (must-not 8).
func TestCiteNorm(t *testing.T) {
	for _, c := range []struct {
		tok, path, span string
		ok              bool
	}{
		// kept as written
		{"core/scripts/look.py", "core/scripts/look.py", "", true},
		{"a.py", "a.py", "", true},
		{"core/scripts/", "core/scripts/", "", true},
		{"src/Makefile", "src/Makefile", "", true},
		// the strips
		{"a.py:12", "a.py", "12", true},
		{"a.py:12-20", "a.py", "12-20", true},
		{"tests/t.py::test_one", "tests/t.py", "", true},
		{"tests/t.py:7::test_one", "tests/t.py", "7", true},
		{"a.py:12.", "", "", false}, // the trailing dot hides the span, and the colon left makes it no path
		{"a/b.py).", "a/b.py", "", true},
		{"a/b.py,", "a/b.py", "", true},
		{"a/b.py;", "a/b.py", "", true},
		{"a/b.py:", "a/b.py", "", true},
		{"./a/b.py", "a/b.py", "", true},
		{"./a.py:3", "a.py", "3", true},
		// the drops
		{"", "", "", false},
		{"./", "", "", false},
		{"././", "", "", false},
		{"././a", "./a", "", true},
		{"main..HEAD", "", "", false},
		{"a/../b.py", "", "", false},
		{"HEAD:core/x.py", "", "", false},
		{"https://example.com/a.md", "", "", false},
		{"core/*.py", "", "", false},
		{"core/a?.py", "", "", false},
		{"core/[ab].py", "", "", false},
		{"core/a].py", "", "", false},
		{"<root>/a.py", "", "", false},
		{"core/{a,b}.py", "", "", false},
		{"$HOME/a.py", "", "", false},
		{"a/b,c.py", "", "", false},
		{"a/^b.py", "", "", false},
		{"a/b=c.py", "", "", false},
		{"a/\"b\".py", "", "", false},
		{"a/b|c.py", "", "", false},
		{"it's/a.py", "", "", false},
		{"/etc/hosts.conf", "", "", false},
		{"/abs/a.py:3", "", "", false},
		{"~/a.py", "", "", false},
		{"-rf/a.py", "", "", false},
		{"--flag.py", "", "", false},
		// no slash: only a dot and a listed extension makes a path
		{"Makefile", "", "", false},
		{"Makefile:3", "", "", false},
		{"x.zzz", "", "", false},
		{"fetch", "", "", false},
		{"fetch.c", "fetch.c", "", true},
		{"happy", "", "", false},
		{"hap.py", "hap.py", "", true},
		{"sync", "", "", false},
		{"ah", "", "", false},
		{"c", "", "", false},
		{".env", ".env", "", true},
		{"a.yml", "a.yml", "", true},
		{"a.yaml", "a.yaml", "", true},
		{"a.yl", "", "", false},
		{"a.py.bak", "", "", false},
	} {
		path, span, ok := citeNorm(c.tok)
		if path != c.path || span != c.span || ok != c.ok {
			t.Errorf("citeNorm(%q) = %q, %q, %v; want %q, %q, %v", c.tok, path, span, ok, c.path, c.span, c.ok)
		}
	}
}

func TestCiteSpans(t *testing.T) {
	text := "see `a/b.py` and a/c.py:4 then `d.md:2-3`, also e/f.go:9).\n" +
		"bare with no span a/g.py is no cite; `two words` neither\n" +
		"\n" +
		"`x/y.py:1` `x/y.py:1`\n" +
		"last line no newline h/i.rs:5-6;"
	want := []CiteSpan{
		{Path: "a/b.py", Line: 1, Ticked: true},
		{Path: "d.md", Span: "2-3", Line: 1, Ticked: true},
		{Path: "a/c.py", Span: "4", Line: 1},
		{Path: "e/f.go", Span: "9", Line: 1},
		{Path: "x/y.py", Span: "1", Line: 4, Ticked: true},
		{Path: "x/y.py", Span: "1", Line: 4, Ticked: true},
		{Path: "h/i.rs", Span: "5-6", Line: 5},
	}
	if got := CiteSpans([]byte(text)); !reflect.DeepEqual(got, want) {
		t.Errorf("CiteSpans:\n got %+v\nwant %+v", got, want)
	}
	if got := CiteSpans(nil); got != nil {
		t.Errorf("an empty text gave %+v", got)
	}
	// a backticked run is taken whole: the text between two cites is not one
	if got := CiteSpans([]byte("`a/b.py`x/y.py:3`c/d.py`\n")); len(got) != 3 || got[2].Path != "x/y.py" || got[2].Ticked {
		t.Errorf("text between two backticked cites: %+v", got)
	}
}

func TestCiteLines(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a\n", []string{"a"}},
		{"a\n\n", []string{"a", ""}},
		{"a\r\nb", []string{"a\r", "b"}},
	} {
		if got := citeLines([]byte(c.text)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("citeLines(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}
