package round

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestJoinDispositionKey(t *testing.T) {
	for l, want := range map[string]bool{
		"- disposition: repaired": true, "disposition: repaired": true, "  - **disposition:** repaired": true,
		"- Disposition: repaired": true, "\t- **DISPOSITION**: x": true, "- `disposition`: x": true,
		"Disposition: 4 repaired": false, "**Disposition:** 4 repaired": false, "- dispositions: x": false,
		"- the disposition: x": false, "disposition x": false, "- d\u0131sposition: x": false, "\u00a0- disposition: x": false,
	} {
		if got := JoinDispositionKey(l); got != want {
			t.Errorf("%q: %v", l, got)
		}
	}
}

func TestJoinFieldValues(t *testing.T) {
	for l, want := range map[string]string{
		"- edit: **N/A** (x)\r": "n/a (x)", "- edit:\t`none` ": "none", "- edit:": "", "- edit: a:B": "a:b", "x": "x",
		"- edit: \u00c9\u00a0": "\u00c9\u00a0",
	} {
		if got := joinFieldVal(l); got != want {
			t.Errorf("%q: %q", l, got)
		}
	}
	for _, c := range []struct {
		v, words string
		want     bool
	}{
		{"called", "called|unavailable", true}, {"called (no concerns)", "called|unavailable", true},
		{"unavailable; went on", "called|unavailable", true}, {"called, twice", "called|unavailable", true},
		{"called -- fine", "called|unavailable", true}, {"called before the write", "called|unavailable", false},
		{"called - fine", "called|unavailable", false}, {"recalled", "called|unavailable", false},
		{"replayed 3", "replayed [0-9]+", true}, {"replayed 3 of 5", "replayed [0-9]+", false},
		{"replayed", "replayed [0-9]+", false}, {"called\u00a0(x)", "called|unavailable", false},
	} {
		if got := joinFieldKw(c.v, c.words); got != c.want {
			t.Errorf("%q %q: %v", c.v, c.words, got)
		}
	}
	for v, want := range map[string]bool{
		"n/a": true, "none": true, "n/a (escalated)": true, "n/a (insertion)": false, "n/a(deletion)": false,
		"n/a (insertions elsewhere)": true, "none of it": false, "": false, "docs/x": false,
	} {
		if got := joinFieldNoedit(v); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

const (
	joinFieldTestEntry = "### F-1\n- disposition: repaired\n- edit: n/a\n"
	joinFieldTestHead  = "- artifact: j\n\n<!-- shard: 01.md -->\n"
	joinFieldTestBoth  = "- advisor: called\n- derivations: replayed 1\n"
)

// joinFieldTestSerial is a joined record with two serial blocks and a render block; second opens the second.
func joinFieldTestSerial(second string) string {
	return joinFieldTestHead + "- artifact: p\n" + joinFieldTestBoth + "\n" + joinFieldTestEntry +
		"\n- artifact: s\n- advisor: called\n- derivations: replayed 2\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n\n" +
		second + "\n### S-2\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 2\n\n" +
		"- artifact: m\n- derivations: replayed 1\n\n### R-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: spec-render 2\n"
}

// Must-not 12: the sixteen records of the check fields, then the cases beside them.
func TestJoinChecksField(t *testing.T) {
	serial1 := "\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n"
	noTriple := func(line int) string {
		return fmt.Sprintf("the serial block closed at line %d by 'repair-complete: serial 1' opens with no sha triple of its own after the entries of the last shard, so its advisor: and derivations: lines cannot be told from those of shard 01.md", line)
	}
	neither := func(where string) []string {
		return []string{"no advisor: line" + where, "no derivations: line" + where}
	}
	prose := "- derivations: the validator reports OK on the PRD\n- advisor: one attempt was made\n\n" + joinFieldTestEntry
	for _, c := range []struct {
		name, text string
		record, no bool // no: a part may not defer
		want       []string
	}{
		{name: "part with neither", text: joinFieldTestEntry, want: neither("")},
		{name: "part, one escalated entry", text: "### F-1\n- disposition: escalated\n- edit: n/a\n", want: neither("")},
		{name: "part with no entry", text: "# Lane 1\n\nThis lane carries no item; no file was edited.\n"},
		{name: "record with neither", text: joinFieldTestEntry, record: true},
		{name: "record not replayed", text: "- advisor: called\n- derivations: not replayed\n\n" + joinFieldTestEntry, record: true,
			want: []string{"derivations: not replayed"}},
		{name: "record in prose", text: prose, record: true},
		{name: "record with trailers and returns", record: true,
			text: "- advisor: called (no concerns)\r\n- derivations: replayed 3 -- validator OK\r\n\r\n### F-1\r\n- disposition: repaired\r\n- edit: n/a\r\n"},
		{name: "record mixed", text: "- advisor: called\n- derivations: the validator reports OK\n\n" + joinFieldTestEntry, record: true,
			want: []string{"no derivations: line", "a value outside the grammar: derivations: the validator reports ok"}},
		{name: "second serial block with neither", text: joinFieldTestSerial(""), record: true,
			want: neither(" (the block closed at line 27 by 'repair-complete: serial 2')")},
		{name: "second serial block with both", text: joinFieldTestSerial("- advisor: unavailable\n- derivations: replayed 0\n"), record: true},
		{name: "serial block with no triple", record: true, want: []string{noTriple(16)},
			text: joinFieldTestHead + "- artifact: p\n" + joinFieldTestBoth + "\n" + joinFieldTestEntry + serial1},
		{name: "open tail", text: joinFieldTestHead + "- artifact: p\n\n" + joinFieldTestEntry + "\n- artifact: s\n\n### S-1\n- disposition: repaired\n- edit: n/a\n", record: true},
		{name: "part with no triple, serial with one", record: true,
			text: joinFieldTestHead + joinFieldTestEntry + "\n- artifact: s\n- advisor: called\n- derivations: replayed 0\n" + serial1},
		{name: "no triple at all", text: joinFieldTestHead + joinFieldTestEntry + serial1, record: true, want: []string{noTriple(12)}},
		{name: "triple below the entry", text: joinFieldTestHead + joinFieldTestEntry + "\n- artifact: p\n" + serial1, record: true,
			want: neither(" (the block closed at line 14 by 'repair-complete: serial 1')")},
		{name: "a title is no entry", record: true, want: neither(" (the block closed at line 19 by 'repair-complete: serial 1')"),
			text: joinFieldTestHead + "### Repair record -- shard 01\n- artifact: p\n" + joinFieldTestBoth + "\n" + joinFieldTestEntry + "\n- artifact: s\n" + serial1},

		{name: "part with both", text: joinFieldTestBoth + joinFieldTestEntry},
		{name: "part in prose", text: prose, want: []string{"no advisor: line", "no derivations: line",
			"a value outside the grammar: derivations: the validator reports ok on the prd advisor: one attempt was made"}},
		{name: "part with capitalised labels", text: "- Advisor: called\n- Derivations: replayed 1\n" + joinFieldTestEntry, want: neither("")},
		{name: "part defers", text: "- advisor: called\n- derivations: deferred to the join (section shard)\n" + joinFieldTestEntry},
		{name: "part may not defer", no: true, text: "- advisor: called\n- derivations: deferred to the join\n" + joinFieldTestEntry,
			want: []string{"a value outside the grammar: derivations: deferred in a files-mode part"}},
		{name: "lines in a fence", text: "```\n" + joinFieldTestBoth + "```\n" + joinFieldTestEntry, want: neither("")},
		{name: "a zero byte ends the line", text: "- advisor:\x00 called\n- derivations: replayed 1\n" + joinFieldTestEntry,
			want: []string{"no advisor: line", "a value outside the grammar: advisor: "}},
		{name: "a wide blank is a letter", text: "- advisor: called\u00a0(x)\n- derivations: replayed 1\n" + joinFieldTestEntry,
			want: []string{"no advisor: line", "a value outside the grammar: advisor: called\u00a0(x)"}},
		{name: "a shard that opened the era", record: true, want: []string{"no derivations: line (shard 01.md)"},
			text: joinFieldTestHead + "- advisor: called\n" + joinFieldTestEntry + "<!-- shard: 02.md -->\n" + joinFieldTestEntry},
		{name: "the same with no repaired entry", record: true,
			text: joinFieldTestHead + "- advisor: called\n### F-1\n- disposition: escalated\n<!-- shard: 02.md -->\n"},
		{name: "above the first marker", record: true, want: []string{"no derivations: line (above the first shard marker)"},
			text: "- advisor: called\n" + joinFieldTestHead + joinFieldTestEntry},
		{name: "an open tail that opened the era", record: true, want: []string{"no advisor: line (the unterminated block from line 7)"},
			text: joinFieldTestHead + joinFieldTestEntry + "- artifact: s\n- derivations: replayed 1\n### S-1\n- disposition: repaired\n"},
		{name: "unmarked record closed by a serial block", text: joinFieldTestEntry + "repair-complete: serial 1\n", record: true,
			want: neither(" (the block closed at line 4 by 'repair-complete: serial 1')")},
		{name: "unmarked record closed by another word", text: joinFieldTestEntry + "repair-complete: serially\n", record: true},
		{name: "empty", record: true},
	} {
		got := JoinChecksField([]byte(c.text), c.record, !c.no)
		var texts []string
		for _, f := range got.Findings {
			texts = append(texts, f.Text)
		}
		if !slices.Equal(texts, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, texts, c.want)
		}
	}
}

// A sealed shard with no entry ends where it was sealed: the artifact line below the seal opens the serial block.
func TestJoinChecksFieldSeal(t *testing.T) {
	seal := func(n int) string {
		return "seat-complete: remediator x sha=" + strings.Repeat("a", n) + " findings=0\n"
	}
	body := func(s string) []byte {
		return []byte(joinFieldTestHead + "# Lane\n" + s + "- artifact: s\n" + joinFieldTestBoth + "### S-1\n- disposition: repaired\nrepair-complete: serial 1\n")
	}
	if got := JoinChecksField(body(seal(64)), true, true).Findings; got != nil {
		t.Errorf("%+v", got)
	}
	for _, s := range []string{seal(63), " " + seal(64), "see seat-complete: x\n"} {
		if got := JoinChecksField(body(s), true, true).Findings; len(got) != 1 || got[0].Kind != JoinChecksNoTriple {
			t.Errorf("%q: %+v", s, got)
		}
	}
}

func TestJoinChecksFieldReplay(t *testing.T) {
	is := func(name string, c JoinChecks, not []int, replayed bool, first, last int) {
		t.Helper()
		if !slices.Equal(c.NotReplayed, not) || c.Replayed != replayed || c.First != first || c.Last != last {
			t.Errorf("%s: %v %v %d %d", name, c.NotReplayed, c.Replayed, c.First, c.Last)
		}
	}
	is("part", JoinChecksField([]byte("- derivations: not replayed\n- derivations: replayed 2\n- derivations: not replayed\n"+joinFieldTestEntry), false, true), []int{1, 3}, true, 1, 6)
	is("part with no entry", JoinChecksField([]byte("- derivations: not replayed\n"), false, true), nil, false, 0, 0)
	is("record with no terminator", JoinChecksField([]byte("- derivations: not replayed\n"+joinFieldTestEntry), true, true), nil, false, 0, 0)
	// Only the block the last terminator closes is reported.
	is("last block", JoinChecksField([]byte(joinFieldTestSerial("- artifact: t\n- advisor: called\n- derivations: not replayed\n")), true, true), nil, true, 30, 38)
	is("last block, not replayed", JoinChecksField([]byte("- derivations: not replayed\n"+joinFieldTestEntry+"repair-complete: serial 1\n- advisor: called\n- derivations: not replayed\nrepair-complete: serial 2\n"), true, true), []int{7}, false, 0, 0)
	is("last block, no replay line", JoinChecksField([]byte(joinFieldTestBoth+joinFieldTestEntry+"repair-complete: serial 1\n- advisor: called\nrepair-complete: spec-render 2\n"), true, true), nil, false, 0, 0)
}

func TestJoinChecksFieldEdits(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{joinFieldTestEntry, nil},
		{"### F\n- disposition: repaired\n- edit: `a/B.md:3`\n", []string{"a/b.md:3"}},
		{"### F\n- disposition: repaired\n- edit:\n  a.md\n", []string{""}},
		{"### F\n- disposition: repaired\n", []string{"(no edit: line)"}},
		{"### F\n- disposition: operator-ruling\n", []string{"(no edit: line)"}},
		{"### F\n- disposition: escalated\n- edit: a.md\n### G\n- edit: b.md\n", []string{"b.md"}},
		{"### F\n- disposition: escalated\n", nil},
		{"### F\n- disposition: repaired\n- edit: n/a (insertion)\n", []string{"n/a (insertion)"}},
		{"```\n- edit: a.md\n```\n", nil},
	} {
		if got := JoinChecksField([]byte(c.text), false, true).Edits; !slices.Equal(got, c.want) {
			t.Errorf("%q: %q", c.text, got)
		}
	}
}

