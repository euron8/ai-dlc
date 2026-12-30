package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// countCheckouts makes w count the checkouts git makes for it.
func countCheckouts(w *base.World) *int {
	n, real := 0, w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if strings.Contains(strings.Join(cmd.Argv, " "), " worktree add ") {
			n++
		}
		return real(cmd)
	}
	return &n
}

// All rules of one call run every receipt in one checkout: the two runs that must agree, the runs with a line added,
// a closed entry's, the traced one and the ones with a file removed. The answers are those of checkouts of their own.
func TestBacklogReuseOneCheckoutPerCall(t *testing.T) {
	const name = "reuse probe"
	files := map[string]string{"src/a.txt": "alpha\n", "src/b.json": "{\"k\": 1}\n", "src/c.txt": "gamma\n", ledgerRel: pre}
	w, c := scoreRepo(t, files)
	put(t, w, ledgerRel, pre+
		entry("1", sh("[ -r src/a.txt ] || exit 9; grep -q 'needle' src/a.txt"))+
		entry("2", sh("[ -r src/b.json ] || exit 9; [ \"$(wc -l < src/b.json)\" -gt 1 ] || grep -q 'zzz' src/b.json"))+
		entry("3", sh("[ -r src/c.txt ] || exit 9; [ -r src/a.txt ] || exit 9; grep -qx 'alpha' src/a.txt || exit 9; grep -qx 'needle' src/c.txt src/a.txt"))+
		entry("4", sh("grep -qx 'alpha' src/a.txt")+"\n**LANDED (v1.5.0).** ok"))
	save(t, w)
	made := countCheckouts(&w)
	var score, closed, trace backlogVerdict
	basetest.Stub(t, name, func(w base.World, args []string) base.Result {
		r := scoreRunOf(t, w)
		score, closed, trace = backlogScoreRules(r), backlogClosedRules(r), backlogTraceRule(r)
		return base.Result{}
	})
	if exit := base.RunProgram(w, "ai-dlc-release", strings.Split(name, " ")); exit != 0 {
		t.Fatalf("exit %d: %s", exit, c.Stderr())
	}
	got := classes(score)
	if score.Err != nil || got["BL-1"] != backlogScoreProse || got["BL-2"] != backlogScoreFormat || got["BL-3"] != backlogScoreBound {
		t.Errorf("open: %+v", score)
	}
	if closed.Err != nil || len(closed.Findings) != 0 || !strings.Contains(strings.Join(closed.Notes, "\n"), "1 receipt(s) run") {
		t.Errorf("closed: %+v", closed)
	}
	if trace.Err != nil || len(trace.Findings) != 0 || !traceNote(trace, "3 judged, 0 replayed") || !traceNote(trace, "4 named removals") {
		t.Errorf("traced: %+v", trace)
	}
	if *made != 1 {
		t.Errorf("%d checkouts made, want 1", *made)
	}
	if list := git(t, w, "worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("a checkout stays registered:\n%s", list)
	}
}

