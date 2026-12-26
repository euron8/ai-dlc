package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A file named to the rotation that is a link whose path cannot be resolved is not taken as a file of its
// own: the call is refused and no file changes. Where every directory on the path can be listed, and where a
// name is not there, the answer is the one the files call for.
func TestSnapshotRotateUnresolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	other := "real.md"
	for _, c := range []struct {
		label  string
		target string // where the link leads, under the root
		flag   string // the flag the link is given to
		exit   int    // with every directory listable
		says   string
	}{
		{"a snapshot that is a link to another file", other, "--absorb", 0, ""},
		{"a snapshot that is a link to the history", OutputName + "/" + SnapshotHistoryName, "--absorb", 2, "same file as the history"},
		{"an archive that is a link to the history", OutputName + "/" + SnapshotHistoryName, "--archive", 2, "same file as the history"},
		{"an archive that is a link to a name that is not there", "gone.md", "--archive", 0, ""},
	} {
		t.Run(c.label, func(t *testing.T) {
			f := snapshotRotateWorld(t)
			root := f.w.Root
			f.put(f.history, snapshotRotateEntries(1, 3))
			f.put(filepath.Join(root, other), snapshotRotateSnap)
			// The link leads through shut/in/back, which is the root again.
			shut := filepath.Join(root, "shut")
			if err := os.MkdirAll(filepath.Join(shut, "in"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(root, filepath.Join(shut, "in", "back")); err != nil {
				t.Fatal(err)
			}
			link := f.snapshot
			if c.flag == "--archive" {
				link = filepath.Join(OutputDir(f.w), "a.md")
			}
			if err := os.Symlink(filepath.Join(shut, "in", "back", c.target), link); err != nil {
				t.Fatal(err)
			}
			args := []string{"--apply", "--keep-entries", "1", c.flag, link}

			t.Cleanup(func() { os.Chmod(shut, 0o755) })
			if err := os.Chmod(shut, 0o111); err != nil {
				t.Fatal(err)
			}
			f.refused(2, "cannot be resolved", args...)
			if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
				t.Errorf("the link was replaced: %v", err)
			}
			if got := f.get(filepath.Join(root, other)); got != snapshotRotateSnap {
				t.Errorf("the other file changed: %q", got)
			}

			if err := os.Chmod(shut, 0o755); err != nil {
				t.Fatal(err)
			}
			if c.exit != 0 {
				f.refused(c.exit, c.says, args...)
				return
			}
			f.run(0, args...)
			if got := f.get(f.history); got != snapshotRotateEntry(3) {
				t.Errorf("history %q", got)
			}
			if c.flag == "--absorb" && f.get(filepath.Join(root, other)) != "" {
				t.Error("the file the link leads to was not emptied")
			}
		})
	}
}

const storedAlone = "on this disk a name opens by its stored name alone, so no other name can be asked for: "

// otherNameOf is a path whose last name is not the stored one and that opens the same file: the first such
// among the candidates tried. The row is skipped on a disk with none.
func otherNameOf(t *testing.T, p string) string {
	t.Helper()
	dir, stored := filepath.Dir(p), filepath.Base(p)
	want, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return dir + "/" + string(b)
			}
		}
	}
	t.Skip(storedAlone + stored)
	return ""
}

// otherRootOf is a test World's root asked for by another name of the directory that holds it.
func otherRootOf(t *testing.T, root string) string {
	t.Helper()
	return otherNameOf(t, filepath.Dir(root)) + "/" + filepath.Base(root)
}

// standAt makes root, as given, the World's project and the directory the call is made in.
func standAt(w *base.World, root string) {
	w.Root, w.Cwd = root, root
	w.FS, w.Run = base.OSFS(root), base.OSRunEnv(root, basetest.CleanEnv)
}

