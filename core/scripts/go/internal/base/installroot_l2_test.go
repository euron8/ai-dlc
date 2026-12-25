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

// The entry directory with a ".." after a link is the directory the system resolves: the install it is in
// is found from where the link leads, never from the directory beside the link.
func TestInstallRootEntryThroughALink(t *testing.T) {
	w, c := basetest.World(t)
	tree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tree, "install")
	for _, d := range []string{filepath.Join(root, ".claude"), filepath.Join(root, "bin", "deep"), filepath.Join(tree, "aside")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "bin", "deep"), filepath.Join(tree, "aside", "ln")); err != nil {
		t.Fatal(err)
	}
	c.SetEnv("AI_DLC_ENTRY_DIR", filepath.Join(tree, "aside", "ln")+"/..")
	if got := base.InstallRoot(w); got != root {
		t.Errorf("InstallRoot = %q, want %q", got, root)
	}
	// A relative one is taken from where the caller stands.
	rel, err := filepath.Rel(w.Cwd, filepath.Join(tree, "aside", "ln"))
	if err != nil {
		t.Fatal(err)
	}
	c.SetEnv("AI_DLC_ENTRY_DIR", rel+"/..")
	if got := base.InstallRoot(w); got != root {
		t.Errorf("InstallRoot from a relative entry directory = %q, want %q", got, root)
	}
	// An entry directory with a ".." that does not resolve is in no install, though its text names one.
	c.SetEnv("AI_DLC_ENTRY_DIR", filepath.Join(tree, "aside", "nope")+"/../../install/bin/deep")
	if got := base.InstallRoot(w); got != "" {
		t.Errorf("InstallRoot through a directory that is not there = %q, want none", got)
	}
}
