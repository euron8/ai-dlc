package push

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func TestDeleteOnly(t *testing.T) {
	z, z64, sha := strings.Repeat("0", 40), strings.Repeat("0", 64), strings.Repeat("a", 40)
	del := "(delete) " + z + " refs/heads/x " + sha
	for _, c := range []struct {
		label, refs string
		want        bool
	}{
		{"no line", "", false},
		{"blank lines only", "\n \t\n", false},
		{"one delete", del + "\n", true},
		{"one delete with no line end", del, true},
		{"a sha of 64 zeros", "(delete) " + z64 + " refs/heads/x " + sha + "\n", true},
		{"a blank line between deletes", del + "\n\n" + del + "\n", true},
		{"a delete and an update", del + "\nrefs/heads/y " + sha + " refs/heads/y " + z + "\n", false},
		{"an update and a delete", "refs/heads/y " + sha + " refs/heads/y " + z + "\n" + del + "\n", false},
		{"a sha that ends in one", "r " + z[:39] + "1 r " + sha, false},
		{"a line with one field", del + "\nr\n", false},
		{"tabs between fields", "r\t" + z + "\tr\t" + sha, false},
		{"a typed ref that holds a blank and a 0", "HEAD^{/fix 0 things} " + sha + " refs/heads/x " + z, false},
		{"a typed ref that holds a blank and zeros", "HEAD^{/" + z + " x} " + sha + " refs/heads/x " + sha, false},
		{"a delete whose local side holds a blank", "(de lete) " + z + " refs/heads/x " + sha, true},
		{"a delete, and the end of a ref typed with a line end", del + "\nx} " + z + " refs/heads/x\n", false},
		{"a line of three fields", z + " refs/heads/x " + sha, false},
		{"one 0 for a sha", "(delete) 0 refs/heads/x " + sha, false},
		{"41 zeros", "(delete) 0" + z + " refs/heads/x " + sha, false},
		{"a remote sha that is none", "(delete) " + z + " refs/heads/x " + sha[:39], false},
		{"a remote sha in capitals", "(delete) " + z + " refs/heads/x " + strings.ToUpper(sha), false},
		{"a carriage return is part of the field", "r " + z + "\r", false},
		{"a non-ASCII space parts nothing", "r\u00a0" + z, false},
		{"bytes that are not UTF-8", "\xff " + z + " \xff " + sha, true},
	} {
		if got := deleteOnly(c.refs); got != c.want {
			t.Errorf("%s: %v", c.label, got)
		}
	}
}

func TestJudgeRule(t *testing.T) {
	one := []base.Finding{{Rule: "r"}}
	for _, c := range []struct {
		label string
		res   base.Result
		skips []string
		want  ruleEnd
	}{
		{"nothing wrong", base.Result{}, nil, rulePass},
		{"a finding", base.Result{Exit: 1, Findings: one}, nil, ruleFail},
		{"exit 1 and no finding", base.Result{Exit: 1}, nil, ruleFail},
		{"a finding beside exit 0", base.Result{Findings: one}, nil, ruleFail},
		{"could not run", base.Result{Exit: 2}, nil, ruleFail},
		{"an exit no rule has", base.Result{Exit: -1}, nil, ruleFail},
		{"a declared skip", base.Result{Status: "SKIP", Reason: "empty"}, []string{"x", "empty"}, ruleSkip},
		{"a skip for another reason", base.Result{Status: "SKIP", Reason: "other"}, []string{"empty"}, ruleFail},
		{"a skip where none is declared", base.Result{Status: "SKIP", Reason: "empty"}, nil, ruleFail},
		{"a skip with no reason", base.Result{Status: "SKIP"}, []string{""}, ruleFail},
		{"a declared skip with exit 1", base.Result{Exit: 1, Status: "SKIP", Reason: "empty"}, []string{"empty"}, ruleFail},
		{"a declared skip with a finding", base.Result{Findings: one, Status: "SKIP", Reason: "empty"}, []string{"empty"}, ruleFail},
		{"another status", base.Result{Status: "PASS", Reason: "empty"}, []string{"empty"}, ruleFail},
	} {
		if got := judgeRule(c.res, c.skips); got != c.want {
			t.Errorf("%s: %d, want %d", c.label, got, c.want)
		}
	}
}

