package hooks

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/derive"
)

// writeDerivFenced is a derived block of the given lines, closed.
func writeDerivFenced(lines ...string) string {
	return writeDerivFence + "derived\n" + strings.Join(lines, "\n") + "\n" + writeDerivFence + "\n"
}

func writeDerivMasked(text string, wrote ...string) string {
	return writeDerivMaskOf(text, writeDerivTouched(text, writeDerivSetOf(wrote)))
}

func TestWriteDerivMask(t *testing.T) {
	two := "# title\n\n" + writeDerivFenced("$ one", "1", "$ two", "2") + "prose\n" + writeDerivFenced("$ three", "3")
	open := writeDerivFence + "derived"
	for _, c := range []struct {
		label, text string
		wrote       []string
		want        string // "" when nothing is left to judge
	}{
		{"by its command line", two, []string{"$ one"}, "\n\n" + open + "\n$ one\n1\n\n\n" + writeDerivFence + "\n\n\n\n\n\n"},
		{"by a line of its output", two, []string{"x\n3\ny"}, "\n\n\n\n\n\n\n\n\n" + open + "\n$ three\n3\n" + writeDerivFence + "\n"},
		{"the whole file", two, []string{two}, "\n\n" + writeDerivFenced("$ one", "1", "$ two", "2") + "\n" + writeDerivFenced("$ three", "3")},
		{"one edit of several", two, []string{"nothing", "$ two"}, "\n\n" + open + "\n\n\n$ two\n2\n" + writeDerivFence + "\n\n\n\n\n\n"},
		{"prose only", two, []string{"prose\n\n# title"}, ""},
		{"a fence line only", two, []string{open + "\n" + writeDerivFence}, ""},
		{"part of a line", two, []string{"$ on"}, ""},
		{"a line with a space more", two, []string{"$ one "}, ""},
		{"a line with a no-break space more", two, []string{"$ one\u00a0"}, ""},
		{"a line in other letters", two, []string{"$ ONE", "$ \uff4fne"}, ""},
		{"an empty output line", writeDerivFenced("$ one", "", "1"), []string{"\n\n"}, ""},
		{"NUL bytes left out", two, []string{"$ o\x00ne"}, "\n\n" + open + "\n$ one\n1\n\n\n" + writeDerivFence + "\n\n\n\n\n\n"},
		{"an indented block", "- item\n  " + open + "\n  $ one\n  1\n  " + writeDerivFence + "\n", []string{"  1"},
			"\n  " + open + "\n  $ one\n  1\n  " + writeDerivFence + "\n"},
		{"an indented block by its line without the indent", "  " + open + "\n  $ one\n  1\n  " + writeDerivFence + "\n", []string{"1"}, ""},
		{"a tab indent", "\t" + open + "\n\t$ one\n\t" + writeDerivFence + "\n", []string{"\t$ one"}, "\t" + open + "\n\t$ one\n\t" + writeDerivFence + "\n"},
		{"never closed, its only command", "a\n" + open + "\n$ one\n1\n", []string{"$ one"}, "\n" + open + "\n$ one\n1\n"},
		{"never closed, the command before the last", open + "\n$ one\n1\n$ two\n2\n", []string{"$ one"}, open + "\n$ one\n1\n$ two\n2\n"},
		{"never closed, not touched", two + open + "\n$ four\n4\n", []string{"$ one"}, "\n\n" + open + "\n$ one\n1\n\n\n" + writeDerivFence + "\n\n\n\n\n\n\n\n\n"},
		{"opened with a carriage return", "a\r\n" + open + "\r\n$ one\r\n1\r\n" + writeDerivFence + "\r\n", []string{"$ one\r\n"}, "\n" + open + "\r\n\n\n\n"},
		{"the same, written without it", open + "\r\n$ one\r\n1\r\n" + writeDerivFence + "\r\n", []string{"$ one"}, open + "\r\n\n\n\n"},
		{"the same, not touched", open + "\r\n$ one\r\n" + writeDerivFence + "\r\n" + writeDerivFenced("$ two"), []string{"$ two"}, "\n\n\n" + writeDerivFenced("$ two")},
		{"no final newline", strings.TrimSuffix(writeDerivFenced("$ one"), "\n"), []string{"$ one"}, writeDerivFenced("$ one")},
	} {
		got := writeDerivMasked(c.text, c.wrote...)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
		if got != "" && len(writeDerivLines(got)) != len(writeDerivLines(c.text)) {
			t.Errorf("%s: %d lines became %d", c.label, len(writeDerivLines(c.text)), len(writeDerivLines(got)))
		}
	}
}

