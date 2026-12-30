package update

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

// writesFS asks before each write. An error from it is the write's.
type writesFS struct {
	base.FS
	before func(op, at string) error
}

func (f writesFS) WriteFile(at string, data []byte, mode uint32) error {
	if err := f.before("write", at); err != nil {
		return err
	}
	return f.FS.WriteFile(at, data, mode)
}
func (f writesFS) Append(at string, data []byte, mode uint32) error {
	if err := f.before("append", at); err != nil {
		return err
	}
	return f.FS.Append(at, data, mode)
}
func (f writesFS) Remove(at string) error {
	if err := f.before("remove", at); err != nil {
		return err
	}
	return f.FS.Remove(at)
}
func (f writesFS) Mkdir(at string, mode uint32) error {
	if err := f.before("mkdir", at); err != nil {
		return err
	}
	return f.FS.Mkdir(at, mode)
}
func (f writesFS) Rename(from, to string) error {
	if err := f.before("rename", to); err != nil {
		return err
	}
	return f.FS.Rename(from, to)
}

// goKit is one World of the test's own, over the shared repository of releases. Each case has a project directory of its own.
type goKit struct {
	w                      base.World
	d                      *Dist
	none, old, next, later string // releases: no Go tree, and three that differ
	small, small2          string // two of a few files, for the test that walks every write
	trees                  map[string]map[string]string
	made                   int
}

// goKitTrees is the Go tree of each release, in the order of their commits.
func goKitTrees() []map[string]string {
	next := goTree("a/f.go", "package a // moved\n", "b/new.go", "package b\n")
	delete(next, "a/empty")
	return []map[string]string{{}, goTree(), next, goTree("a/f.go", "package a // later\n"),
		{"launch": "1", "a/f.go": "1"}, {"launch": "2", "a/g.go": "2"}}
}

var goKitReleased = shareRelease(func() (changes []classifyFiles) {
	was := map[string]string{}
	for i, tree := range goKitTrees() {
		change := classifyFiles{"VERSION": "1.0." + strconv.Itoa(i) + "\n", "core/other": "not Go"}
		for name := range was {
			change[incomingGo+"/"+name] = "-"
		}
		for name, text := range tree {
			change[incomingGo+"/"+name] = text
		}
		changes, was = append(changes, change), tree
	}
	return changes
})

func newGoKit(t *testing.T) *goKit {
	t.Helper()
	w, _ := basetest.World(t)
	_, _, places := goKitReleased.ReadOnly(t)
	trees, id := goKitTrees(), goKitReleased.ids
	k := &goKit{w: w, d: DistOpen(w, places[basetest.Project]), none: id[0], old: id[1], next: id[2], later: id[3], small: id[4], small2: id[5], trees: map[string]map[string]string{}}
	for i := range id {
		k.trees[id[i]] = trees[i]
	}
	return k
}

// lay writes a release's tree at rel; edits are pairs of a name and its text, "-" for a file to leave out.
func (k *goKit) lay(t *testing.T, root, rel, release string, edits ...string) {
	t.Helper()
	files := map[string]string{}
	for name, text := range k.trees[release] {
		files[name] = text
	}
	for i := 0; i < len(edits); i += 2 {
		files[edits[i]] = edits[i+1]
	}
	must(t, os.MkdirAll(filepath.Join(root, rel), 0o755))
	for name, text := range files {
		if text == "-" {
			continue
		}
		put(t, root, rel+"/"+name, text)
		if name == "launch" {
			must(t, os.Chmod(filepath.Join(root, rel, name), 0o755))
		}
	}
}

func (k *goKit) project(t *testing.T) string {
	t.Helper()
	k.made++
	root := filepath.Join(filepath.Dir(k.w.Root), fmt.Sprintf("project%d", k.made))
	must(t, os.MkdirAll(filepath.Join(root, "scripts/ai-dlc"), 0o755))
	return root
}

