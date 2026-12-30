package checks

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// closeSeed is a project made once, with git's own files, and copied into the directories of every test that asks for
// it, the first one too. Nothing writes it after that.
type closeSeed struct {
	once sync.Once
	made bool
	from []string          // the directories it was made in
	tree [][]closeSeedFile // the files of each
	said []string          // what build answered: the commits it made
}

type closeSeedFile struct {
	name string
	text []byte
	mode fs.FileMode
}

var closeSeeds sync.Map

// closeSeedWhy is why the World a project is made in is changed with git.
var closeSeedWhy = basetest.OtherChange("the project is made here once, and every test that begins from it takes a copy")

// closeSeeded puts the project of that name into w's root, which holds nothing but a new repository, and into the
// directories beside it, which are not there yet, and answers what build answered. The first test that asks has
// build make it, in a World of the build's own with w's layout and in as many directories beside it, none of which
// is there yet; each layout has a project of its own. In a copy, a path of a directory it was made in becomes that
// of the new one in the project's git configuration, and no other file may hold one: one inside a compressed git
// object is not seen. A directory with no file in it is not copied.
func closeSeeded(t *testing.T, w base.World, name string, beside []string, build func(w base.World, beside []string) []string) []string {
	t.Helper()
	v, _ := closeSeeds.LoadOrStore(fmt.Sprint(name, " ", w.Layout), &closeSeed{})
	s := v.(*closeSeed)
	s.once.Do(func() {
		var opts []basetest.Option
		if w.Layout == base.Installed {
			opts = append(opts, basetest.Installed())
		}
		own, _ := basetest.WorldToChange(t, closeSeedWhy, opts...)
		s.from = []string{own.Root}
		for range beside {
			s.from = append(s.from, filepath.Join(t.TempDir(), "beside"))
		}
		s.said = build(own, s.from[1:])
		for _, d := range s.from {
			s.tree = append(s.tree, closeSeedRead(t, d))
		}
		for i, files := range s.tree {
			for _, f := range files {
				for _, from := range s.from {
					if (i > 0 || f.name != closeSeedConfig) && strings.Contains(string(f.text), from) {
						t.Fatalf("%s of the project %q names the directory it was made in", f.name, name)
					}
				}
			}
		}
		s.made = true
	})
	if !s.made {
		t.Fatalf("the project %q could not be made", name)
	}
	dirs := append([]string{w.Root}, beside...)
	for i, files := range s.tree {
		for _, f := range files {
			p := filepath.Join(dirs[i], f.name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			text := f.text
			if i == 0 && f.name == closeSeedConfig {
				for j, from := range s.from {
					text = []byte(strings.ReplaceAll(string(text), from, dirs[j]))
				}
			}
			if err := closeWriteAlone(p, text, f.mode); err != nil {
				t.Fatal(err)
			}
		}
	}
	return s.said
}

const closeSeedConfig = ".git/config"

// closeWriteAlone writes a file while this process starts no other: a program started beside the write would
// hold the file open for a moment, and a file open for writing may not be startable.
func closeWriteAlone(path string, text []byte, mode fs.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	return os.WriteFile(path, text, mode)
}

func closeSeedRead(t *testing.T, dir string) (files []closeSeedFile) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			if name == ".git/hooks" || name == "hooks" { // git's samples
				return fs.SkipDir
			}
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		text, err := os.ReadFile(p)
		files = append(files, closeSeedFile{name, text, st.Mode().Perm()})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// closeRepoHead is the text of a checkout's HEAD and the directory its repository keeps its refs in.
func closeRepoHead(t *testing.T, root string) (head, common string) {
	t.Helper()
	own := filepath.Join(root, ".git")
	common = own
	if b, err := os.ReadFile(own); err == nil { // a linked worktree names its directory below the common one
		own = strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir: "))
		common = filepath.Dir(filepath.Dir(own))
	}
	b, err := os.ReadFile(filepath.Join(own, "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b), common
}

// closeHead is the commit a checkout stands at, just after a commit or in a copy of closeSeeded: git keeps that branch in a file of its own.
func closeHead(t *testing.T, root string) string {
	t.Helper()
	head, common := closeRepoHead(t, root)
	if ref, ok := strings.CutPrefix(head, "ref: "); ok {
		b, err := os.ReadFile(filepath.Join(common, strings.TrimSpace(ref)))
		if err != nil {
			t.Fatal(err)
		}
		head = string(b)
	}
	return strings.TrimSpace(head)
}

// closeRepoState is what git's own files say of the repository a checkout belongs to: the checkout's HEAD,
// every ref with its commit, and every worktree with its place.
func closeRepoState(t *testing.T, root string) string {
	t.Helper()
	head, common := closeRepoHead(t, root)
	said := "HEAD " + head
	paths := []string{filepath.Join(common, "packed-refs")}
	trees, _ := filepath.Glob(filepath.Join(common, "worktrees", "*", "gitdir"))
	paths = append(paths, trees...)
	err := filepath.WalkDir(filepath.Join(common, "refs"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			paths = append(paths, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			said += strings.TrimPrefix(p, common) + " " + string(b)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	return said
}

// A copy is the project that was made, to git too, and what one test does to its own reaches no other.
func TestCloseSeededCopies(t *testing.T) {
	basetest.Beside(t)
	a, seed := closeTrunkNewRepoToChange(t, basetest.BetweenRuns)
	was := closeRepoState(t, a.w.Root)
	one := a.commit("seed", "changed\n")
	if got := a.git("rev-parse", "HEAD"); got != one || one == seed {
		t.Errorf("HEAD is %s, read as %s", got, one)
	}
	a.git("branch", "other")
	if got := closeRepoState(t, a.w.Root); !strings.Contains(got, one) || !strings.Contains(got, "/refs/heads/other") || got == was {
		t.Errorf("the state does not show a commit and a branch: %s", got)
	}
	b, again := closeTrunkNewRepo(t)
	if again != seed || closeRepoState(t, b.w.Root) != was {
		t.Errorf("%s %s, want %s %s", again, closeRepoState(t, b.w.Root), seed, was)
	}
	if got := b.git("status", "--porcelain") + b.git("fsck", "--strict") + b.git("rev-parse", "HEAD") + b.git("show", "HEAD:seed"); got != seed+"s" {
		t.Errorf("git says %q of the copy", got)
	}

	c, link := closeTrunkLinkedRepo(t)
	first, tip := c.git("rev-parse", "main~1"), c.git("rev-parse", "main")
	if got := closeHead(t, link); got != first {
		t.Errorf("a detached HEAD is read as %s", got)
	}
	if got := closeRepoState(t, link); !strings.HasPrefix(got, "HEAD "+first) || !strings.Contains(got, link) || !strings.Contains(got, "/refs/heads/main "+tip) {
		t.Errorf("the state from a linked worktree: %s", got)
	}
	if got := closeRepoState(t, c.w.Root); !strings.Contains(got, link) {
		t.Errorf("the state does not show a worktree: %s", got)
	}
}

// The project is made in directories of its own, so the first test that asks holds a copy, as every later one does.
func TestCloseSeededGivesTheFirstAskerACopy(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	bare := filepath.Join(t.TempDir(), "trunk.git")
	var ran []string
	tip := closeSeeded(t, w, w.Root, []string{bare}, func(own base.World, beside []string) []string { // no other test has this root's name
		ran = append([]string{own.Root}, beside...)
		m := making{w: own}
		basetest.EmptyBareAtToChange(t, own, beside[0], closeSeedWhy)
		tip := m.commit("a", "1\n")
		m.git(own.Root, "remote", "add", "origin", beside[0])
		m.git(own.Root, "push", "-q", "origin", "HEAD:refs/heads/main")
		if m.err != nil {
			t.Fatal(m.err)
		}
		return []string{tip}
	})[0]
	if len(ran) != 2 || ran[0] == w.Root || ran[1] == bare {
		t.Fatalf("it was made in %q, and the first test that asked has %q", ran, []string{w.Root, bare})
	}
	for _, d := range ran { // a copy needs nothing of where it was made
		if err := os.RemoveAll(d); err != nil {
			t.Fatal(err)
		}
	}
	r := closeTrunkRepo{t, w, c}
	if got := r.git("rev-parse", "HEAD"); got != tip {
		t.Errorf("HEAD is %s, want %s", got, tip)
	}
	if got := r.git("status", "--porcelain"); got != "" {
		t.Errorf("the copy is not clean: %s", got)
	}
	if got := r.git("remote", "get-url", "origin"); got != bare {
		t.Errorf("the trunk is at %s, want %s", got, bare)
	}
	if got := r.git("ls-remote", "origin", "refs/heads/main"); got != tip+"\trefs/heads/main" {
		t.Errorf("the trunk answers %q, want %s", got, tip)
	}
}

// A project is made once for each layout, in a World of that layout.
func TestCloseSeededLayouts(t *testing.T) {
	basetest.Beside(t)
	first, _ := basetest.World(t)
	installed, _ := basetest.World(t, basetest.Installed())
	again, _ := basetest.World(t)
	runs := 0
	for _, w := range []base.World{first, installed, again} {
		said := closeSeeded(t, w, first.Root, nil, func(own base.World, _ []string) []string {
			runs++
			return []string{fmt.Sprint(own.Layout)}
		})
		if want := fmt.Sprint(w.Layout); said[0] != want {
			t.Errorf("it was made in the layout %s, want %s", said[0], want)
		}
	}
	if runs != 2 {
		t.Errorf("it was made %d times for two layouts", runs)
	}
}