// A snapshot whose directory is asked for by another name than the history's is not taken as beside it.
func TestSnapshotRotateAnotherName(t *testing.T) {
	outside := "outside the history's directory"
	for _, c := range []struct {
		label string
		args  func(f *snapshotRotateFx) []string
		exit  int
	}{
		{"the snapshot's directory", func(f *snapshotRotateFx) []string {
			return []string{"--absorb", otherNameOf(t, filepath.Dir(f.snapshot)) + "/" + SnapshotName}
		}, 1},
		{"the history's directory", func(f *snapshotRotateFx) []string {
			return []string{otherNameOf(t, filepath.Dir(f.history)) + "/" + SnapshotHistoryName, "--absorb", f.snapshot}
		}, 1},
		{"the root above the snapshot", func(f *snapshotRotateFx) []string {
			return []string{"--absorb", otherRootOf(t, f.w.Root) + "/" + OutputName + "/" + SnapshotName}
		}, 1},
		{"the project's root", func(f *snapshotRotateFx) []string {
			standAt(&f.w, otherRootOf(t, f.w.Root))
			return []string{"--absorb", f.snapshot}
		}, 1},
		{"both directories, by one other name", func(f *snapshotRotateFx) []string {
			dir := otherNameOf(t, filepath.Dir(f.history))
			return []string{dir + "/" + SnapshotHistoryName, "--absorb", dir + "/" + SnapshotName}
		}, 0},
		{"the snapshot's last name", func(f *snapshotRotateFx) []string {
			return []string{"--absorb", otherNameOf(t, f.snapshot)}
		}, 0},
		{"none", func(f *snapshotRotateFx) []string {
			return []string{f.history, "--absorb", OutputName + "/" + SnapshotName}
		}, 0},
	} {
		eachRow(&t, c.label, func() {
			f := snapshotRotateWorld(t)
			f.put(f.history, snapshotRotateEntries(1, 3))
			f.put(f.snapshot, snapshotRotateSnap)
			args := append([]string{"--apply", "--keep-entries", "1"}, c.args(f)...)
			before, said := f.all(), len(f.c.Stderr())
			res := SnapshotRotate(f.w, args)
			if errOut := f.c.Stderr()[said:]; res.Exit != c.exit || (c.exit == 1) != strings.Contains(errOut, outside) || (c.exit == 1) != (f.all() == before) {
				t.Errorf("another name for %s: exit %d, want %d; stderr %q", c.label, res.Exit, c.exit, errOut)
			}
		})
	}
}

// eachRow runs one row as a test of its own, so that a row skipped for want of another name takes no other
// row with it. The row's functions read *t, which is the row's own test while it runs.
func eachRow(t **testing.T, label string, row func()) {
	whole := *t
	whole.Run(label, func(one *testing.T) {
		*t = one
		defer func() { *t = whole }()
		row()
	})
}

// A transcript directory asked for by another name, or one that is named only for the stored name of a root
// asked for by another, is not taken as this project's: no decision verb is answered from it.
func TestDecAnotherName(t *testing.T) {
	for _, c := range []struct {
		label  string
		corpus func(x *dw) []string
		ours   bool
	}{
		{"the transcript directory", func(x *dw) []string { return []string{"--dir", otherNameOf(t, x.dir)} }, false},
		{"the directory of a transcript file", func(x *dw) []string {
			x.put(x.dir+"/s.jsonl", "{}\n")
			return []string{"--transcript", otherNameOf(t, x.dir) + "/s.jsonl"}
		}, false},
		{"the project's root", func(x *dw) []string {
			standAt(&x.w, otherRootOf(t, x.w.Root))
			return []string{"--dir", x.dir}
		}, false},
		{"the project's root, in a link's text", func(x *dw) []string {
			link := filepath.Join(t.TempDir(), "Kestrel")
			if err := os.Symlink(otherRootOf(t, x.w.Root), link); err != nil {
				t.Fatal(err)
			}
			standAt(&x.w, link)
			return []string{"--dir", x.dir}
		}, false},
		{"the project's root, with this session's transcript", func(x *dw) []string {
			standAt(&x.w, otherRootOf(t, x.w.Root))
			return nil
		}, false},
		{"none, with this session's transcript", func(x *dw) []string { return nil }, true},
		{"the root, reached by a link to its stored name", func(x *dw) []string {
			link := filepath.Join(t.TempDir(), "Kestrel")
			if err := os.Symlink(x.w.Root, link); err != nil {
				t.Fatal(err)
			}
			standAt(&x.w, link)
			return nil
		}, true},
	} {
		eachRow(&t, c.label, func() { decAnotherNameRow(t, c.label, c.corpus, c.ours) })
	}
}

