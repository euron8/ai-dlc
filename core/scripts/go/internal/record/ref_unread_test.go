package record_test

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A branch whose file git cannot read is told from a name that no branch has, whatever the name is.
func TestRefUnread(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	git := func(args ...string) base.Out {
		return w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Unset: base.GitVars()})
	}
	must := func(args ...string) string {
		t.Helper()
		out := git(append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v, exit %d: %s", args, out.Err, out.Exit, out.Stderr)
		}
		return strings.TrimSpace(string(out.Stdout))
	}
	want := func(name string, unread bool) {
		t.Helper()
		if out, got := record.RefUnread(git, name); got != unread {
			t.Errorf("%.40q: unread %v, want %v: %s", name, got, unread, out.Stderr)
		}
	}
	want("HEAD", false) // no commit yet
	must("commit", "-q", "--allow-empty", "-m", "x")
	must("branch", "shut")
	must("update-ref", "refs/remotes/origin/far", "HEAD")
	must("branch", "one")
	const nothing = "1111111111111111111111111111111111111111\n"
	write := func(file, text string) {
		t.Helper()
		if err := os.WriteFile(w.Root+"/.git/"+file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("refs/heads/broken", nothing)
	head := w.Root + "/.git/" + must("symbolic-ref", "HEAD")
	for _, file := range []string{w.Root + "/.git/refs/heads/shut", w.Root + "/.git/refs/remotes/origin/far", head} {
		if err := os.Chmod(file, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	}
	for name, unread := range map[string]bool{
		"shut": true, "broken": true, "origin/far": true, "HEAD": true,
		"nosuch": false, "one/below": false, strings.Repeat("n", 300): false, "a b": false, "a..b": false, "-x": false, "": false,
	} {
		want(name, unread)
	}
	must("symbolic-ref", "HEAD", "refs/heads/none")
	want("HEAD", false)
	must("symbolic-ref", "HEAD", "refs/heads/broken")
	want("HEAD", true)
	if out, _ := record.RefUnread(git, "HEAD"); !strings.Contains(base.GitSaid(out), "refs/heads/broken is there and leads to no commit") {
		t.Errorf("the reason: %q", base.GitSaid(out))
	}
	for text, unread := range map[string]bool{
		"error: unable to open .git/objects/3b: Permission denied\n":                 true,
		"hint: x\nerror: unable to open object pack directory: x: Permission denied": true,
		"hint:   3b11 commit 2030-01-01 - error: unable to open the file\n":          false,
		"error: unable to normalize alternate object path: x\n":                      false, "": false,
	} {
		if got := record.ObjectUnread(base.Out{Stderr: []byte(text)}); got != unread {
			t.Errorf("%q: unread %v, want %v", text, got, unread)
		}
	}
	write("HEAD", nothing) // checked out by its id
	want("HEAD", true)
	w.Run = func(base.Cmd) base.Out { return base.Out{Err: base.ErrTimeout} }
	want("nosuch", true)
	want("HEAD", true)
}
