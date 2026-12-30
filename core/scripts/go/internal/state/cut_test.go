package state

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// cutAt is the World with exits of its own, and a git commit during which a signal ends the program, when there is
// one: Run does not answer then.
func cutAt(w base.World, signum int) base.World {
	w = w.WithExits(base.NewExits())
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if signum > 0 && c.Argv[0] == "git" && slices.Contains(c.Argv, "commit") {
			base.EndOnSignal(w, "t", signum)
			runtime.Goexit()
		}
		return run(c)
	}
	return w
}

// A signal during the commit ends the program, and what the caller has to do is still printed; one that comes when the
// commit is done prints nothing of it.
func TestCommitCut(t *testing.T) {
	check := func(name string, w base.World, c *basetest.Control, want string, call func(w base.World) base.Result) {
		t.Helper()
		for _, signum := range []int{1, 2, 3} {
			at, over := len(c.Stderr()), make(chan struct{})
			go func() {
				defer close(over)
				call(cutAt(w, signum))
				t.Errorf("%s: it went on after signal %d", name, signum)
			}()
			<-over
			if said := c.Stderr()[at:]; strings.Count(said, want) != 1 {
				t.Errorf("%s: signal %d printed %q, want %q", name, signum, said, want)
			}
		}
		at, w := len(c.Stderr()), cutAt(w, 0)
		if r := call(w); r.Exit != 0 {
			t.Fatalf("%s: %+v %s", name, r, c.Stderr()[at:])
		}
		base.EndOnSignal(w, "t", 2)
		if said := c.Stderr()[at:]; said != "" {
			t.Errorf("%s: a signal after the commit printed %q", name, said)
		}
	}

	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.BetweenRuns)
	rel := func(p string) string { return strings.TrimPrefix(p, f.wt+"/") }
	look := "the views are changed; look at them with: git -C '" + f.wt + "' diff HEAD -- " + rel(f.impl) + " " + rel(f.plan) + "\n"
	check("story transition", f.w, f.c, look, func(w base.World) base.Result {
		f.git(f.wt, "checkout", "--", rel(f.impl), rel(f.plan)) // nothing else wrote them here
		return StoryTransition(w, []string{"1.1", "in-progress", "review", "dev", "--worktree", f.wt})
	})

	w, c := sessionTestWorld(t)
	syncTestPut(t, w, "work.txt", "two\n")
	check("session handoff-commit", w, c, "run scripts/ai-dlc/go/ai-dlc session handoff-commit again; never --no-verify\n", func(w base.World) base.Result {
		return SessionHandoffCommit(w, nil)
	})
}
