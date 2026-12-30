package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Degree 4 of the standards' 5.10, as in selfup_push_open_test.go.

// The gate of a project where a stopped push stands in a rebase names the rebase and the push's command, not only that HEAD is on no
// branch. With no operation open the same project gets the row of files that are not as committed.
func TestSelfupGateOpenRebaseIsNamed(t *testing.T) {
	basetest.Beside(t)
	s := selfupStoppedMake(t, selfupTool)
	asks := func(says, not string) {
		t.Helper()
		was := s.state()
		a := s.gate()
		said := selfupShown(a)
		if a.Outcome != SelfupUndecided || len(a.Rows) != 1 || a.Record != "" || !strings.Contains(said, says) ||
			!strings.Contains(said, "`"+s.again+"`") || strings.Contains(said, not) {
			t.Errorf("want %q: %s\n%s", says, a.Outcome, said)
		}
		if now := s.state(); now != was {
			t.Errorf("something was changed:\n%s\nthen\n%s", was, now)
		}
	}
	asks("files it writes are not as committed", "is in progress")

	s.git("checkout", "-q", "--", s.place(selfupTool)) // git starts no rebase over a changed file
	out := base.Git(s.w, s.w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "rebase", "side")
	if _, err := os.Lstat(filepath.Join(s.w.Root, ".git/rebase-merge")); out.Exit == 0 || err != nil {
		t.Fatalf("no rebase stopped: %d %s%s %v", out.Exit, out.Stdout, out.Stderr, err)
	}
	asks("a rebase is in progress in the project", "is not known")
}

// The operation is asked for wherever the self-update's branch stands: with a commit made on it since, and with it gone. The gate and
// the push give the same answer.
func TestSelfupGateOpenMergeOffItsCommit(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name  string
		moved func(s *selfupStopped)
	}{
		{"a commit more on the branch", func(s *selfupStopped) {
			s.put("mine/more", "more\n")
			s.git("add", "mine/more")
			s.git("commit", "-q", "-m", "more")
		}},
		{"the branch is gone", func(s *selfupStopped) {
			s.git("checkout", "-q", "--", s.place(selfupTool))
			s.git("checkout", "-q", s.old)
			s.git("branch", "-q", "-D", s.branch)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := selfupStoppedMake(t, "mine/work")
			c.moved(s)
			s.git("merge", "-q", "--no-ff", "--no-commit", "side")
			a := s.gate()
			if said := selfupShown(a); a.Outcome != SelfupUndecided || len(a.Rows) != 1 || a.Record != "" ||
				!strings.Contains(said, "a merge is in progress in the project") || !strings.Contains(said, "`"+s.again+"`") {
				t.Errorf("the gate: %s\n%s", a.Outcome, said)
			}
			s.refuses("a merge is in progress in the project", "MERGE_HEAD")
		})
	}
}