// open is a World whose writes go through before, and the project read through it.
func (k *goKit) open(t *testing.T, root string, before func(op, at string) error) (base.World, Proj) {
	t.Helper()
	w := k.w
	if before != nil {
		w.FS = writesFS{w.FS, before}
	}
	p, err := ProjOpen(w, root)
	must(t, err)
	return w, p
}

// holds says which release stands whole at rel: its id, "" for nothing there, or "other".
func (k *goKit) holds(t *testing.T, root, rel string) string {
	t.Helper()
	_, p := k.open(t, root, nil)
	have, present, err := applyGoRead(p, rel)
	must(t, err)
	if !present {
		return ""
	}
	for _, id := range []string{k.old, k.next, k.later, k.small, k.small2} {
		want, err := applyGoWant(k.d, id)
		must(t, err)
		if names, _ := incomingDiff(have, want); len(names) == 0 {
			return id
		}
	}
	return "other"
}

func (k *goKit) quiet(t *testing.T, root string) {
	t.Helper()
	_, p := k.open(t, root, nil)
	if left, err := applyGoLeft(p); err != nil || len(left) > 0 {
		t.Errorf("left beside the tree: %v, %v", left, err)
	}
}

var errStopped = errors.New("the machine stopped")

// stopAt lets n-1 writes through and none after. A file write that is stopped leaves what a killed one can: a
// part of the text under a temporary name.
func stopAt(n int, seen *int) func(op, at string) error {
	return func(op, at string) error {
		*seen++
		if *seen < n {
			return nil
		}
		if *seen == n && op == "write" {
			_ = os.WriteFile(filepath.Join(filepath.Dir(at), "."+filepath.Base(at)+base.TempMark+"1"), []byte("pa"), 0o600)
		}
		return errStopped
	}
}

// Every point the exchange can be stopped at, and at each of them every point its repair can be stopped at.
func TestApplyGoStoppedAnywhere(t *testing.T) {
	basetest.Beside(t)
	k := newGoKit(t)
	for _, c := range []struct {
		name, live string
		stamp      Stamp
	}{
		{"a tree is there", k.small, safeStamp(k.none, k.small)},
		{"no tree yet", "", safeStamp(k.none, "")},
	} {
		t.Run(c.name, func(t *testing.T) {
			gaps := 0
			for n := 1; ; n++ {
				if n > 200 {
					t.Fatal("the exchange does not end")
				}
				root := k.project(t)
				if c.live != "" {
					k.lay(t, root, applyGoTreeRel, c.live)
				}
				seen := 0
				w, p := k.open(t, root, stopAt(n, &seen))
				_, err := applyGoSwap(w, k.d, p, c.stamp, k.small2)
				if seen < n {
					must(t, err)
					break
				}
				if err == nil {
					t.Fatalf("stopped at write %d and no error", n)
				}
				at := k.holds(t, root, applyGoTreeRel)
				if at == "" && c.live != "" {
					gaps++
					if k.holds(t, root, applyGoOld) != k.small || k.holds(t, root, applyGoNew) != k.small2 {
						t.Errorf("write %d: no tree in place and not both whole beside it", n)
					}
				} else if at != c.live && at != k.small2 {
					t.Errorf("write %d: the live tree is %q", n, at)
				}
				for m := 1; ; m++ {
					if m > 200 {
						t.Fatal("the repair does not end")
					}
					again := k.project(t) + "/copy"
					must(t, os.CopyFS(again, os.DirFS(root)))
					did := 0
					w, p := k.open(t, again, stopAt(m, &did))
					first, err := applyGoRepair(w, k.d, p, c.stamp, k.small2)
					if did >= m && err == nil {
						t.Fatalf("write %d, repair stopped at %d and no error", n, m)
					}
					w, p = k.open(t, again, nil)
					second, err2 := applyGoRepair(w, k.d, p, c.stamp, k.small2)
					if err2 != nil || len(first.Rows)+len(second.Rows) > 0 {
						t.Errorf("write %d, repair stopped at %d: %v %v %v", n, m, err2, first.Rows, second.Rows)
					}
					if got := k.holds(t, again, applyGoTreeRel); got != at && !(at == "" && got == c.live) {
						t.Errorf("write %d, repair stopped at %d: the live tree went from %q to %q", n, m, at, got)
					}
					k.quiet(t, again)
					if did < m {
						if _, err := applyGoSwap(w, k.d, p, c.stamp, k.small2); err != nil || k.holds(t, again, applyGoTreeRel) != k.small2 {
							t.Errorf("write %d: the run after the repair: %v", n, err)
						}
						k.quiet(t, again)
						break
					}
				}
			}
			if want := map[bool]int{true: 1, false: 0}[c.live != ""]; gaps != want {
				t.Errorf("%d points with no tree in place, not %d", gaps, want)
			}
		})
	}
}

