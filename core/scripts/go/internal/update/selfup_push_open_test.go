package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Each test here is degree 4 of the standards' 5.10: a copy of the prepared world that the test changes with git. selfupPushWorldMake says why.

// selfupStopped is a project where a push was stopped after its move: it stands on the self-update's branch, the note of that push is
// there, the remote has nothing, and an installed file holds only the beginning of its content, which a push that is taken up puts
// back. The branch side changes the file path from the old commit; it is made before the push.
type selfupStopped struct {
	*selfupPushWorld
	again, branch string
}

func selfupStoppedMake(t *testing.T, path string) *selfupStopped {
	t.Helper()
	x := selfupPushWorldMake(t)
	x.git("checkout", "-q", "-b", "side")
	x.put(x.placed(path), "side\n")
	x.git("add", "-A")
	x.git("commit", "-q", "-m", "side")
	x.git("checkout", "-q", x.old)
	x.passed()
	x.hook("#!/bin/sh\ncp .git/ai-dlc-pull/" + selfupNoteName + " .git/kept\n")
	r, out := x.push()
	if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
		t.Fatalf("%+v\n%s\n%s", r, out, x.c.Stderr())
	}
	s := &selfupStopped{selfupPushWorld: x, branch: r.Values["branch"]}
	x.put(".git/ai-dlc-pull/"+selfupNoteName, x.read(".git/kept"))
	s.again = s.note().Again
	x.git("--git-dir", x.bare, "update-ref", "-d", "refs/heads/"+s.branch)
	x.hook(selfupHookText)
	x.put(x.place(selfupTool), "1.2")
	return s
}

// placed is where a file of the side branch stands: the tool file at its installed place, any other where it is named.
func (x *selfupPushWorld) placed(path string) string {
	if path == selfupTool {
		return x.place(path)
	}
	return path
}

func (s *selfupStopped) note() selfupNote {
	s.t.Helper()
	n, err := selfupNoteParse([]byte(s.read(".git/ai-dlc-pull/" + selfupNoteName)))
	must(s.t, err)
	return n
}

// state is HEAD, the index, the files, the branches, the remote and the note.
func (s *selfupStopped) state() string {
	s.t.Helper()
	return strings.Join([]string{s.read(".git/HEAD"), s.git("rev-parse", "HEAD"), s.git("ls-files", "-s"),
		s.git("status", "--porcelain", "-uall"), s.read(s.place(selfupTool)), s.git("for-each-ref"), s.remote(),
		s.read(".git/ai-dlc-pull/" + selfupNoteName)}, "\n--\n")
}

// refuses is a push that answers UNDECIDED, names the operation and the command to run, and leaves everything, the mark too.
func (s *selfupStopped) refuses(operation, mark string) {
	s.t.Helper()
	was := s.state()
	r, out := s.push()
	if r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") || !strings.Contains(out, operation) ||
		!strings.Contains(out, "nothing was changed") || !strings.Contains(out, "Then run `"+s.again+"`") {
		s.t.Errorf("not refused for %q: %+v\n%s\n%s", operation, r, out, s.c.Stderr())
	}
	if now := s.state(); now != was {
		s.t.Errorf("something was changed:\n%s\nthen\n%s", was, now)
	}
	if _, err := os.Lstat(filepath.Join(s.w.Root, ".git", mark)); err != nil {
		s.t.Errorf("the operation is no longer open: %v", err)
	}
}

func TestSelfupPushOpenMergeIsNotTakenUp(t *testing.T) {
	basetest.Beside(t)
	s := selfupStoppedMake(t, "mine/work")
	s.git("merge", "-q", "--no-ff", "--no-commit", "side")
	s.refuses("a merge is in progress in the project", "MERGE_HEAD")
}

// The same state with no operation open is taken up: the file is put back and the commit reaches the remote.
func TestSelfupPushOpenNoneIsTakenUp(t *testing.T) {
	basetest.Beside(t)
	s := selfupStoppedMake(t, "mine/work")
	sha := s.git("rev-parse", "HEAD")
	r, out := s.push()
	if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || s.remote() != sha+" refs/heads/"+s.branch || s.read(s.place(selfupTool)) != "1.2.0\n" {
		t.Errorf("%+v\n%s\n%s", r, out, s.c.Stderr())
	}
}

// A rebase leaves the project on no branch; the answer names the rebase, not that alone.
func TestSelfupPushOpenRebaseIsNamed(t *testing.T) {
	basetest.Beside(t)
	s := selfupStoppedMake(t, selfupTool)
	s.git("checkout", "-q", "--", s.place(selfupTool)) // git starts no rebase over a changed file
	out := base.Git(s.w, s.w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "rebase", "side")
	if _, err := os.Lstat(filepath.Join(s.w.Root, ".git/rebase-merge")); out.Exit == 0 || err != nil {
		t.Fatalf("no rebase stopped: %d %s%s %v", out.Exit, out.Stdout, out.Stderr, err)
	}
	s.refuses("a rebase is in progress in the project", "rebase-merge")
}