func TestOutcome(t *testing.T) {
	g, b, r := record.PrepushKindGreen, record.PrepushKindBlocked, record.PrepushKindRefused
	for _, c := range []struct {
		red   bool
		tests []testEnd
		want  record.PrepushKind
	}{
		{false, nil, g}, {true, nil, b},
		{false, []testEnd{testPass, testPass}, g}, {true, []testEnd{testPass}, b},
		{false, []testEnd{testPass, testFail}, b}, {false, []testEnd{testLost, testPass}, b},
		{false, []testEnd{testStuck, testPass}, r}, {true, []testEnd{testStuck}, b},
		{false, []testEnd{testStuck, testFail}, b}, {false, []testEnd{testLost, testStuck}, b},
		{false, make([]testEnd, 1), b},
	} {
		if got := outcome(c.red, c.tests); got != c.want {
			t.Errorf("rule red %v, tests %v: %s, want %s", c.red, c.tests, got, c.want)
		}
	}
}

// The whole table, written out: what each layout runs, in order, with what, and which skip it lets pass.
func TestRows(t *testing.T) {
	line := func(r Row) string { return fmt.Sprintf("%d %s %q %q", r.When, r.Verb, r.Args, r.Skips) }
	for _, c := range []struct {
		l    base.Layout
		want string
	}{
		{base.Installed, `0 check audit-backfill [] ["empty"]
1 check layer-entries [] []
1 check compact-window [] []
1 sync taught-schema ["--check"] []
1 provenance strays [] []
1 check rule-files ["--fail-on" "local-deterministic"] []
1 check artifact-paths [] ["empty"]
1 check write-format ["--report"] ["pre-adoption"]
1 sync agents ["--check"] ["empty"]
1 check hook-registration [] ["empty"]
2 check drivability [] ["empty"]`},
		{base.Distribution, `1 sync taught-schema ["--check"] []
1 provenance strays [] []
1 check reattach-budget [] []
1 check rule-files ["--fail-on" "deterministic"] []
1 check write-format ["--max-undeclared" "15"] []
1 sync agents ["--check"] ["empty"]`},
	} {
		var got []string
		titles := map[string]bool{}
		for _, r := range Rows(c.l) {
			got = append(got, line(r))
			if r.Title == "" || titles[r.Title] || strings.Contains(r.Title, "\n") {
				t.Errorf("layout %d, %s: title %q is empty, taken or of two lines", c.l, r.Verb, r.Title)
			}
			titles[r.Title] = true
		}
		if strings.Join(got, "\n") != c.want {
			t.Errorf("layout %d:\n%s", c.l, strings.Join(got, "\n"))
		}
	}
	// What a caller does to a row stays with the caller.
	Rows(base.Installed)[0].Skips[0] = "x"
	if got := Rows(base.Installed)[0].Skips[0]; got != "empty" {
		t.Errorf("a caller changed the table: %q", got)
	}
}

func TestPool(t *testing.T) {
	for _, c := range []struct {
		depth, jobs string
		d, w        int
		bad         bool
	}{
		{"", "", 0, 12, false}, {"0", "", 0, 12, false}, {"", "3", 0, 3, false}, {"", "99", 0, 99, false},
		{"", "0", 0, 0, false}, {"", "x", 0, 12, true}, {"", "-1", 0, 12, true}, {"", "123456", 0, 12, true},
		{"", "٣", 0, 12, true}, {"", "3\n", 0, 12, true},
		{"1", "", 1, 2, false}, {"1", "0", 1, 2, false}, {"1", "1", 1, 1, false}, {"1", "2", 1, 2, false},
		{"1", "99", 1, 2, false}, {"1", "x", 1, 2, false}, {"01", "1", 1, 1, false},
		{"2", "", 2, 2, false}, {"x", "", 2, 2, false}, {"123456", "", 2, 2, false}, {"-1", "", 2, 2, false},
		{" ", "", 2, 2, false}, {"08", "", 8, 2, false},
	} {
		if d, w, bad := pool(c.depth, c.jobs); d != c.d || w != c.w || bad != c.bad {
			t.Errorf("depth %q, jobs %q: %d %d %v", c.depth, c.jobs, d, w, bad)
		}
	}
}