func TestJoinChecksRefusals(t *testing.T) {
	got := JoinChecksField([]byte("- advisor: called\n"+joinFieldTestEntry), false, true).Refusals("01.md")
	want := "01.md: no derivations: line; a remediator's record states under its sha triple whether the advisor ran ('- advisor: called|unavailable') and whether its derivations were replayed ('- derivations: replayed <n>|deferred to the join (section/subject shard)'), and the join refuses 'not replayed' (team-roles/remediator.md)"
	if len(got) != 1 || got[0] != want {
		t.Errorf("%q", got)
	}
}

// Must-not 10, both ways: a part with a title and prose holds no entry; an entry in any spelling is one.
func TestJoinFieldEntryless(t *testing.T) {
	for text, want := range map[string]bool{
		"# Lane 1\n\nThis lane carries no item; no file was edited.\n": true,
		"This lane carries no item.\n":                                 true,
		"# Lane 1\nseat-complete: remediator x sha=a findings=0\n":     true,
		"# Lane 1\nThe fix-up ran at 10:30.\n":                         true,
		"# Lane 1\nThe major point\n":                                  true,
		"":                                                             false,
		"\n \t\n":                                                      false,
		"seat-complete: remediator x sha=a findings=0\n":               false,
		"## F-1\n":                                                     false,
		"# Lane 1\n# F-1\n":                                            false,
		"# Lane 1\n  ### F-1\n":                                        false,
		"# Lane 1\n- F-1 repaired\n":                                   false,
		"# Lane 1\n  * F-1 repaired\n":                                 false,
		"# Lane 1\n-\tF-1 repaired\n":                                  false,
		"# Lane 1\n1. F-1 repaired\n":                                  false,
		"# Lane 1\n2) F-1 repaired\n":                                  false,
		"# Lane 1\n**F-1** repaired\n":                                 false,
		"# Lane 1\n__F-1__ repaired\n":                                 false,
		"# Lane 1\nThe MAJOR one is done\n":                            false,
		"# Lane 1\nWhat I did: nothing\n":                              false,
		"# Lane 1\n*Edit*: a.md\n":                                     false,
		"# Lane 1\n```\n- edit: a.md\n```\n":                           false,
	} {
		if got := joinFieldEntryless([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
