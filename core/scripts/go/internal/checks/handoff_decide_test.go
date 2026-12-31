package checks

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func handoffTokens(cites []handoffCite) string {
	var out []string
	for _, c := range cites {
		t := c.Token
		if c.Red {
			t = "red:" + t
		}
		if c.Bare {
			t = "bare:" + t
		}
		out = append(out, t)
	}
	return strings.Join(out, " ")
}

// A field is in doubt when it begins or ends with a blank outside ASCII or a byte that is not UTF-8, or when it holds
// such a byte and its last byte is A0.
func TestHandoffEdge(t *testing.T) {
	for _, r := range handoffWide {
		if w := string(r); !handoffEdge(w+"x") || !handoffEdge("x"+w) || handoffEdge("x"+w+"x") {
			t.Errorf("%U", r)
		}
		// The same blanks a capture's command line is judged by.
		if record.CaptureCommandLine("command:" + string(r) + "x") {
			t.Errorf("%U opens a command", r)
		}
	}
	for s, want := range map[string]bool{
		"\xa0x": true, "x\xff": true, "x\xe3\x80": true, "x\xffx": false, "": false, "x": false, " x ": false,
		"\u00e9": false, "x\ufffd": false, "\u200bx": false, "x\u0085": false,
		"x \xff \u00e0": true, "\xff\u4e20": true, "x \xff \u00e0 z": false, "x \xff \u00c5": false, "x \xff \u0105": false,
		"x \u00e0": false, "\u4e20": false, "\u00e0 \xff x": false,
	} {
		if handoffEdge(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}

// What is a cited capture, what is a red one, and the nearest spelling of each that is not.
func TestHandoffCites(t *testing.T) {
	for line, want := range map[string]string{
		"see `ev/a.txt`, ev/b.log. and (ev/c.out)":     "ev/a.txt ev/b.log ev/c.out",
		"ev/a.md ev/a.txtx ev/.txt ev/a.TXT ev/atxt":   "",
		"hook/out name/log":                            "",
		"ev/.../a.txt a.txt":                           "bare:a.txt",
		"x/requirements-dev.txt x/CMakeLists.txt":      "",
		"x/LICENSE.txt x/robots.txt x/constraints.txt": "",
		"x/MYLICENSE.txt":                              "x/MYLICENSE.txt",
		"RED run: ev/a.txt":                            "red:ev/a.txt",
		"mutation-RED ev/a.txt":                        "red:ev/a.txt",
		"PROVEN: ev/a.txt":                             "red:ev/a.txt",
		"REDO ev/a.txt":                                "ev/a.txt",
		"red ev/a.txt":                                 "ev/a.txt",
		"CO-S318-RED-AT-1 ev/a.txt":                    "ev/a.txt",
		"RED-AT ev/a.txt":                              "red:ev/a.txt",
		"\u00e9RED\u00a0ev/a.txt":                      "red:ev/a.txt",
		"ev/a\u00e9.txt ev/\u00e9/b.txt":               "/b.txt",
		"ev/a.txt\u00a0ev/b.txt":                       "ev/a.txt ev/b.txt",
	} {
		if got := handoffTokens(handoffCites([]string{line})); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	for name, want := range map[string]bool{
		"ev/a-red.txt": true, "ev/RED.txt": true, "ev/mut_1.log": true, "ev/x.mutation.out": true,
		"ev/reduce.txt": false, "red/a.txt": false, "ev/mutant.txt": false, "ev/a-r\u00e9d.txt": false,
	} {
		if handoffRedName(name) != want {
			t.Errorf("%s: red %v", name, !want)
		}
	}
}

func TestHandoffUnder(t *testing.T) {
	for p, want := range map[string]string{"a/b": "a/b", "./a//b": "a/b", "a/../b": "b", "a/./b/": "a/b", "../a": "", "a/../../b": "", ".": "", "": "", "a/..": ""} {
		got, ok := handoffUnder(p)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%q: %q %v, want %q", p, got, ok, want)
		}
	}
}

func TestHandoffGlobs(t *testing.T) {
	dirs := map[string]bool{"ev": true}
	line := []string{"`ev/s1-*` ev/** ev/{a,b}.txt other/x-* other/*.log, /api/{id} {ROOT}/x.py *.txt ev/a.txt"}
	want := []string{"ev/s1-*", "ev/{a,b}.txt", "other/*.log"}
	if got := handoffGlobs(line, dirs); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	names := []string{"ev/a.txt", "ev/b.txt", "ev/sub/c.txt", "ev/\u00e9.log", "ev/c-1.txt"}
	for g, want := range map[string]bool{
		"ev/*.txt": true, "ev/{a,b}.txt": true, "ev/{a,z}.txt": false, "ev/{a,}.txt": false, "ev/{}.txt": false,
		"ev/s*c.txt": true, "ev/*.log": false, "ev/*.out": false, "e*/a.txt": false, "./ev/*.txt": false,
		"ev/c-*.txt": true, "ev/a*a.txt": false, "ev/{a.txt": false, "ev/*b*.txt": true, "{ev/a,ev/b}.txt": true,
	} {
		if handoffGlobMatches(g, names) != want {
			t.Errorf("%s: matches %v", g, !want)
		}
	}
}

// Must-not 11: -k with an unquoted expression and a placeholder, on the command line of either program that writes
// a replay's capture, and their nearest misses.
func TestHandoffCommandLines(t *testing.T) {
	for _, tool := range []string{"pytest", "scripts/ai-dlc/" + "validate-mutation-red" + ".s" + "h", "scripts/ai-dlc/g" + "o/ai-dlc check mutation-red"} {
		for args, want := range map[string]int{
			"-k a or b": 1, "-q -k  a\tand b": 1, "-k a not b": 1,
			`-k "a or b"`: 0, "-k 'a or b'": 0, `-k a\ or\ b`: 0, "-k a": 0, "-k a orb c": 0, "-k a or": 0, "-ka or b": 0, "x-k a or b": 0,
			"-k\u00a0a or b": 0, "-k a\u00a0or b": 0,
		} {
			if got := handoffUnquoted([]string{"$ " + tool + " " + args}); got != want {
				t.Errorf("%s %s: line %d, want %d", tool, args, got, want)
			}
		}
		for args, want := range map[string]int{
			"<scratch>/x": 1, "<a> <b-c>": 2, "<redacted> <base-worktree>": 0, "<redacted-x>": 1,
			`\<scratch\>`: 0, "<a b>": 0, "<a1>": 0, "< x >": 0, "<\u00e9>": 0,
		} {
			if got := handoffPlaceholders([]string{"head: x", "$ " + tool + " " + args}); len(got) != want || want > 0 && got[0].Line != 2 {
				t.Errorf("%s %s: %v, want %d", tool, args, got, want)
			}
		}
	}
	if handoffUnquoted([]string{"command: pytest -k a or b"}) != 0 || len(handoffPlaceholders([]string{"command: <x>"})) != 0 {
		t.Error("a line not opening with a dollar is read")
	}
}

// Must-not 13: the block's bytes, written out here in full.
func TestHandoffBlockBytes(t *testing.T) {
	head := func(text string) record.Capture { c, _ := record.CaptureParse([]byte(text)); return c }
	got := strings.Join(handoffBlock([]handoffHead{
		{Path: "ev/a.txt", Head: head("$ pytest -q  \r\nhead: 0123456 (+dirty)\r\n")},
		{Path: "ev/b.txt", Head: head("$ echo `x`\nhead: abcdef0123\n"), Count: "== 3 passed, 1 failed =="},
		{Path: "ev/c.txt", Head: head("nothing\n")},
		{Path: "ev/d.txt", Head: head("mutation-red replay\n  head:   0123456\n")},
	}), "\n")
	want := "<!-- capture-heads: generated by validate-handoff-evidence" + "." + "sh --render-dar; do not edit -->\n" +
		"- `ev/a.txt` \u2014 head `0123456 (+dirty)` \u2014 `$ pytest -q`\n" +
		"- `ev/b.txt` \u2014 head `abcdef0123` \u2014 `` $ echo `x` `` \u2014 `== 3 passed, 1 failed ==`\n" +
		"- `ev/c.txt` \u2014 head (none) \u2014 command (none)\n" +
		"- `ev/d.txt` \u2014 head `0123456` \u2014 `mutation-red replay`\n" +
		"<!-- /capture-heads -->"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for text, want := range map[string]string{
		"1 passed\n 2 failed in 3s \r\nend\n": "2 failed in 3s", "12 passedX\n": "", "passed\n": "", "3 passed": "3 passed",
		"3\u00a0passed": "", "3 passed \u00a0 x": "3 passed \u00a0 x", "3 PASSED": "", "": "", "\u00e93 passed": "\u00e93 passed",
	} {
		if got, ok := handoffCount(text); got != want || !ok {
			t.Errorf("count of %q: %q %v, want %q", text, got, ok, want)
		}
	}
	for _, text := range []string{"\u00a03 passed", "3 passed\u3000", "\xa03 passed", "3 passed\xa0 \n", "3 passed\n4 failed\u2003\n"} {
		if got, ok := handoffCount(text); ok {
			t.Errorf("count of %q: %q is shown without a doubt", text, got)
		}
	}
}

// Must-not 13 and 14: which block is the same, stale, missing or one too many, and what a block hides.
func TestHandoffBlockJudge(t *testing.T) {
	body := "- `ev/a.txt` \u2014 head (none) \u2014 command (none)"
	render := []string{handoffBlockOpen, body, handoffBlockClose}
	empty := []string{handoffBlockOpen, handoffBlockClose}
	story := func(l ...string) []string { return append(append([]string{"# S"}, l...), "tail") }
	for _, c := range []struct {
		name   string
		story  []string
		render []string
		want   handoffBlockState
		hides  bool // the citation in the block's place is not read
	}{
		{"same", story(render...), render, handoffBlockSame, true},
		{"carriage returns", story(handoffBlockOpen+"\r", body+"\r", handoffBlockClose+"\r"), render, handoffBlockSame, true},
		{"one byte", story(handoffBlockOpen, body+" ", handoffBlockClose), render, handoffBlockStale, true},
		{"edited opener", story("<!-- capture-heads -->", body, handoffBlockClose), render, handoffBlockStale, true},
		{"line taken out", story(empty...), render, handoffBlockStale, true},
		{"line put in", story(handoffBlockOpen, body, body, handoffBlockClose), render, handoffBlockStale, true},
		{"never closed", story(handoffBlockOpen, body), render, handoffBlockStale, false},
		{"other opener", story("<!-- capture-headsX -->", body, handoffBlockClose), render, handoffBlockMissing, false},
		{"indented", story(" "+handoffBlockOpen, body, handoffBlockClose), render, handoffBlockMissing, false},
		{"fenced", story("```", handoffBlockOpen, body, handoffBlockClose, "```"), render, handoffBlockMissing, false},
		{"after a fence", story(append([]string{"```", "~~~", "```"}, render...)...), render, handoffBlockSame, true},
		{"twice", story(append(slices.Clone(render), render...)...), render, handoffBlockDuplicate, true},
		{"none owed", story("x"), empty, handoffBlockNone, true},
		{"none owed, one there", story(empty...), empty, handoffBlockSame, true},
	} {
		if got, why := handoffBlockJudge(c.story, c.render); got != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, got, why, c.want)
		}
		if got := len(handoffCites(handoffStrip(c.story))) == 0; got != c.hides {
			t.Errorf("%s: hides %v", c.name, got)
		}
		if last := handoffStrip(c.story); last[len(last)-1] != "tail" {
			t.Errorf("%s: the text after the block is lost: %q", c.name, last)
		}
	}
	if _, why := handoffBlockJudge(append(slices.Clone(render[:2]), "", ""), render); !strings.Contains(why, "line 3 of the block") {
		t.Errorf("open: %s", why)
	}
}

