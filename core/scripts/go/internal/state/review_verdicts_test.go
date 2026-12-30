package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// reviewVerdictsStand puts a stand-in for the carried-findings check until the test ends; it returns the pairs asked.
func reviewVerdictsStand(t *testing.T, answer func(w base.World) base.Result) *[]string {
	t.Helper()
	was := reviewVerdictsCarried
	t.Cleanup(func() { reviewVerdictsCarried = was })
	var asked []string
	reviewVerdictsCarried = func(w base.World, prev, cur string) base.Result {
		asked = append(asked, prev+" "+cur)
		return answer(w)
	}
	return &asked
}

// Must-not 24, 25, 27
func TestReviewVerdicts(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{
		"distribution":   nil,
		"installed":      {basetest.Installed()},
		"a subdirectory": {basetest.Installed(), basetest.In("sub")},
	} {
		w, c := reviewVerdictsWorld(t, opts...)
		asked := reviewVerdictsStand(t, func(base.World) base.Result { return base.Result{Exit: 1} })
		reviewSeatsWrite(t, w, map[string]string{
			"r/a.md": "Verdict: APPROVED\n", "r/b.md": "## Verdict\n\nAPPROVED\n", "r/q.md": "Verdict: PASS\n",
			"r/n.md": "Verdict: NEEDS_REWORK\n", "r/n-p9.md": "Verdict: NEEDS_REWORK\n", "r/n-p11.md": "Verdict: APPROVED\n",
		})
		abs := filepath.Join(w.Cwd, "r/a.md")
		if res := ReviewVerdicts(w, []string{"r/a.md", "r/b.md", "r/n.md", abs}); res.Exit != 0 {
			t.Errorf("%s: %+v %s", name, res, c.Stderr())
		}
		want := "PASS r/a.md APPROVED\nPASS r/b.md APPROVED\nPASS r/n.md -> r/n-p11.md APPROVED\nPASS " + abs + " APPROVED\n"
		if c.Stdout() != want {
			t.Errorf("%s: %q", name, c.Stdout())
		}
		before := len(c.Stdout())
		if res := ReviewVerdicts(w, []string{"--gate", "2", "r/a.md", "r/q.md"}); res.Exit != 1 {
			t.Errorf("%s: %+v", name, res)
		}
		if got := c.Stdout()[before:]; got != "FAIL r/a.md Check 1 reads 'APPROVED' from r/a.md, which is not one of PASS NEEDS_REWORK (qa.md's ## Verdict set)\nPASS r/q.md PASS\n" {
			t.Errorf("%s: %q", name, got)
		}
		// r/q.md passes at gate 2 and not at gate 1; r/a.md the other way round: a file passes at one gate at most.
		if res := ReviewVerdicts(w, []string{"--gate", "1", "r/q.md"}); res.Exit != 1 {
			t.Errorf("%s: %+v", name, res)
		}
		if len(*asked) != 0 {
			t.Errorf("%s: the carried findings were asked for: %q", name, *asked)
		}
	}
}

// Must-not 26: pass 2 or later, with the pass before it there, is asked about, and its answer decides.
func TestReviewVerdictsCarried(t *testing.T) {
	files := map[string]string{"r/s.md": "Verdict: BLOCKED\n", "r/s-p2.md": "Verdict: APPROVED\n", "r/o.md": "Verdict: APPROVED\n"}
	for _, c := range []struct {
		name   string
		answer func(w base.World) base.Result
		exit   int
		out    string
	}{
		{"carried", func(w base.World) base.Result { fmt.Fprintln(w.Stdout, "fine"); return base.Result{} }, 0,
			"PASS r/o.md APPROVED\nPASS r/s.md -> r/s-p2.md APPROVED\n"},
		{"open", func(w base.World) base.Result {
			fmt.Fprintln(w.Stdout, "F1 is open\nmore")
			return base.Result{Exit: 1}
		}, 1,
			"PASS r/o.md APPROVED\nFAIL r/s.md -> r/s-p2.md carried findings: F1 is open\n"},
		{"open, on standard error", func(w base.World) base.Result { fmt.Fprintln(w.Stderr, "F1 is open"); return base.Result{Exit: 1} }, 1,
			"PASS r/o.md APPROVED\nFAIL r/s.md -> r/s-p2.md carried findings: F1 is open\n"},
		{"open, as a finding", func(w base.World) base.Result {
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "rule", Path: "p", Line: 3, Text: "open"}}}
		}, 1, "PASS r/o.md APPROVED\nFAIL r/s.md -> r/s-p2.md carried findings: rule: p:3: open\n"},
		{"could not run", func(w base.World) base.Result { return base.Refuse(w, "no such reader") }, 2, ""},
	} {
		w, ctl := reviewVerdictsWorld(t)
		reviewSeatsWrite(t, w, files)
		asked := reviewVerdictsStand(t, c.answer)
		res := ReviewVerdicts(w, []string{"r/o.md", "r/s.md"})
		if res.Exit != c.exit || ctl.Stdout() != c.out || len(*asked) != 1 || (*asked)[0] != "r/s.md r/s-p2.md" {
			t.Errorf("%s: %+v %q %q", c.name, res, ctl.Stdout(), *asked)
		}
		if c.exit == 2 && !strings.Contains(ctl.Stderr(), "no such reader") {
			t.Errorf("%s: %q", c.name, ctl.Stderr())
		}
	}
}