func TestApplyGoSwap(t *testing.T) {
	basetest.Beside(t)
	k := newGoKit(t)
	stamp := safeStamp(k.none, k.old)

	root := k.project(t)
	k.lay(t, root, applyGoTreeRel, k.old)
	_, p := k.open(t, root, nil)
	done, err := applyGoSwap(k.w, k.d, p, stamp, k.next)
	must(t, err)
	if got := strings.Join(done.Paths, " "); got != "scripts/ai-dlc/go/a/empty scripts/ai-dlc/go/a/f.go scripts/ai-dlc/go/b/new.go" || !done.Wrote || len(done.Rows) > 0 {
		t.Errorf("%+v", done)
	}
	if k.holds(t, root, applyGoTreeRel) != k.next {
		t.Error("the live tree is not the incoming one")
	}
	k.quiet(t, root)
	// The launcher sees the directory as newer than whatever was built while the files were being written.
	top, err := os.Stat(filepath.Join(root, applyGoTreeRel))
	must(t, err)
	last, err := os.Stat(filepath.Join(root, applyGoTreeRel, "é/no end"))
	must(t, err)
	if !top.ModTime().After(last.ModTime()) {
		t.Error("the directory is not newer than its last file")
	}
	for name, theirs := range map[string]string{"already there": k.next, "a release with no Go tree": k.none} {
		if done, err := applyGoSwap(k.w, k.d, p, safeStamp(k.none, k.next), theirs); err != nil || done.Wrote || len(done.Paths)+len(done.Rows) > 0 {
			t.Errorf("%s: %+v %v", name, done, err)
		}
	}
	must(t, os.Mkdir(filepath.Join(root, applyGoNew), 0o755))
	if done, err := applyGoSwap(k.w, k.d, p, safeStamp(k.none, k.next), k.later); err == nil || done.Wrote {
		t.Errorf("a sibling stands: %+v %v", done, err)
	}

	// failing makes a project of the old release whose writes fail where told.
	failing := func(before func(root, op, at string) error) (string, applyGoDone, error) {
		root := k.project(t)
		k.lay(t, root, applyGoTreeRel, k.old)
		w, p := k.open(t, root, func(op, at string) error { return before(root, op, at) })
		done, err := applyGoSwap(w, k.d, p, stamp, k.next)
		return root, done, err
	}
	refused := errors.New("refused")
	root, done, err = failing(func(root, op, at string) error {
		if op == "write" && strings.HasSuffix(at, "/launch") {
			return refused
		}
		return nil
	})
	if !errors.Is(err, refused) || len(done.Paths) > 0 || k.holds(t, root, applyGoTreeRel) != k.old {
		t.Errorf("a write that fails: %+v %v", done, err)
	}
	k.quiet(t, root)

	root, done, err = failing(func(root, op, at string) error {
		if op == "mkdir" && strings.HasSuffix(at, "/b") {
			return os.WriteFile(filepath.Join(root, applyGoNew, "a/f.go"), []byte("other"), 0o644)
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "does not read back") || k.holds(t, root, applyGoTreeRel) != k.old {
		t.Errorf("a tree that does not read back: %+v %v", done, err)
	}
	k.quiet(t, root)

	moves := 0
	root, done, err = failing(func(root, op, at string) error {
		if op == "rename" && strings.HasSuffix(at, applyGoTreeRel) {
			if moves++; moves == 1 {
				return refused
			}
		}
		return nil
	})
	if !errors.Is(err, refused) || len(done.Paths) > 0 || k.holds(t, root, applyGoTreeRel) != k.old {
		t.Errorf("the second rename fails: %+v %v", done, err)
	}
	k.quiet(t, root)

	root, _, err = failing(func(root, op, at string) error {
		if op == "rename" && strings.HasSuffix(at, applyGoTreeRel) {
			return refused
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "Rename "+applyGoOld+" to "+applyGoTreeRel) || k.holds(t, root, applyGoOld) != k.old || k.holds(t, root, applyGoNew) != k.next {
		t.Errorf("neither rename can be made or undone: %v", err)
	}

	root, done, err = failing(func(root, op, at string) error {
		if op == "mkdir" && strings.HasSuffix(at, "/b") {
			return os.WriteFile(filepath.Join(root, applyGoTreeRel, "a/f.go"), []byte("mine"), 0o644)
		}
		return nil
	})
	if err != nil || len(done.Rows) != 1 || !strings.Contains(done.Rows[0].Detail, applyGoOld+"/a/f.go was edited") || len(done.Paths) == 0 {
		t.Errorf("an edit made meanwhile: %+v %v", done, err)
	}
	if text, _ := os.ReadFile(filepath.Join(root, applyGoOld, "a/f.go")); string(text) != "mine" {
		t.Error("an edit made meanwhile is lost")
	}
}

func TestApplyGoRepairStates(t *testing.T) {
	basetest.Beside(t)
	k := newGoKit(t)
	old, next := []string{k.old}, []string{k.next}
	cut := []string{k.old, "launch", "-"}
	half := []string{k.next, "launch", "-", ".launch" + base.TempMark + "1", "pa"}
	edited := []string{k.old, "a/f.go", "mine"}
	extra := []string{k.old, "a/mine.go", "mine", "launch", "-"}
	other := []string{k.later}
	for _, c := range []struct {
		name          string
		live, out, in []string // a release and edits to it; nil: nothing there
		commit, skill string
		want          string // what the live tree is afterwards
		row           string // words of the refusal; "" when there is none
	}{
		{"nothing left, an edited tree", edited, nil, nil, k.old, "", "other", ""},
		{"stopped while writing", old, nil, half, k.old, "", k.old, ""},
		{"stopped before the first rename", old, nil, next, k.old, "", k.old, ""},
		{"stopped between the renames", nil, old, next, k.old, "", k.old, ""},
		{"the incoming one half gone as well", nil, old, half, k.old, "", k.old, ""},
		{"stopped before the removal", next, old, nil, k.old, "", k.next, ""},
		{"stopped in the removal", next, cut, nil, k.old, "", k.next, ""},
		{"all three", next, old, next, k.old, "", k.next, ""},
		{"no tree is due and one was being written", nil, nil, next, k.none, "", "", ""},
		{"the rulebook has no tree, the tool has", nil, old, next, k.none, k.old, k.old, ""},
		{"only the incoming one is whole", nil, cut, next, k.old, "", k.next, ""},
		{"only the incoming one is there", nil, nil, next, k.old, "", k.next, ""},
		{"nothing is whole", nil, cut, half, k.old, "", "", "git checkout HEAD -- " + applyGoTreeRel},
		{"nothing is whole, and the tool has a tree", nil, cut, half, k.none, k.old, "", "git checkout HEAD -- " + applyGoTreeRel},
		{"the outgoing one was edited", next, edited, nil, k.old, "", k.next, "Move " + applyGoOld + " out of the project"},
		{"the outgoing one holds a new file", next, extra, nil, k.old, "", k.next, applyGoOld + "/a/mine.go is no file of that release"},
		{"edited, and no tree in place", nil, edited, next, k.old, "", "", "Rename " + applyGoOld + " to " + applyGoTreeRel},
		{"the live one was edited", edited, nil, next, k.old, "", "other", applyGoTreeRel + "/a/f.go was edited"},
		{"the live one is damaged, the one before is whole", half, old, nil, k.old, "", "other", "it puts that tree back"},
		{"the live one is of a release not accepted", other, old, nil, k.old, "", k.later, "it puts that tree back"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := k.project(t)
			for i, tree := range [][]string{c.live, c.out, c.in} {
				if tree != nil {
					k.lay(t, root, []string{applyGoTreeRel, applyGoOld, applyGoNew}[i], tree[0], tree[1:]...)
				}
			}
			_, was := k.open(t, root, nil)
			before, err := applyGoLeft(was)
			must(t, err)
			writes := 0
			w, p := k.open(t, root, func(op, at string) error { writes++; return nil })
			done, err := applyGoRepair(w, k.d, p, safeStamp(c.commit, c.skill), k.next)
			must(t, err)
			if got := k.holds(t, root, applyGoTreeRel); got != c.want {
				t.Errorf("the live tree is %q, not %q", got, c.want)
			}
			if c.row == "" {
				if len(done.Rows) > 0 {
					t.Errorf("refused: %+v", done.Rows)
				}
				k.quiet(t, root)
				return
			}
			if len(done.Rows) != 1 || done.Rows[0].Code != ApplyGoTreeConflict || !strings.Contains(done.Rows[0].Detail, c.row) {
				t.Fatalf("%+v", done.Rows)
			}
			if _, err := ApplyRowLine(done.Rows[0]); err != nil {
				t.Error(err)
			}
			if after, _ := applyGoLeft(was); writes > 0 || done.Wrote || len(after) != len(before) {
				t.Errorf("a refusal wrote %d times: %v, %v", writes, before, after)
			}
		})
	}
}

func TestApplyGoCheck(t *testing.T) {
	basetest.Beside(t)
	k := newGoKit(t)
	at := func(root, name string) string { return filepath.Join(root, applyGoTreeRel, name) }
	for _, c := range []struct {
		name          string
		live          string
		commit, skill string
		change        func(root string) error
		row           string // "" accepted, "!" an error
	}{
		{"the rulebook's release", k.old, k.old, k.later, nil, ""},
		{"the tool's release", k.later, k.old, k.later, nil, ""},
		{"the incoming release", k.next, k.old, "", nil, ""},
		{"no tree, none due", "", k.none, "", nil, ""},
		{"no tree, one due", "", k.old, "", nil, "There is no " + applyGoTreeRel},
		{"another release", k.later, k.old, "", nil, "a/f.go was edited"},
		{"a tree, none due", k.old, k.none, "", nil, "a/empty is no file of that release"},
		{"extra", k.old, k.old, "", func(r string) error { return os.WriteFile(at(r, ".note"), nil, 0o644) }, "/.note is no file"},
		{"missing", k.old, k.old, "", func(r string) error { return os.Remove(at(r, "go.mod")) }, "go.mod is missing"},
		{"may be run", k.old, k.old, "", func(r string) error { return os.Chmod(at(r, "go.mod"), 0o755) }, "go.mod has another mode"},
		{"may not be run", k.old, k.old, "", func(r string) error { return os.Chmod(at(r, "launch"), 0o644) }, "launch has another mode"},
		{"a file of two releases", k.next, k.old, "", func(r string) error { return os.WriteFile(at(r, "a/empty"), nil, 0o644) }, "a/empty is no file"},
		{"linked", k.old, k.old, "", func(r string) error {
			return errors.Join(os.Rename(at(r, "go.mod"), r+"/kept"), os.Symlink(r+"/kept", at(r, "go.mod")))
		}, "go.mod is not a plain file"},
		{"unreadable", k.old, k.old, "", func(r string) error { return os.Chmod(at(r, "go.mod"), 0) }, "!"},
		{"the tree is a link", k.old, k.old, "", func(r string) error {
			return errors.Join(os.Rename(at(r, ""), r+"/kept"), os.Symlink(r+"/kept", filepath.Join(r, applyGoTreeRel)))
		}, "!"},
		{"below a link out of the project", k.old, k.old, "", func(r string) error {
			return errors.Join(os.Rename(r+"/scripts", r+"-out"), os.Symlink(r+"-out", r+"/scripts"))
		}, "!"},
		{"below a link that stays inside", k.old, k.old, "", func(r string) error {
			return errors.Join(os.Rename(r+"/scripts", r+"/kept"), os.Symlink("kept", r+"/scripts"))
		}, ""},
		{"a release that is not there", k.old, strings.Repeat("1", 40), "", nil, "!"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := k.project(t)
			if c.live != "" {
				k.lay(t, root, applyGoTreeRel, c.live)
			}
			if c.change != nil {
				must(t, c.change(root))
			}
			w, p := k.open(t, root, func(op, at string) error { t.Errorf("%s %s", op, at); return nil })
			done, err := applyGoCheck(w, k.d, p, safeStamp(c.commit, c.skill), k.next)
			switch {
			case (err != nil) != (c.row == "!"):
				t.Errorf("error %v", err)
			case err != nil:
			case c.row == "" && len(done.Rows) > 0, c.row != "" && (len(done.Rows) != 1 || !strings.Contains(done.Rows[0].Detail, c.row)):
				t.Errorf("%+v", done.Rows)
			}
			if c.row != "" {
				if done, err := applyGoSwap(w, k.d, p, safeStamp(c.commit, c.skill), k.next); err == nil && len(done.Rows) == 0 {
					t.Error("the exchange was made")
				}
			}
		})
	}
	// A sibling that is no directory is nothing this program made.
	root := k.project(t)
	k.lay(t, root, applyGoTreeRel, k.old)
	put(t, root, applyGoNew, "mine")
	_, p := k.open(t, root, nil)
	if done, err := applyGoRepair(k.w, k.d, p, safeStamp(k.old, ""), k.next); err == nil || done.Wrote {
		t.Errorf("a file in a sibling's place: %+v %v", done, err)
	}
}

func TestApplyGoOtherPull(t *testing.T) {
	basetest.Beside(t)
	k := newGoKit(t)
	const finish = "again and finish it, then start this one"
	const back = "Put each edited or missing file back"
	for _, c := range []struct {
		name, live, theirs string
		edits              []string
		has, not           string
	}{
		{"its release is in place", k.later, k.later, nil, finish, back},
		{"its release, edited", k.later, k.later, []string{"go.mod", "mine"}, back, finish},
		{"a release the clone does not hold", k.later, strings.Repeat("1", 40), nil, back, finish},
		{"this pull's own marker", k.later, k.next, nil, back, "The marker names"},
	} {
		root := k.project(t)
		k.lay(t, root, applyGoTreeRel, c.live, c.edits...)
		w, p := k.open(t, root, nil)
		must(t, applyMarkerWrite(w, applyMarker{Base: k.old, Theirs: c.theirs}))
		done, err := applyGoCheck(w, k.d, p, safeStamp(k.old, ""), k.next)
		must(t, err)
		if len(done.Rows) != 1 || !strings.Contains(done.Rows[0].Detail, c.has) || strings.Contains(done.Rows[0].Detail, c.not) ||
			strings.Contains(done.Rows[0].Detail, "The marker names another pull") != (c.theirs != k.next) {
			t.Errorf("%s: %+v", c.name, done.Rows)
		}
		if c.has == finish {
			k.lay(t, root, applyGoOld, k.old)
			done, err := applyGoRepair(w, k.d, p, safeStamp(k.old, ""), k.next)
			must(t, err)
			if len(done.Rows) != 1 || !strings.Contains(done.Rows[0].Detail, finish) {
				t.Errorf("%s, its exchange not cleared: %+v", c.name, done.Rows)
			}
			// What the row asks for works.
			if done, err := applyGoRepair(w, k.d, p, safeStamp(k.old, ""), c.theirs); err != nil || len(done.Rows) > 0 {
				t.Errorf("the pull it names: %+v %v", done.Rows, err)
			}
			k.quiet(t, root)
		}
	}
}
