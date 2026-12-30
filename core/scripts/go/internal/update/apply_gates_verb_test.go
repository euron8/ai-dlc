package update

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestApplyGateAnswers(t *testing.T) {
	basetest.Beside(t)
	refused := []ClassifyRefusal{{"d", "cause", "text", "next"}}
	site := func(state ClassifyState, r []ClassifyRefusal, rows ...ClassifySite) applyGateCheck {
		return applyGateSitesOf(ClassifyAnswer[ClassifySite]{State: state, Refusals: r, Rows: rows})
	}
	blockers := func(state ClassifyState, r []ClassifyRefusal, notes []string, rows ...ClassifyBlocker) applyGateCheck {
		return applyGateBlockersOf(ClassifyAnswer[ClassifyBlocker]{State: state, Refusals: r, Notes: notes, Rows: rows})
	}
	good, bad := ClassifySite{Status: "SETUP-SITE-OK", Project: "a"}, ClassifySite{Status: "SETUP-SITE-DRIFT", Project: "b", Line: 3, Failing: true, Detail: "why"}
	hard := ClassifyBlocker{Detector: "layers", Status: "HARD-X", Path: "p"}
	for _, c := range []struct {
		name string
		got  applyGateCheck
		want string // the words of the check's verdict line after its name
		row  string // a row of it
	}{
		{"passed", applyGateOf(applyGateHooks, base.Result{Printed: []byte("one\n\ntwo\n")}), "PASS rc=0", "two"},
		{"found", applyGateOf(applyGateHooks, base.Result{Exit: 1, Findings: []base.Finding{{Rule: "r", Path: "p", Line: 2, Text: "t"}}}), "FAIL rc=1", "r: p:2: t"},
		{"could not run", applyGateOf(applyGateHooks, base.Result{Exit: 2, PrintedErr: []byte("no git\n")}), "UNDECIDED rc=2", "no git"},
		{"skipped", applyGateOf(applyGateHooks, base.Result{Status: "SKIP", Reason: "empty", Printed: []byte("nothing here\n")}), "UNDECIDED rc=none", "nothing here"},
		{"sites right", site(ClassifyRan, nil, good), "PASS rc=0", "SETUP-SITE-OK\ta"},
		{"a site drifted", site(ClassifyRan, nil, good, bad), "FAIL rc=1", "SETUP-SITE-DRIFT\tb:3\twhy"},
		{"no site compared", site(ClassifyRan, nil), "UNDECIDED rc=2", ""},
		{"sites refused past a drift", site(ClassifyPartial, refused, bad), "UNDECIDED rc=2", "SETUP-SITE-DRIFT\tb:3\twhy"},
		{"sites cut short", site(ClassifyPartial, nil, good), "UNDECIDED rc=2", ""},
		{"sites not run", site(ClassifyNotRun, refused), "UNDECIDED rc=none", ""},
		{"no blocker", blockers(ClassifyRan, nil, nil), "PASS rc=0 hard=0 refused=0 degenerate=0", classifyNoBlockers},
		{"a blocker is counted", blockers(ClassifyRan, nil, nil, hard), "PASS rc=0 hard=1 refused=0 degenerate=0", ""},
		{"a degenerate range", blockers(ClassifyRan, nil, []string{"DRIFT-RANGE-DEGENERATE x"}), "FAIL rc=0 hard=0 refused=0 degenerate=1", ""},
		{"blockers refused", blockers(ClassifyPartial, refused, nil, hard), "UNDECIDED rc=2 hard=1 refused=1 degenerate=0", ""},
		{"blockers not run", blockers(ClassifyNotRun, refused, nil), "UNDECIDED rc=none hard=0 refused=1 degenerate=0", ""},
	} {
		text, words, _ := applyGateVerdict([]applyGateCheck{c.got})
		if !strings.Contains("\n"+text, "\nGATE "+c.got.Name+" "+c.want+"\n") {
			t.Errorf("%s: no %q in\n%s", c.name, c.want, text)
		}
		if word, _, _ := strings.Cut(c.want, " "); words[c.got.Name] != word {
			t.Errorf("%s: the value is %q", c.name, words[c.got.Name])
		}
		found := c.row == ""
		for _, r := range c.got.Rows {
			found = found || r == c.row
		}
		if !found {
			t.Errorf("%s: no row %q in %q", c.name, c.row, c.got.Rows)
		}
	}
	if c := applyGateAsk("x", errors.New("no release"), func() applyGateCheck { return applyGateCheck{Ran: true} }); c.Ran || c.Why != "no release" {
		t.Errorf("a release that did not open gives %+v", c)
	}
	if c := applyGateAsk("x", nil, func() applyGateCheck { panic("p") }); c.Ran || c.Why != "panic: p" || c.Name != "x" {
		t.Errorf("a panic gives %+v", c)
	}
}

