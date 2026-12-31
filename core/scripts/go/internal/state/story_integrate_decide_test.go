package state

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Must-not 15 and 34: what is refused before any work, and the nearest arguments that are taken.
func TestStoryIntegrateChanges(t *testing.T) {
	const sha = " 1 2 "
	got, ok := storyIntegrateChanges(":000000 100644" + sha + "A\x00a b\x00:160000 000000" + sha + "D\x00m\x00:000000 160000" + sha + "A\x00n\x00")
	want := []storyIntegrateChange{{"a b", 'A', "000000", "100644", "2"}, {"m", 'D', "160000", "000000", "2"}, {"n", 'A', "000000", "160000", "2"}}
	if !ok || !slices.Equal(got, want) {
		t.Errorf("%v %+v", ok, got)
	}
	if got, ok := storyIntegrateChanges(""); !ok || len(got) != 0 {
		t.Errorf("none: %v %v", ok, got)
	}
	for _, raw := range []string{"a\x00", "a\x00b\x00", ":0 1 2 3 A\x00\x00", "0 1 2 3 A\x00a\x00", ":0 1 2 3 R100\x00a\x00b\x00"} {
		if got, ok := storyIntegrateChanges(raw); ok {
			t.Errorf("%q: %+v", raw, got)
		}
	}
}