func TestStall(t *testing.T) {
	for _, c := range []struct {
		text string
		n    int
		bad  bool
	}{{"", 600, false}, {"1", 1, false}, {"99999", 99999, false}, {"0", 600, true}, {"000", 600, true}, {"100000", 600, true}, {"1s", 600, true}} {
		if n, bad := stall(c.text); n != c.n || bad != c.bad {
			t.Errorf("%q: %d %v", c.text, n, bad)
		}
	}
}

func TestShortEnough(t *testing.T) {
	at := "/" + strings.Repeat("a", 32) // 33 characters and one slash: 35
	for p, want := range map[string]bool{at: true, at + "a": false, "/a/" + strings.Repeat("a", 26): true, "/a/" + strings.Repeat("a", 29): false,
		"/" + strings.Repeat("é", 32): true} {
		if got := shortEnough(p); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestOldFailures(t *testing.T) {
	var names []string
	for i := 0; i < 23; i++ {
		names = append(names, fmt.Sprintf("%s.20300102T0304%02dZ.77", failuresName, i))
	}
	want := slices.Clone(names[:3])
	mine := []string{failuresName, failuresName + ".mine", failuresName + ".20200102T030405Z", failuresName + ".20200102T030405Z.",
		failuresName + ".20200102T030405Z.7x", failuresName + ".20200102T030405Z.7.old", failuresName + ".2020-102T030405Z.7",
		"." + failuresName + ".20200102T030405Z.7", "x"}
	slices.Reverse(names)
	if got := oldFailures(append(mine, names...), 20); !slices.Equal(got, want) {
		t.Errorf("took %q", got)
	}
	if got := oldFailures(names[:20], 20); len(got) != 0 {
		t.Errorf("twenty are kept, took %q", got)
	}
	if got := oldFailures(nil, 20); len(got) != 0 {
		t.Errorf("none: %q", got)
	}
}

func TestSortTests(t *testing.T) {
	shipped := map[string]bool{"lib": true, "old": true}
	got := sortTests([]testDir{{"a", true, false}, {"lib", false, false}, {"old", true, true}, {"none", false, true}, {"z", true, true}, {"Old", true, false}}, shipped)
	if want := (suite{Run: []string{"a", "z", "Old"}, Declares: []string{"z"}, Left: []string{"lib", "old"}, NoDriver: []string{"none"}}); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%+v", got)
	}
}

func TestWithoutLeft(t *testing.T) {
	shipped := map[string]bool{"lib": true}
	f := func(p string) base.Finding { return base.Finding{Rule: "r", Path: p} }
	for _, c := range []struct {
		label     string
		in        base.Result
		exit, out int
		left      int
	}{
		{"only a leftover", base.Result{Exit: 1, Findings: []base.Finding{f("tests/fixtures/lib")}}, 0, 1, 0},
		{"a leftover and one of the project's", base.Result{Exit: 1, Findings: []base.Finding{f("tests/fixtures/lib"), f("tests/fixtures/x")}}, 1, 1, 1},
		{"one inside a leftover is not the leftover", base.Result{Exit: 1, Findings: []base.Finding{f("tests/fixtures/lib/x")}}, 1, 0, 1},
		{"the same name elsewhere", base.Result{Exit: 1, Findings: []base.Finding{f("lib")}}, 1, 0, 1},
		{"red with no finding", base.Result{Exit: 1}, 1, 0, 0},
		{"could not run", base.Result{Exit: 2, Findings: []base.Finding{f("tests/fixtures/lib")}}, 2, 0, 1},
	} {
		got, n := withoutLeft(c.in, shipped)
		if got.Exit != c.exit || n != c.out || len(got.Findings) != c.left {
			t.Errorf("%s: exit %d, %d taken, %d left", c.label, got.Exit, n, len(got.Findings))
		}
	}
}
