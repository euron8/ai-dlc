package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Each table holds the plain control beside the rows whose wide byte or letter decides.

func TestM1bSeparators(t *testing.T) {
	for _, c := range []struct {
		sep  string
		awk  bool // a field separator
		size int  // bytes read as white space
	}{
		{" ", true, 1}, {"\t", true, 1}, {"\r", false, 1}, {"\v", false, 1}, {"\f", false, 1},
		{"\u0085", false, 0}, {"\u00a0", false, 2}, {"\u2003", false, 3}, {"x", false, 0},
	} {
		if _, _, ok := pendingParse([]byte("12" + c.sep + "34\n")); ok != c.awk {
			t.Errorf("a marker split by %q: read %v", c.sep, ok)
		}
		want := ""
		if c.awk {
			want = "ab12"
		}
		if got := provenanceNewest([]byte("t" + c.sep + "ab12\n")); got != want {
			t.Errorf("a store line split by %q: %q", c.sep, got)
		}
		want = "a.md" + c.sep + "z"
		if c.awk {
			want = "a.md"
		}
		if got := snapshotPosBase("a.md" + c.sep + "z"); got != want {
			t.Errorf("a position split by %q: %q", c.sep, got)
		}
		if got := m1bHasSpace("a" + c.sep + "b"); got != (c.size > 0) {
			t.Errorf("a name holding %q: white space %v", c.sep, got)
		}
		if got := snapshotOpensHash(c.sep + "# x"); got != (c.size > 0) {
			t.Errorf("a text led by %q and then '#': %v", c.sep, got)
		}
		if got := m1bSpaceAt(c.sep, true); got != c.size {
			t.Errorf("%q takes %d bytes", c.sep, got)
		}
		doc := SnapshotParse([]byte("## Pipeline Position\n" + c.sep + "- current_step_file: a.md\n"))
		if got, want := SnapshotStepFile(doc).Bullets == 1, base.IsSpaceC(c.sep[0]); got != want {
			t.Errorf("a bullet led by %q: counted %v", c.sep, got)
		}
		if got := snapshotCountedPos(c.sep+"- current_step: a.md", base.Blanks); got != c.awk {
			t.Errorf("a bullet led by %q, as the update counts it: %v", c.sep, got)
		}
		// Read beside its counterpart, not run: the heading the gate operation wrote under.
		field, _ := snapshotGateLines("g", "2030-01-02T03:04:05Z", "n")
		doc = SnapshotParse([]byte("## " + c.sep + "Pipeline Position\n" + field + "\n"))
		if got, want := SnapshotGateRecorded(doc, "g", "2030-01-02T03:04:05Z", "n"), base.IsSpaceC(c.sep[0]); got != want {
			t.Errorf("a heading with %q before its text: recorded %v", c.sep, got)
		}
	}
	// A name is read with the spaces of either locale.
	for text, want := range map[string]bool{"a\xa0b": true, "\u00a0\xff": true, "a\xffb": false, "a\x85b": false, "a \xff": true, "a\tb": true, "ab": false} {
		if got := m1bHasSpace(text); got != want {
			t.Errorf("%q: white space %v", text, got)
		}
	}
	// The program's own words: a name stays on the marker's one line.
	if got := provenanceWord("a b\tc\u00a0d\x7f"); got != "a_b_c\u00a0d_" {
		t.Errorf("%q", got)
	}
}

func TestM1bLetterCase(t *testing.T) {
	const head = "## Pipeline Position\n"
	for _, c := range []struct {
		line    string
		bullets int
	}{
		{"- prior current_step_file: a.md", 0},
		{"- PRIOR current_step_file: a.md", 0},
		{"- prİor current_step_file: a.md", 1},
		{"- ſuperseded current_step_file: a.md", 1},
		{"- Current_Step_File: a.md", 1},
		{"- current_step_fİle: a.md", 0},
		{"- current_ſtep_file: a.md", 0},
		{"- current.step-file: a.md", 1},
		{"- currentéstep_file: a.md", 0}, // two bytes between the words
	} {
		if got := SnapshotStepFile(SnapshotParse([]byte(head + c.line + "\n"))).Bullets; got != c.bullets {
			t.Errorf("%q: %d bullets", c.line, got)
		}
	}
	for line, want := range map[string]string{"- GIT_Branch: x": "x", "- gİt_branch: x": "", "- fİnalized_branch: x": "", "- finalized_branch: x": "x"} {
		if got := SnapshotBranchValue(line); got != want {
			t.Errorf("%q: branch %q", line, got)
		}
	}
	for name, whole := range map[string]bool{"x.GIF": false, "x.gİf": true, "x.gıf": true, "x.İpynb": true, "x.ipynb": false} {
		if got := protectedCore("").WholeRead(".claude/rules/" + name); got != whole {
			t.Errorf("%s: whole %v", name, got)
		}
	}
}