func TestStoryIntegrateReplacesModule(t *testing.T) {
	for c, want := range map[storyIntegrateChange]bool{
		{"m", 'T', "160000", "100644", ""}: true,
		{"m", 'T', "160000", "120000", ""}: true,
		{"m", 'M', "160000", "160000", ""}: false,
		{"m", 'D', "160000", "000000", ""}: false,
		{"m", 'T', "100644", "160000", ""}: false,
	} {
		if got := c.replacesModule(); got != want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestStoryIntegrateStrategy(t *testing.T) {
	const own = "branch.sp.r.mergeoptions\n"
	for set, want := range map[string]bool{
		"":                                        false,
		own + "--no-commit --squash --stat -n":    false,
		own + "--signoff --summary -Skeys -ms":    false,
		own + "-s ours":                           true,
		own + "--no-ff\t-Xours":                   true,
		own + "-ns ours":                          true,
		own + "--strategy=ours":                   true,
		own + "--strat ours":                      true,
		own + "--no-ff '-s' ours":                 true,
		"branch.sp.mergeoptions\n-s ours":         false,
		"pull.twohead\nort":                       false,
		"pull.twohead":                            false,
		"pull.twohead\nsubtree":                   true,
		"pull.twohead\nours\x00pull.twohead\nort": false,
		"pull.twohead\nort\x00pull.twohead\nours": true,
		own + "--into-name \"a\"":                 false,
		own + "--into-name \"-n\" -m \\s":         false,
		own + "\"-s ours\"":                       true,
		own + "-\\s ours":                         true,
		own + "--\\strategy=ours":                 true,
		own + "-Fsigns":                           false,
		own + "-Fsigns -s ours":                   true,
		own + "--no-ff '--stra'tegy=ours":         true,
		own + "-s ours\x00" + own + "--no-ff":     true,
		own + "--no-ff\x00pull.twohead\noctopus":  true,
	} {
		if got := storyIntegrateStrategy(set, "refs/heads/sp.r"); (got != "") != want {
			t.Errorf("%q: %q", set, got)
		}
	}
	if got := storyIntegrateStrategy("branch..mergeoptions\n-s ours", ""); got != "" {
		t.Errorf("a detached HEAD has no branch: %q", got)
	}
}

func TestStoryIntegrateParse(t *testing.T) {
	for _, c := range []struct {
		args []string
		why  string // part of the refusal; "" when taken
	}{
		{nil, StoryIntegrateExaminedNone},
		{[]string{"--onto", "x", "--base", "y"}, StoryIntegrateExaminedNone},
		{[]string{"--suite", "true", "--suite-summary", "s"}, StoryIntegrateExaminedNone},
		{[]string{"--story-file", "f"}, ""},
		{[]string{"--append-only", "l"}, "need --base"},
		{[]string{"--registry", "r"}, "need --base"},
		{[]string{"--append-only", "l", "--base", "b"}, ""},
		{[]string{"--append-only", "/l", "--base", "b"}, "from the top of the tree"},
		{[]string{"b1"}, "needs --onto"},
		{[]string{"b1", "--onto", "x"}, ""},
		{[]string{"--story-file", "f", "--suite", "true"}, "together"},
		{[]string{"--story-file", "f", "--suite-summary", "s"}, "together"},
		{[]string{"--story-file", "f", "--suite", "a\nb", "--suite-summary", "s"}, ""},
		{[]string{"--story-file"}, "needs a value"},
		{[]string{"--story-file", ""}, "empty"},
		{[]string{"--story-file", "a\nRESULT PASS"}, "line break"},
		{[]string{"--onto", "x", ""}, "empty"},
		{[]string{"--story-files", "f"}, "unknown option"},
		{[]string{"--story-file=f"}, "unknown option"},
		{[]string{"-"}, "unknown option"},
	} {
		_, why := storyIntegrateParse(c.args)
		if (c.why == "") != (why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%q: %q, want %q", c.args, why, c.why)
		}
	}
	a, why := storyIntegrateParse([]string{"--onto", "x", "--onto", "y", "b1", "--story-file", "f", "--story-file", "g", "--", "--base", "b2"})
	if why != "" || a.Onto != "y" || a.Base != "" || strings.Join(a.Branches, ",") != "b1,--base,b2" || strings.Join(a.Stories, ",") != "f,g" {
		t.Errorf("%+v %q", a, why)
	}
}

// Must-not 15 and 16: which trees the merges may land on.
func TestStoryIntegrateOnto(t *testing.T) {
	const a, b = "aaaa", "bbbb"
	for _, c := range []struct {
		label                                     string
		onto, short, full, head, ontoSha, ontoRef string
		want                                      bool
	}{
		{"the branch by name", "s", "s", "refs/heads/s", a, a, "refs/heads/s", true},
		{"the branch by its full name", "refs/heads/s", "s", "refs/heads/s", a, a, "refs/heads/s", true},
		{"the commit, on a branch", a, "s", "refs/heads/s", a, a, "", true},
		{"the commit, detached", a, "", "", a, a, "", true},
		{"another commit", b, "s", "refs/heads/s", a, b, "", false},
		{"no such name", "n", "s", "refs/heads/s", a, "", "", false},
		{"another branch at the same commit", "o", "s", "refs/heads/s", a, a, "refs/heads/o", false},
		{"a branch at this commit, detached", "s", "", "", a, a, "refs/heads/s", false},
		{"a tag at this commit", "v", "s", "refs/heads/s", a, a, "refs/tags/v", true},
		{"no commit yet", "s", "s", "refs/heads/s", "", "", "", false},
	} {
		if got := storyIntegrateOnto(c.onto, c.short, c.full, c.head, c.ontoSha, c.ontoRef); got != c.want {
			t.Errorf("%s: %v", c.label, got)
		}
	}
}

func TestStoryIntegrateSha(t *testing.T) {
	h := strings.Repeat("0a", 20)
	for s, want := range map[string]bool{h: true, h + h[:24]: true, "^" + h: false, h[:39]: false, h[:39] + "g": false, "": false, h + "\n" + h: false} {
		if storyIntegrateSha(s) != want {
			t.Errorf("%q: want %v", s, want)
		}
	}
}

// Must-not 17: a lost line, and its nearest misses.
func TestStoryIntegrateLost(t *testing.T) {
	for _, c := range []struct{ base, head, want string }{
		{"a\nb\n", "b\nc\na\n", ""},
		{"a\nb", "a\nb\n", ""},
		{"a\nb\n", "a\nb", ""},
		{"b\na\nb\n", "", "a|b"},
		{"a\n", "a \n", "a"},
		{"a\r\n", "a\n", "a\r"},
		{"a\n\nb\n", "a\nb\n", "<blank>"},
		{"", "x\n", ""},
		{"é\n", "e\n", "é"},
	} {
		got := storyIntegrateLost(c.base, c.head)
		for i := range got {
			if got[i] == "" {
				got[i] = "<blank>"
			}
		}
		if strings.Join(got, "|") != c.want {
			t.Errorf("%q in %q: %q, want %q", c.base, c.head, got, c.want)
		}
	}
}

// Must-not 17: exactly one record heading.
func TestStoryIntegrateRecord(t *testing.T) {
	const h = storyIntegrateRecordHeading
	for _, c := range []struct{ text, want string }{
		{"# s\n" + h + "\nx\n", ""},
		{h, ""},
		{h + " \t\r\n", ""},
		{h + "\n### Dev Agent Record\n" + h + "s\n " + h + "\n`" + h + "`\n", ""},
		{"", "NO-RECORD f"},
		{"## dev agent record\n", "NO-RECORD f"},
		{h + " notes\n", "NO-RECORD f"},
		{h + "\u00a0\n", "NO-RECORD f"},
		{h + "\x00\n", "NO-RECORD f"},
		{h + "\nx\n" + h + "\n", "DUP-RECORD f 2"},
		{h + "\n" + h + "\u3000\n", "DUP-RECORD f 2"},
		{h + "\n" + h + "\u0085\n", "DUP-RECORD f 2"},
		{h + "\n" + h + "\x00x\n" + h + "\r\n", "DUP-RECORD f 3"},
	} {
		if got := storyIntegrateRecord("f", c.text); got != c.want {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// Must-not 17 and 18: which added files are tests, and when a text names one.
func TestStoryIntegrateRegistryNames(t *testing.T) {
	for p, want := range map[string]bool{
		"a/test_x.py": true, "x_test.go": true, "a/x.test.ts": true, "x.spec.js": true, `"a/test_\303\251.py"`: true, `"test_\303\251.py"`: true,
		"test_dir/x.py": false, "a/testx.py": false, "x_tests.go": false, "a/x.spec": false, "Test_x.py": false, "latest_x.py": false,
	} {
		if storyIntegrateIsTest(p) != want {
			t.Errorf("%s: want %v", p, want)
		}
	}
	for _, c := range []struct {
		text, file string
		want       bool
	}{
		{"run t/a_test.go\n", "t/a_test.go", true},
		{"run a_test.go", "t/a_test.go", true},
		{"other/a_test.go:3", "t/a_test.go", true},
		{"see a_test.go.\n", "a_test.go", true},
		{"aa_test.go x a_test.go", "a_test.go", true},
		{"aa_test.go", "a_test.go", false},
		{"x.a_test.go", "a_test.go", false},
		{"éa_test.go", "a_test.go", false},
		{"a_test.golden a_test.go.old a_test.go-1", "a_test.go", false},
		{"A_test.go", "a_test.go", false},
		{"", "a_test.go", false},
		{"./ci-local --all", "tools/ci-local", true},
		{"./ci-local2", "tools/ci-local", false},
		{"anything", "tools/", false},
	} {
		if !storyIntegrateIsText(c.text) {
			t.Errorf("%q is text", c.text)
		}
		if got := storyIntegrateNames(c.text, c.file); got != c.want {
			t.Errorf("%q names %q: %v", c.text, c.file, got)
		}
	}
	for _, not := range []string{"\xff", "\xc3", "\x80", "\x85", "\xa0", "\xe2\x80", "\x00"} {
		if storyIntegrateIsText(not+" a_test.go\n") || storyIntegrateIsText("a_test.go\n"+not) {
			t.Errorf("%q is not text", not)
		}
	}
	tests, missing := storyIntegrateUnregistered([]string{"a.go", "a_test.go", "b_test.go"}, "a_test.go a.go")
	if tests != 2 || strings.Join(missing, ",") != "b_test.go" {
		t.Errorf("%d %q", tests, missing)
	}
}

// Must-not 18 and 20: which lines of a suite's log are pass lines and which are failing lines.
func TestStoryIntegrateSuiteLines(t *testing.T) {
	for _, c := range []struct {
		line       string
		pass, fail int
	}{
		{"ok 1 - x", 1, 0},
		{"  ok x", 1, 0},
		{"\tok x", 1, 0},
		{"\x1b[32mok\x1b[0m x", 1, 0},
		{"\x1b[1;31mFAIL\x1b[m x", 0, 1},
		{"okay", 0, 0},
		{"\u00a0ok x", 0, 0},
		{"Ok x", 0, 0},
		{"PASS", 1, 0},
		{" PASS", 0, 0},
		{"12 passed in 3s", 1, 0},
		{"== 10 passed", 1, 0},
		{"é5 passed", 1, 0},
		{"0 passed", 0, 0},
		{"00 passed", 0, 0},
		{"v1.5 passed", 0, 0},
		{"x5 passed", 0, 0},
		{"3 failed, 0 passed", 0, 0},
		{"not ok 2", 0, 1},
		{"FAILED t", 0, 1},
		{"a FAIL", 0, 0},
		{" RAN, CLEAN x", 1, 0},
		{"RAN, CLEAN: 4", 0, 0},
		{"RAN, FLAGGED x", 0, 1},
		{"RAN, FLAGGED: 1", 0, 0},
		{"✗ x", 0, 0},
		{"", 0, 0},
	} {
		s := storyIntegrateReadSuite(0, "before\n"+c.line+"\nafter")
		if s.Pass != c.pass || s.Fail != c.fail {
			t.Errorf("%q: pass %d fail %d", c.line, s.Pass, s.Fail)
		}
	}
	// A match never spans two lines.
	if s := storyIntegrateReadSuite(0, "\n\nok"+"\n"+" passed\n3\n passed"); s.Pass != 0 {
		t.Errorf("%+v", s)
	}
}

// Must-not 18 and 19: the summary's text, the finding, and which logs are kept.
func TestStoryIntegrateSuiteSummary(t *testing.T) {
	for _, c := range []struct {
		label, log     string
		exit           int
		keep           bool
		finding        string
		holds, without string
	}{
		{"clean", "ok 1\nchatter\n", 0, false, "", "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n", "chatter"},
		{"failed", "ok 1\nFAIL b\nchatter\n", 3, false, "SUITE-FAIL 3", "suite_exit: 3\npass_lines: 1\nfail_lines: 1\nfailing: FAIL b\n", "chatter"},
		{"failed, no line says so", "ok 1\nboom\n", 1, true, "SUITE-FAIL 1", "unmatched: the suite exited 1 but", "boom"},
		{"failed, nothing printed", "", 127, true, "SUITE-FAIL 127", "read the full suite log at /g/x.log\n", "vacuous"},
		{"vacuous", "0 passed\n", 0, true, StoryIntegrateSuiteVacuous, "vacuous: the suite exited 0 but", "unmatched"},
		{"passed with a failing line", "ok 1\nFAIL b\n", 0, false, "", "failing: FAIL b\n", "vacuous"},
	} {
		s := storyIntegrateReadSuite(c.exit, c.log)
		text := s.summary("/g/x.log")
		if s.keepLog() != c.keep || s.finding() != c.finding || !strings.Contains(text, c.holds) || strings.Contains(text, c.without) {
			t.Errorf("%s: keep %v finding %q summary %q", c.label, s.keepLog(), s.finding(), text)
		}
	}
	// At most 40 failing lines, each cut at 200 characters, never inside one; the count is of them all.
	long := strings.Repeat("FAIL "+strings.Repeat("é", 300)+"\n", 41)
	s := storyIntegrateReadSuite(1, long)
	if s.Fail != 41 || len(s.Failing) != 40 || s.Failing[0] != "FAIL "+strings.Repeat("é", 195) {
		t.Errorf("fail %d shown %d first %q", s.Fail, len(s.Failing), s.Failing[0])
	}
	if got := storyIntegrateCut("\xff\xfeab", 3); got != "\xff\xfea" {
		t.Errorf("%q", got)
	}
}

func TestStoryIntegrateLogName(t *testing.T) {
	if got := storyIntegrateLogName(basetest.Start, 1); got != "integrate-suite-20300102T030405Z.log" {
		t.Error(got)
	}
	if got := storyIntegrateLogName(basetest.Start, 2); got != "integrate-suite-20300102T030405Z-2.log" {
		t.Error(got)
	}
}

func TestStoryIntegrateResult(t *testing.T) {
	a := storyIntegrateArgs{Branches: []string{"a", "b"}, Logs: []string{"l"}, Stories: []string{"s"}, Suite: "x"}
	ex := storyIntegrateExamined(a, 3)
	if ex != "branches=2 story-files=1 logs=1 test-files=3 suites=1" {
		t.Error(ex)
	}
	if line, exit := storyIntegrateResult(0, ex); line != "RESULT PASS examined "+ex || exit != 0 {
		t.Error(line, exit)
	}
	if line, exit := storyIntegrateResult(2, ex); line != "RESULT FAIL 2 examined "+ex || exit != 1 {
		t.Error(line, exit)
	}
	if both, others := storyIntegrateSplit([]string{"a", "b", "c"}, []string{"c", "a", "d"}); fmt.Sprint(both, others) != "[a c] [b]" {
		t.Error(both, others)
	}
	if got := storyIntegrateChanged(" M a b\x00D  \"q\x00"); fmt.Sprintf("%q", got) != `["a b" "\"q"]` || storyIntegrateChanged("") != nil {
		t.Errorf("%q", got)
	}
}

func TestStoryIntegrateOnDisk(t *testing.T) {
	listed := "H 100644 aa 0\ta b\x00S 100644 bb 0\tleft/out\x00H 160000 cc 0\tsub\x00H 100755 dd 0\tother\x00H 120000 ee 0\tq\tt\n\x00"
	got := storyIntegrateOnDisk(listed, []string{"sub", "left/out", "a b", "a b", "q\tt\n", "none"})
	if fmt.Sprintf("%q", got) != `[{"100644 aa 0" "a b"} {"160000 cc 0" "sub"} {"120000 ee 0" "q\tt\n"}]` || got[0].module() || !got[1].module() {
		t.Errorf("%q", got)
	}
}

func TestStoryIntegrateLeftOut(t *testing.T) {
	if got := storyIntegrateLeftOut("H a\x00S b c\x00S S d\x00s e\x00"); len(got) != 2 || !got["b c"] || !got["S d"] {
		t.Errorf("%v", got)
	}
}

func TestStoryIntegrateRefs(t *testing.T) {
	for name, want := range map[string]string{
		"s1":       `["s1" "refs/s1" "refs/tags/s1" "refs/heads/s1" "refs/remotes/s1" "refs/remotes/s1/HEAD"]`,
		"s1~2^{}":  `["s1" "refs/s1" "refs/tags/s1" "refs/heads/s1" "refs/remotes/s1" "refs/remotes/s1/HEAD"]`,
		"s1@{1}":   `["s1" "refs/s1" "refs/tags/s1" "refs/heads/s1" "refs/remotes/s1" "refs/remotes/s1/HEAD"]`,
		":/a text": `[]`,
		"":         `[]`,
	} {
		if got := fmt.Sprintf("%q", storyIntegrateRefs(name)); got != want {
			t.Errorf("%q: %s", name, got)
		}
	}
}

// The words prose and other programs act on.
func TestStoryIntegrateWords(t *testing.T) {
	got := strings.Join([]string{StoryIntegrateAncestor, StoryIntegrateMerged, StoryIntegrateConflict, StoryIntegrateNoRef, StoryIntegrateLostLine,
		StoryIntegrateAbsentAtBase, StoryIntegrateDupRecord, StoryIntegrateNoRecord, StoryIntegrateNoRegistry, StoryIntegrateUnregistered,
		StoryIntegrateSuiteSummary, StoryIntegrateSuiteFail, StoryIntegrateSuiteNotReg, StoryIntegrateSuiteVacuous, StoryIntegrateResultPass,
		StoryIntegrateResultFail, StoryIntegrateExaminedNone, StoryIntegrateVerb}, "|")
	want := "ANCESTOR|MERGED|CONFLICT|NO-REF|LOST-LINE|ABSENT-AT-BASE|DUP-RECORD|NO-RECORD|NO-REGISTRY|UNREGISTERED|SUITE-SUMMARY|SUITE-FAIL|" +
		"SUITE-NOT-REGISTRY|SUITE-VACUOUS|RESULT PASS|RESULT FAIL|EXAMINED NOTHING|story integrate"
	if got != want {
		t.Error(got)
	}
}

func TestStoryIntegrateCopied(t *testing.T) {
	t.Parallel()
	const stamp = "<!-- SKILL_INVOCATION_PROVENANCE v1\n-->\n"
	const record = storyIntegrateRecordHeading + "\n\n- Summary: s.\n\n### Scope\n\nin scope.\n"
	was := "# Story\n\nbody\n\n" + stamp
	copied := "# Story\n\nbody\n\n" + record + stamp
	tip := "# Story\n\nbody, more\n\n" + record + "\n" + stamp
	for name, c := range map[string]struct {
		was, sprint, tip string
		held             []string
		want             bool
	}{
		"the copy":                   {was, copied, tip, []string{tip}, true},
		"the copy and blank lines":   {was, "# Story\n\nbody\n\n\n" + record + "\n\n" + stamp, tip, []string{tip}, true},
		"a stub record filled":       {"# Story\n\n" + storyIntegrateRecordHeading + "\n\n## Next\n", "# Story\n\n" + record + "## Next\n", tip, []string{tip}, true},
		"one more line":              {was, strings.Replace(copied, "body", "body!", 1), tip, []string{tip}, false},
		"a line after the stamp":     {was, copied + "more\n", tip, []string{tip}, false},
		"a section after the record": {was, "# Story\n\nbody\n\n" + record + "## Extra\n\n" + stamp, tip, []string{tip}, false},
		"a record never held":        {was, strings.Replace(copied, "s.", "t.", 1), tip, []string{tip}, false},
		"no record on the sprint":    {was, "# Story\n\nbody\n" + stamp, tip, []string{tip}, false},
		"two records on the sprint":  {was, "# Story\n\nbody\n\n" + record + record + stamp, tip, []string{tip}, false},
		"the tip has none":           {was, copied, was, []string{tip}, false},
		"the record is the base's":   {copied, copied, tip, []string{tip}, false},
		"not text":                   {was, copied + "\x00", tip, []string{tip}, false},
	} {
		if got := storyIntegrateCopied(c.was, c.sprint, c.tip, c.held); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The engine's own tests and the archived copies an update commits are not counted; the project's tests are, one
// whose directory only begins like the engine's too.
func TestStoryIntegrateInstalledFiles(t *testing.T) {
	added := []string{"scripts/ai-dlc/go/internal/state/a_test.go", "docs/pre-ai-dlc/20300101/x_test.go", "scripts/ai-dlc-local/x_test.go", "tests/b_test.go"}
	tests, missing := storyIntegrateUnregistered(added, "")
	if tests != 2 || strings.Join(missing, ",") != "scripts/ai-dlc-local/x_test.go,tests/b_test.go" {
		t.Errorf("%d %q", tests, missing)
	}
	install, err := os.ReadFile("../../../../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, named := range []string{"\"$PROJECT_ROOT/" + base.ArchiveDir + "/", "\"$PROJECT_ROOT/scripts/ai-dlc\""} {
		if !strings.Contains(string(install), named) {
			t.Errorf("install.sh names no %s", named)
		}
	}
}
