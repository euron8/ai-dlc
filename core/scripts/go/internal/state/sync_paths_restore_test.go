package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// syncPathsLost builds the state a failed index update leaves: the file at its destination, and its source
// gone from the index. under is where the project root lies in the work tree ("" or "sub/"). It returns the
// apply state holding that one move, and the index as it stood.
func syncPathsLost(t *testing.T, under string) (x syncPathsTree, a *syncPathsApply, src, before string) {
	t.Helper()
	src = "docs/reviews/s1-a.md"
	const dest = "docs/reviews/s1/a.md"
	x = syncPathsNew(t, map[string]string{under + src: "a\n", under + "docs/reviews/s2-b.md": "b\n"})
	before = x.git("ls-files", "-s")
	f := strings.Split(strings.TrimSuffix(x.git("ls-files", "-s", under+src), " 0\t"+under+src+"\n"), " ")
	if len(f) != 2 {
		t.Fatalf("the source's entry: %q", f)
	}
	if err := os.Mkdir(filepath.Join(x.w.Root, under, "docs/reviews/s1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(x.w.Root, under, src), filepath.Join(x.w.Root, under, dest)); err != nil {
		t.Fatal(err)
	}
	if x.git("update-index", "--force-remove", under+src); x.git("ls-files", under+src) != "" {
		t.Fatal("the index still holds the source, so this test shows nothing")
	}
	a = &syncPathsApply{prefix: under, made: []string{"docs/reviews/s1"}, moved: []syncPathsMoved{
		{syncPathsMove: syncPathsMove{Src: src, Dest: dest}, Entry: syncPathsEntry{Mode: f[0], Blob: f[1]}}}}
	return x, a, src, before
}

// The exit function begins while the verb is giving a file its entry back, and the verb's own update never
// answers: the exit function gives the entry back through the World it is handed, and the verb says nothing.
func TestSyncPathsRestoreInterrupted(t *testing.T) {
	x, a, src, before := syncPathsLost(t, "")
	w, updates, dead := x.w, 0, false
	w.Run = func(cmd base.Cmd) base.Out {
		if syncPathsIsUpdate(cmd) {
			updates++
			a.undo(x.w, true)
			dead = true
		}
		if dead { // from the signal on, the verb's own World starts nothing
			return base.Out{Err: errors.New("stopped")}
		}
		return x.w.Run(cmd)
	}
	a.undo(w, false)
	if updates != 1 {
		t.Fatalf("%d update(s) by the verb, want 1", updates)
	}
	if x.text(src) != "a\n" {
		t.Error("the file is not back")
	}
	if got := x.git("ls-files", "-s"); got != before {
		t.Errorf("the index holds\n%s\nwant\n%s", got, before)
	}
	if len(a.owed) != 0 {
		t.Errorf("%d file(s) still owed an entry", len(a.owed))
	}
	if strings.Contains(x.c.Stderr(), "does not hold it again") {
		t.Errorf("a file whose entry is back is named:\n%s", x.c.Stderr())
	}
}

// An update that gives no entry back: the file is named, with its path shown whole.
func TestSyncPathsRestoreFails(t *testing.T) {
	x, a, src, before := syncPathsLost(t, "")
	w := x.w
	w.Run = func(cmd base.Cmd) base.Out {
		if syncPathsIsUpdate(cmd) {
			return base.Out{}
		}
		return x.w.Run(cmd)
	}
	a.undo(w, false)
	if x.text(src) != "a\n" {
		t.Error("the file is not back")
	}
	if got := x.git("ls-files", "-s"); got == before {
		t.Fatal("the index holds the source, so this test shows nothing")
	}
	if !strings.Contains(x.c.Stderr(), src+" was moved back, and the index does not hold it again") {
		t.Errorf("the file is not named:\n%s", x.c.Stderr())
	}
	if len(a.owed) != 0 {
		t.Errorf("%d file(s) still owed after being named", len(a.owed))
	}
}

// A project root below the top of the work tree: the entry goes back under the root's own path.
func TestSyncPathsRestoreBelowTheTop(t *testing.T) {
	x, a, _, before := syncPathsLost(t, "sub/")
	w := x.w
	w.Root = x.w.Root + "/sub"
	w.Cwd = w.Root
	a.undo(w, false)
	if x.text("sub/docs/reviews/s1-a.md") != "a\n" {
		t.Error("the file is not back")
	}
	if got := x.git("ls-files", "-s"); got != before {
		t.Errorf("the index holds\n%s\nwant\n%s", got, before)
	}
}

// The exit function has begun before the verb reaches the entries it owes: the verb starts nothing and
// leaves them on the list for the exit function.
func TestSyncPathsRestoreLeftToTheExit(t *testing.T) {
	x, a, src, before := syncPathsLost(t, "")
	a.owed, a.moved, a.made, a.stop = a.moved, nil, nil, true
	if err := os.Rename(filepath.Join(x.w.Root, "docs/reviews/s1/a.md"), filepath.Join(x.w.Root, src)); err != nil {
		t.Fatal(err)
	}
	w, started := x.w, 0
	w.Run = func(cmd base.Cmd) base.Out {
		started++
		return x.w.Run(cmd)
	}
	a.undo(w, false)
	if started != 0 || len(a.owed) != 1 {
		t.Fatalf("the verb started %d command(s) and left %d owed, want 0 and 1", started, len(a.owed))
	}
	a.undo(x.w, true)
	if got := x.git("ls-files", "-s"); got != before || len(a.owed) != 0 {
		t.Errorf("after the exit function %d owed, and the index holds\n%s\nwant\n%s", len(a.owed), got, before)
	}
}