func TestM1bGlob(t *testing.T) {
	for _, c := range []struct {
		pattern, text    string
		protect, exclude bool
	}{
		{"a?c", "abc", true, true},
		{"a?c", "aéc", true, false},
		{"a??c", "aéc", true, false},
		{"a???c", "aéc", false, false},
		{"a*c", "aéc", true, true},
		{"aéc", "aéc", true, true},
		{`a\éc`, "aéc", true, true},
		{"aéc", "aÉc", false, false},
		{"a\xffc", "a\xfec", false, false},
		{"a[!b]c", "aéc", true, false},
		{"a[é]c", "aéc", true, false},
		{"a[é]c", "abc", true, false},
		{"a[é]d", "abc", false, false},
		{"a[[:alpha:]]c", "aéc", true, false},
		{"a[[:space:]]c", "a\rc", true, true},
		{"a[[:space:]]c", "a\u00a0c", true, false},
		{"a[[:blank:]]c", "a\tc", true, true},
		{"a[[:blank:]]c", "a\rc", false, false},
		{"a[[:xdigit:]]c", "aFc", true, true},
		{"a[[:xdigit:]]c", "aGc", false, false},
		{"a[[:cntrl:]]c", "a\x01c", true, true},
		{"a[[:print:]]c", "a c", true, true},
		{"a[[:graph:]]c", "a c", false, false},
		{"a[[:graph:]]c", "a-c", true, true},
	} {
		if got := protectedGlob(c.pattern, c.text); got != c.protect {
			t.Errorf("%q against %q, protecting: %v", c.pattern, c.text, got)
		}
		if got := protectedAny([]string{c.pattern}, c.text); got != c.exclude {
			t.Errorf("%q against %q, excluding: %v", c.pattern, c.text, got)
		}
	}
}

// A reader that looks for one witnessing row keeps a row whose bytes are not UTF-8; the whole record refuses it.
func TestM1bOwedBytes(t *testing.T) {
	const good, odd = "OWED\ta.md:1\tc\t3\t4\tr\tl\n", "OWED\ta.md:1\tc\t3\xff\t4\tr\tl\n"
	if rows, err := OwedParse(good); err != nil || len(rows) != 1 {
		t.Errorf("%v %v", rows, err)
	}
	if rows, err := OwedParse(good + odd); err == nil || rows != nil {
		t.Errorf("%v %v", rows, err)
	}
	if rows := OwedParseLoose(good + odd); len(rows) != 2 {
		t.Errorf("%v", rows)
	}
}

