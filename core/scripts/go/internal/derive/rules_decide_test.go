package derive

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// The tables are data: the row counts, the arity split, and no token both refused and carried.
func TestTablesAreWhole(t *testing.T) {
	if tables().bad != "" {
		t.Fatalf("the tables do not parse: %s", tables().bad)
	}
	if n := len(tableRows(optionRows)); n != 1119 {
		t.Errorf("option rows: %d", n)
	}
	if n := len(tableRows(endoptsRows)); n != 21 {
		t.Errorf("end-of-options rows: %d", n)
	}
	if n := len(tableRows(neverRows)); n != 53 {
		t.Errorf("never rows: %d", n)
	}
	count := map[string]int{}
	for _, a := range tables().arity {
		count[a]++
	}
	want := map[string]int{"none": 774, "required": 230, "optional": 112, "num": 3}
	if !reflect.DeepEqual(count, want) {
		t.Errorf("arity split %v, want %v", count, want)
	}
	for k := range tables().never {
		if _, both := tables().arity[k]; both {
			t.Errorf("%s is refused and carried", k)
		}
	}
	// A damaged table is said, never read as an empty one.
	if bad := parseTables("grep||-n|sometimes|x\n", "", "").bad; bad == "" {
		t.Error("an unknown arity parsed")
	}
	if bad := parseTables("grep||-n|none|x\n", "", "grep||-n|x\n").bad; bad == "" {
		t.Error("a token both carried and refused parsed")
	}
}

func walkOf(argv ...string) segWalk {
	return walkSegment(strings.Join(argv, " "), argv, false, func(string) bool { return false })
}