func TestApplyRefsOf(t *testing.T) {
	basetest.Beside(t)
	if r, bad := applyRefsOf([]string{"--theirs", "t", "--dist", "d", "--base", "b"}); bad != "" || r != (applyRefs{"d", "b", "t"}) {
		t.Errorf("%+v %s", r, bad)
	}
	for _, args := range []string{"", "--base b", "--theirs t", "--base b --theirs", "--base b --theirs t --theirs t", "--base b --theirs t x", "--base b --theirs t --stub", "b t"} {
		if _, bad := applyRefsOf(strings.Fields(args)); bad == "" {
			t.Errorf("%q is taken", args)
		}
	}
}

// The real checks behind the verdicts, on a real tree.
func TestApplyGates(t *testing.T) {
	basetest.Beside(t)
	w, _, r := applyTree(t)
	args := []string{"--dist", r.Dist.Dir(), "--base", r.Base, "--theirs", r.Theirs}
	own := []string{applyGateTokens, applyGateHooks, applyGateTaught}
	ask := func(name string, args []string, want ...string) {
		t.Helper()
		got := base.Call(w, ApplyGatesVerb, args...)
		var have []string
		for _, n := range own {
			have = append(have, got.Values[n])
		}
		if !reflect.DeepEqual(have, want) {
			t.Errorf("%s: %q, not %q\n%s%s", name, have, want, got.Printed, got.PrintedErr)
		}
		lines := strings.Split(string(got.Printed), "\n")
		if last := lines[len(lines)-2]; !strings.HasPrefix(last, "POST-WRITE-GATES "+got.Values["outcome"]+" gates=5/5 ") {
			t.Errorf("%s: it closes with %q", name, last)
		}
		if exit := map[string]int{"PASS": 0, "FAIL": 1, "UNDECIDED": 2}[got.Values["outcome"]]; got.Exit != exit {
			t.Errorf("%s: %s and exit %d", name, got.Values["outcome"], got.Exit)
		}
	}
	const pass, fail, unknown = "PASS", "FAIL", "UNDECIDED"
	ask("right", args, pass, pass, pass)
	applyAt(t, w, ".claude/team-roles/dev.md", "use {tool_name}\n", func() { ask("a token", args, fail, pass, pass) })
	applyAt(t, w, ".claude/hooks/ai-dlc-old"+".sh", "x", func() { ask("an old hook", args, pass, fail, pass) })
	applyAt(t, w, settingsPath, "{", func() { ask("settings unread", args, pass, unknown, pass) })
	must(t, os.Rename(filepath.Join(w.Root, settingsPath), filepath.Join(w.Root, "kept")))
	ask("no settings", args, pass, unknown, pass)
	must(t, os.Rename(filepath.Join(w.Root, "kept"), filepath.Join(w.Root, settingsPath)))
	applyAt(t, w, applyTaughtAt, "{", func() { ask("a schema that is not one", args, pass, pass, unknown) })
	bad := append(args[:4:4], "--theirs", "none")
	ask("a release that is not there", bad, pass, pass, pass)
	got := base.Call(w, ApplyGatesVerb, bad...)
	if got.Exit != 2 || got.Values[applyGateSites] != unknown || got.Values[applyGateBlockers] != unknown {
		t.Errorf("a release that is not there: exit %d %v", got.Exit, got.Values)
	}
	if got := base.Call(w, ApplyGatesVerb, "--base", "b"); got.Exit != 2 || len(got.Printed) > 0 {
		t.Errorf("one ref: exit %d %q", got.Exit, got.Printed)
	}
	// With the project's own clone, the project is opened once.
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: "file://" + r.Dist.Dir()})
	must(t, err)
	counted, count := startsOf(w)
	if got := base.Call(counted, ApplyGatesVerb, "--base", r.Base, "--theirs", r.Theirs); got.Values[applyGateTaught] != pass {
		t.Errorf("the project's own clone: %v %s%s", got.Values, got.Printed, got.PrintedErr)
	}
	placedOnce(t, w.Root, count)
}