// An exempt pair leaves the mask, and an unclosed block keeps its opener though its pairs are exempt.
func TestWriteDerivMaskExempt(t *testing.T) {
	closed := writeDerivFenced("$ one", "1", "$ two", "2")
	for _, c := range []struct{ label, text, want string }{
		{"closed", closed, writeDerivFence + "derived\n\n\n$ two\n2\n" + writeDerivFence + "\n"},
		{"never closed", writeDerivFence + "derived\n$ one\n1\n", writeDerivFence + "derived\n$ one\n1\n"},
	} {
		blocks := writeDerivTouched(c.text, writeDerivSetOf([]string{c.text}))
		blocks[0].All[0].Exempt = true
		if got := writeDerivMaskOf(c.text, blocks); got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
	blocks := writeDerivTouched(closed, writeDerivSetOf([]string{closed}))
	blocks[0].All[0].Exempt, blocks[0].All[1].Exempt = true, true
	if got := writeDerivMaskOf(closed, blocks); got != "" {
		t.Errorf("every pair exempt: %q", got)
	}
}

func TestWriteDerivWritten(t *testing.T) {
	for _, c := range []struct {
		edits string
		want  []string
	}{
		{`[{"new_string":"a"},{"old_string":"x"},{"new_string":"b\nc"}]`, []string{"C", "N", "a", "", "b\nc"}},
		{`[7,{"new_string":"b"}]`, []string{"C", "N", "b"}},
		{``, []string{"C", "N"}},
		{`"text"`, []string{"C", "N"}},
	} {
		if got := writeDerivWritten("C", "N", json.RawMessage(c.edits)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.edits, got, c.want)
		}
	}
}

