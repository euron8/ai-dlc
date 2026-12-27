package update

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// classifyTemps counts the temporary directories this process made.
var classifyTemps atomic.Int64

// classifyTemp is a directory of this process alone. Once ended nothing more is written there, so a signal
// leaves none of it.
type classifyTemp struct {
	fsys  base.FS
	dir   string
	mu    sync.Mutex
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
		return nil, fmt.Errorf("%s is not a directory", tmp)
	}
	t := &classifyTemp{fsys: w.FS}
	for t.dir == "" {
		dir := fmt.Sprintf("%s/ai-dlc-classify.%d.%d", strings.TrimRight(tmp, "/"), w.Pid, classifyTemps.Add(1))
		if _, err := w.FS.Lstat(dir); err != nil {
			t.dir = dir
		}
	}
	if w.AtExit != nil {
		w.AtExit(func(base.World) { t.end() })
		w.Sleep(0) // does not return when a signal came before the function was added
	}
	return t, t.do(func() error { return t.fsys.Mkdir(t.dir, 0o700) })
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
