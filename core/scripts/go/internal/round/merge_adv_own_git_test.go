package round

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A merge and the owed set of a subject with a base are refused, with nothing written, when the GIT_DIR they inherit
// names another repository or none; the project's own changes no answer. The other repository is a copy that holds
// every commit. The plain map has no part of a commit to hash, and says the same under each.
func TestMergeAdvInheritedGitDir(t *testing.T) {
	s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 2)
	s.save()
	w, own, other := s.w, s.w.Root+"/.git", filepath.Join(t.TempDir(), "other.git")
	if err := os.CopyFS(other, os.DirFS(own)); err != nil {
		t.Fatal(err)
	}
	derived := append(append([]string{"--derived"}, s.Args...), s.dir())
	had := len(s.ctl.Stdout())
	if r := MergeMap(w, derived[1:]); r.Exit != 0 || len(s.ctl.Stdout()) == had {
		t.Fatalf("the plain map: exit %d %s", r.Exit, s.ctl.Stderr())
	}
	plain := s.ctl.Stdout()[had:]
	for _, c := range []struct{ env, plain string }{{other, other}, {other + "/nowhere", ""}, {own, own}} {
		x := basetest.Inherit(w, "GIT_DIR", c.env)
		if out := base.Git(x, w.Root, "rev-parse", "--absolute-git-dir"); strings.TrimSpace(string(out.Stdout)) != c.plain || (out.Exit == 0) != (c.plain != "") {
			t.Fatalf("the control: plain git under GIT_DIR=%s says %q, exit %d", c.env, out.Stdout, out.Exit)
		}
		run, started := x.Run, 0
		x.Run = func(cmd base.Cmd) base.Out {
			if !slices.Contains(cmd.Argv, "--absolute-git-dir") { // base.OwnGitDir asks what GIT_DIR names
				started++
				for _, name := range base.GitVars() {
					if !slices.Contains(cmd.Unset, name) {
						t.Errorf("%q keeps the caller's %s", cmd.Argv, name)
					}
				}
			}
			return run(cmd)
		}
		s.w = x
		had := len(s.ctl.Stdout())
		if r := MergeMap(x, derived[1:]); r.Exit != 0 || s.ctl.Stdout()[had:] != plain {
			t.Errorf("the plain map with GIT_DIR=%s: exit %d %q", c.env, r.Exit, s.ctl.Stdout()[had:])
		}
		if c.env != own {
			was, had := s.tree(), len(s.ctl.Stderr())
			if r := MergeMap(x, derived); r.Exit != 2 || !strings.Contains(s.ctl.Stderr()[had:], "GIT_DIR") || !strings.Contains(s.ctl.Stderr()[had:], c.env) {
				t.Errorf("the owed set with GIT_DIR=%s: exit %d %s", c.env, r.Exit, s.ctl.Stderr()[had:])
			}
			s.same("the owed set", was)
			s.refused("the merge", 2, "GIT_DIR")
			continue
		}
		if r := MergeMap(x, derived); r.Exit != 0 {
			t.Errorf("the owed set with the project's own GIT_DIR: exit %d %s", r.Exit, s.ctl.Stderr())
		}
		if r, out := s.merge(); r.Exit != 0 || s.tree()[s.out()] == "" {
			t.Errorf("the merge with the project's own GIT_DIR: exit %d %s %s", r.Exit, out, s.ctl.Stderr())
		}
		if started == 0 {
			t.Error("the control: no git call was seen")
		}
	}
}