// The option walk, on words given as bash would build them.
func TestWalkSegment(t *testing.T) {
	cases := []struct {
		argv []string
		kind string
	}{
		{[]string{"grep", "-n", "x", "f"}, ""},
		{[]string{"grep", "-rn", "x", "f"}, ""},
		{[]string{"grep", "-c", "x", "f"}, ""},
		{[]string{"grep", "-A", "2", "x", "f"}, ""},
		{[]string{"grep", "-A2", "x", "f"}, ""},
		{[]string{"grep", "--after-context=2", "x", "f"}, ""},
		{[]string{"head", "-5", "f"}, ""},
		{[]string{"grep", "-5", "x", "f"}, kindUnlisted},
		{[]string{"grep", "--", "-x", "f"}, ""},
		{[]string{"grep", "--no-such-option", "x", "f"}, kindUnlisted},
		{[]string{"grep", "-nQ", "x", "f"}, kindUnlisted},
		{[]string{"rm", "f"}, kindBad},
		{[]string{"", "f"}, kindBad},
		{[]string{"git", "log", "--oneline", "-3"}, ""},
		{[]string{"git", "push"}, kindBadGit},
		{[]string{"git"}, kindBadGit},
		{[]string{"git", "-c", "a=b", "log"}, kindBadGit},
		{[]string{"git", "-C", "sub", "log"}, kindBadGit},
		{[]string{"git", "-C", "/abs", "log"}, kindBadGitDir},
		{[]string{"git", "-C", "a b", "log"}, kindBadGit},
		{[]string{"git", "-C", "a", "-C", "b", "log"}, kindBadGit},
		{[]string{"git", "diff", "--output=x"}, kindBadOpt},
		{[]string{"git", "grep", "-O", "x"}, kindBadOpt},
		{[]string{"sort", "-o", "out", "f"}, kindBadOpt},
		{[]string{"sort", "f"}, ""},
		{[]string{"find", ".", "-name", "x"}, ""},
		{[]string{"find", ".", "-delete"}, kindBadOpt},
		{[]string{"find", ".", "-exec", "rm", "{}", ";"}, kindBadOpt},
		{[]string{"uniq", "in", "out"}, kindBadOpt},
		{[]string{"uniq", "in"}, ""},
		{[]string{"awk", "{print $1}", "f"}, ""},
		{[]string{"awk", `{print > "x"}`, "f"}, kindBadOpt},
		{[]string{"awk", `$1 > 2 {print}`, "f"}, ""},
		{[]string{"awk", `{system("x")}`, "f"}, kindBadOpt},
		{[]string{"awk", "-f", "prog.awk", "f"}, kindBadOpt},
		{[]string{"sed", "-n", "1,3p", "f"}, ""},
		{[]string{"sed", "-i", "s/a/b/", "f"}, kindBadOpt},
		{[]string{"wc", "-l", "f"}, ""},
	}
	for _, tc := range cases {
		if got := walkOf(tc.argv...); got.Kind != tc.kind {
			t.Errorf("%q: kind %q (%s), want %q", tc.argv, got.Kind, got.Why, tc.kind)
		}
	}
	// `--` ends the options only for a command on the end-of-options list; for any other command a dash
	// word after it is still refused.
	if !tables().optEnds("grep", "") || tables().optEnds("head", "") {
		t.Fatal("the end-of-options list no longer holds grep and leaves out head; pick another pair")
	}
	if got := walkOf("head", "--", "-f"); got.Kind == "" && got.Nops == 1 && len(got.Notes) == 2 && got.Notes[0].Class == "end" {
		t.Errorf("head is not on the end-of-options list and its -- ended the options: %+v", got)
	}
	// What the walk read each word as.
	got := walkOf("grep", "-n", "-A", "2", "-e", "pat", "--", "-f", "file")
	want := []wordNote{{"opt", "-n", "-n"}, {"opt", "-A", "-A"}, {"val", "-A", "2"}, {"opt", "-e", "-e"}, {"val", "-e", "pat"}, {"end", "--", "--"}, {"operand", "", "-f"}, {"operand", "", "file"}}
	if !reflect.DeepEqual(got.Notes, want) {
		t.Errorf("notes %v, want %v", got.Notes, want)
	}
	if got.Cmd != "grep" || got.Nops != 2 || !reflect.DeepEqual(got.Opts, []string{"-n", "-A", "-e"}) || !reflect.DeepEqual(got.Vals, []string{"-A2", "-epat"}) {
		t.Errorf("walk %+v", got)
	}
	// A directory the caller vouches for is skipped, once.
	ok := walkSegment("", []string{"git", "-C", "sub", "log"}, false, func(d string) bool { return d == "sub" })
	if ok.Kind != "" || ok.Sub != "log" {
		t.Errorf("a vouched -C: %+v", ok)
	}
	// With all set, every word is read past the first refusal, which stays the first.
	all := walkSegment("", []string{"grep", "--bogus", "x", "f"}, true, nil)
	if all.Kind != kindUnlisted || all.Nops != 2 {
		t.Errorf("all: %+v", all)
	}
	for _, k := range []string{kindBad, kindBadGit, kindBadGitDir, kindBadOpt, kindUnlisted, kindParse} {
		if s := segRefusal(k, "x"); s == "" || strings.Contains(s, "\n") {
			t.Errorf("refusal of %s: %q", k, s)
		}
	}
}

// Sed's writing and running verbs are inside the script, where no option scan reaches. Each canary of the
// old header, and beside each a script that only reads.
func TestSedScripts(t *testing.T) {
	writes := []string{"w canary", "/a/w canary", "$w canary", "2!w canary", "/alpha/wp", "s/a/b/w canary", "s/a/b/gw canary",
		"1,3w canary", "1{w canary\n}", "W canary", "e date", "s/a/b/e", "1e date", "/x/{p;w out\n}", "s|a|b|w f", "y/a/b/;w f"}
	for _, s := range writes {
		if sedScriptsRefusal([]string{s}) == "" {
			t.Errorf("sed script %q is admitted", s)
		}
	}
	reads := []string{"p", "1,3p", "/w canary/p", "s/w/e/", "s/a/b/g", "s/a/b/gp", "$p", "2!p", "/alpha/p", "s|w|e|", "y/we/ab/", "/a/,/b/p", "1{p\n}", "5q", "s/a\\/w/b/", "s/x/\\w/", "/w/p", "/[w]/p", "s/[/]w/x/", "="}
	for _, s := range reads {
		if why := sedScriptsRefusal([]string{s}); why != "" {
			t.Errorf("sed script %q is refused: %s", s, why)
		}
	}
	// Through the walk: the first operand is the script; -e scripts are each read; -f is never admitted.
	for _, argv := range [][]string{
		{"sed", "-n", "w canary", "data.txt"}, {"sed", "s/a/b/w canary", "data.txt"}, {"sed", "-e", "p", "-e", "w canary", "data.txt"},
		{"sed", "-n", "-f", "evil.sed", "data.txt"}, {"sed", "-n", "--expression=w canary", "data.txt"}, {"sed", "-n", "-e", "p", "-e", "1,3w canary", "data.txt"},
	} {
		if got := walkOf(argv...); got.Kind == "" {
			t.Errorf("%q: admitted", argv)
		}
	}
	for _, argv := range [][]string{{"sed", "-n", "/w canary/p", "data.txt"}, {"sed", "-e", "p", "-e", "s/w/e/", "data.txt"}, {"sed", "-n", "2p", "w"}} {
		if got := walkOf(argv...); got.Kind != "" {
			t.Errorf("%q: refused (%s)", argv, got.Why)
		}
	}
}

