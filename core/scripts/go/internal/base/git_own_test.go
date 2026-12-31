package base_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// committedWithWorktree is an installed project with one commit and a detached linked worktree beside it.
var committedWithWorktree = basetest.Prepare(func(m *basetest.Making) error {
	for _, args := range [][]string{{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one"},
		{"worktree", "add", "-q", "--detach", m.Place("linked")}} {
		if out := base.Git(m.World, m.World.Root, args...); out.Err != nil || out.Exit != 0 {
			return fmt.Errorf("git %q: %v %s", args, out.Err, out.Stderr)
		}
	}
	return nil
}, basetest.Installed())

// A failure that stands on several lines, or holds a byte that does not print, ends the sentence with one line.
func TestGitSaidOneLine(t *testing.T) {
	for text, want := range map[string]string{
		"git failed": ": git failed",
		"a\nb":       ": a",
		"x\x01y":     ": " + strconv.Quote("x\x01y"),
	} {
		if got := base.GitSaid(base.Out{Err: errors.New(text)}); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

// The worktree's own GIT_DIR passes, as a git hook exports it; another repository's, or none, is refused by name.
func TestOwnGitDir(t *testing.T) {
	basetest.Beside(t)
	w, c, places := committedWithWorktree.Copy(t)
	beside := func(name string) string { return filepath.Join(filepath.Dir(w.Root), name) }
	own, other, empty, linked := w.Root+"/.git", beside("other"), beside("empty"), places["linked"]
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{other, empty, w.Root + "/sub"} {
		must(os.MkdirAll(dir, 0o755))
	}
	basetest.EmptyAt(t, w, other)
	must(os.Symlink(own, beside("link")))
	inTree := own + "/worktrees/linked"
	type row struct{ root, own, env, plain, says string }
	rows := []row{
		{w.Root, own, "", own, ""}, {w.Root, own, "GIT_DIR=" + own, own, ""}, {w.Root, own, "GIT_DIR=.git", own, ""},
		{w.Root, own, "GIT_DIR=" + beside("link"), own, ""}, {w.Root + "/sub", own, "GIT_DIR=" + own, own, ""},
		{w.Root, own, "GIT_DIR=" + other + "/.git", other + "/.git", "names " + other + "/.git, and"},
		{w.Root, own, "GIT_DIR=" + other + "/nowhere", "", "GIT_DIR (" + other + "/nowhere) names no git repository"}, {w.Root, own, "GIT_DIR=", "", "names no git repository"},
		// a linked worktree has a git directory of its own: its repository's is another one
		{linked, inTree, "", inTree, ""}, {linked, inTree, "GIT_DIR=" + inTree, inTree, ""}, {linked, inTree, "GIT_DIR=.git", inTree, ""},
		{linked, inTree, "GIT_DIR=" + own, own, "names " + own + ", and"}, {w.Root, own, "GIT_DIR=" + inTree, inTree, "names " + inTree + ", and"},
		// the other variables are not judged here, and are not mistaken for GIT_DIR
		{w.Root, own, "GIT_WORK_TREE=/nowhere/x", "", ""}, {w.Root, own, "GIT_COMMON_DIR=" + other + "/nowhere", "", ""}, {w.Root, own, "GIT_REFERENCE_BACKEND=no such", "", ""},
	}
	run := w.Run
	check := func(r row) {
		t.Helper()
		name, value, _ := strings.Cut(r.env, "=")
		if name != "" {
			c.SetEnv(name, value)
			defer c.SetEnv(name, "")
		}
		// What a command inherits. The test kit itself hands on no git variable, so the control shows that this
		// one reaches git: a plain call answers for the repository GIT_DIR names, or fails when it names none.
		w.Run = func(cmd base.Cmd) base.Out {
			if name != "" && !strings.Contains(" "+strings.Join(cmd.Unset, " ")+" ", " "+name+" ") {
				cmd.Env = append([]string{r.env}, cmd.Env...)
			}
			return run(cmd)
		}
		if out := base.Git(w, r.root, "rev-parse", "--absolute-git-dir"); strings.TrimSpace(string(out.Stdout)) != r.plain || (out.Exit == 0) != (r.plain != "") {
			t.Fatalf("%q: the control: plain git in %s says %q, exit %d, want %q", r.env, r.root, out.Stdout, out.Exit, r.plain)
		}
		dir, err := base.OwnGitDir(w, r.root)
		if r.says == "" && (err != nil || dir != r.own) {
			t.Errorf("%q in %s: %q %v, want %s", r.env, r.root, dir, err, r.own)
		}
		if r.says != "" && (err == nil || dir != "" || !strings.Contains(err.Error(), "GIT_DIR") || !strings.Contains(err.Error(), r.says) || !strings.Contains(err.Error(), r.own)) {
			t.Errorf("%q in %s: %q %v, want a refusal that says %q and names %s", r.env, r.root, dir, err, r.says, r.own)
		}
	}
	for _, r := range rows {
		check(r)
	}
	// One directory under two spellings, where the disk takes both.
	if _, err := os.Stat(w.Root + "/.GIT"); err == nil {
		check(row{w.Root, own, "GIT_DIR=" + w.Root + "/.GIT", w.Root + "/.GIT", ""})
		must(os.WriteFile(linked+"/.git", []byte("gitdir: "+w.Root+"/.GIT/worktrees/linked\n"), 0o644))
		check(row{linked, inTree, "", w.Root + "/.GIT/worktrees/linked", ""})
	}
	// A git that cannot be started, at the first question and at the second.
	for n := 1; n <= 2; n++ {
		calls := 0
		w.Run = func(cmd base.Cmd) base.Out {
			if calls++; calls == n {
				return base.Out{Err: errors.New("no git here")}
			}
			return run(cmd)
		}
		if dir, err := base.OwnGitDir(w, w.Root); err == nil || dir != "" || !strings.Contains(err.Error(), "no git here") || strings.Contains(err.Error(), "names no") {
			t.Errorf("git not started at question %d: %q %v", n, dir, err)
		}
	}
	w.Run = run
	for root, says := range map[string]string{"": "no project is named", empty: "git finds no repository at " + empty} {
		if dir, err := base.OwnGitDir(w, root); err == nil || !strings.HasPrefix(err.Error(), says) {
			t.Errorf("root %q: %q %v, want %q", root, dir, err, says)
		}
	}
}

// Where GIT_DIR is not in the environment, git is asked once. One that is there is always judged: an empty one is refused.
func TestOwnGitDirAsksOnceWithoutGitDir(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	run, asked := w.Run, 0
	w.Run = func(cmd base.Cmd) base.Out {
		asked++
		return run(cmd)
	}
	for _, r := range []struct {
		name string
		w    base.World
		dir  string
		want int
	}{
		{"not there", w, w.Root + "/.git", 1},
		{"the project's own", basetest.Inherit(w, "GIT_DIR", w.Root+"/.git"), w.Root + "/.git", 2},
		{"empty", basetest.Inherit(w, "GIT_DIR", ""), "", 2},
	} {
		asked = 0
		dir, err := base.OwnGitDir(r.w, w.Root)
		if dir != r.dir || (err == nil) != (r.dir != "") || asked != r.want {
			t.Errorf("GIT_DIR %s: %q %v, asked %d times, want %d", r.name, dir, err, asked, r.want)
		}
	}
}
