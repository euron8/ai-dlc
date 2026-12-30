package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Whatever operation of git is open, the self-update's push is refused by that operation's name, the project is as it was,
// the mark stands and the remote has nothing. TestApplyInTheMiddle holds each mark to what git itself leaves.
func TestSelfupOpenOperation(t *testing.T) {
	basetest.Beside(t)
	x := selfupPushWorldMake(t)
	x.ready()
	again := x.save()
	const quit = "`git cherry-pick --quit`"
	for _, k := range []struct {
		mark, file string // the mark in .git, and the file that plants it
		said       string
		detached   bool // git leaves a rebase on no branch
		lands      bool // the row goes on to push with the mark taken away: one for each of the two places that ask
	}{
		{"rebase-merge", "rebase-merge/head-name", "a rebase is in progress in the project", true, true},
		{"rebase-apply", "rebase-apply/applying", "a git am is in progress in the project", false, true},
		{"rebase-apply", "rebase-apply/next", "a rebase is in progress in the project", true, false},
		{"MERGE_HEAD", "MERGE_HEAD", "a merge is in progress in the project", false, false},
		{"CHERRY_PICK_HEAD", "CHERRY_PICK_HEAD", "a cherry-pick is in progress in the project", false, false},
		{"REVERT_HEAD", "REVERT_HEAD", "a revert is in progress in the project", false, false},
		{"sequencer", "sequencer/todo", "a " + pullSeries + " is not ended in the project", false, false},
	} {
		again()
		if k.detached {
			x.git("checkout", "-q", "--detach")
		}
		mark := filepath.Join(x.w.Root, ".git", k.mark)
		x.put(".git/"+k.file, x.head+"\n")
		way := "Finish it or abort it first. "
		if k.mark == "sequencer" {
			way = quit
		}
		errs := len(x.c.Stderr())
		r, out := x.push()
		if r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") || !strings.Contains(out, k.said) || !strings.Contains(out, way) ||
			!strings.Contains(out, "How it ends is for whoever began it to decide.") || !strings.Contains(out, "start the update again from its first step") {
			t.Errorf("%s: exit %d\n%s\n%s", k.file, r.Exit, out, x.c.Stderr()[errs:])
		}
		if k.detached && !strings.Contains(out, "the project is on no branch") {
			t.Errorf("%s: that HEAD is on no branch is not said:\n%s", k.file, out)
		}
		if _, err := os.Lstat(filepath.Join(x.w.Root, ".git", k.file)); err != nil {
			t.Errorf("%s: the mark is gone: %v", k.file, err)
		}
		if k.detached {
			if x.git("rev-parse", "HEAD") != x.head || x.git("rev-parse", "--abbrev-ref", "HEAD") != "HEAD" {
				t.Errorf("%s: HEAD moved", k.file)
			}
			x.git("checkout", "-q", x.old)
		}
		x.asBefore(k.file)
		if got := x.remote(); got != "" {
			t.Errorf("%s: the remote got %q", k.file, got)
		}
		if !k.lands {
			continue
		}
		if err := os.RemoveAll(mark); err != nil {
			t.Fatal(err)
		}
		errs = len(x.c.Stderr())
		r, out = x.push()
		if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") || x.remote() == "" {
			t.Errorf("%s taken away: exit %d\n%s\n%s", k.file, r.Exit, out, x.c.Stderr()[errs:])
		}
	}

	again()
	x.git("checkout", "-q", "--detach")
	r, out := x.push()
	if r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") || !strings.Contains(out, "the project is on no branch") ||
		strings.Contains(out, "in progress") || strings.Contains(out, "not ended") {
		t.Errorf("on no branch with no operation: exit %d\n%s", r.Exit, out)
	}
	x.git("checkout", "-q", x.old)
	x.asBefore("on no branch with no operation")

	// A mark that cannot be read is no "nothing is open".
	for _, detached := range []bool{false, true} {
		again()
		if detached {
			x.git("checkout", "-q", "--detach")
		}
		shut := filepath.Join(x.w.Root, ".git/rebase-apply")
		if err := os.Mkdir(shut, 0o000); err != nil {
			t.Fatal(err)
		}
		func() {
			// Put back before asBefore and before the world is, also when the test ends here.
			defer func() {
				if err := os.Chmod(shut, 0o755); err != nil {
					t.Error(err)
				}
			}()
			r, out = x.push()
		}()
		if r.Exit != 2 || !strings.HasPrefix(out, selfupRowUndecided+"\t") || !strings.Contains(out, "whether an operation of git is open could not be read") ||
			detached && !strings.Contains(out, "the project is on no branch") {
			t.Errorf("a mark that cannot be read, detached %v: exit %d\n%s", detached, r.Exit, out)
		}
		if err := os.Remove(shut); err != nil {
			t.Fatal(err)
		}
		if detached {
			x.git("checkout", "-q", x.old)
		}
		x.asBefore("a mark that cannot be read")
		if got := x.remote(); got != "" {
			t.Errorf("a mark that cannot be read, detached %v: the remote got %q", detached, got)
		}
	}
}

// What pull apply prints in the middle of an operation, whole.
func TestSelfupOpenLeavesMidwayWords(t *testing.T) {
	basetest.Beside(t)
	const tail = " Then run `scripts/ai-dlc/go/ai-dlc-update pull apply 1111 2222`."
	for _, k := range []struct{ mark, want string }{
		{"MERGE_HEAD", "a merge is in progress in the project, and an apply would end it or write into the middle of it. Nothing was written. " +
			"Finish it or abort it first. An abort is git's own: it can discard uncommitted and staged changes and the commits that the operation has made. " +
			"Save what you want to keep first." + tail},
		{"sequencer", "a series of cherry-picks or reverts is not ended in the project, and an apply would end it or write into the middle of it. Nothing was written. " +
			"If it is left over from earlier, `git cherry-pick --quit` forgets it, for reverts too, and changes nothing else. If you want what is left of it, finish it." + tail},
	} {
		w, _ := basetest.World(t)
		gitDir := filepath.Join(w.Root, ".git")
		put(t, w.Root, ".git/"+k.mark, "x\n")
		err := pullMidway(w, pullPair{from: "1111", theirs: "2222", gitDir: gitDir}, "apply", "an apply would end it or write into the middle of it", false)
		if err == nil || err.Error() != k.want {
			t.Errorf("%s: %v\nwant %s", k.mark, err, k.want)
		}
	}
}
