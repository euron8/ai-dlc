package basetest

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
)

// madeFile is one file or directory of an empty repository, by its path in the git directory.
type madeFile struct {
	path string
	mode fs.FileMode
	text []byte
}

// What git init makes, asked of git once for a test process and written out for each repository. The
// sample hooks are left out: git never runs one.
var (
	emptyRepo = sync.OnceValues(func() ([]madeFile, error) { return askInit() })
	emptyBare = sync.OnceValues(func() ([]madeFile, error) { return askInit("--bare") })
)

func askInit(options ...string) ([]madeFile, error) {
	dir, err := os.MkdirTemp("", "basetest-init")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	top := filepath.Join(dir, ".git")
	git := exec.Command("git", append(append([]string{"-c", "init.defaultBranch=main", "init", "-q"}, options...), dir)...)
	if len(options) > 0 {
		top = dir
	}
	git.Dir, git.Env = dir, CleanEnv()
	if out, err := git.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("git init: %v: %s", err, out)
	}
	var made []madeFile
	err = filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
		if err != nil || strings.HasSuffix(path, ".sample") {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		f := madeFile{path: strings.TrimPrefix(path, top), mode: st.Mode()}
		if !d.IsDir() {
			if f.text, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		made = append(made, f)
		return nil
	})
	return made, err
}

// initRepo makes root an empty git repository on branch main, with all that git init makes but the sample hooks.
func initRepo(root string) error { return layEmpty(filepath.Join(root, ".git"), emptyRepo) }

// needed is what of it git asks for before it takes a directory for a repository, and the settings. git makes what it needs of the
// rest when it first writes there, but never description, hooks or info/exclude: a test that puts a file into .git/hooks or
// .git/info makes that directory.
var needed = []string{"", "/HEAD", "/config", "/objects", "/refs"}

var neededRepo = sync.OnceValues(func() ([]madeFile, error) {
	made, err := emptyRepo()
	return slices.DeleteFunc(slices.Clone(made), func(f madeFile) bool { return !slices.Contains(needed, f.path) }), err
})

// layEmpty writes an empty repository's git directory at gitDir, which is not there yet.
func layEmpty(gitDir string, asked func() ([]madeFile, error)) error {
	made, err := asked()
	if err != nil {
		return err
	}
	for _, f := range made {
		at := gitDir + f.path
		if f.mode.IsDir() {
			err = os.Mkdir(at, f.mode.Perm()|0o700)
		} else {
			err = os.WriteFile(at, f.text, f.mode.Perm())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// EmptyAt makes path, from where w's caller stands, a second empty repository on branch main: degree 3. The directory may
// be there and hold files, but no repository. No git is started for it.
func EmptyAt(t *testing.T, w base.World, path string) string {
	t.Helper()
	path = from(w, path)
	err := os.MkdirAll(path, 0o755)
	if err == nil {
		err = initRepo(path)
	}
	if err != nil {
		t.Fatalf("basetest: an empty repository at %q: %v", path, err)
	}
	return path
}

// EmptyBareAt makes path an empty bare repository whose HEAD is main: degree 3. Nothing may be there yet.
func EmptyBareAt(t *testing.T, w base.World, path string) string {
	t.Helper()
	path = from(w, path)
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = layEmpty(path, emptyBare)
	}
	if err != nil {
		t.Fatalf("basetest: an empty bare repository at %q: %v", path, err)
	}
	return path
}

// EmptyAtToChange is EmptyAt for a test that then changes the repository with git: degree 4.
func EmptyAtToChange(t *testing.T, w base.World, path string, why WhyChange) string {
	t.Helper()
	owes(t, why.word, why.says)
	sayOver(t, w)
	return EmptyAt(t, w, path)
}

// EmptyBareAtToChange is EmptyBareAt for a test that then changes the repository with git, a push to it
// among them: degree 4.
func EmptyBareAtToChange(t *testing.T, w base.World, path string, why WhyChange) string {
	t.Helper()
	owes(t, why.word, why.says)
	sayOver(t, w)
	return EmptyBareAt(t, w, path)
}

func from(w base.World, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(w.Cwd, path)
}