// From a second pass on, both ask git when the rulebook took the rule. The project's own GIT_DIR changes neither answer.
func TestMergeAdvInheritedGitDirSecondPass(t *testing.T) {
	s := mergeAdvMainTestNarrow(t, mergeAdvDeriveSubject, mergeAdvMainTestLastPart)
	s.owe("2")
	s.save()
	w := s.w
	owed := func(w base.World) string {
		had := len(s.ctl.Stdout())
		if r := MergeMap(w, append(append([]string{"--derived"}, s.Args...), s.dir())); r.Exit != 0 {
			t.Fatalf("the owed set: exit %d %s", r.Exit, s.ctl.Stderr())
		}
		return s.ctl.Stdout()[had:]
	}
	plain := owed(w)
	if !strings.HasPrefix(plain, "2\t") || strings.Count(plain, "\n") != 1 {
		t.Fatalf("the control: the owed set is not part 2 alone, where the first pass left its MAJOR: %q", plain)
	}
	x := basetest.Inherit(w, "GIT_DIR", w.Root+"/.git")
	run, era := x.Run, 0
	x.Run = func(cmd base.Cmd) base.Out {
		if slices.ContainsFunc(cmd.Argv, func(a string) bool {
			return a == "--is-inside-work-tree" || a == "--is-shallow-repository" || a == "-S"+ConvEraToken || a == "-S"+ConvNarrowEraToken
		}) {
			era++
		}
		if !slices.Contains(cmd.Argv, "--absolute-git-dir") { // base.OwnGitDir asks what GIT_DIR names
			for _, name := range base.GitVars() {
				if !slices.Contains(cmd.Unset, name) {
					t.Errorf("%q keeps the caller's %s", cmd.Argv, name)
				}
			}
		}
		return run(cmd)
	}
	if got := owed(x); got != plain || era == 0 {
		t.Errorf("the owed set with the project's own GIT_DIR: %q, want %q; questions of the rule seen: %d", got, plain, era)
	}
	s.w, era = x, 0
	if r, out := s.merge(); r.Exit != 0 || s.tree()[s.out()] == "" || era == 0 {
		t.Errorf("the merge with the project's own GIT_DIR: exit %d %s %s; questions of the rule seen: %d", r.Exit, out, s.ctl.Stderr(), era)
	}
}

// A git hook of the project exports the project's own GIT_DIR, and the subject may lie in a story's worktree.
func TestMergeMapOfASubjectInASecondWorktree(t *testing.T) {
	tree := filepath.Join(t.TempDir(), "dev")
	w, ctl := mergeMadeOf(map[string]string{"a": "a\n"}, nil, true).copy(t, tree, []basetest.WhyChange{basetest.OnlyThisTest})
	s := mergeAdvMainTestOver(t, w, ctl, mergeAdvDeriveSubject, "1", 2, "")
	s.save()
	convTestGit(t, w, w.Root, "2026-01-01T00:00:00Z", "add", "-A", "-f")
	convTestGit(t, w, w.Root, "2026-01-01T00:00:00Z", "commit", "-q", "-m", "all")
	convTestGit(t, w, tree, "", "checkout", "-q", "--detach", strings.TrimSpace(string(mergeGit(w, w.Root, "rev-parse", "HEAD").Stdout)))
	own, story := w.Root+"/.git", w.Root+"/.git/worktrees/dev"
	other, _ := basetest.World(t)
	for _, c := range []struct {
		root, env string
		exit      int
	}{
		{tree, own, 0}, {tree, story, 0}, {w.Root, own, 0}, {w.Root, story, 2},
		{tree, other.Root + "/.git", 2}, {tree, "/nowhere", 2}, {tree, "", 2},
	} {
		args := append(append([]string{"--derived"}, s.Args...), c.root+"/"+s.dir())
		had := len(s.ctl.Stdout())
		if r := MergeMap(w, args); r.Exit != 0 {
			t.Fatalf("%s without GIT_DIR: exit %d %s", c.root, r.Exit, s.ctl.Stderr())
		}
		plain := s.ctl.Stdout()[had:]
		had, said := len(s.ctl.Stdout()), len(s.ctl.Stderr())
		r := MergeMap(basetest.Inherit(w, "GIT_DIR", c.env), args)
		if out := s.ctl.Stdout()[had:]; r.Exit != c.exit || c.exit == 0 && out != plain || c.exit != 0 && !strings.Contains(s.ctl.Stderr()[said:], "GIT_DIR") {
			t.Errorf("%s with GIT_DIR=%q: exit %d, want %d; %q %s", c.root, c.env, r.Exit, c.exit, out, s.ctl.Stderr()[said:])
		}
	}
}
