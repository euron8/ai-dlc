package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// With no GIT_DIR an opened project asks git once, however often its guard is called. A set one is judged each time: an
// empty one names no repository, so it is refused.
func TestOwnGitAsksOnceWithoutTheVariable(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	other, _ := basetest.World(t)
	for _, r := range []struct {
		name, value, says string
		set               bool
		asks              int // over three calls
	}{
		{name: "unset", asks: 1},
		{name: "right", set: true, value: w.Root + "/.git", asks: 6},
		{name: "wrong", set: true, value: other.Root + "/.git", asks: 6, says: "names " + other.Root + "/.git, and"},
		{name: "empty", set: true, asks: 6, says: "names no git repository"},
	} {
		in := w
		if r.set {
			in = basetest.Inherit(w, "GIT_DIR", r.value)
		}
		asks, run := 0, in.Run
		in.Run = func(c base.Cmd) base.Out { asks++; return run(c) }
		p, err := ProjOpen(in, w.Root)
		must(t, err)
		asks = 0
		for range 3 {
			dir, err := p.OwnGit()
			if r.says == "" && (err != nil || dir != w.Root+"/.git") || r.says != "" && (err == nil || dir != "" || !strings.Contains(err.Error(), r.says)) {
				t.Errorf("%s: %q %v, want %q", r.name, dir, err, r.says)
			}
		}
		if asks != r.asks {
			t.Errorf("%s: git was asked %d times, want %d", r.name, asks, r.asks)
		}
	}
}

// ownRepositories is an installed project with one commit, and beside it a linked worktree of it (linked), a repository whose git
// directory is elsewhere (apart, held) and a directory that is no repository (none). Its readers write nothing.
var ownRepositories = basetest.Share(func(m *basetest.Making) error {
	w := m.World
	gitMade(w, w.Root, "commit", "-q", "--allow-empty", "-m", "one")
	gitMade(w, w.Root, "worktree", "add", "-q", "--detach", m.Place("linked"))
	gitMade(w, w.Root, "init", "-q", "--separate-git-dir", m.Place("held"), m.Place("apart"))
	return os.Mkdir(m.Place("none"), 0o755)
}, basetest.Installed())

// With no GIT_DIR the guard's answer is base's, whatever holds the git directory, and so are its words when there is none.
func TestOwnGitAnswersAsBaseDoes(t *testing.T) {
	basetest.Beside(t)
	w, _, places := ownRepositories.ReadOnly(t)
	beside := filepath.Dir(w.Root)
	linked, apart, none := places["linked"], places["apart"], places["none"]
	if info, err := os.Lstat(apart + "/.git"); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the control: .git was to be a file: %v %v", info, err)
	}
	for root, want := range map[string]string{w.Root: w.Root + "/.git", linked: w.Root + "/.git/worktrees/linked", apart: beside + "/held", none: ""} {
		p, err := ProjOpen(w, root)
		must(t, err)
		judged, why := base.OwnGitDir(w, root)
		if judged != want || (why == nil) != (want != "") {
			t.Fatalf("the control: base says %q %v of %s", judged, why, root)
		}
		for range 2 {
			if dir, err := p.OwnGit(); dir != judged || (err == nil) != (why == nil) || err != nil && err.Error() != why.Error() {
				t.Errorf("%s: %q %v, and base says %q %v", root, dir, err, judged, why)
			}
		}
	}
	if dir, err := (Proj{}).OwnGit(); err == nil || dir != "" {
		t.Errorf("no project: %q", dir)
	}
}

// A World says GIT_DIR is set exactly when its commands get it, so none reaches git without being judged: the test kit's
// World, and the program's own.
func TestTheWorldSaysWhatItsCommandsGet(t *testing.T) {
	k, _ := basetest.World(t, basetest.Installed())
	gets := func(w base.World) (value string, has bool) {
		out := w.Run(base.Cmd{Dir: k.Root, Argv: []string{"/usr/bin/env"}})
		if !strings.Contains("\n"+string(out.Stdout), "\nHOME=") {
			t.Fatalf("the control: a command starts with %q %v", out.Stdout, out.Err)
		}
		for _, line := range strings.Split(string(out.Stdout), "\n") {
			if v, is := strings.CutPrefix(line, "GIT_DIR="); is {
				return v, true
			}
		}
		return "", false
	}
	agree := func(name string, w base.World, want string, set bool) {
		if got, has := gets(w); has != set || w.EnvSet("GIT_DIR") != set || got != want || w.Env("GIT_DIR") != want {
			t.Errorf("%s: a command gets %q (%v), and the World says %q (%v)", name, got, has, w.Env("GIT_DIR"), w.EnvSet("GIT_DIR"))
		}
	}
	agree("the kit's", k, "", false)
	agree("the kit's with one", basetest.Inherit(k, "GIT_DIR", "/x"), "/x", true)
	agree("the kit's with an empty one", basetest.Inherit(k, "GIT_DIR", ""), "", true)
	for value, says := range map[string]string{k.Root + "/.git": "", k.Root + "/nowhere": "names no git repository", "": "names no git repository"} {
		t.Setenv("GIT_DIR", value)
		w := base.RealWorld()
		agree("the program's", w, value, true)
		p, err := ProjOpen(w, k.Root)
		must(t, err)
		if dir, err := p.OwnGit(); says == "" && (err != nil || dir != k.Root+"/.git") || says != "" && (err == nil || !strings.Contains(err.Error(), says)) {
			t.Errorf("GIT_DIR=%q: %q %v", value, dir, err)
		}
	}
	must(t, os.Unsetenv("GIT_DIR")) // t.Setenv puts back what was there
	agree("the program's without one", base.RealWorld(), "", false)
}
