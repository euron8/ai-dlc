package base_test

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestInstallRoot(t *testing.T) {
	const entryEnv = "AI_DLC_ENTRY_DIR"
	w, c := basetest.World(t)
	if got := base.InstallRoot(w); got != "" {
		t.Errorf("with the variable unset: %q, want none", got)
	}

	tree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, marker := range map[string]string{"a distribution": "core/skills/ai-dlc", "an install": ".claude"} {
		root := filepath.Join(tree, name)
		entry := filepath.Join(root, "deep", "er")
		for _, d := range []string{filepath.Join(root, marker), entry} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		c.SetEnv(entryEnv, entry)
		if got := base.InstallRoot(w); got != root {
			t.Errorf("%s: InstallRoot = %q, want %q", name, got, root)
		}
		c.SetEnv(entryEnv, root)
		if got := base.InstallRoot(w); got != root {
			t.Errorf("%s, entry at the root itself: InstallRoot = %q, want %q", name, got, root)
		}
	}

	// A directory with no marker in it is not a root: the walk goes on above it.
	bare := filepath.Join(tree, "bare", "bin")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	c.SetEnv(entryEnv, bare)
	if got := base.InstallRoot(w); got == bare || got == filepath.Dir(bare) {
		t.Errorf("a tree with no marker gave %q", got)
	}
	// A marker that is a file is not one.
	if err := os.WriteFile(filepath.Join(tree, "bare", ".claude"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := base.InstallRoot(w); got == filepath.Dir(bare) {
		t.Errorf("a file named like the marker directory made %q a root", got)
	}
	// A relative entry directory is taken against where the caller stands.
	if err := os.MkdirAll(filepath.Join(w.Root, "tools", "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	c.SetEnv(entryEnv, "tools/bin")
	if got := base.InstallRoot(w); got != w.Root {
		t.Errorf("a relative entry: InstallRoot = %q, want %q", got, w.Root)
	}
}
