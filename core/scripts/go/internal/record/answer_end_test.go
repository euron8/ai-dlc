package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

var answerEndGate = []string{"--gate-passed", "gate-3", "n-2", "2026-01-02T04:04:05Z", "retro.md"}

// The branch is switched while the lock is waited for: the snapshot names the branch of the moment it is written.
func TestSnapshotUpdateAsksTheBranchUnderTheLock(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.run(0, "--init", "sprint.md", "3")
	lock := f.w.Lock
	f.w.Lock = func(l base.LockSpec) (func(), error) {
		unlock, err := lock(l)
		if out := base.Git(f.w, f.w.Root, "symbolic-ref", "HEAD", "refs/heads/other"); out.Err != nil || out.Exit != 0 {
			t.Errorf("git symbolic-ref: %v %s", out.Err, out.Stderr)
		}
		return unlock, err
	}
	f.run(0, answerEndGate...)
	if got := f.get(f.snap); !strings.Contains(got, "- branch: other\n") {
		t.Errorf("the snapshot names another branch:\n%s", got)
	}
}

// A git that fails has named no branch: the gate is not written beside the branch of an earlier one. A project in no
// repository has none to write.
func TestSnapshotUpdateBranchCannotBeAsked(t *testing.T) {
	for _, c := range []struct {
		name string
		out  base.Out
		exit int
	}{
		{"git fails", base.Out{Exit: 128, Stderr: []byte("fatal: detected dubious ownership in repository\n")}, 2},
		{"a .git that git cannot use", base.Out{Exit: 128, Stderr: []byte("fatal: not a git repository: (null)\n")}, 2},
		{"a damaged repository", base.Out{Exit: 128, Stderr: []byte("fatal: not a git repository (or any of the parent directories): .git\n")}, 2},
		{"a damaged repository above the root", base.Out{}, 2},
		{"no repository", base.Out{}, 0},
	} {
		f := snapshotUpdateWorld(t)
		f.run(0, "--init", "sprint.md", "3")
		before, run := f.get(f.snap), f.w.Run
		real, above := c.out.Exit == 0, filepath.Join(filepath.Dir(f.w.Root), ".git")
		if real { // the real git answers
			if err := os.RemoveAll(filepath.Join(f.w.Root, ".git")); err != nil {
				t.Fatal(err)
			}
			if c.exit != 0 {
				if err := os.Mkdir(above, 0o755); err != nil {
					t.Fatal(err)
				}
			}
		}
		f.w.Run = func(cmd base.Cmd) base.Out {
			if len(cmd.Argv) > 1 && cmd.Argv[1] == "branch" && !real {
				return c.out
			}
			return run(cmd)
		}
		_, _, stderr := f.run(c.exit, answerEndGate...)
		if wrote := f.get(f.snap) != before; wrote != (c.exit == 0) || c.exit != 0 && !strings.Contains(stderr, "the branch cannot be recorded") {
			t.Errorf("%s: written %v, stderr %q", c.name, wrote, stderr)
		}
		if err := os.RemoveAll(above); err != nil {
			t.Fatal(err)
		}
	}
}