// An operation that begins while the pre-push file runs: the refused push is not taken back.
func TestSelfupPushOpenedByTheHookIsNotTakenBack(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.passed()
	x.hook("#!/bin/sh\ngit rev-parse HEAD >.git/MERGE_HEAD\nexit 7\n")
	r, out := x.push()
	branch := r.Values["branch"]
	if r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 7 ") || !strings.HasPrefix(branch, selfupBranchHead) {
		t.Fatalf("%+v\n%s\n%s", r, out, x.c.Stderr())
	}
	// The move printed the command too, so the lines are held to the one that names the operation.
	said := ""
	for _, l := range strings.Split(x.c.Stderr(), "\n") {
		if strings.Contains(l, "a merge is in progress in the project") {
			said = l
		}
	}
	note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
	must(t, err)
	if !strings.Contains(said, "the project is on "+base.ShownName(branch)+", and ") || !strings.Contains(said, "nothing was changed") ||
		!strings.Contains(said, "Then run `"+note.Again+"`") {
		t.Errorf("why it was not taken back:\n%s", x.c.Stderr())
	}
	if x.git("symbolic-ref", "--short", "HEAD") != branch || x.git("rev-parse", "HEAD") != note.Commit || x.remote() != "" {
		t.Error("the project was moved, or something was pushed")
	}
	if got := x.git("status", "--porcelain", "--untracked-files=no"); got != "" {
		t.Errorf("files were changed: %s", got)
	}
	if x.read(".git/MERGE_HEAD") != note.Commit+"\n" {
		t.Error("the operation is no longer open")
	}
}

// The pre-push file takes the project back to its branch and refuses. The self-update's branch is named while it is there, from off it
// too, and not once the file has deleted it.
func TestSelfupPushOpenedByTheHookOffItsBranch(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, then string
		left       bool
	}{
		{"a merge is open", "git rev-parse HEAD >.git/MERGE_HEAD\n", true},
		{"the branch is deleted", "git branch -q -D \"$b\"\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := selfupPushWorldMake(t)
			x.passed()
			x.hook("#!/bin/sh\nb=$(git symbolic-ref --short HEAD)\ngit checkout -q -\n" + c.then + "exit 7\n")
			r, out := x.push()
			if r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 7 ") {
				t.Fatalf("%+v\n%s\n%s", r, out, x.c.Stderr())
			}
			note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
			must(t, err)
			if on := x.git("symbolic-ref", "--short", "HEAD"); strings.HasPrefix(on, selfupBranchHead) {
				t.Fatalf("the file left the project on %s", on)
			}
			if named := strings.Contains(out, "\nbranch: "+note.Branch+"\n"); named != c.left || strings.Contains(out, "\nbranch: ") != c.left {
				t.Errorf("the branch line:\n%s", out)
			}
			if there := x.git("for-each-ref", "refs/heads/"+note.Branch) != ""; there != c.left {
				t.Errorf("the branch is there: %v", there)
			}
		})
	}
}

// A push run again from off the self-update's branch, with an operation open, takes nothing up and still names that branch while it
// is there. Nothing else is named.
func TestSelfupPushOpenOffItsBranchIsNamed(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name    string
		deleted bool
	}{{"the branch is there", false}, {"the branch is gone", true}} {
		t.Run(c.name, func(t *testing.T) {
			s := selfupStoppedMake(t, "mine/work")
			s.git("checkout", "-q", "--", s.place(selfupTool))
			s.git("checkout", "-q", s.old)
			if c.deleted {
				s.git("branch", "-q", "-D", s.branch)
			}
			s.git("merge", "-q", "--no-ff", "--no-commit", "side")
			s.refuses("a merge is in progress in the project", "MERGE_HEAD")
			_, out := s.push()
			if strings.Contains(out, "\nbranch: "+s.branch+"\n") == c.deleted || strings.Contains(out, "\nbranch: ") == c.deleted ||
				strings.Contains(out, "gate-record: ") || strings.Contains(out, "\nsha: ") {
				t.Errorf("the lines:\n%s", out)
			}
		})
	}
}

// A rebase that begins while the pre-push file runs leaves HEAD on no branch: the refused push is not taken back, and the answer names
// the rebase. The file leaves the marks alone, with HEAD detached; with no mark beside the detached HEAD the answer is that alone.
func TestSelfupPushOpenedByTheHookOnNoBranch(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, mark string
		rebase     bool
	}{
		{"a rebase", "mkdir .git/rebase-merge\n", true},
		{"no operation", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			x := selfupPushWorldMake(t)
			x.passed()
			x.hook("#!/bin/sh\ngit rev-parse HEAD >.git/detached && mv .git/detached .git/HEAD\n" + c.mark + "exit 7\n")
			r, out := x.push()
			if r.Exit != 1 || !strings.HasPrefix(out, "HOOK-REFUSED 7 ") {
				t.Fatalf("%+v\n%s\n%s", r, out, x.c.Stderr())
			}
			note, err := selfupNoteParse([]byte(x.read(".git/ai-dlc-pull/" + selfupNoteName)))
			must(t, err)
			branch := note.Branch
			if !strings.HasPrefix(branch, selfupBranchHead) || !strings.Contains(out, "\nbranch: "+branch+"\n") {
				t.Fatalf("the branch that is left is not named: %+v\n%s", note, out)
			}
			said := x.c.Stderr()
			named := strings.Contains(said, "the project is on no branch, and a rebase is in progress in the project") &&
				strings.Contains(said, "nothing was changed")
			if !strings.Contains(said, "the project is on no branch") || named != c.rebase || strings.Contains(said, "is in progress") != c.rebase {
				t.Errorf("why it was not taken back:\n%s", said)
			}
			if x.read(".git/HEAD") != note.Commit+"\n" || x.git("rev-parse", "refs/heads/"+branch) != note.Commit || x.remote() != "" {
				t.Error("the project was moved, or something was pushed")
			}
			if got := x.git("status", "--porcelain", "--untracked-files=no"); got != "" {
				t.Errorf("files were changed: %s", got)
			}
		})
	}
}
