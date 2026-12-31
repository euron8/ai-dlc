package base_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// realWorktrees is a distribution with one commit and a detached linked worktree of it: a shape.
var realWorktrees = basetest.Prepare(func(m *basetest.Making) error {
	main := m.World.Root
	for _, name := range []string{"core/skills/ai-dlc/x", "core/scripts/go/x"} {
		at := filepath.Join(main, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(at, nil, 0o644); err != nil {
			return err
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "seed"},
		{"worktree", "add", "-q", "--detach", m.Place("second")}} {
		if out := base.Git(m.World, main, args...); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
})

// The real World, in a real second worktree and under the override: the entry directory resolves the
// worktree it is in, not the main checkout, and the override beats it.
func TestRealWorldRoot(t *testing.T) {
	_, _, places := realWorktrees.Copy(t)
	main, second := places[basetest.Project], places["second"]
	elsewhere := t.TempDir()

	for _, c := range []struct {
		label          string
		override, entr string
		wantRoot       string
		wantLayout     base.Layout
	}{
		{"from the second worktree's entry directory", "", filepath.Join(second, "core/scripts/go"), second, base.Distribution},
		{"from the main checkout's entry directory", "", filepath.Join(main, "core/scripts/go"), main, base.Distribution},
		{"the override beats the entry directory", elsewhere, filepath.Join(main, "core/scripts/go"), filepath.Clean(elsewhere), base.Installed},
	} {
		t.Setenv("AI_DLC_PROJECT_ROOT", c.override)
		t.Setenv("AI_DLC_ENTRY_DIR", c.entr)
		t.Setenv("CLAUDE_PROJECT_DIR", "")
		w := base.RealWorld()
		if w.Root != c.wantRoot || w.Layout != c.wantLayout {
			t.Errorf("%s: root %q layout %v, want %q %v", c.label, w.Root, w.Layout, c.wantRoot, c.wantLayout)
		}
		if w.Cwd == "" || w.Pid != os.Getpid() || w.FS == nil || w.Run == nil || w.Lock == nil {
			t.Errorf("%s: the real World is not whole: %+v", c.label, w)
		}
	}
}
