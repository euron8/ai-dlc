package basetest

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ai-dlc/internal/base"
)

// Inherit is w as a caller with one more variable in its environment sees it: the World's Env and HasEnv answer it, and every
// command that does not drop it gets it. A World's own commands start in CleanEnv, so SetEnv alone reaches none.
func Inherit(w base.World, name, value string) base.World {
	run, env, has := w.Run, w.Env, w.EnvSet
	w.Env = func(n string) string {
		if n == name {
			return value
		}
		return env(n)
	}
	w.HasEnv = func(n string) bool { return n == name || has(n) }
	w.Run = func(c base.Cmd) base.Out {
		if !slices.Contains(c.Unset, name) {
			c.Env = append([]string{name + "=" + value}, c.Env...)
		}
		return run(c)
	}
	return w
}

// Refs is a GIT_REFERENCE_BACKEND that makes a git of w's project read its refs from a copy of gitDir whose HEAD is
// the commit at. It fails the test unless a plain git shows it, but a git too old for the variable is logged.
func Refs(t *testing.T, w base.World, gitDir, at string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "refs.git")
	if err := os.CopyFS(dir, os.DirFS(gitDir)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(at+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const name = "GIT_REFERENCE_BACKEND"
	value := "files://" + dir
	ask := func(w base.World) string {
		return base.TrimSpaceC(string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout))
	}
	plain := ask(w)
	switch got := ask(Inherit(w, name, value)); {
	case plain == at:
		t.Fatalf("the control: HEAD is already %s", at)
	case got == plain:
		t.Logf("%s is not shown: %s does not follow it", name, base.TrimSpaceC(string(base.Git(w, w.Root, "version").Stdout)))
	case got != at:
		t.Fatalf("the control: plain git under %s says HEAD is %q, want %s", name, got, at)
	}
	return value
}