func TestM1bLetterRange(t *testing.T) {
	for _, c := range []struct {
		pattern, text    string
		protect, exclude bool
	}{
		{"a[a-z]c", "abc", true, true},
		{"a[a-z]c", "aGc", true, false},
		{"a[a-z]c", "aZc", true, false},
		{"a[A-Z]c", "aGc", true, true},
		{"a[A-Z]c", "agc", true, false},
		{"a[A-F]c", "afc", true, false},
		{"a[A-F]c", "agc", false, false},
		{"a[a-Z]c", "agc", true, false},
		{"a[a-Z]c", "aGc", true, false},
		{"a[A-z]c", "a_c", true, false},
		{"a[!a-z]c", "a7c", true, true},
		{"a[!a-z]c", "abc", false, false},
		{"a[!a-z]c", "aGc", true, false},
		{"a[!A-F]c", "agc", true, true},
		{"a[!A-F]c", "afc", true, false},
		{"a[a-z]c", "a7c", false, false},
		{"a[0-9a-z]c", "a7c", true, true},
		{"a[0-9]c", "aGc", false, false},
		{"a[!0-9]c", "aGc", true, true},
		// Where the readings of a pattern differ, it protects in either reading.
		{"a[0-Z]c", "aGc", true, false},
		{"a[0-Z]c", "agc", true, false},
		{"a[0-z]c", "a-c", true, false},
		{"a[_-z]c", "aGc", true, false},
		{"a[ -~]c", "abc", true, false},
		{"a[0-Z]c", "a\x01c", false, false},
		{"a[!0-Z]c", "aGc", true, false},
		{"a[!_-z]c", "aGc", true, false},
		{"a[!0-Z]c", "a\x01c", true, false},
		{"a[x0-Z]c", "axc", true, true}, // the x beside the range counts by itself
		{"a[!x0-Z]c", "axc", false, false},
		{"a[2-4]c", "a3c", true, true},
		{"a[2-4]c", "a5c", false, false},
		{"a[!2-4]c", "a5c", true, true},
		{"a[bg]c", "aGc", false, false}, // letters named one by one are no range
		{"[][:nope:]]", "]", true, false},
		{"[0-9[:nope:]]", "1", true, false},
		{"[[:nope:]]", "1", true, false},
		{"[[:nope:]]", "n]", true, false},
		{"a[[:nope:]", "an", true, false},
		{"docs/[![:nope:]]*.md", "docs/plan.md", true, false},
		{"docs/[[.p.]]lan.md", "docs/plan.md", true, false},
		{"docs/[[=p=]]lan.md", "docs/plan.md", true, false},
		{"docs/[![.q]lan.md", "docs/plan.md", true, false},
		{"docs/[.q]lan.md", "docs/qlan.md", true, true}, // a dot in a set is a dot
		{"docs/[.q]lan.md", "docs/plan.md", false, false},
		{"docs/[:q]lan.md", "docs/:lan.md", true, true},
		{"docs/\\[[.q]lan.md", "docs/[.lan.md", true, true}, // an escaped bracket opens no set
		{"[![:alpha]", "[", true, false},
		{"[ [:alpha]", "[", true, false},
		{"[a-k[:alpha]", "k", true, false},
		{"docs/[p0-[:alpha:]]lan.md", "docs/plan.md", true, false},
		{"docs/[pa-[:digit:]]lan.md", "docs/plan.md", true, false},
		{"docs/[0-9_-[:alpha:]]*.md", "docs/3-x.md", true, false},
		{"docs/[_[!0-[:digit:]lan.md", "docs/_lan.md", true, false},
		{"docs/[a-", "docs/[a-", true, false},
		{"docs/*[a-", "docs/x[a-", true, false},
		{"[a", "[a", true, true},
		{"[\\\x7f", "[\\\x7f", true, false},
		{"a[\\\x01", "a[\\\x01", true, false},
		{"a\\", "a\\", true, false},
		{"\\", "\\", true, false},
		{"a[[:alpha:]]c", "abc", true, true}, // a class of that name is sure
		{"a[[:alpha:]]c", "a1c", false, false},
		{"a\\bc", "abc", true, true},
	} {
		if got := protectedGlob(c.pattern, c.text); got != c.protect {
			t.Errorf("%q against %q, protecting: %v", c.pattern, c.text, got)
		}
		if got := protectedAny([]string{c.pattern}, c.text); got != c.exclude {
			t.Errorf("%q against %q, excluding: %v", c.pattern, c.text, got)
		}
	}
}

// A NUL byte gives the answer that refuses: no step file name, and a path that is protected and excluded by nothing.
func TestM1bNUL(t *testing.T) {
	const head = "## Pipeline Position\n"
	for text, want := range map[string]string{
		head + "- current_step_file: plan.md\n":           "plan.md",
		head + "- current\x00step_file: plan.md\n":        "",
		head + "- \x00current_step_file: plan.md\n":       "",
		head + "- current_step_file: plan.md\nx \x00 y\n": "",
	} {
		if r := SnapshotStepFile(SnapshotParse([]byte(text))); r.Name != want {
			t.Errorf("%q: %q, want %q", text, r.Name, want)
		}
	}
	core := ProtectedSet{Root: "/p", Patterns: []string{"docs/*"}, Excludes: []string{"docs/old/*", "tmp?/*"}}
	for _, c := range []struct {
		path                string
		protected, excluded bool
	}{
		{"docs/a.md", true, false},
		{"docs/old/a.md", false, true},
		{"src/a.md", false, false},
		{"tmp1/a.md", false, true},
		{"do\x00cs/a.md", true, false},
		{"docs/old/a\x00.md", true, false},
		{"tmp\x00/a.md", true, false},
		{"/q/do\x00cs/old/docs/old/a.md", true, false},
	} {
		if p, x := core.Protected(c.path), core.Excluded(c.path); p != c.protected || x != c.excluded {
			t.Errorf("%q: protected %v excluded %v", c.path, p, x)
		}
	}
	for data, bad := range map[string]bool{
		`{"protected_paths":["lib/*"]}`:            false,
		`{"protected_paths":["lib/\u0000*"]}`:      true,
		`{"excluded_paths":["docs/\u0000keep/*"]}`: true,
	} {
		if s := protectedExtend(core, "f", []byte(data)); (s.BadFile != "") != bad || s.Protected("src/a.md") != bad {
			t.Errorf("%s: bad file %q", data, s.BadFile)
		}
	}
}