func TestWriteDerivClean(t *testing.T) {
	for in, want := range map[string]string{
		"/a/b.md\n\n": "/a/b.md", "/a/\x00b.md": "/a/b.md", "/a/b.md\n\x00\n": "/a/b.md",
		"/a/b.md\r": "/a/b.md\r", "/a/b.md ": "/a/b.md ", "\n/a": "\n/a",
	} {
		if got := writeDerivClean(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestWriteDerivPlace(t *testing.T) {
	for _, c := range []struct {
		path string
		want writeDerivPlace
		ok   bool
	}{
		{"/p/shards/doc-repair-p1/sections/02.md", writeDerivPlace{"/p/shards/doc-repair-p1", "02", true}, true},
		{"/p/shards/doc-repair-p1/02.md", writeDerivPlace{"/p/shards/doc-repair-p1", "02", false}, true},
		{"/p//shards/doc-repair-p1//02.md", writeDerivPlace{"/p/shards/doc-repair-p1", "02", false}, true},
		{"/shards/doc-repair-p1/02.md", writeDerivPlace{"/shards/doc-repair-p1", "02", false}, true},
		{"p/shards/doc-repair-p1/02.md", writeDerivPlace{"p/shards/doc-repair-p1", "02", false}, true},
		{"shards/doc-repair-p1/02.md", writeDerivPlace{}, false},
		{"/p/shards/doc-repair-p1/deep/02.md", writeDerivPlace{}, false},
		{"/p/shards/doc-repair-p1/./02.md", writeDerivPlace{}, false},
		{"/p/shards/doc-repair/02.md", writeDerivPlace{}, false},
		{"/p/Shards/doc-repair-p1/02.md", writeDerivPlace{}, false},
		{"/p/shards/doc-repair\u2010p1/02.md", writeDerivPlace{}, false},
		{"/p/shards/doc-repair-p1/02.md\u00a0", writeDerivPlace{}, false},
		{"/p/shards/doc-repair-p1/02.MD", writeDerivPlace{}, false},
		{"/p/doc.md", writeDerivPlace{}, false},
		{"doc.md", writeDerivPlace{}, false},
	} {
		if got, ok := writeDerivPlaceOf(c.path); got != c.want || ok != c.ok {
			t.Errorf("%q: %+v %v, want %+v %v", c.path, got, ok, c.want, c.ok)
		}
	}
}

// What exempts and what refuses read the byte beside a path in opposite ways.
func TestWriteDerivNamesAndUnder(t *testing.T) {
	for _, c := range []struct {
		command string
		want    bool
	}{
		{"wc -l plan/doc.md", true},
		{"wc -l ./plan/doc.md", true},
		{"wc -l <plan/doc.md", true},
		{"wc -l \"plan/doc.md\"|cat", true},
		{"wc -l\tplan/doc.md", true},
		{"wc -l x/plan/doc.md plan/doc.md", true},
		{"wc -l ../plan/doc.md", false},
		{"wc -l a./plan/doc.md", false},
		{"wc -l old/plan/doc.md", false},
		{"wc -l old-plan/doc.md", false},
		{"wc -l plan/doc.md.bak", false},
		{"wc -l plan/doc.md/x", false},
		{"wc -l plan/doc.md\u00e9", false},
		{"wc -l \u00e9plan/doc.md", false},
		{"wc -l plan/doc.md\u00a0", false},
		{"wc -l plan/doc.md\r", false},
		{"wc -l +plan/doc.md", false},
		{"wc -l plan/Doc.md", false},
		{"wc -l \uff50lan/doc.md", false},
	} {
		if got := writeDerivNames(c.command, "plan/doc.md"); got != c.want {
			t.Errorf("names %q: %v", c.command, got)
		}
	}
	if writeDerivNames("wc -l x", "") || writeDerivUnder("wc -l /x", "") {
		t.Error("an empty path is named")
	}
	for _, c := range []struct {
		command string
		want    bool
	}{
		{"cat plan/sections/2.md", true},
		{"cat ./plan/sections/2.md", true},
		{"grep --file=plan/sections/2.md x", true},
		{"cat \u00e9plan/sections/2.md", true},
		{"cat \u00a0plan/sections/2.md", true},
		{"cat +plan/sections/2.md", true},
		{"cat x/plan/sections/2.md plan/sections/2.md", true},
		{"cat x/plan/sections/2.md", false},
		{"cat ../plan/sections/2.md", false},
		{"cat plan/sections.bak/2.md", false},
		{"cat plan/Sections/2.md", false},
	} {
		if got := writeDerivUnder(c.command, "plan/sections"); got != c.want {
			t.Errorf("under %q: %v", c.command, got)
		}
	}
}

func TestWriteDerivReads(t *testing.T) {
	for _, c := range []struct {
		command string
		want    bool
	}{
		{"wc -l plan/doc.md", true},
		{"wc -l ./plan/doc.md", true},
		{"grep -c x plan/doc.md", true},
		{"grep -c -e x plan/doc.md", true},
		{"grep -cex plan/doc.md", true},
		{"grep --regexp=x plan/doc.md", true},
		{"grep --count x plan/doc.md | wc -l", true},
		{"cat plan/doc.md | grep x - other", true},
		{"sed -n 1p 'plan/doc.md'", true},
		{"sed -n 1p plan\\/doc.md", true},
		{"awk -F , '{print $1}' plan/doc.md", true},
		{"grep -f plan/doc.md other", true},
		{"wc -l -- plan/doc.md", true},
		{"wc -l plan/doc.md # note", true},
		{"wc -l plan/doc.md#x", false},
		{"grep plan/doc.md other", false},
		{"grep -c plan/doc.md", false},
		{"grep -e plan/doc.md other", false},
		{"grep x other # plan/doc.md", false},
		{"grep x other -m plan/doc.md", false},
		{"sed -f plan/doc.md other", false},
		{"echo plan/doc.md", false},
		{"ls plan/doc.md", false},
		{"find plan/doc.md", false},
		{"cat plan/doc.md | grep x other", false},
		{"cat plan/doc.md | ls", false},
		{"cat other | wc -l", false},
		{"git log plan/doc.md", false},
		{"grep --unknown x plan/doc.md", false},
		{"grep x plan/doc.md > out", false},
		{"grep x plan/doc.md; cat other", false},
		{"grep x plan/doc.md && true", false},
		{"grep x plan/doc.md || true", false},
		{"grep $x plan/doc.md", false},
		{"grep \"$(x)\" plan/doc.md", false},
		{"grep `x` plan/doc.md", false},
		{"grep $'x' plan/doc.md", false},
		{"grep 'x plan/doc.md", false},
		{"grep x plan/doc.md \\", false},
		{"cat plan/doc.md |", false},
		{"cat plan/doc.md -n -- ", true},
		{"cat\u00a0plan/doc.md", false},
		{"cat plan/doc.md\u00a0", false},
		{"cat plan/doc.md\r", false},
		{"cat plan/doc.md\u00e9", false},
		{"CAT plan/doc.md", false},
		{"c\u0430t plan/doc.md", false},
		{"cat plan/DOC.md", false},
		{"grep -\u00e9 x plan/doc.md", true},
		{"", false},
	} {
		if got := writeDerivReads(c.command, []string{"/r/plan/doc.md", "./plan/doc.md", ""}); got != c.want {
			t.Errorf("%q: %v", c.command, got)
		}
	}
}

func TestWriteDerivAnswer(t *testing.T) {
	const mask = "/t/d/mask.md"
	d := func(kind, why string) derive.Derivation {
		return derive.Derivation{Path: mask, Line: 7, Command: "wc -l x", Kind: kind, Why: why, Recorded: "1", Actual: "2"}
	}
	for _, c := range []struct {
		label    string
		rep      derive.Report
		feedback string // a piece of it; "" for none at all
	}{
		{"reproduces", derive.Report{Outcome: derive.OutcomeReproduce, Checked: 1, Derivations: []derive.Derivation{d(derive.KindReproduced, "")}}, ""},
		{"superseded", derive.Report{Outcome: derive.OutcomeReproduce, Derivations: []derive.Derivation{d(derive.KindSuperseded, "")}}, ""},
		{"stale", derive.Report{Outcome: derive.OutcomeStale, Failed: 1, Derivations: []derive.Derivation{d(derive.KindStale, "")}}, derive.RuleStale + ": plan/x.md:7: "},
		{"refused", derive.Report{Outcome: derive.OutcomeStale, Failed: 1, Derivations: []derive.Derivation{d(derive.KindRefused, "no")}}, derive.RuleRefused + ": plan/x.md:7: "},
		{"reads its input", derive.Report{Outcome: derive.OutcomeStale, Failed: 1, Derivations: []derive.Derivation{d(derive.KindReadsStdin, "")}}, derive.RuleReadsStdin + ": plan/x.md:7: "},
		{"never closed", derive.Report{Outcome: derive.OutcomeStale, Failed: 1, Grammar: []derive.GrammarFinding{{Path: mask, Line: 3, Text: "open"}}}, derive.RuleGrammar + ": plan/x.md:3: open"},
		{"unrun", derive.Report{Outcome: derive.OutcomeUnrun, Unrun: 1, Derivations: []derive.Derivation{d(derive.KindUnrun, "late")}}, "UNRUN: plan/x.md:7 did not run to completion (late)"},
		{"unrun beside stale", derive.Report{Outcome: derive.OutcomeUnrun, Unrun: 1, Failed: 1, Derivations: []derive.Derivation{d(derive.KindUnrun, "late"), d(derive.KindStale, "")}}, derive.RuleStale + ": plan/x.md:7: "},
	} {
		f := writeDerivAnswer(c.rep, mask, "plan/x.md")
		if (f == "") != (c.feedback == "") || !strings.Contains(f, c.feedback) {
			t.Errorf("%s: feedback %q, want %q in it", c.label, f, c.feedback)
		}
		if strings.Contains(f, mask) {
			t.Errorf("%s: the mask is named: %q", c.label, f)
		}
		if strings.Contains(f, "UNRUN") && strings.Contains(f, "is not backed") {
			t.Errorf("%s: an unrun block is called unbacked: %q", c.label, f)
		}
	}
}

// Edits given by name are read as edits given in a list are.
func TestWriteDerivWrittenNamedEdits(t *testing.T) {
	for input, want := range map[string]string{
		`{"a":{"new_string":"3"}}`:                             "3",
		`{"a":null,"b":{"new_string":"$ grep -c . data.txt"}}`: "$ grep -c . data.txt",
		`[{"new_string":"3"}]`:                                 "3",
	} {
		set := writeDerivSetOf(writeDerivWritten("", "", json.RawMessage(input)))
		if !set.has(want, false) {
			t.Errorf("%s: the line %q is not among what the call wrote", input, want)
		}
	}
	if set := writeDerivSetOf(writeDerivWritten("", "", json.RawMessage(`"3"`))); set.has("3", false) {
		t.Error("edits that are one string count as written text")
	}
}
