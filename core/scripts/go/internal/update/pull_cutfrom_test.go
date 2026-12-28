package update

import (
	"slices"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullTestGit runs one git command of a test in its project.
func pullTestGit(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@t"}, args...)
	out := w.Run(base.Cmd{Dir: w.Root, Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %q: %v %d %s", args, out.Err, out.Exit, out.Stderr)
	}
	return string(out.Stdout)
}

func TestPullCutFrom(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)

	if r := PullCutFrom(w, []string{"work"}); r.Exit != 2 {
		t.Errorf("a repository whose reflog cannot be listed: %+v", r)
	}
	pullTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "one")
	pullTestGit(t, w, "checkout", "-q", "-b", "work")

	if r := PullCutFrom(w, []string{"work"}); r.Exit != 0 || r.Values["outcome"] != "printed" || c.Stdout() != "main\n" {
		t.Errorf("printed: %+v %q %s", r, c.Stdout(), c.Stderr())
	}
	if r := PullCutFrom(w, []string{"wor"}); r.Exit != 0 || r.Values["outcome"] != "none" || c.Stdout() != "main\n" {
		t.Errorf("none: %+v %q", r, c.Stdout())
	}
	for _, args := range [][]string{nil, {""}, {"work", "work"}} {
		if r := PullCutFrom(w, args); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}

	// Every git drops the caller's variables but the one that asks what they name. When that is not the project,
	// every form stops.
	run, asks := w.Run, func(out base.Out) base.Out { return out }
	has := w.EnvSet
	w.HasEnv = func(n string) bool { return n == "GIT_DIR" || has(n) } // the caller's is set; what it names is asks' to say
	w.Run = func(cmd base.Cmd) base.Out {
		out := run(cmd)
		if slices.Contains(cmd.Unset, "GIT_DIR") {
			return out
		}
		if !slices.Equal(cmd.Argv, []string{"git", "rev-parse", "--absolute-git-dir"}) {
			t.Errorf("a git that obeys the caller's variables: %q", cmd.Argv)
		}
		return asks(out)
	}
	all := func(name string, ok bool) {
		t.Helper()
		_, found, err := pullCutFrom(w, "work")
		if (err == nil && found) != ok {
			t.Errorf("%s: cut-from: %v %v", name, found, err)
		}
		if a := pullApproval(w, ""); (a.Exit == 1) != ok {
			t.Errorf("%s: merge-approval: %+v", name, a)
		}
		if _, err := pullPRBody(w); (err == nil) != ok {
			t.Errorf("%s: the body: %v", name, err)
		}
		if _, err := pullBegin(w, false); (err == nil) != ok {
			t.Errorf("%s: a step's start: %v", name, err)
		}
	}
	all("the same repository", true)
	other := t.TempDir()
	asks = func(out base.Out) base.Out { out.Stdout = []byte(other + "\n"); return out }
	all("another repository", false)
	asks = func(out base.Out) base.Out { out.Exit = 128; return out }
	all("no repository", false)
}