func TestAwkPrograms(t *testing.T) {
	bad := []string{`{system("id")}`, `{print | "sh"}`, `{"date" | getline d}`, `{print > "f"}`, `{printf "x" >> "f"}`, "@\u3000include \"x\"", "@\u3000foo(1)", "@\u00a0load \"x\"", "@ include \"x\"", "@foo(1)"}
	for _, p := range bad {
		if awkProgramRefusal(p) == "" && walkOf("awk", p, "f").Kind == "" {
			t.Errorf("awk program %q is admitted", p)
		}
	}
	for _, p := range []string{`{print $1}`, `$3 > 2`, `NR==1{print "systematic"}`, `{n++} END{print n}`, `/getlines/`} {
		if got := walkOf("awk", p, "f"); got.Kind != "" {
			t.Errorf("awk program %q is refused: %s", p, got.Why)
		}
	}
}

// One table drives the reader a hook calls and the pairs the check judges.
var blockCases = []struct {
	name   string
	text   string
	blocks []Block
}{
	{"one pair", "a\n```derived\n$ wc -l f\n 3 f\n```\n", []Block{{Open: 2, Close: 5, Pairs: []Pair{{3, "wc -l f", 4, 4}}}}},
	{"two pairs, the first records nothing", "```derived\n$ a\n$ b\nx\ny\n```\n", []Block{{Open: 1, Close: 6, Pairs: []Pair{{2, "a", 0, 0}, {3, "b", 4, 5}}}}},
	{"indented under a list item", "- x\n  ```derived\n  $ a\n  out\n  ```\n", []Block{{Open: 2, Indent: "  ", Close: 5, Pairs: []Pair{{3, "a", 4, 4}}}}},
	{"an output line indented deeper that opens with $", "  ```derived\n  $ a\n    $ not\n  ```\n", []Block{{Open: 1, Indent: "  ", Close: 4, Pairs: []Pair{{2, "a", 3, 3}}}}},
	{"a text fence is no block", "```text\n$ a\n```\n$ b\n", nil},
	{"an opener with more on its line is no block", "```derived x\n$ a\n```\n", nil},
	{"trailing blanks after the word", "```derived \t\n$ a\n```\n", []Block{{Open: 1, Close: 3, Pairs: []Pair{{2, "a", 0, 0}}}}},
	{"a bare $ line is no pair and ends the one above", "```derived\n$ a\n1\n$ \n2\n```\n", []Block{{Open: 1, Close: 6, Pairs: []Pair{{2, "a", 3, 3}}}}},
	{"never closed: the last command is not a pair", "```derived\n$ a\n1\n$ b\n2\n", []Block{{Open: 1, Pairs: []Pair{{2, "a", 3, 3}}}}},
	{"never closed, no command", "x\n```derived\n", []Block{{Open: 2}}},
	{"a closer of any fence closes it", "```derived\n$ a\n```text\n$ b\n```\n", []Block{{Open: 1, Close: 3, Pairs: []Pair{{2, "a", 0, 0}}}}},
	{"two blocks", "```derived\n$ a\n```\n```derived\n$ b\n```\n", []Block{{Open: 1, Close: 3, Pairs: []Pair{{2, "a", 0, 0}}}, {Open: 4, Close: 6, Pairs: []Pair{{5, "b", 0, 0}}}}},
	{"a CRLF opener opens nothing", "```derived\r\n$ a\r\n```\r\n", []Block{{Open: 1, CRLF: true}}},
	{"no final newline", "```derived\n$ a\n1\n```", []Block{{Open: 1, Close: 4, Pairs: []Pair{{2, "a", 3, 3}}}}},
	{"a tab indent", "\t```derived\n\t$ a\n\t1\n\t```\n", []Block{{Open: 1, Indent: "\t", Close: 4, Pairs: []Pair{{2, "a", 3, 3}}}}},
	{"empty", "", nil},
}