// A receipt that leaves anything behind gets the next one a new checkout; its neighbour that leaves nothing does not.
// Where this program changed a file in the checkout first, its own change is undone and what the receipt left is not
// undone with it. Either way the next receipt finds the pushed commit. Every row is a run of its own over one repository.
func TestBacklogReuseOnlyWhenClean(t *testing.T) {
	// A commit can leave git's own upkeep running, and that is a process left running: it is switched off here.
	const as = "git -c user.name=t -c user.email=t@example.invalid -c maintenance.auto=false -c gc.auto=0 "
	w, _ := scoreRepo(t, map[string]string{".gitignore": "*.ign\n", "src/a.txt": "alpha\n", "src/b.txt": "beta\n", ledgerRel: pre})
	// Settings of the user that let git pass over a changed file: one whose time was put back, and one that a monitor
	// does not name.
	monitor := filepath.Join(t.TempDir(), "monitor")
	if err := os.WriteFile(monitor, []byte("#!/bin/sh\nprintf 'token\\0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, w, "config", "core.trustctime", "false")
	git(t, w, "config", "core.fsmonitor", monitor)
	stop := filepath.Join(w.Env("TMPDIR"), "stop")
	t.Cleanup(func() { os.WriteFile(stop, nil, 0o644) }) // ends the process one row leaves running; so does the end of the directory
	branch, status := git(t, w, "symbolic-ref", "HEAD"), git(t, w, "-c", "core.fsmonitor=false", "status", "--porcelain")
	made := countCheckouts(&w)
	for _, c := range []struct {
		name, line string
		seed       bool // a line is added to src/a.txt before the receipt runs
		again      bool // the same checkout serves the next receipt
	}{
		{"reads", "cat src/a.txt; git status; git log -1", false, true},
		{"one argument, its own text", "[ $# = 1 ]", false, true},
		{"a file made and removed again", "echo x > src/x; rm src/x", false, true},
		{"a file", "echo x > src/new.txt", false, false},
		{"an ignored file", "echo x > src/x.ign", false, false},
		{"an empty directory", "mkdir src/empty", false, false},
		{"a file of one size, its time put back, that the monitor does not name", "git status; git status; cp -p src/b.txt \"$TMPDIR/keep\"; printf 'betA\\n' > src/b.txt; touch -r \"$TMPDIR/keep\" src/b.txt; [ \"$(git ls-files -f src/b.txt)\" = 'h src/b.txt' ]", false, false},
		{"a file changed", "echo x >> src/b.txt", false, false},
		{"a file of one size, its time put back", "touch -m -A 0100 \"$(git rev-parse --git-path index)\"; cp -p src/b.txt \"$TMPDIR/keep\"; printf 'betA\\n' > src/b.txt; touch -r \"$TMPDIR/keep\" src/b.txt", false, false},
		{"a file's time", "touch -t 200001010000 src/b.txt", false, false},
		{"a file's mode", "chmod 604 src/b.txt", false, false},
		{"a file removed", "rm src/b.txt", false, false},
		{"a file git is told to skip", "git update-index --skip-worktree src/b.txt", false, false},
		{"a file git is told is unchanged", "git update-index --assume-unchanged src/b.txt", false, false},
		{"a file taken from the index", "git rm -q --cached src/b.txt", false, false},
		{"a commit", as + "commit -q --allow-empty -m y", false, false},
		{"a branch", "git checkout -q -b other", false, false},
		{"a setting of the checkout", "git config --file \"$(git rev-parse --git-dir)/config.worktree\" probe.key x", false, false},
		{"the git file", "echo >> .git", false, false},
		{"the mode of the git directory", "chmod 705 \"$(git rev-parse --absolute-git-dir)\"", false, false},
		{"the index made a link", "i=\"$(git rev-parse --absolute-git-dir)/index\"; mv \"$i\" \"$TMPDIR/ix\"; ln -s \"$TMPDIR/ix\" \"$i\"", false, false},
		{"a process that has ended", "true & wait", false, true},
		{"a process that still runs", "{ n=0; while [ -d \"$TMPDIR\" ] && [ ! -e \"$TMPDIR/stop\" ] && [ $n -lt 1200 ]; do n=$((n+1)); sleep 0.1; done; } >/dev/null 2>&1 &", false, false},
		{"after a line was added: nothing", "true", true, true},
		{"after a line was added: a file", "echo x > src/new.txt", true, false},
		{"after a line was added: another file changed", "echo x >> src/b.txt", true, false},
		{"after a line was added: the caller's git directory named", "printf 'gitdir: %s\n' \"$(git rev-parse --path-format=absolute --git-common-dir)\" > .git", true, false},
		{"after a line was added: a setting of the checkout", "git config --file \"$(git rev-parse --git-dir)/config.worktree\" probe.key x", true, false},
		{"after a line was added: the line committed", as + "commit -q -a -m y", true, true},
		{"after a line was added: committed on a branch", "git checkout -q -b more && " + as + "commit -q -a -m y", true, true},
	} {
		*made = 0
		r := scoreRunOf(t, w)
		s, err := backlogScoreStart(r)
		if err != nil {
			t.Fatal(err)
		}
		var dir, class, seen string
		if c.seed {
			dir, class, _, err = s.seeded([]string{"src/a.txt"}, "# x")
			seen = "grep -qx '# x' src/a.txt || exit 9; "
		} else {
			dir, err = s.tree()
		}
		if err != nil || class != "" {
			t.Fatalf("%s: %q %v", c.name, class, err)
		}
		if out, err := s.run("BL-1", dir, seen+c.line); err != nil || out.Exit != 0 {
			t.Fatalf("%s: the receipt did not do its part: %+v %v", c.name, out, err)
		}
		s.drop(dir)
		next, err := s.tree()
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{true: 1, false: 2}[c.again]; *made != want || (next == dir) != c.again {
			t.Errorf("%s: %d checkouts made, want %d", c.name, *made, want)
		}
		whole := "[ \"$(cat src/a.txt src/b.txt)\" = \"$(printf 'alpha\\nbeta')\" ] && [ -z \"$(git status --porcelain --ignored)\" ] && [ \"$(git rev-parse HEAD)\" = " +
			r.Head + " ] && ! git symbolic-ref -q HEAD"
		if out, err := s.run("BL-1", next, whole); err != nil || out.Exit != 0 {
			t.Errorf("%s: the next receipt does not find the pushed commit: %+v %v", c.name, out, err)
		}
	}
	if b, st := git(t, w, "symbolic-ref", "HEAD"), git(t, w, "-c", "core.fsmonitor=false", "status", "--porcelain"); b != branch || st != status {
		t.Errorf("the caller's checkout was changed: %s%s", b, st)
	}
	// What was committed on a branch stays on it: undoing moves no branch.
	if got := git(t, w, "log", "--format=%s", "more"); !strings.HasPrefix(got, "y\n") {
		t.Errorf("the branch a receipt made was moved: %q", got)
	}
}

// A change of this program is undone once: the same file changed by a later receipt is that receipt's. A checkout that
// was not given back is not handed out.
func TestBacklogReuseTwice(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{"src/a.txt": "alpha\n", ledgerRel: pre})
	s, err := backlogScoreStart(scoreRunOf(t, w))
	if err != nil {
		t.Fatal(err)
	}
	take := func() string {
		t.Helper()
		dir, err := s.tree()
		if err != nil {
			t.Fatal(err)
		}
		return dir
	}
	one, class, _, err := s.seeded([]string{"src/a.txt"}, "# x")
	if err != nil || class != "" {
		t.Fatalf("%q %v", class, err)
	}
	s.drop(one)
	two := take()
	if two != one {
		t.Fatalf("a line added and undone: %s, want %s again", two, one)
	}
	if out, err := s.run("BL-1", two, "echo x >> src/a.txt"); err != nil || out.Exit != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	s.drop(two)
	three := take()
	if three == two {
		t.Error("what a receipt wrote was undone as this program's own")
	}
	s.drop(three)
	if four, five := take(), take(); four != three || five == four {
		t.Errorf("given back: %s, want %s; then, still held: %s", four, three, five)
	}
}
