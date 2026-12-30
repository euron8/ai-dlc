package basetest

import (
	"testing"

	"ai-dlc/internal/base"
)

// MadeByGit has git make a repository for this test alone: degree 5. args are git's, from its own options on: init, clone, worktree
// add or submodule add, and nothing else. dir is where git stands, "" for w's caller. The test fails when git does.
func MadeByGit(t *testing.T, w base.World, dir string, why WhyMake, args ...string) {
	t.Helper()
	owes(t, why.word, why.says)
	sayOver(t, w).used.Store(true)
	argv := append([]string{"git"}, args...)
	if makesRepository(argv) == "" {
		t.Fatalf("basetest: git %q makes no repository: start it through the World", args)
	}
	out := w.Run(base.Cmd{Dir: dir, Argv: argv, Env: []string{leave}})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("basetest: git %q: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
}