func TestBlocks(t *testing.T) {
	for _, tc := range blockCases {
		if got := Blocks([]byte(tc.text)); !reflect.DeepEqual(got, tc.blocks) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, tc.blocks)
		}
	}
	// The recorded output sheds the block's indent and no more: `wc -l` opens with spaces.
	blocks, lines := walkBlocks("```derived\n$ wc -l f\n       3 f\n```\n  ```derived\n  $ a\n    deep\n  ```\n")
	if got := recorded(lines, blocks[0].Indent, blocks[0].Pairs[0]); !reflect.DeepEqual(got, []string{"       3 f"}) {
		t.Errorf("unindented block: %q", got)
	}
	if got := recorded(lines, blocks[1].Indent, blocks[1].Pairs[0]); !reflect.DeepEqual(got, []string{"  deep"}) {
		t.Errorf("indented block: %q", got)
	}
}

// Both sides lose trailing white space and empty lines, and nothing else.
func TestNormAndRender(t *testing.T) {
	got := normLines([]string{"a  ", "", " \t", "  b", "c\r", "d\u00a0"}, false)
	if want := []string{"a", "  b", "c", "d\u00a0"}; !reflect.DeepEqual(got, want) {
		t.Errorf("normLines %q, want %q", got, want)
	}
	if got := normLines([]string{"d\u00a0", "e\u3000 ", "\u00a0", "f\u0085"}, true); !reflect.DeepEqual(got, []string{"d", "e", "f\u0085"}) {
		t.Errorf("normLines in UTF-8: %q", got)
	}
	if got := normLines([]string{"d\u00a0", "\u00a0"}, false); !reflect.DeepEqual(got, []string{"d\u00a0", "\u00a0"}) {
		t.Errorf("normLines in bytes: %q", got)
	}
	if !sameLines(normLines([]string{"x ", ""}, false), normLines([]string{"x"}, true)) || sameLines([]string{"x"}, []string{" x"}) || sameLines([]string{"x"}, []string{"x", "y"}) {
		t.Error("sameLines")
	}
	long := strings.Repeat("é", 200)
	if got := Render160([]string{long}, true); got != strings.Repeat("é", 160) {
		t.Errorf("160 characters: %d bytes", len(got))
	}
	if got := Render160([]string{long}, false); len(got) != 160 {
		t.Errorf("160 bytes: %d", len(got))
	}
	if got := Render160([]string{"a", "b"}, true); got != "a/b" {
		t.Errorf("joined: %q", got)
	}
	if got := Render160([]string{strings.Repeat("x", 159), "yz"}, true); got != strings.Repeat("x", 159)+"/" {
		t.Errorf("the cut counts the slash: %q", got[150:])
	}
	if got := Render160([]string{"\xff" + strings.Repeat("a", 200)}, true); len(got) != 160 {
		t.Errorf("a byte that is no character is one column: %d", len(got))
	}
}

