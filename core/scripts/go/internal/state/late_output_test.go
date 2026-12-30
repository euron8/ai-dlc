package state

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// lateChild is a command that leaves a child running. The child prints nothing until print lets it, so what it
// prints comes after the command was judged however busy the computer is.
type lateChild struct {
	t          *testing.T
	goOn, done *os.File
}

func newLateChild(t *testing.T) *lateChild {
	t.Helper()
	open := func(name string) *os.File {
		p := filepath.Join(t.TempDir(), name)
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.OpenFile(p, os.O_RDWR, 0) // both ends, so that no open waits for the other side
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	return &lateChild{t: t, goOn: open("go"), done: open("done")}
}

// command prints first, when it is not empty, leaves the child that will print late, and exits 0. The child goes on
// when its output has no reader any more, so that print does not wait for one that is gone. Both pipes are open
// before the child is left, the second for reading too: a test that ends without print closes the first, and the
// child then ends by itself.
func (l *lateChild) command(first, late string) string {
	if first != "" {
		first = "echo '" + first + "'; "
	}
	return "exec 3< '" + l.goOn.Name() + "' 4<> '" + l.done.Name() + "'; " + first +
		"( trap '' PIPE; read -r x <&3; echo '" + late + "'; echo end >&4 ) & exit 0"
}

// print lets the child print, and returns when it has.
func (l *lateChild) print() {
	l.t.Helper()
	if _, err := l.goOn.WriteString("go\n"); err != nil {
		l.t.Fatal(err)
	}
	for said := bufio.NewReader(l.done); ; {
		line, err := said.ReadString('\n')
		if err != nil {
			l.t.Fatal(err)
		}
		if line == "end\n" { // before it can come words the child could not write to an output nobody reads
			return
		}
	}
}

// What a child the suite left running prints after the suite has ended is not judged: a pass line of it does not
// make a pass of a suite that shows none, and a failing line of it is not counted. The child still writes into the
// log that is kept.
func TestStoryIntegrateSuiteLateChild(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateWorld(t)
	run := f.w.Run
	var suite base.Cmd
	f.w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] == "bash" {
			suite = k
		}
		return run(k)
	}
	for _, c := range []struct { // one project for both; the row that keeps a log comes last
		name, first, late string
		exit              int
		says, sum         string
		kept              string // the log that is kept once the child has printed; "" for none
	}{
		{"a late failing line", "5 passed", "FAILED x", 0, "RESULT PASS ", "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n", ""},
		{"a late pass line", "", "5 passed", 1, "SUITE-VACUOUS\nRESULT FAIL 1 ", "suite_exit: 0\npass_lines: 0\nfail_lines: 0\nvacuous: ", "5 passed\n"},
	} {
		suite = base.Cmd{}
		child := newLateChild(t)
		out, _ := f.run(c.exit, "--story-file", "story.md", "--suite", child.command(c.first, c.late), "--suite-summary", "sum")
		if t.Failed() {
			t.Fatalf("%s: %q", c.name, out)
		}
		child.print()
		if !strings.Contains(out, "SUITE-SUMMARY sum\n"+c.says) || !strings.HasPrefix(f.get("sum"), c.sum) || strings.Contains(f.get("sum"), "failing:") {
			t.Errorf("%s: %q %q", c.name, out, f.get("sum"))
		}
		if suite.OutputFile == "" {
			t.Errorf("%s: the suite does not write into its log itself: %+v", c.name, suite)
		}
		kept := ""
		for _, p := range f.logs() {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			kept += string(b)
		}
		if kept != c.kept {
			t.Errorf("%s: the kept log holds %q, want %q", c.name, kept, c.kept)
		}
	}
}

// The capture is made from what the log holds when the suite has ended; a child the suite left running still
// writes into the log.
func TestSessionAdmitLateChild(t *testing.T) {
	w, c, state, _ := sessionTestAdmit(t)
	child := newLateChild(t)
	r := SessionAdmit(w, []string{"--capture", "run.txt", "--", "sh", "-c", child.command("", "5 passed")})
	sessionTestWant(t, "the suite", r, 0, "passed")
	if t.Failed() {
		t.FailNow()
	}
	child.print()
	data, err := os.ReadFile(w.Cwd + "/run.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\nexit=0 lines=0\nfull log: ") || strings.Contains(c.Stdout(), "\n5 passed\n") {
		t.Errorf("the capture: %q, printed %q", data, c.Stdout())
	}
	logs, _ := filepath.Glob(state + "/logs/suite-*.log")
	if len(logs) != 1 {
		t.Fatalf("logs: %v", logs)
	}
	if b, err := os.ReadFile(logs[0]); err != nil || string(b) != "5 passed\n" {
		t.Errorf("the log holds %q (%v)", b, err)
	}
}

// What the project's commit hook prints reaches the caller, of a commit that is made and of one that is refused:
// the commit writes to the caller's own standard error, not to a copy of it.
func TestStoryTransitionHookWords(t *testing.T) {
	f := storyTransitionToChange(t, storyTransitionTwoTreesInstalled, basetest.BetweenRuns)
	hook := f.w.Root + "/.git/hooks/pre-commit"
	for _, exit := range []string{"1", "0"} { // the refused commit first: what it leaves is put back
		f.git(f.wt, "checkout", "-q", "--", ".")
		f.cmds = nil
		f.put(hook, "#!/bin/sh\necho words of the hook >&2\nexit "+exit+"\n")
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
		res, out, errOut := f.sync("1.1")
		if want := map[string]int{"0": 0, "1": 1}[exit]; res.Exit != want || strings.Count(errOut, "words of the hook\n") != 1 || strings.Contains(out, "words") {
			t.Errorf("hook exit %s: %+v %q %q", exit, res, out, errOut)
		}
		if made := f.git(f.wt, "rev-parse", "HEAD") != f.head; made != (exit == "0") {
			t.Errorf("hook exit %s: a commit was made: %v", exit, made)
		}
		at := slices.IndexFunc(f.cmds, func(c base.Cmd) bool { return slices.Contains(c.Argv, "--only") })
		if at < 0 || f.cmds[at].Stderr != f.w.Stderr {
			t.Errorf("hook exit %s: the commit does not write to the caller's standard error", exit)
		}
	}
}
