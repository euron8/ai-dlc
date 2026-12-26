package round

import (
	"slices"
	"testing"
)

func joinSrcTestFile(name, text string) joinFile { return joinFile{Name: name, Data: []byte(text)} }

// Must-not 14: each way a source fails, and beside it the source that resolves.
func TestJoinSrcCheck(t *testing.T) {
	seats := []joinFile{
		joinSrcTestFile("a-1.md", "# seat a\n\n## F-1 (major) sections: 1\n## F-2 x\n"),
		joinSrcTestFile("b-1.md", "# seat b\n\n## Finding A1-2 (MAJOR) sections: 1\n```\n## Z-9 x\n```\n### [F-2] y\n"),
		joinSrcTestFile("none.md", "# seat with no id\n"),
		joinSrcTestFile("empty.md", ""),
	}
	entry := func(lines string) string { return "### F-1\n- disposition: repaired\n" + lines }
	for _, c := range []struct {
		name, text       string
		entries, sources int
		want             []string
	}{
		{"resolves", entry("- source: a-1.md#F-1\n"), 1, 1, nil},
		{"an id only another seat carries", entry("- source: b-1.md#F-1\n"), 1, 1,
			[]string{"r.md: source b-1.md#F-1 is UNRESOLVED -- b-1.md carries no finding F-1; a source is keyed on the seat file AND the id, because ids collide across seats (F-1 is in: a-1.md)"}},
		{"an id two other files carry, one no file does", entry("- source: a-1.md#F-9, a-1.md#A1-2\n"), 1, 2, []string{
			"r.md: source a-1.md#F-9 is UNRESOLVED -- a-1.md carries no finding F-9; a source is keyed on the seat file AND the id, because ids collide across seats (F-9 is in: no seat file)",
			"r.md: source a-1.md#A1-2 is UNRESOLVED -- a-1.md carries no finding A1-2; a source is keyed on the seat file AND the id, because ids collide across seats (A1-2 is in: b-1.md)"}},
		{"an id in a fence", entry("- source: b-1.md#Z-9\n"), 1, 1,
			[]string{"r.md: source b-1.md#Z-9 is UNRESOLVED -- b-1.md carries no finding Z-9; a source is keyed on the seat file AND the id, because ids collide across seats (Z-9 is in: no seat file)"}},
		{"a seat file with no id", entry("- source: none.md#F-2\n"), 1, 1,
			[]string{"r.md: source none.md#F-2 is UNRESOLVED -- none.md carries no finding id at all (no '## <id> ...' heading); the seat wrote findings nothing can attribute"}},
		{"no such seat file", entry("- source: c-1.md#F-1\n"), 1, 1, []string{"r.md: source c-1.md#F-1 names no seat file (st/seats/s9/c-1.md does not exist)"}},
		{"an empty seat file", entry("- source: empty.md#F-1\n"), 1, 1, []string{"r.md: source empty.md#F-1 names no seat file (st/seats/s9/empty.md does not exist)"}},
		{"another sprint's seat", entry("- source: seats/s8/a-1.md#F-1\n"), 1, 1,
			[]string{"r.md: source seats/s8/a-1.md#F-1 names a file outside st/seats/s9; a party repair applies its own sprint's seat findings"}},
		{"a part of a directory name", entry("- source: 9/a-1.md#F-1\n"), 1, 1,
			[]string{"r.md: source 9/a-1.md#F-1 names a file outside st/seats/s9; a party repair applies its own sprint's seat findings"}},
		{"every spelling of the directory", entry("- source: s9/a-1.md#F-1, st/seats/s9//a-1.md#F-2 /real/seats/s9/b-1.md#A1-2, real/seats/s9/b-1.md#F-2.\n"), 1, 4, nil},
		{"no source", entry(""), 1, 0,
			[]string{"r.md: the entry 'F-1' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"}},
		{"a ruling needs none", "### F-1\n- disposition: **operator-ruling** (x)\n", 1, 0, nil},
		{"a word that only opens as a ruling", "### F-1\n- disposition: operator-rulings\n", 1, 0,
			[]string{"r.md: the entry 'F-1' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"}},
		{"no disposition is no entry", "### F-1\ntext\n", 0, 0, nil},
		{"bad form", entry("  - source: a-1.md F-1\t(x)\n"), 1, 0, []string{"r.md: '- source: a-1.md F-1' names no <seat-file>.md#<finding-id>"}},
		{"a token past a zero byte", entry("- source:\x00 a-1.md#F-1\n"), 1, 0, []string{"r.md: '- source:' names no <seat-file>.md#<finding-id>"}},
		{"in a fence", entry("```\n- source: a-1.md#F-1\n```\n"), 1, 0,
			[]string{"r.md: the entry 'F-1' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"}},
	} {
		got := joinSrcCheck("st/seats/s9", "/real/seats/s9", seats, []joinFile{joinSrcTestFile("r.md", c.text)})
		if texts := joinSrcRefusals("st/seats/s9", got); !slices.Equal(texts, c.want) || got.Entries != c.entries || got.Sources != c.sources {
			t.Errorf("%s: %d %d\n got %q\nwant %q", c.name, got.Entries, got.Sources, texts, c.want)
		}
	}
	// Two records: the counts add up, each defect names its own record, and no entry runs on into the next.
	got := joinSrcCheck("d", "d", nil, []joinFile{joinSrcTestFile("1.md", entry("")), joinSrcTestFile("2.md", "- source: a.md#F-1\n")})
	if got.Entries != 1 || got.Sources != 1 || len(got.Rows) != 2 || got.Rows[0].Record != "1.md" || got.Rows[1].Record != "2.md" || got.Rows[1].Kind != joinSrcNoFile {
		t.Errorf("%+v", got)
	}
}

// Must-not 45: the scan as another caller reads it.
func TestJoinSourceTokens(t *testing.T) {
	s := JoinSourceTokens("p.md", []byte("- disposition: repaired\n## A\n- disposition: repaired\n- source: x//y.md#A-1. and z.md#B2\n## B\n- source: none\n"))
	if !slices.Equal(s.Of(JoinSourceToken), []string{"x/y.md#A-1", "z.md#B2"}) || !slices.Equal(s.Of(JoinSourceBad), []string{"- source: none"}) ||
		!slices.Equal(s.Of(JoinSourceAbsent), []string{"(before any heading)"}) || s.Entries != 2 || s.Sources != 2 || s.Rows[0].Record != "p.md" {
		t.Errorf("%+v", s)
	}
}

// Must-not 31: only a record whose every source names a part is of the other kind.
func TestJoinSrcKind(t *testing.T) {
	for text, want := range map[string]string{
		"- source: 01.md#F-1\n- source: x/cross-2.md#A1, cross.md#A2\n": "PART",
		"- source: 01.md#F-1\n- source: pm-seat-1.md#F-1\n":             "PARTY",
		"- source: crossing.md#F-1\n":                                   "PARTY",
		"- disposition: repaired\n- source: nothing\n":                  "NONE",
		"```\n- source: 01.md#F-1\n```\n":                               "NONE",
		"":                                                              "NONE",
	} {
		if got := joinSrcKind([]byte(text)); got != want {
			t.Errorf("%q: %s", text, got)
		}
	}
}