// Must-not 27, 34: a file that cannot be read ends the call before any line is printed.
func TestReviewVerdictsCannotRun(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"a.md": "Verdict: APPROVED\n", "b c.md": "Verdict: APPROVED\n", "-b.md": "Verdict: APPROVED\n",
		"w.md": "Verdict: BLOCKED\n", "w-p9223372036854775808.md": "Verdict: APPROVED\n", "w-p2.md": "Verdict: BLOCKED\n",
		"v.md": "Verdict: APPROVED\n", "v-p9223372036854775808.md/x": "", "l.md": "Verdict: APPROVED\n", "d.md/x": ""})
	if err := os.Symlink("none", filepath.Join(w.Root, "l-p2.md")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		nil, {"--gate", "1"}, {"--gate", "3", "a.md"}, {"--gate", "both", "a.md"}, {"--both", "a.md"},
		{"a.md", "none.md"}, {"a.md", "d.md"}, {"a.md", "b c.md"}, {"a.md", ""}, {"a.md", "a.md/"}, {"a.md", "l.md"},
		{"--", "-b.md"}, {"a.md", "-b.md"}, {"a.md", "w.md"},
	} {
		said := len(c.Stderr())
		if res := ReviewVerdicts(w, args); res.Exit != 2 || c.Stdout() != "" || len(c.Stderr()) == said {
			t.Errorf("%q: %+v %q", args, res, c.Stdout())
		}
	}
	if !strings.Contains(c.Stderr(), "w-p9223372036854775808.md is too large") {
		t.Errorf("the pass is not named: %q", c.Stderr())
	}
	if res := ReviewVerdicts(w, []string{"a.md", "./-b.md", "v.md"}); res.Exit != 0 || c.Stdout() != "PASS a.md APPROVED\nPASS ./-b.md APPROVED\nPASS v.md APPROVED\n" {
		t.Errorf("%+v %q", res, c.Stdout())
	}
}

// Must-not 27: no permission to read is could-not-run too.
func TestReviewVerdictsNoPermission(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"a.md": "Verdict: APPROVED\n", "b.md": "Verdict: APPROVED\n"})
	if err := os.Chmod(filepath.Join(w.Root, "b.md"), 0); err != nil {
		t.Fatal(err)
	}
	if res := ReviewVerdicts(w, []string{"a.md", "b.md"}); res.Exit != 2 || c.Stdout() != "" {
		t.Errorf("%+v %q", res, c.Stdout())
	}
}

// Must-not 24, 26: a later pass whose verdict fails stays failed, whatever the carried findings say.
func TestReviewVerdictsCarriedDoesNotAcquit(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"s.md": "Verdict: APPROVED\n", "s-p2.md": "Verdict: BLOCKED\n"})
	asked := reviewVerdictsStand(t, func(base.World) base.Result { return base.Result{} })
	res := ReviewVerdicts(w, []string{"s.md"})
	if res.Exit != 1 || c.Stdout() != "FAIL s.md -> ./s-p2.md value 'BLOCKED' does not pass gate 1\n" || len(*asked) != 0 {
		t.Errorf("%+v %q %q", res, c.Stdout(), *asked)
	}
}

// Must-not 26: a directory whose name is that of a later pass is no pass.
func TestReviewVerdictsPassIsAFile(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"s.md": "Verdict: APPROVED\n", "s-p2.md/x": "Verdict: BLOCKED\n"})
	asked := reviewVerdictsStand(t, func(base.World) base.Result { return base.Result{} })
	if res := ReviewVerdicts(w, []string{"s.md"}); res.Exit != 0 || c.Stdout() != "PASS s.md APPROVED\n" || len(*asked) != 0 {
		t.Errorf("%+v %q %q %q", res, c.Stdout(), c.Stderr(), *asked)
	}
}

// Must-not 25: a name the directory lists in other letters is refused, not judged without its later passes.
func TestReviewVerdictsOtherLetters(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"a.md": "Verdict: APPROVED\n", "a-p2.md": "Verdict: BLOCKED\n"})
	if _, err := os.Stat(filepath.Join(w.Cwd, "A.md")); err != nil {
		t.Skip("this volume tells letters of another case apart")
	}
	if res := ReviewVerdicts(w, []string{"A.md"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "cannot read A.md: its directory lists no file of exactly that name") {
		t.Errorf("%+v %q %q", res, c.Stdout(), c.Stderr())
	}
	if res := ReviewVerdicts(w, []string{"a.md"}); res.Exit != 1 {
		t.Errorf("%+v %q", res, c.Stdout())
	}
}

