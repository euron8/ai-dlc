package checks

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// attestTemps counts the temporary directories this process made.
var attestTemps atomic.Int64

// attestTemp is the directory the mechanical case runs in. Once ended nothing more is written there, so a
// signal leaves none of it.
type attestTemp struct {
	dir   string
	mu    sync.Mutex
	ended bool
}

// attestTempNew makes a new directory in the one for temporary files. It goes when the verb ends, however it
// ends; the caller also ends it when the case is done.
func attestTempNew(w base.World) (*attestTemp, error) {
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
		return nil, checksErrorf("%s is not a directory", tmp)
	}
	t := &attestTemp{}
	for t.dir == "" {
		dir := fmt.Sprintf("%s/ai-dlc-attest.%d.%d", strings.TrimRight(tmp, "/"), w.Pid, attestTemps.Add(1))
		if _, err := w.FS.Lstat(dir); err != nil {
			t.dir = dir
		}
	}
	if w.AtExit != nil {
		w.AtExit(func(x base.World) { t.end(x.FS) })
		w.Sleep(0) // does not return when a signal came before the function was added
	}
	return t, t.mkdir(w.FS, "")
}

func (t *attestTemp) do(f func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return errors.New("the process is ending")
	}
	return f()
}

func (t *attestTemp) mkdir(fsys base.FS, rel string) error {
	return t.do(func() error { return fsys.Mkdir(t.dir+"/"+rel, 0o700) })
}

// put writes one file, given by its path under the directory, and makes the directories above it.
func (t *attestTemp) put(fsys base.FS, rel, text string) error {
	return t.do(func() error {
		p := t.dir + "/" + rel
		if err := fsys.Mkdir(p[:strings.LastIndex(p, "/")], 0o700); err != nil {
			return err
		}
		return fsys.WriteFile(p, []byte(text), 0o600)
	})
}

// end takes the directory away with everything in it. A second call does nothing.
func (t *attestTemp) end(fsys base.FS) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return nil
	}
	t.ended = true
	return attestRemove(fsys, t.dir)
}

// attestRemove removes a file, a link as a link, or a directory with what is in it.
func attestRemove(fsys base.FS, p string) error {
	if st, err := fsys.Lstat(p); err == nil && st.IsDir {
		names, err := fsys.ReadDir(p)
		if err != nil {
			return err
		}
		for _, n := range names {
			if err := attestRemove(fsys, p+"/"+n); err != nil {
				return err
			}
		}
	}
	return fsys.Remove(p)
}