func TestRecordsAndSupersession(t *testing.T) {
	for _, tc := range []struct {
		parent, name string
		want         bool
	}{
		{"s12", "story-adversarial-p1.md", true}, {"s12", "x-repair-p12.md", true}, {"s12", "requirements-elicitation.md", true},
		{"s12", "requirements-party-repair.md", true}, {"s12", "requirements-elicitation-repair.md", true},
		{"s12", "story.md", false}, {"s12", "x-repair-p.md", false}, {"s12x", "x-repair-p1.md", false}, {"docs", "x-repair-p1.md", false},
		{"s12", "x-repair-p1.md.bak", false},
	} {
		if got := isRecord(tc.parent, tc.name); got != tc.want {
			t.Errorf("isRecord(%s, %s) = %v", tc.parent, tc.name, got)
		}
	}
	pairs := []Pair{{Line: 2, Command: "a"}, {Line: 5, Command: "b"}, {Line: 9, Command: "a"}}
	if got := superseded(pairs, pairs); !reflect.DeepEqual(got, map[int]int{2: 9}) {
		t.Errorf("superseded %v", got)
	}
	// A masked copy holding the first only is still superseded by the real file's later one.
	if got := superseded(pairs[:1], pairs); !reflect.DeepEqual(got, map[int]int{2: 9}) {
		t.Errorf("masked: %v", got)
	}
	if !carries(pairs, pairs[:2]) || carries(pairs, []Pair{{Line: 3, Command: "a"}}) || carries(pairs, []Pair{{Line: 2, Command: "b"}}) {
		t.Error("carries")
	}
}