// Another pass that the volume finds and the directory lists in other letters is not passed over: the pass before is
// what the carried findings are checked against, and a later one is the one to read.
func TestReviewVerdictsOtherLettersPass(t *testing.T) {
	const one, two = "r\u00e9", "re\u0301" // one letter as one code point and as two
	for _, c := range []struct{ typed, other, as string }{
		{"a-p2.md", "A.md", "a.md"},
		{"b-p3.md", "B-p2.md", "b-p2.md"},
		{"a.md", "A-p2.md", "a-p2.md"},
		{"c.md", "c-P2.MD", "c-p2.md"},
		{one + "-p2.md", two + ".md", one + ".md"},
		{one + ".md", two + "-p2.md", one + "-p2.md"},
	} {
		w, out := reviewVerdictsWorld(t)
		reviewSeatsWrite(t, w, map[string]string{c.typed: "Verdict: APPROVED\n", c.other: "Verdict: BLOCKED\n"})
		if _, err := os.Stat(filepath.Join(w.Cwd, c.as)); err != nil {
			continue // this volume tells the two names apart
		}
		if res := ReviewVerdicts(w, []string{c.typed}); res.Exit != 2 || out.Stdout() != "" || !strings.Contains(out.Stderr(), "another pass of it is there as ./"+c.as+",") {
			t.Errorf("%q beside %q: %+v %q %q", c.typed, c.other, res, out.Stdout(), out.Stderr())
		}
	}
	// A link that leads nowhere is a pass that cannot be read, in other letters too; another review's is not looked at.
	for name, exit := range map[string]int{"A-p2.md": 2, "other-p2.md": 0} {
		w, out := reviewVerdictsWorld(t)
		reviewSeatsWrite(t, w, map[string]string{"a.md": "Verdict: APPROVED\n"})
		if err := os.Symlink("nowhere", filepath.Join(w.Cwd, name)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(w.Cwd, "A.md")); err != nil && exit == 2 {
			continue // this volume tells letters of another case apart
		}
		if res := ReviewVerdicts(w, []string{"a.md"}); res.Exit != exit {
			t.Errorf("a dangling %s: %+v %q %q", name, res, out.Stdout(), out.Stderr())
		}
	}
	// The nearest miss: files of other reviews, with a number the typed one does not have.
	w, out := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{one + ".md": "Verdict: APPROVED\n", "other-p2.md": "Verdict: BLOCKED\n", "log2.md": "x\n"})
	if res := ReviewVerdicts(w, []string{one + ".md"}); res.Exit != 0 || out.Stderr() != "" {
		t.Errorf("%+v %q %q", res, out.Stdout(), out.Stderr())
	}
}

// Another pass of a review that cannot be looked at is no answer: here its name is longer than the volume takes. With
// no numbered name beside it there is no such pass to ask for.
func TestReviewVerdictsPassUnseen(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	name := strings.Repeat("n", 250) + ".md"
	reviewSeatsWrite(t, w, map[string]string{name: "Verdict: APPROVED\n"})
	if res := ReviewVerdicts(w, []string{name}); res.Exit != 0 {
		t.Fatalf("on its own: %+v %q", res, c.Stderr())
	}
	reviewSeatsWrite(t, w, map[string]string{"x-p2.md": "Verdict: BLOCKED\n"})
	before := c.Stdout()
	if res := ReviewVerdicts(w, []string{name}); res.Exit != 2 || c.Stdout() != before || !strings.Contains(c.Stderr(), "another pass of it cannot be looked at: ") {
		t.Errorf("%+v %q %q", res, c.Stdout(), c.Stderr())
	}
}

// A rule that is not there ends the call before any line is printed; a call reads the rules of its own gate alone.
func TestReviewVerdictsNoRules(t *testing.T) {
	w, c := reviewVerdictsWorld(t)
	reviewSeatsWrite(t, w, map[string]string{"a.md": "Verdict: APPROVED\n"})
	role, _ := base.InLayout(w.Layout, "core/team-roles/qa"+".md")
	if err := w.FS.Remove(w.Root + "/" + role); err != nil {
		t.Fatal(err)
	}
	if res := ReviewVerdicts(w, []string{"--gate", "2", "a.md"}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "the rules of gate 2 cannot be read: qa.md is not readable") {
		t.Errorf("%+v %q %q", res, c.Stdout(), c.Stderr())
	}
	if res := ReviewVerdicts(w, []string{"a.md"}); res.Exit != 0 || c.Stdout() != "PASS a.md APPROVED\n" {
		t.Errorf("gate 1 alone: %+v %q", res, c.Stdout())
	}
}