// A root directory name is read as the words between its blanks.
func TestM1bRootWords(t *testing.T) {
	for _, c := range []struct {
		pattern, exclude, path string
		protected, excluded    bool
	}{
		{"my docs/plan.md", "my docs/drafts/*", "my docs/plan.md", true, false},
		{"my docs/plan.md", "my docs/drafts/*", "/other/my docs/drafts/a.md", false, false},
		{"my docs/plan.md", "my docs/drafts/*", "/p/my docs/drafts/a.md", false, true},
		{"mydocs/plan.md", "mydocs/drafts/*", "/other/mydocs/drafts/a.md", false, true},
		{"a b/a b/x", "", "a b/a b/x", true, false},
		{"a\tb/a\tb/x", "", "a\tb/a\tb/x", true, false},
	} {
		s := ProtectedSet{Root: "/p", Patterns: []string{c.pattern}}
		if c.exclude != "" {
			s.Excludes = []string{c.exclude}
		}
		if p, x := s.Protected(c.path), s.Excluded(c.path); p != c.protected || x != c.excluded {
			t.Errorf("%q against %q: protected %v excluded %v", c.path, c.pattern, p, x)
		}
	}
	s := ProtectedSet{Patterns: []string{"a src/plan.md", "src*/a.md", "src/b.md", "c\u00a0d/e"}}
	if got := s.roots(); len(got) != 3 || got[0] != "a" || got[1] != "src" || got[2] != "c\u00a0d" {
		t.Errorf("roots %q", got)
	}
}

// A protected-paths file that is not text, or that spells half a surrogate pair, protects every path.
func TestM1bProtectedFileText(t *testing.T) {
	for data, bad := range map[string]bool{
		`{"excluded_paths":["x"]}`:             false,
		"{\"excluded_paths\":[\"x\u00e9\"]}":   false,
		`{"excluded_paths":["x\ufffd"]}`:       false,
		`{"excluded_paths":["x\ud83d\ude00"]}`: false,
		`{"excluded_paths":["x\\ud83d"]}`:      false,
		"{\"excluded_paths\":[\"x\xe2\x80\"]}": true,
		"{\"note\":\"\xff\"}":                  true,
		`{"excluded_paths":["x\ud83d"]}`:       true,
		`{"excluded_paths":["x\ud83dA"]}`:      true,
		`{"note":"\ud83d\ud83d\ude00"}`:        true,
		`{"note":"\ude00\ud83d"}`:              true,
		`{"note":"\\\ud83d"}`:                  true,
	} {
		s := protectedExtend(ProtectedSet{Patterns: []string{"docs/*"}}, "f", []byte(data))
		if (s.BadFile != "") != bad || s.Protected("src/a.md") != bad {
			t.Errorf("%q: bad file %q", data, s.BadFile)
		}
	}
}

// A protected-paths file that nests deeper than jq reads protects every path. The last count read and the first
// refused are jq's own, for arrays, for objects and for the two in turn.
func TestM1bProtectedFileDepth(t *testing.T) {
	nest := func(n int, open, end string) string {
		return `{"n":` + strings.Repeat(open, n) + "1" + strings.Repeat(end, n) + "}"
	}
	for _, c := range []struct {
		name, data string
		bad        bool
	}{
		{"254 arrays", nest(254, "[", "]"), false},
		{"255 arrays", nest(255, "[", "]"), true},
		{"127 objects", nest(127, `{"a":`, "}"), false},
		{"128 objects", nest(128, `{"a":`, "}"), true},
		{"84 pairs", nest(84, `{"a":[`, "]}"), false},
		{"85 pairs", nest(85, `{"a":[`, "]}"), true},
		{"closed ones do not count", `{"n":[` + strings.Repeat(`[],{"a":{}},`, 300) + "1]}", false},
		{"brackets in a text do not count", `{"n":"` + strings.Repeat("[{", 300) + `"}`, false},
		{"an escaped quote does not end a text", `{"n":"\"` + strings.Repeat("[{", 300) + `"}`, false},
		{"an escaped backslash does not hold a text open", `{"n":"\\","m":` + strings.Repeat("[", 255) + strings.Repeat("]", 255) + "}", true},
	} {
		s := protectedExtend(ProtectedSet{Patterns: []string{"docs/*"}}, "f", []byte(c.data))
		if (s.BadFile != "") != c.bad || s.Protected("src/a.md") != c.bad {
			t.Errorf("%s: bad file %q", c.name, s.BadFile)
		}
	}
}
