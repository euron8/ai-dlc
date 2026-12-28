package update

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"

	"ai-dlc/internal/basetest"
)

// newerCopy is what newNewerKit gives to each test: the releases, the project with its clone, and the ids. Git makes
// them for the first test of the process that asks, and each test gets files of its own, written from memory.
type newerCopy struct {
	dist, root   string // where they were made
	release, own []kitFile
	b, th        string
	drops, side  string
	from, now    classifyFiles
}

// kitFile is one file or directory by its path below the copied one.
type kitFile struct {
	path string
	mode fs.FileMode
	text []byte
}

var newerKept struct {
	sync.Mutex
	*newerCopy
}

// kitFiles is everything below root.
func kitFiles(t *testing.T, root string) (out []kitFile) {
	t.Helper()
	must(t, filepath.WalkDir(root, func(at string, e fs.DirEntry, err error) error {
		if err != nil || at == root {
			return err
		}
		st, err := e.Info()
		if err != nil {
			return err
		}
		f := kitFile{path: strings.TrimPrefix(at, root+"/"), mode: st.Mode()}
		if !e.IsDir() {
			if !f.mode.IsRegular() {
				t.Fatalf("%s is no file that can be copied", at)
			}
			if f.text, err = os.ReadFile(at); err != nil {
				return err
			}
		}
		out = append(out, f)
		return nil
	}))
	return out
}

// kitLay writes the files below root in place of what is there. Outside git's store of objects each name of moved, which goes by
// pairs, is written as the one after it.
func kitLay(t *testing.T, root string, files []kitFile, moved ...string) {
	t.Helper()
	old, err := os.ReadDir(root)
	must(t, err)
	for _, e := range old {
		must(t, os.RemoveAll(filepath.Join(root, e.Name())))
	}
	for _, f := range files {
		at := filepath.Join(root, f.path)
		if f.mode.IsDir() {
			must(t, os.Mkdir(at, f.mode.Perm()))
			continue
		}
		text := f.text
		if !strings.Contains(f.path, "/objects/") {
			for i := 0; i < len(moved); i += 2 {
				text = bytes.ReplaceAll(text, []byte(moved[i]), []byte(moved[i+1]))
			}
		}
		must(t, os.WriteFile(at, text, f.mode.Perm()))
	}
}

func newNewerKit(t *testing.T) *newerKit {
	t.Helper()
	named := basetest.Named("it's a b")
	newerKept.Lock()
	defer newerKept.Unlock()
	if newerKept.newerCopy == nil {
		k := makeNewerKit(t, named)
		newerKept.newerCopy = &newerCopy{k.r.Dist.dir, k.w.Root, kitFiles(t, k.r.Dist.dir), kitFiles(t, k.w.Root), k.b, k.th, k.drops, k.side, k.from, k.now}
	}
	c := newerKept.newerCopy
	dw, _ := basetest.World(t) // a stamp names its place in one word
	kitLay(t, dw.Root, c.release)
	w, _ := basetest.World(t, named, basetest.Installed())
	kitLay(t, w.Root, c.own, c.dist, dw.Root, c.root, w.Root)
	proj, gitDir, err := pullProject(w)
	must(t, err)
	a := &applyKit{w: w, r: ClassifyRefs{Dist: DistOpen(w, dw.Root), Proj: proj, Base: c.b, Theirs: c.th}, from: maps.Clone(c.from), now: maps.Clone(c.now)}
	return &newerKit{pullKit: pullKit{a, t, gitDir, new(int)}, b: c.b, th: c.th, drops: c.drops, side: c.side, one: filepath.Join(w.Root, pullScripts+"one.sh")}
}

// Each test's copy is its own to the last file: what one writes, in the clone's store of objects too, no other sees.
func TestEachCopyIsItsOwn(t *testing.T) {
	basetest.Beside(t)
	one, two := newNewerKit(t), newNewerKit(t)
	for _, at := range [][2]string{{one.r.Dist.dir, two.r.Dist.dir}, {one.w.Root, two.w.Root}} {
		var files int
		for _, f := range kitFiles(t, at[0]) {
			if f.mode.IsDir() {
				continue
			}
			files++
			a, err := os.Stat(filepath.Join(at[0], f.path))
			must(t, err)
			b, err := os.Stat(filepath.Join(at[1], f.path))
			must(t, err)
			if n := a.Sys().(*syscall.Stat_t).Nlink; os.SameFile(a, b) || n != 1 {
				t.Errorf("%s: %d names", f.path, n)
			}
			if bytes.Contains(f.text, []byte(at[1])) || bytes.Contains(f.text, []byte(newerKept.dist)) || bytes.Contains(f.text, []byte(newerKept.root)) || strings.HasSuffix(f.path, "alternates") {
				t.Errorf("%s leads to the other copy", f.path)
			}
			must(t, os.Remove(filepath.Join(at[0], f.path)))
			must(t, os.WriteFile(filepath.Join(at[0], f.path), []byte("spoiled"), 0o644))
		}
		if files < 20 {
			t.Errorf("%d files are no release and no project", files)
		}
	}
	next := newNewerKit(t) // after one was spoiled
	for _, at := range [][2]string{{two.r.Dist.dir, next.r.Dist.dir}, {two.w.Root, next.w.Root}} {
		was, now := kitFiles(t, at[0]), kitFiles(t, at[1])
		for i := range was {
			for _, p := range [][2]string{{two.r.Dist.dir, next.r.Dist.dir}, {two.w.Root, next.w.Root}} {
				was[i].text = bytes.ReplaceAll(was[i].text, []byte(p[0]), []byte(p[1]))
			}
		}
		if !reflect.DeepEqual(was, now) {
			t.Errorf("%s is not as the copy before it", at[1])
		}
	}
	git(t, two.w, two.r.Dist.dir, "fsck", "--strict")
	git(t, two.w, two.clone(), "fsck", "--strict")
	two.at(two.from, two.b)
	pair := []string{two.b, two.th}
	two.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	two.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
}