func TestShiftRules(t *testing.T) {
	w := func(argv ...string) segWalk { return walkSegment(strings.Join(argv, " "), argv, false, nil) }
	forms := []struct {
		walks []segWalk
		form  string
	}{
		{[]segWalk{w("grep", "-n", "x", "f")}, shiftPlain},
		{[]segWalk{w("grep", "-rn", "x", "d")}, shiftPlain},
		{[]segWalk{w("git", "grep", "-n", "x")}, shiftPlain},
		{[]segWalk{w("grep", "--line-number", "x", "f")}, shiftPlain},
		{[]segWalk{w("grep", "-n", "-A", "2", "x", "f")}, shiftContext},
		{[]segWalk{w("grep", "-n", "x", "f"), w("cut", "-d:", "-f1")}, shiftCut},
		{[]segWalk{w("grep", "-n", "x", "f"), w("cut", "-f1", "-d:")}, shiftCut},
		{[]segWalk{w("sed", "-n", "3,5p", "f")}, shiftLines},
		{[]segWalk{w("sed", "-n", "3p", "f")}, shiftLines},
		{[]segWalk{w("grep", "x", "f")}, ""},
		{[]segWalk{w("grep", "-e", "-n", "f")}, ""},
		{[]segWalk{w("grep", "--", "-n", "f")}, ""},
		{[]segWalk{w("grep", "-nc", "x", "f")}, ""},
		{[]segWalk{w("grep", "-n", "--color", "x", "f")}, ""},
		{[]segWalk{w("grep", "-nh", "-A", "1", "x", "f")}, ""},
		{[]segWalk{w("grep", "-n", "-A", "1", "x", "f"), w("cut", "-d:", "-f1")}, ""},
		{[]segWalk{w("grep", "-n", "x", "f"), w("cut", "-d:", "-f2")}, ""},
		{[]segWalk{w("grep", "-n", "x", "f"), w("cut", "-d:", "-f1", "g")}, ""},
		{[]segWalk{w("grep", "-n", "x", "f"), w("wc", "-l")}, ""},
		{[]segWalk{w("grep", "-n", "x", "f"), w("cut", "-d:", "-f1"), w("sort")}, ""},
		{[]segWalk{w("sed", "-n", "3,5p", "f*")}, ""},
		{[]segWalk{w("sed", "-n", "/x/p", "f")}, ""},
		{[]segWalk{w("sed", "3,5p", "f")}, ""},
		{[]segWalk{w("wc", "-l", "f")}, ""},
	}
	for _, tc := range forms {
		got, ok := shiftForm(tc.walks)
		if ok != (tc.form != "") || got.Form != tc.form {
			t.Errorf("shiftForm(%q) = %q %v, want %q", tc.walks[0].Seg, got.Form, ok, tc.form)
		}
	}
	if got, _ := shiftForm(forms[7].walks); got.File != "f" || got.From != 3 || got.Want != 3 {
		t.Errorf("line range: %+v", got)
	}
	strips := []struct {
		form string
		in   []string
		out  []string
	}{
		{shiftPlain, []string{"12:alpha", "f.md:3:beta:9:x"}, []string{"alpha", "f.md:beta:9:x"}},
		{shiftPlain, []string{"alpha"}, nil},
		{shiftPlain, nil, nil},
		{shiftContext, []string{"3-before", "4:hit", "--", "9:hit"}, []string{"-before", ":hit", "--", ":hit"}},
		{shiftContext, []string{"f.md-3-before"}, nil},
		{shiftCut, []string{"7:x"}, []string{"x"}},
	}
	for _, tc := range strips {
		got, ok := shiftStrip(tc.form, tc.in)
		if ok != (tc.out != nil) || !reflect.DeepEqual(got, tc.out) {
			t.Errorf("shiftStrip(%s, %q) = %q %v", tc.form, tc.in, got, ok)
		}
	}
	long := strings.Repeat("y", 200)
	rows := []record.OwedRow{
		{Kind: record.OwedKindShifted, Key: "d/a.md:4", Command: "grep -n x f", Recorded: "aa", Actual: "t1"},
		{Kind: record.OwedKindShifted, Key: "d/a.md:9", Command: "grep -n x f", Recorded: "aa", Actual: "t2"},
		{Kind: record.OwedKindShifted, Key: "d/a.md:9", Command: "grep -n x f", Recorded: "bb", Actual: "t3"},
		{Kind: record.OwedKindShifted, Key: "d/b.md:9", Command: "grep -n x f", Recorded: "aa", Actual: "t4"},
		{Kind: record.OwedKindOwed, Key: "d/a.md:4", Command: "grep -n x f", Recorded: "1:x/2:x"},
		{Kind: record.OwedKindOwed, Key: "d/a.md:4", Command: "grep -n y f", Recorded: long[:160]},
		{Kind: record.OwedKindRepointed, Key: "d/a.md:4", NewKey: "d/a.md:5", Command: "grep -n x f"},
	}
	if s, o := shiftRows(rows, "d/a.md", "grep -n x f", "aa", "1:x/2:x"); s != "t2" || !o {
		t.Errorf("the latest row for the file, the command and the output: %q %v", s, o)
	}
	if s, o := shiftRows(rows, "d/a.md", "grep -n x f", "cc", "other"); s != "" || o {
		t.Errorf("another output: %q %v", s, o)
	}
	if s, o := shiftRows(rows, "d/c.md", "grep -n x f", "aa", "1:x/2:x"); s != "" || o {
		t.Errorf("another file: %q %v", s, o)
	}
	if _, o := shiftRows(rows, "d/a.md", "grep -n y f", "zz", long); !o {
		t.Error("a row cut at 160 columns does not witness the longer output")
	}
	if _, o := shiftRows(rows, "d/a.md", "grep -n x f", "zz", "1:x/2:x/3:x"); o {
		t.Error("a short row witnesses an output it only opens")
	}
	file := []string{"a", "b", "c", "a", "b", "d"}
	if !standsOnce([]string{"b", "c"}, file) || standsOnce([]string{"a", "b"}, file) || standsOnce([]string{"c", "b"}, file) || standsOnce(nil, file) || standsOnce([]string{"d", "e"}, file) {
		t.Error("standsOnce")
	}
	carried := []struct {
		diff     string
		from, to int
		want     bool
	}{
		{"2a3,4\n> x\n> y\n", 5, 7, true},
		{"5a6\n> x\n", 5, 7, false},
		{"7a8\n> x\n", 5, 7, true},
		{"4a5\n> x\n", 5, 7, true},
		{"6d5\n< x\n", 5, 7, false},
		{"1,4c1,2\n< a\n---\n> b\n", 5, 7, true},
		{"3,5c3\n< a\n", 5, 7, false},
		{"8,9d7\n< a\n", 5, 7, true},
		{"", 5, 7, false},
		{"2a3\n> x\n6c7\n< a\n---\n> b\n", 5, 7, false},
	}
	for _, tc := range carried {
		if got := shiftCarried(tc.diff, tc.from, tc.to); got != tc.want {
			t.Errorf("shiftCarried(%q) = %v", tc.diff, got)
		}
	}
}
