package basetest

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// madeFile is one file or directory of the empty repository, by its path in .git.
type madeFile struct {
	path string
	mode fs.FileMode
	text []byte
}

// emptyRepo is what git init makes, asked of git once for a test process and written out for each World. The
// sample hooks are left out: git never runs one.
var emptyRepo = sync.OnceValues(func() ([]madeFile, error) {
	dir, err := os.MkdirTemp("", "basetest-init")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	git := exec.Command("git", "-c", "init.defaultBranch=main", "init", "-q", dir)
	git.Dir, git.Env = dir, CleanEnv()
	if out, err := git.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("git init: %v: %s", err, out)
	}
	var made []madeFile
	top := filepath.Join(dir, ".git")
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
})

// initRepo makes root an empty git repository on branch main.
func initRepo(root string) error {
	made, err := emptyRepo()
	if err != nil {
		return err
	}
	for _, f := range made {
		at := filepath.Join(root, ".git") + f.path
		if f.mode.IsDir() {
			err = os.Mkdir(at, f.mode.Perm())
		} else {
			err = os.WriteFile(at, f.text, f.mode.Perm())
		}
		if err != nil {
			return err
		}
	}
	return nil
}
