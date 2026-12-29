package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Before 0.126.0 a script of ours stood in scripts/, a directory that is the project's. The update removes no file there.

// oldPlaceProject is a project at the kit's base with four files at the old place of scripts that theirs changes: a
// release's own copy, a copy with a line that is not committed, one whose change is committed, and a file of the project's
// own that never was. A fifth, committed, the user has deleted since. Three more files of its own were never committed:
// they have the names of a script that theirs drops, of one in a directory, and of one that theirs does not change.
func oldPlaceProject(t *testing.T) (k *newerKit, mine map[string]string) {
	t.Helper()
	k = newNewerKit(t)
	files := k.typedRelease(
		classifyFiles{"core/scripts/equal.sh": "equal 1\n", "core/scripts/edited.sh": "edited 1\n", "core/scripts/late.sh": "late 1\n", "core/scripts/removed.sh": "removed 1\n", "core/scripts/own.sh": "own 1\n", "core/scripts/dropped.sh": "dropped 1\n", "core/scripts/lib/run.sh": "run 1\n", "core/scripts/still.sh": "still\n"},
		classifyFiles{"core/scripts/equal.sh": "equal 2\n", "core/scripts/edited.sh": "edited 2\n", "core/scripts/late.sh": "late 2\n", "core/scripts/removed.sh": "removed 2\n", "core/scripts/own.sh": "own 2\n", "core/scripts/dropped.sh": "", "core/scripts/lib/run.sh": "run 2\n"})
	k.at(files, k.b)
	put(t, k.w.Root, "scripts/equal.sh", "equal, edited and committed\n")
	put(t, k.w.Root, "scripts/edited.sh", "edited 1\n")
	put(t, k.w.Root, "scripts/late.sh", "late, edited and committed\n")
	put(t, k.w.Root, "scripts/removed.sh", "the project's own\n")
	k.commit()
	must(t, os.Remove(filepath.Join(k.w.Root, "scripts/removed.sh"))) // the user's own deletion, not committed
	put(t, k.w.Root, "scripts/equal.sh", "equal 1\n")                 // put back without a commit: changed when the update begins
	mine = map[string]string{"scripts/edited.sh": "edited 1\nnever committed\n", "scripts/own.sh": "the project's own\n",
		"scripts/late.sh": "late, edited and committed\n", "scripts/dropped.sh": "the project's own\n", "scripts/lib/run.sh": "the project's own\n", "scripts/still.sh": "the project's own\n"}
	for name, text := range mine {
		put(t, k.w.Root, name, text)
	}
	return k, mine
}

// oldPlaceDelivered holds that the update's commit has the scripts and nothing of the project's files at the old place.
func oldPlaceDelivered(t *testing.T, k *newerKit, mine map[string]string) {
	t.Helper()
	in := strings.Split(git(t, k.w, k.w.Root, "ls-tree", "-r", "--name-only", "HEAD"), "\n")
	for _, name := range []string{"scripts/own.sh", "scripts/dropped.sh", "scripts/lib/run.sh", "scripts/still.sh"} {
		if slices.Contains(in, name) {
			t.Errorf("the commit holds the project's own %s", name)
		}
	}
	if !slices.Contains(in, "scripts/removed.sh") {
		t.Error("the commit holds the user's own deletion of scripts/removed.sh")
	}
	if slices.Contains(in, pullScripts+"dropped.sh") {
		t.Error("the commit still holds the script that theirs dropped")
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:scripts/edited.sh"); got != "edited 1" {
		t.Errorf("the commit holds the line that was not committed: %q", got)
	}
	if got := git(t, k.w, k.w.Root, "show", "HEAD:scripts/late.sh"); got != "late, edited and committed" {
		t.Errorf("the commit holds the line that was added during the update: %q", got)
	}
	for _, n := range []string{"edited", "late", "removed", "own", "lib/run"} {
		if got := git(t, k.w, k.w.Root, "show", "HEAD:"+pullScripts+n+".sh"); got != filepath.Base(n)+" 2" {
			t.Errorf("the update did not commit %s: %q", n, got)
		}
	}
	for name, text := range mine {
		if got := k.read(filepath.Join(k.w.Root, name)); got != text {
			t.Errorf("%s holds %q, want %q", name, got, text)
		}
	}
}

// The Go update leaves every one of them where it is, the release's own copy too, and commits nothing of them.
func TestOldPlaceGoUpdateLeavesEveryFile(t *testing.T) {
	basetest.Beside(t)
	k, mine := oldPlaceProject(t)
	mine["scripts/equal.sh"] = "equal 1\n"
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	k.delivers("the delivery", []string{k.b, k.th})
	oldPlaceDelivered(t, k, mine)
}
