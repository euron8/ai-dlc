package release

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// stopped runs a step as the program itself in another process, waits until its git has run the command
// that holds the words given, ends the process there, and gives its exit and what it said.
func (l *leadLab) stopped(words string, args ...string) (int, string) {
	l.t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		l.t.Fatal(err)
	}
	dir := l.t.TempDir()
	// Once: the command is run, and its answer is held back.
	shim := testSh + "'" + git + "' \"$@\"\nrc=$?\ncase \"$*\" in *'" + words + "'*) if mkdir '" + dir + "/held' 2>/dev/null; then exec sleep 600; fi ;; esac\nexit $rc\n"
	if err := os.WriteFile(dir+"/git", []byte(shim), 0o755); err != nil {
		l.t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestLeadProgram$", "--"}, args...)...)
	cmd.Dir = l.w.Root
	cmd.Env = append(basetest.CleanEnv(), "AI_DLC_LEAD_PROGRAM=yes", "PATH="+dir+":"+os.Getenv("PATH"), leadHomeEnv+"="+l.home, "AI_DLC_PROJECT_ROOT="+l.w.Root)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		l.t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	for !l.there(dir + "/held") {
		select {
		case err := <-ended:
			l.t.Fatalf("%v ended before it was stopped: %v\n%s", args, err, out.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		l.t.Fatal(err)
	}
	<-ended
	return cmd.ProcessState.ExitCode(), out.String()
}

// TestLeadProgram is that other process.
func TestLeadProgram(t *testing.T) {
	if os.Getenv("AI_DLC_LEAD_PROGRAM") == "" {
		return
	}
	for i, a := range os.Args {
		if a == "--" {
			os.Args = append([]string{"ai-dlc-release"}, os.Args[i+1:]...)
			break
		}
	}
	base.Main()
}

// A step that is ended in its middle leaves what the next step can go on from.
func TestLeadStopped(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	member := l.member("First", "one text", "more", nil)
	stamp := []string{"--version", "1.6.0", "--branch", "r", member}
	for _, at := range []string{"cherry-pick", "commit -q"} {
		if exit, said := l.stopped(at, append(strings.Split(LeadStampVerb, " "), stamp...)...); exit != 143 {
			t.Fatalf("a stamp ended at %s: exit %d\n%s", at, exit, said)
		}
		if l.state("r/stamp") != "no file" || !l.there(l.home+"/r/tree/.git") {
			t.Errorf("ended at %s: stamp %q, or no worktree", at, l.state("r/stamp"))
		}
		l.want(LeadPush, 2, "") // it is no stamp
	}
	sha := l.want(LeadStamp, 0, "", stamp...).Values["stamp"]

	open := append(strings.Split(LeadWindowOpenVerb, " "), "--confirmed", "s")
	exit, said := l.stopped("checkout -q --detach", open...)
	if exit != 143 || l.rev("HEAD") != l.base || l.state(leadWindowFile) != "no file" {
		t.Fatalf("a window ended after its checkout: exit %d, HEAD %s, window %q\n%s", exit, l.rev("HEAD"), l.state(leadWindowFile), said)
	}
	// What a killed opening leaves, before and after its checkout, a close clears.
	for _, head := range []string{l.base, sha} {
		l.git("checkout", "-q", "--detach", head)
		put(t, base.World{Root: l.home}, leadWindowFile, leadWindow{"r", sha, l.base, "x", "s"}.text())
		l.want(LeadWindowClose, 0, "")
		if l.rev("HEAD") != l.base || l.state(leadWindowFile) != "no file" {
			t.Errorf("closed from %s: HEAD %s, window %q", head, l.rev("HEAD"), l.state(leadWindowFile))
		}
	}
	l.want(LeadWindowOpen, 0, "", "--confirmed", "s")
}

// The directory of a stamp as the shell program leaves it: its files, a file of a use that is gone, and a
// void one beside it.
func TestLeadReadsTheShellsState(t *testing.T) {
	t.Parallel()
	l := newLeadLabLinked(t, labStampTree)
	sha := l.commit(l.base, "plain\n", map[string]string{"x": "x\n"})
	l.move(sha) // the worktree of a stamp as the shell program left it
	home := base.World{Root: l.home}
	for _, dir := range []string{"r", "r.void-" + l.base[:9]} {
		for name, text := range map[string]string{"branch": "r\n", "base": l.base + "\n", "version": "\n", "on": "\n", "stamp": sha + "\n", "members": sha + "\n",
			"candidates": "", "accept-absent": "", "precheck.rc": "0\n", "precheck.start": "Fri Dec 25 10:00:00 EST 2026\n"} {
			put(t, home, dir+"/"+name, text)
		}
	}
	put(t, home, ".window", "branch r\nstamp "+sha+"\nrestore "+l.base+"\nopened Fri Dec 25 10:00:00 EST 2026\nconfirmed a b\n")
	if r := l.want(LeadWindowStatus, 0, ""); r.Values["held"] != "r" {
		t.Errorf("the window: %+v", r.Values)
	}
	l.want(LeadStatus, 0, "")
	if out := l.c.Stdout(); !strings.Contains(out, "r: stamp "+sha) {
		t.Errorf("status: %s", out)
	}
	l.shell(l.want(LeadPush, 0, "").Values["line"])
	l.want(LeadVerifyPush, 0, "")
	l.want(LeadWindowClose, 0, "")
	l.want(LeadStamp, 1, "S12", "--branch", "r", sha)
	l.want(LeadVoid, 0, "")
}

// The caller may stand in the main checkout, in a linked worktree, or ask for either by another name of
// its directory: the main checkout is the one git lists first.
func TestLeadFindsTheMainCheckout(t *testing.T) {
	t.Parallel()
	l := newLeadLabLinked(t, nil)
	sha := l.commit(l.base, "plain\n", map[string]string{"x": "x\n"})
	sha = l.want(LeadStamp, 0, "", "--branch", "r", sha).Values["stamp"]
	top := l.w.Root
	linked := l.at(l.base).Root
	link := t.TempDir() + "/link"
	if err := os.Symlink(top, link); err != nil {
		t.Fatal(err)
	}
	roots := []string{top, linked, link}
	t.Run("another name", func(t *testing.T) {
		dir := filepath.Dir(filepath.Dir(top))
		roots = append(roots, dir+"/"+anotherName(t, dir, filepath.Base(filepath.Dir(top)))+"/"+filepath.Base(top))
	})
	for _, root := range roots {
		w := l.w
		w.Root, w.Cwd = root, root
		for _, c := range []struct {
			run  func(base.World, []string) base.Result
			args []string
			head string
		}{{LeadWindowOpen, []string{"--confirmed", "s"}, sha}, {LeadWindowClose, nil, l.base}, {ClaimCheck, []string{"--commit", "HEAD"}, l.base}} {
			if r := c.run(w, c.args); r.Exit != 0 || l.rev("HEAD") != c.head {
				t.Errorf("from %s: %+v, the main checkout is at %s, want %s\n%s", root, r, l.rev("HEAD"), c.head, l.c.Stderr())
			}
		}
	}
	w := l.w
	w.Root = top + "/core"
	if err := os.MkdirAll(w.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := ClaimCheck(w, nil); r.Exit != 2 {
		t.Errorf("a root that is not the top of its work tree: %+v", r)
	}
}
