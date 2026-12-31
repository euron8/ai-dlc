package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// gitCommit makes dir a repository, if it is none, and commits all that stands in it. It gives the commit.
func gitCommit(t *testing.T, dir, date string) string {
	t.Helper()
	w, _ := basetest.WorldToChange(t, basetest.OtherChange("a repository at the directory that the caller names, committed to at the date it names"))
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		basetest.EmptyAt(t, w, dir)
	}
	var out base.Out
	for _, args := range [][]string{{"add", "-A", "-f"}, {"commit", "-q", "--allow-empty", "-m", "x"}, {"rev-parse", "HEAD"}} {
		argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
		if out = w.Run(base.Cmd{Dir: dir, Argv: argv, Env: []string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}}); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q in %s: %v %s", args, dir, out.Err, out.Stderr)
		}
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// gitAway makes every command of the World start with the variables a hook of the repository in other
// exports, and checks that they do lead git there.
func gitAway(t *testing.T, w *base.World, other string) {
	t.Helper()
	w.Run = base.OSRunExits(w.Cwd, func() []string {
		d := other + "/.git"
		return append(basetest.CleanEnv(), "GIT_DIR="+d, "GIT_WORK_TREE="+other, "GIT_COMMON_DIR="+d, "GIT_INDEX_FILE="+d+"/index", "GIT_REFERENCE_BACKEND=files://"+d)
	}, base.NewExits())
	if out := base.Git(*w, w.Root, "rev-parse", "--show-toplevel"); strings.TrimSuffix(string(out.Stdout), "\n") != other {
		t.Fatalf("the environment does not lead git away: %s%s", out.Stdout, out.Stderr)
	}
}
