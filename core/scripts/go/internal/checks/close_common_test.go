package checks

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestCloseCallOwnKeepsOutput(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	verb := func(w base.World, args []string) base.Result {
		io.WriteString(w.Stdout, "out:"+strings.Join(args, ","))
		io.WriteString(w.Stderr, "err")
		return base.Result{Exit: 1, Values: map[string]string{"k": "v"}}
	}
	res := closeCallOwn(w, verb, "a", "b")
	if res.Exit != 1 || string(res.Printed) != "out:a,b" || string(res.PrintedErr) != "err" || res.Values["k"] != "v" {
		t.Errorf("%+v", res)
	}
	if c.Stdout() != "" || c.Stderr() != "" {
		t.Errorf("the caller's output got %q and %q", c.Stdout(), c.Stderr())
	}
}

func TestCloseAbsAndTrunk(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.In("sub"))
	for in, want := range map[string]string{"a.md": w.Cwd + "/a.md", "../a.md": w.Cwd + "/../a.md", "/x/a.md": "/x/a.md", "": ""} {
		if got := closeAbs(w, in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if got := closeTrunk(w); got != "main" {
		t.Errorf("trunk %q", got)
	}
	c.SetEnv("AI_DLC_TRUNK", "trunk")
	if got := closeTrunk(w); got != "trunk" {
		t.Errorf("trunk %q", got)
	}
}

func TestCloseWorldAt(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	c.SetEnv("AI_DLC_PROJECT_ROOT", w.Root)
	dir := filepath.Join(t.TempDir(), "tree")
	closeTestPut(t, filepath.Join(dir, "f.txt"), "in the tree")
	closeTestPut(t, filepath.Join(w.Root, "f.txt"), "at the root")
	at := closeWorldAt(w, dir)
	if at.Root != dir || at.Cwd != dir || at.Layout != base.Installed {
		t.Errorf("root %q cwd %q layout %v", at.Root, at.Cwd, at.Layout)
	}
	// A relative path, an absolute one, and every FS call that takes one.
	if b, err := at.FS.ReadFile("f.txt"); err != nil || string(b) != "in the tree" {
		t.Errorf("relative read: %q %v", b, err)
	}
	if b, err := at.FS.ReadFile(filepath.Join(w.Root, "f.txt")); err != nil || string(b) != "at the root" {
		t.Errorf("absolute read: %q %v", b, err)
	}
	if err := at.FS.WriteFile("new/g.txt", []byte("x"), 0o644); err == nil {
		t.Error("a write into a directory that is not there succeeded")
	}
	if err := at.FS.Mkdir("new", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := at.FS.WriteFile("new/g.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := at.FS.Append("new/g.txt", []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := at.FS.Rename("new/g.txt", "new/h.txt"); err != nil {
		t.Fatal(err)
	}
	if got := closeTestRead(t, filepath.Join(dir, "new", "h.txt")); got != "xy" {
		t.Errorf("written %q", got)
	}
	if names, err := at.FS.ReadDir("new"); err != nil || len(names) != 1 || names[0] != "h.txt" {
		t.Errorf("ReadDir %v %v", names, err)
	}
	if got, err := at.FS.Glob("new/*.txt"); err != nil || len(got) != 1 {
		t.Errorf("Glob %v %v", got, err)
	}
	if in, err := at.FS.Stat("new"); err != nil || !in.IsDir {
		t.Errorf("Stat %+v %v", in, err)
	}
	if in, err := at.FS.Lstat("f.txt"); err != nil || in.IsDir {
		t.Errorf("Lstat %+v %v", in, err)
	}
	if same, err := at.FS.SameFile("f.txt", filepath.Join(dir, "f.txt")); err != nil || !same {
		t.Errorf("SameFile %v %v", same, err)
	}
	if b, err := at.FS.ReadTail("f.txt", 100); err != nil || string(b) != "in the tree" {
		t.Errorf("ReadTail %q %v", b, err)
	}
	if err := os.Symlink("f.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if got, err := at.FS.Readlink("link"); err != nil || got != "f.txt" {
		t.Errorf("Readlink %q %v", got, err)
	}
	if err := at.FS.Remove("new/h.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "new")); err == nil {
		t.Error("a relative write landed at the caller's root")
	}
	// A command with no Dir, a relative Dir and an absolute Dir; none inherits the caller's project root.
	for dirArg, want := range map[string]string{"": dir, "new": filepath.Join(dir, "new"), w.Root: w.Root} {
		out := at.Run(base.Cmd{Dir: dirArg, Argv: []string{"sh", "-c", `pwd -P; printf '%s' "${AI_DLC_PROJECT_ROOT-unset}"`}})
		real, err := filepath.EvalSymlinks(want)
		if err != nil {
			t.Fatal(err)
		}
		if out.Exit != 0 || string(out.Stdout) != real+"\nunset" {
			t.Errorf("Dir %q: exit %d, printed %q, want %q", dirArg, out.Exit, out.Stdout, real+"\nunset")
		}
	}
	// The command is handed on with the name in its Unset list, after whatever the caller already unset.
	var seen []base.Cmd
	rec := w
	rec.Run = func(c base.Cmd) base.Out { seen = append(seen, c); return base.Out{} }
	rec.Run(base.Cmd{Argv: []string{"true"}})
	closeWorldAt(rec, dir).Run(base.Cmd{Argv: []string{"true"}, Unset: []string{"GIT_DIR"}})
	if len(seen) != 2 || len(seen[0].Unset) != 0 || strings.Join(seen[1].Unset, " ") != "GIT_DIR AI_DLC_PROJECT_ROOT" || seen[1].Dir != dir {
		t.Errorf("commands handed on: %+v", seen)
	}
	// The layout is the tree's own, whatever the caller's is.
	closeTestPut(t, filepath.Join(dir, "core", "skills", "ai-dlc", "SKILL.md"), "x")
	if got := closeWorldAt(w, dir).Layout; got != base.Distribution {
		t.Errorf("a tree with the distribution's marker: layout %v", got)
	}
	closeTestPut(t, filepath.Join(dir, ".claude", "skills", "ai-dlc", "SKILL.md"), "x")
	if got := closeWorldAt(w, dir).Layout; got != base.Installed {
		t.Errorf("a tree with both markers: layout %v", got)
	}
}
