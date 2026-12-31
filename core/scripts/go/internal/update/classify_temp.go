package update

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"ai-dlc/internal/base"
)

// classifyTemp is a directory of this process alone. Once ended nothing more is written there, so a signal
// leaves none of it. Git names its own directory for a worktree after the last part of the worktree's path, so a worktree made in it
// takes its name.
type classifyTemp struct {
	fsys  base.FS
	dir   string
	mu    sync.Mutex
	made  bool // by this run: only then is it taken away
	ended bool
}

// classifyTempNew makes the directory in the one for temporary files. It goes when the verb ends, however it
// ends; the caller also ends it when its work is done.
func classifyTempNew(w base.World) (*classifyTemp, error) {
	tmp := w.Env("TMPDIR")
	if tmp == "" {
		tmp = "/tmp"
	}
	tmp, err := base.PhysicalPath(w.FS, w.Cwd, tmp+"/")
	if err != nil {
		return nil, err
	}
	if st, err := w.FS.Stat(tmp); err != nil {
		return nil, err
	} else if !st.IsDir {
		return nil, fmt.Errorf("%s is not a directory", base.ShownName(tmp))
	}
	// Two containers can share this directory and give two processes one number. The random part makes the name this run's alone; the
	// number is there for a later run, which looks whether the process still runs.
	const size = 16
	random, err := w.RandomBytes(size)
	if err != nil {
		return nil, fmt.Errorf("no random name could be made: %w", err)
	}
	t := &classifyTemp{fsys: w.FS, dir: fmt.Sprintf("%s/ai-dlc-classify.%d.%x", strings.TrimRight(tmp, "/"), w.Pid, random)}
	if w.AtExit != nil {
		w.AtExit(func(base.World) { t.end() })
		w.Sleep(0) // does not return when a signal came before the function was added
	}
	// The look and the making are two steps: Mkdir takes a directory that is there for its own. Another process would have to make the
	// same name between them, and 128 bits of the name are random. The exit function waits for the lock, so it finds the directory made
	// or keeps it from being made.
	err = t.do(func() error {
		_, err := t.fsys.Lstat(t.dir)
		if err == nil {
			err = errors.New("the name is taken")
		} else if base.NothingThere(err) {
			err = t.fsys.Mkdir(t.dir, 0o700)
		}
		t.made = err == nil
		return err
	})
	if w.AtExit != nil {
		w.Sleep(0) // does not return when a signal came: the verb says nothing more
	}
	if err != nil {
		return nil, fmt.Errorf("the directory %s could not be made: %w", base.ShownName(t.dir), err)
	}
	return t, nil
}

func (t *classifyTemp) do(f func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return errors.New("the process is ending")
	}
	return f()
}

// put writes one file, given by its path under the directory, and makes the directories above it.
func (t *classifyTemp) put(rel string, data []byte) error {
	return t.do(func() error {
		p := t.dir + "/" + rel
		if err := t.fsys.Mkdir(p[:strings.LastIndex(p, "/")], 0o700); err != nil {
			return err
		}
		return t.fsys.WriteFile(p, data, 0o600)
	})
}

// end takes the directory away with everything in it. A second call does nothing.
func (t *classifyTemp) end() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return nil
	}
	t.ended = true
	if !t.made {
		return nil
	}
	return classifyRemoveAll(t.fsys, t.dir)
}

// classifyRemoveAll removes a file, a link as a link, or a directory with what is in it.
func classifyRemoveAll(fsys base.FS, p string) error {
	if st, err := fsys.Lstat(p); err == nil && st.IsDir {
		names, err := fsys.ReadDir(p)
		if err != nil {
			return err
		}
		for _, n := range names {
			if err := classifyRemoveAll(fsys, p+"/"+n); err != nil {
				return err
			}
		}
	}
	return fsys.Remove(p)
}