// Must-not 17's neighbour: a Dev Agent Record with nothing in it is none.
func TestHandoffRecord(t *testing.T) {
	const h = "## Dev Agent Record"
	for _, c := range []struct{ name, body, want string }{
		{"text", h + "\nBuilt it.", ""},
		{"text under a suffix", h + " (dev)\r\nBuilt it.\r", ""},
		{"no heading", "Built it.", "absent"},
		{"level three", "### Dev Agent Record\nBuilt it.", "absent"},
		{"fenced heading", "```\n" + h + "\n```\nBuilt it.", "absent"},
		{"nothing", h, "empty"},
		{"next section", h + "\n## Other\nBuilt it.", "empty"},
		{"next section, level one", h + "\n# Other\nBuilt it.", "empty"},
		{"subheading and text", h + "\n### Files\na.go", ""},
		{"subheadings", h + "\n### Files\n### Model", "empty"},
		{"subheading with a value", h + "\n### Model: opus", ""},
		{"subheading, value after a dash", h + "\n### Model \u2014 opus", ""},
		{"subheading, no real value", h + "\n### Model: {{x}}\n### M: TBD\n### M: -\n### X - see above\n### X: N/A.", "empty"},
		{"placeholders", h + "\nTBD\n- TODO\n* [TODO]\n{{agent}}\n- Model:\n**Date:**\n(populated during implementation)\n_To be filled by dev agent_", "empty"},
		{"label with a value", h + "\n- Model: opus", ""},
		{"a no-break space", h + "\n\u00a0", ""},
		{"comments", h + "\n<!-- a --> \n<!--\nBuilt it.\n-->", "empty"},
		{"text beside a comment", h + "\n<!-- a --> Built it.", ""},
		{"text after a comment", h + "\n<!--\nx --> Built it.", ""},
		{"table head", h + "\n| Field | Value |\n|---|---|\n| Model | |", "empty"},
		{"table row", h + "\n| Field | Value |\n|---|---|\n| Model | opus |", ""},
		{"fenced text", h + "\n```\nran it\n```", ""},
		{"fenced nothing", h + "\n```\nTODO\n```", "empty"},
		{"fence never closed", h + "\n```\nran it", "empty"},
		{"second section", h + "\n## A\n" + h + "\nBuilt it.", ""},
		{"lead", h + "\nlead (self-executed)", ""},
	} {
		if got := handoffRecord(strings.Split(c.body, "\n")); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHandoffRowCites(t *testing.T) {
	head := []string{"## Strategy Test IDs", "", "| Strategy id | Case | Kind | Resolves to |", "|---|---|---|---|"}
	read := func(rows ...string) string {
		cites, unclosed := handoffRowCites(append(slices.Clone(head), rows...))
		var out []string
		for _, c := range cites {
			out = append(out, c.ID+"/"+c.Case+"/"+c.Token)
		}
		return strings.Join(append(out, unclosed), " ")
	}
	for cell, want := range map[string]string{
		"`tests/a.py::t`": "S/c/tests/a.py ", "tests/a.py::t": "S/c/tests/a.py ", "see tests/a.py": "", "see `x y tests/a.py` or `b.py`": "S/c/tests/a.py S/c/b.py ",
		"`(tests/a.py:12-14).`": "S/c/tests/a.py ", "`tests/a.py...`": "", "`tests/a`": "", "`a b` | `t/c.py`": "S/c/t/c.py ", "`t/a.py` `t/a.py`": "S/c/t/a.py ",
		"`t/*.py`": "", "`t/\u00e9.py`": "", "'t/a.py'": "S/c/t/a.py ", "a.x\u00a0b.py": "",
	} {
		if got := read("| S | c | test | " + cell + " |"); got != want {
			t.Errorf("%s: %q, want %q", cell, got, want)
		}
	}
	if got := read("| S | | manual | `a.py` |", "| | | test | `b.py` |\r"); got != "-/-/b.py " {
		t.Errorf("kinds: %q", got)
	}
	if got := read("| S | c | test | a.py |", "", "| AC | Kind | Status | Note |", "|---|---|---|---|", "| 1 | 2 | test | b.py |"); got != "S/c/a.py " {
		t.Errorf("another table: %q", got)
	}
	if got := read("| S | c | test | a.py |", "", "| T | c | test | b.py |"); got != "S/c/a.py T/c/b.py " {
		t.Errorf("a parted table: %q", got)
	}
	if got := read("||", "|---|", "| S | c | test | a.py |"); got != "S/c/a.py " {
		t.Errorf("a line with no cell: %q", got)
	}
	if got := read("text", "| S | c | test | a.py |", "```", "|---|", "```", "| T | c | test | b.py |"); got != "S/c/a.py T/c/b.py " {
		t.Errorf("text between: %q", got)
	}
	if got := read("| S | c | test | a.py |", "```sh", "| T | c | test | b.py |"); got != "S/c/a.py ```sh" {
		t.Errorf("an open fence: %q", got)
	}
	names := []string{"t/a.py", "u/conf.toml"}
	for p, want := range map[string]string{
		"t/a.py": "", "t/b.py": "t/b.py is not tracked", "a.py": "", "b.py": "no path tracked", "self.x": "", "x.toml": "no path tracked",
	} {
		if got := handoffCiteLost(p, "0", names); (got == "") != (want == "") || !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}

func TestHandoffSmokeRead(t *testing.T) {
	got := handoffSmokeListed([]string{
		"`before/a.js`", "## Smoke Test Updates (dev)\r", "- `web/a.spec.js::t` and `web/b.spec.js:12`", "- Removed `web/c.js`; `x y/z`",
		"`/api/x` `K=a/b` `http://h/x` `web/*.js` `bare.js` plain/x.js", "```", "`web/fenced.js`", "```", "### Sub", "`web/d.js` was not touched, UNDELETED\u00e9", "## Next", "`after/a.js`",
	})
	want := []handoffListed{{"web/a.spec.js", false}, {"web/b.spec.js", false}, {"web/c.js", true}, {"web/d.js", false}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	for text, want := range map[string]string{
		"a: b\nconsumer_smoke_surface_file:  docs/x.txt \r\n": "docs/x.txt", "consumer_smoke_surface_file:\n": "", " consumer_smoke_surface_file: x": "none", "": "none",
	} {
		file, ok := handoffSurfaceDeclared(text)
		if !ok {
			file = "none"
		}
		if file != want {
			t.Errorf("%q: %q, want %q", text, file, want)
		}
	}
	for text, want := range map[string]bool{"# c\n None \r\n": true, "none\nweb/": false, "none.": false, "# none": false, "": false} {
		if _, none := handoffSurfaceSpecs(text); none != want {
			t.Errorf("%q: none %v", text, none)
		}
	}
	listed := []handoffListed{{"a/\u00e9.js", false}, {"a/b.js", false}}
	if got := handoffSmokeHit(listed, []string{"a/\u00e9.js", "a/c.js"}); got != "" {
		t.Errorf("hit %q", got)
	}
	if got := handoffSmokeHit(listed, []string{"a/c.js", "a/b.js"}); got != "a/b.js" {
		t.Errorf("hit %q", got)
	}
}

func TestHandoffNodeLost(t *testing.T) {
	src := "class A(B):\n    async  def test_a (self):\n\tdef test_b():\n# def test_c(:\ndef test_dd():\nclass E:\ndef\u00a0test_f():\n"
	for names, want := range map[string]string{
		"A": "", "A test_a": "", "test_b": "", "E": "", "A test_c": "test_c", "test_d": "test_d", "Z test_a": "Z", "test_f": "test_f", "a": "a",
	} {
		if got := handoffNodeLost(src, strings.Split(names, " ")); got != want {
			t.Errorf("%s: %q, want %q", names, got, want)
		}
	}
	// A byte that is not UTF-8 right after the parenthesis or the colon takes the definition away; later it does not.
	for src, want := range map[string]string{
		"def one(\xff": "one", "def one:\xff": "one", "class one:\xa0": "one", "def one(\xc3": "one", "def one (\xe3\x80)": "one",
		"def one(a\xff):": "", "def one(): # \xff": "", "def one( \xff": "", "def one(\u00e9):": "", "def one(\ufffd": "", "def one(\xff\ndef one():": "",
	} {
		if got := handoffNodeLost(src, []string{"one"}); got != want {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
	got := handoffNodes("`t/a.py::A::b` and x.py::c, t/a.py d.pyx::e")
	if len(got) != 2 || got[0].Path != "t/a.py" || !slices.Equal(got[0].Names, []string{"A", "b"}) || got[1].Text != "x.py::c" {
		t.Errorf("%v", got)
	}
}

// A replay writes a single quote in a dollar-quoted word as \047, and the pattern stops at a quote: on a line that opens
// as the replay's command line does it is read as the quote, so that line has the verdict the backslash-quote spelling has.
func TestHandoffReplayQuotes(t *testing.T) {
	const run = "$ " + mutateProgram + " " + MutateVerb + " "
	replay := func(args ...string) string { return "$ " + MutateCommand(args) }
	quoted := replay("\tpytest -k 'a or b' tests")
	bare := replay("\tpytest -k a or b tests")
	for _, c := range []struct {
		line string
		want int
	}{
		// A quoted expression inside one word, in both spellings, and behind a word that is not dollar-quoted.
		{quoted, 0},
		{run + `$'\tpytest -k \'a or b\' tests'`, 0},
		{replay("bash", "-c", "pytest -k 'a or b' caf\u00e9"), 0},
		{replay("it's", "\tpytest -k 'a or b' tests"), 0},
		{replay(`say"hi`, "\tpytest -k 'a or b' tests"), 0},
		{run + `$'a' $'x -k \047a or b\047'`, 0},
		{run + `-k $'x\011y' foo or bar`, 0},
		// An unquoted one is still refused, inside a word and outside.
		{bare, 1},
		{run + `bash -c $'pytest -k a or b'`, 1},
		{run + `-k a or b`, 1},
		{run + `$'a\011b' -k a or b`, 1},
		// A backslash and 047 are not a quote.
		{run + `$'\011pytest -k a\\047 or b'`, 1},
		// No word opens inside quotes, behind a backslash, or without an end.
		{run + `'a$' -k x\047 or b 'c'`, 1},
		{run + `"a$'" -k x\047 or b 'c'`, 1},
		{run + `\$' -k x\047 or b 'c'`, 1},
		{run + `$'a -k x\047 or b`, 1},
		{run + `'a$' -k foo or bar 'b'`, 1},
		{run + `$'a\047' -k x\047 or b`, 1},
		// On a line that does not open so, a quoted word that is no shell text passes nothing: the first row holds
		// its -k inside such a word.
		{`$ p $'\011pytest -k \047a or b\047'`, 0},
		{`$ echo 'x -k a or b'`, 0},
		{`$ echo "x -k a or b"`, 0},
		{`$ echo $'x -k a or b'`, 0},
		{`$ python -c 'x -k a or b'`, 0},
		{`$ echo 'x'-k a or b`, 0},
		{`$ echo x -k a or b`, 1},
		{`$ echo 'x' -k a or b`, 1},
		{`$ echo 'x -k a or b`, 1},
		// The word after a shell's -c, after eval or after ssh is shell text, and so is a command substitution in
		// double quotes. The shell's name may stand before other options.
		{`$ bash -e -c 'pytest -k a or b'`, 1},
		{`$ bash -o pipefail -c 'pytest -k a or b'`, 1},
		{`$ bash -ec 'pytest -k a or b'`, 1},
		{`$ env bash -c 'pytest -k a or b'`, 1},
		{`$ ssh host 'pytest -k a or b'`, 1},
		{`$ cd x && ssh h 'pytest -k a or b'`, 1},
		// Shell text is every quoted piece of its word and of the words after it in the same command, and nothing is masked
		// from a command substitution in double quotes on.
		{`$ echo "$(pytest "$DIR" -k a or b)"`, 1},
		{`$ bash -c 'pytest '"$X"' -k a or b'`, 1},
		{`$ bash -c pytest' -k a or b'`, 1},
		{`$ bash -c $"pytest -k a or b"`, 1},
		{`$ bash -c -e 'pytest -k a or b'`, 1},
		{`$ bash -c -- 'pytest -k a or b'`, 1},
		{`$ eval 'cd x;' 'pytest -k a or b'`, 1},
		{`$ bash -c ls; echo 'x -k a or b'`, 0},
		// The words before a parenthesis count again after it closes, and an option that is quoted is read as one.
		{`$ ssh $(cat host) 'pytest -k a or b'`, 1},
		{`$ eval $(cat env) 'pytest -k a or b'`, 1},
		{`$ eval $(printf %s 'pytest -k a or b')`, 1},
		{`$ eval $(cd x; printf %s 'pytest -k a or b')`, 1},
		{`$ ssh h $(echo 'x -k a or b')`, 1},
		{`$ (bash -c ls); echo 'x -k a or b'`, 0},
		{`$ bash '-c' 'pytest -k a or b'`, 1},
		// A redirection ends no command.
		{`$ ssh h 2>&1 'pytest -k a or b'`, 1},
		{`$ ssh h &>log 'pytest -k a or b'`, 1},
		{`$ bash -c ls && echo 'x -k a or b'`, 0},
		{`$ bash -c 'pytest -k a or b'`, 1},
		{`$ cd x;/bin/bash -lc 'pytest -k a or b'`, 1},
		{`$ sh -c $'pytest -k a or b'`, 1},
		{`$ eval 'pytest -k a or b'`, 1},
		{`$ echo "$(pytest -k a or b)"`, 1},
	} {
		lines := []string{c.line}
		if got := handoffUnquoted(lines); got != c.want {
			t.Errorf("%q: line %d, want %d", c.line, got, c.want)
		}
		if lines[0] != c.line {
			t.Errorf("%q: the line was changed to %q", c.line, lines[0])
		}
	}
	// The line is read so wherever it stands: a second replay in one file, a capture with carriage returns, and a command
	// on the last head line, whose replay header is cut off. Each passes, and its unquoted twin is refused.
	first := quoted + "\nmutation-red replay\n  head:       0123456\n"
	filler := strings.Repeat("x\n", record.CaptureHeadLines-1)
	for _, c := range []struct {
		text string
		want int
	}{
		{first + quoted + "\nmutation-red replay\n", 0},
		{first + bare + "\nmutation-red replay\n", 4},
		{quoted + "\r\nmutation-red replay\r\n", 0},
		{bare + "\r\nmutation-red replay\r\n", 1},
		{filler + quoted + "\nmutation-red replay\n", 0},
		{filler + bare + "\nmutation-red replay\n", record.CaptureHeadLines},
		{quoted + "\n$ p\nmutation-red replay\n", 0},
	} {
		head, ok := record.CaptureParseRaw([]byte(c.text))
		if got := handoffUnquoted(head.Lines); !ok || got != c.want {
			t.Errorf("%q: line %d (read %v), want %d", c.text, got, ok, c.want)
		}
	}
}