func decAnotherNameRow(t *testing.T, label string, corpus func(x *dw) []string, ours bool) {
	{
		for _, verb := range []string{DecVerifyVerb, DecProceedVerb, DecArmVerb, DecPreActVerb} {
			x := newDec(t)
			x.session()
			switch verb {
			case DecVerifyVerb:
				x.seed([]string{"**Proceeded:** 2030-01-02T03:01:00Z"})
			case DecProceedVerb:
				x.seed(nil)
			case DecArmVerb:
				x.seed(decAct("touch acted", "**Act check:** 2030-01-02T03:01:00Z MATCH touch acted"))
			default:
				x.seed(decAct("touch acted"))
			}
			// With no repository, git does not name the root by its stored name.
			if err := os.RemoveAll(filepath.Join(x.w.Root, ".git")); err != nil {
				t.Fatal(err)
			}
			before := x.get(x.pending)
			args := corpus(x)
			switch {
			case verb == DecPreActVerb && args != nil:
				continue // pre-act reads this session's transcript alone
			case verb == DecPreActVerb:
				args = []string{"DP-7-1", "--", "touch acted"}
			case verb != DecArmVerb:
				args = append(append([]string{"DP-7-1"}, args...), decHold...)
			}
			r, out, _ := x.run(verb, args...)
			if (r.Exit == 0) != ours || (len(x.calls) > 0) != ours || !ours && x.get(x.pending) != before {
				t.Errorf("another name for %s: %s exit %d, asked %d time(s)\n%s", label, verb, r.Exit, len(x.calls), out)
			}
		}
	}
}

// A link between the two views is found whatever names its text asks for: no writer writes through it.
func TestSprintLinkAnotherName(t *testing.T) {
	for _, c := range []struct {
		label      string
		flag, link bool // which of the two asks for the root by another name
	}{{"--root and the link", true, true}, {"--root", true, false}, {"the link", false, true}, {"none", false, false}} {
		eachRow(&t, c.label, func() { sprintLinkRow(t, c.label, c.flag, c.link) })
	}
}

func sprintLinkRow(t *testing.T, label string, flag, link bool) {
	{
		for _, args := range [][]string{{SprintDeriveVerb}, {SprintCloseVerb, "--evidence", "e"}, {SprintRollVerb, "--sprint", "4"}} {
			x := newWorld(t)
			status := "in_progress"
			if args[0] == SprintRollVerb {
				status = "done"
			}
			view := viewText(3, status, entry("story-3-1", "draft", "story-3-1-a.md"))
			x.put(implView, view)
			x.put(x.storyRel(3, "story-3-1-a.md"), storyText("review"))
			root := map[bool]string{false: x.w.Root}
			if flag || link {
				root[true] = otherRootOf(t, x.w.Root)
			}
			if err := os.MkdirAll(filepath.Dir(x.abs(planView)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(root[link]+"/"+implView, x.abs(planView)); err != nil {
				t.Fatal(err)
			}
			r, _, errOut := x.run(args[0], append(args[1:], "--root", root[flag])...)
			if r.Exit != 1 || !strings.Contains(errOut, "are one file on disk") || x.get(implView) != view {
				t.Errorf("another name in %s: %s exit %d, written %v\n%s", label, args[0], r.Exit, x.get(implView) != view, errOut)
			}
		}
	}
}
