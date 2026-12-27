package update

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestLatestCompare(t *testing.T) {
	big := "123456789012345678901234567890"
	for _, row := range []struct {
		a, b string
		want int
	}{{"1.2.3", "1.2.3", 0}, {"1.2.3", "1.2.10", -1}, {"1.10.0", "1.9.9", 1}, {"2.0.0", "1.9.9", 1}, {"0.9.9", "1.0.0", -1}, {"1.02.3", "1.2.3", 0}, {"0.0.0", "0.0.00", 0},
		{"0.0." + big, "0.0." + big + "0", -1}, {"0.0." + big, "0.0.9", 1}, {"0.0.18446744073709551617", "0.0.1", 1}} {
		if got := latestCompare(row.a, row.b); got != row.want {
			t.Errorf("%s and %s: %d, want %d", row.a, row.b, got, row.want)
		}
		if got := latestCompare(row.b, row.a); got != -row.want {
			t.Errorf("%s and %s: %d, want %d", row.b, row.a, got, -row.want)
		}
	}
}

func TestLatest(t *testing.T) {
	basetest.Beside(t)
	say := func(text string) base.Out { return base.Out{Stdout: []byte(text)} }
	for _, row := range []struct {
		name, stamp string
		curl        base.Out
		outcome     string
		exit        int
	}{
		{"the same", stampWhole, say("0.10.0\n"), "current", 0},
		{"behind", stampWhole, say("0.10.1\n"), "behind", 1},
		{"ahead", stampWhole, say("0.9.9"), "ahead", 0},
		{"the older form", "0.9.0 @ abc1234\n", say("0.9.0\n"), "current", 0},
		{"no stamp", "", say("0.10.0\n"), "no-stamp", 2},
		{"a stamp with no version", "commit: aaaa111\n", say("0.10.0\n"), "bad-stamp", 2},
		{"a stamp with an odd version", "version: v1\ncommit: aaaa111\n", say("v1\n"), "bad-stamp", 2},
		{"a stamp that is not text", "version: 1.0.0\ncommit: \xff\n", say("1.0.0\n"), "bad-stamp", 2},
		{"no curl", stampWhole, base.Out{Err: errors.New("not found")}, "no-curl", 2},
		{"refused", stampWhole, base.Out{Exit: 22, Stdout: []byte("0.10.0\n")}, "no-answer", 2},
		{"too slow", stampWhole, base.Out{Err: base.ErrTimeout}, "no-answer", 2},
		{"empty", stampWhole, say(""), "no-answer", 2},
		{"a page", stampWhole, say("<!DOCTYPE html><html>0.10.0</html>"), "no-answer", 2},
		{"two lines", stampWhole, say("0.10.0\n0.10.1\n"), "no-answer", 2},
		{"a NUL", stampWhole, say("0.10.0\x00"), "no-answer", 2},
		{"too long", stampWhole, say("0.10." + strings.Repeat("0", latestBytes)), "no-answer", 2},
	} {
		w, c := basetest.World(t, basetest.Installed())
		if row.stamp != "" {
			put(t, w.Root, StampRel, row.stamp)
		}
		asked := 0
		w.Run = func(cmd base.Cmd) base.Out {
			asked++
			line := strings.Join(cmd.Argv, " ")
			if !strings.HasPrefix(line, "curl ") || !strings.Contains(line, "--proto =https") || !strings.Contains(line, "--max-time 30") || !strings.HasSuffix(line, " https://raw.githubusercontent.com/euron8/ai-dlc/main/VERSION") || cmd.Timeout == 0 {
				t.Errorf("%s: started %s", row.name, line)
			}
			return row.curl
		}
		got := Latest(w, nil)
		if got.Exit != row.exit || got.Values["outcome"] != row.outcome {
			t.Errorf("%s: exit %d, %q; want %d, %q\n%s", row.name, got.Exit, got.Values["outcome"], row.exit, row.outcome, c.Stderr())
		}
		if (c.Stderr() != "") != (row.exit == 2) || (c.Stdout() == "") != (row.exit == 2) {
			t.Errorf("%s: printed %q and %q", row.name, c.Stdout(), c.Stderr())
		}
		if strings.HasSuffix(row.outcome, "stamp") && asked != 0 || !strings.HasSuffix(row.outcome, "stamp") && asked != 1 {
			t.Errorf("%s: upstream was asked %d times", row.name, asked)
		}
		if row.exit < 2 && Latest(w, []string{w.Root}).Exit != row.exit {
			t.Errorf("%s: another answer with the root named", row.name)
		}
		if Latest(w, []string{w.Root, "x"}).Exit != 2 || Latest(w, []string{w.Root + "/nope"}).Exit != 2 {
			t.Errorf("%s: odd arguments were taken", row.name)
		}
	}
}

// Only this unit's five rows are looked at: the other units of the package add their own.
func TestReplacedRowsOfU1(t *testing.T) {
	want := map[string]string{ // each old program and the verb that takes its place, "" for a note
		"scripts/check-version" + ".sh":             "ai-dlc-update " + LatestVerb,
		replacedReconcile + "dist-clone" + ".sh":    "",
		replacedReconcile + "pull-key" + ".sh":      "",
		replacedReconcile + "consumer-read" + ".sh": "",
		replacedReconcile + "lib" + ".sh":           "",
	}
	for _, r := range base.ReplacedAll() {
		verb, mine := want[r.Old]
		if !mine {
			continue
		}
		delete(want, r.Old)
		if r.Verb != verb || (r.Note == "") != (verb != "") {
			t.Errorf("%s: verb %q, note %q", r.Old, r.Verb, r.Note)
		}
	}
	if len(want) != 0 {
		t.Errorf("no row for %v", want)
	}
	known := false
	for _, n := range base.Names() {
		known = known || n == LatestVerb
	}
	if !known {
		t.Errorf("%s is no verb", LatestVerb)
	}
}

// With no argument the project is the directory the verb is called from, wherever the program itself stands.
func TestLatestJudgesWhereItIsCalled(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	w.Cwd = filepath.Join(filepath.Dir(w.Root), "project")
	put(t, w.Cwd, StampRel, "version: 1.0.0\ncommit: 1111aaa\n")
	w.Run = func(base.Cmd) base.Out { return base.Out{Stdout: []byte("1.0.0\n")} }
	if r := Latest(w, nil); r.Exit != 0 || r.Values["installed"] != "1.0.0" {
		t.Errorf("called from the project: %+v", r)
	}
	if r := Latest(w, []string{w.Root}); r.Exit != 2 || r.Values["outcome"] != "no-stamp" {
		t.Errorf("the program's own tree, by name: %+v", r)
	}
}
