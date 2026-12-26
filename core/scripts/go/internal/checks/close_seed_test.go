package checks

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"ai-dlc/internal/basetest"
)

// closeSeed is a project made once, with git's own files, by the first test that asks for it, and copied into
// the directories of every later one. Nothing writes it after that.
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

// closeSeeded puts the project of that name into dirs, which hold nothing but a new repository or nothing at
// all, and answers what build answered. A path of a directory it was made in, in git's configuration, becomes
// that of the new one; a file outside git that holds such a path is the caller's to write again. A directory
// with no file in it is not copied.
func closeSeeded(t *testing.T, name string, dirs []string, build func() []string) []string {
	t.Helper()
	v, _ := closeSeeds.LoadOrStore(name, &closeSeed{})
	s, first := v.(*closeSeed), false
	s.once.Do(func() {
		first = true
		s.said, s.from = build(), dirs
		for _, d := range dirs {
			s.tree = append(s.tree, closeSeedRead(t, d))
		}
		s.made = true
	})
	if !s.made {
		t.Fatalf("the project %q could not be made", name)
	}
	if first {
		return s.said
	}
	for i, files := range s.tree {
		for _, f := range files {
			p := filepath.Join(dirs[i], f.name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			text := f.text
			if f.name == ".git/config" {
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

// closeHead is the commit a checkout stands at, just after a commit: git keeps that branch in a file of its own.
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
	a, seed := closeTrunkNewRepo(t)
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
	link := filepath.Join(t.TempDir(), "link")
	b.git("worktree", "add", "-q", "--detach", link, seed)
	if got := closeHead(t, link); got != seed {
		t.Errorf("a detached HEAD is read as %s", got)
	}
	if got := closeRepoState(t, link); !strings.HasPrefix(got, "HEAD "+seed) || !strings.Contains(got, link) || !strings.Contains(got, "/refs/heads/main "+seed) {
		t.Errorf("the state from a linked worktree: %s", got)
	}
	if got := closeRepoState(t, b.w.Root); !strings.Contains(got, link) || got == was {
		t.Errorf("the state does not show a worktree: %s", got)
	}
}
