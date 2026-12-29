package update

import (
	"errors"
	"fmt"
	"strconv"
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
	// Two containers can share this directory and give two processes one number. The random part makes the name this run's alone; the
	// number is there for a later run, which looks whether the process still runs.
	const size = 16
	out := w.Run(base.Cmd{Argv: []string{"head", "-c", strconv.Itoa(size), "/dev/urandom"}})
	if out.Err != nil || out.Exit != 0 || len(out.Stdout) != size {
		return nil, fmt.Errorf("no random name could be made: head read %d of %d bytes from /dev/urandom%s", len(out.Stdout), size, classifyTempSaid(out))
	}
	t := &classifyTemp{fsys: w.FS, dir: fmt.Sprintf("%s/ai-dlc-classify.%d.%x", strings.TrimRight(tmp, "/"), w.Pid, out.Stdout)}
	if w.AtExit != nil {
		w.AtExit(func(base.World) { t.end() })
		w.Sleep(0) // does not return when a signal came before the function was added
	}
	// The command fails on a name that is there. No lock is held over it: after a signal it never returns.
	if out := w.Run(base.Cmd{Argv: []string{"mkdir", "-m", "700", t.dir}}); out.Err != nil || out.Exit != 0 {
		t.mu.Lock()
		t.ended = true // not this run's: never taken away
		t.mu.Unlock()
		return nil, fmt.Errorf("the directory %s could not be made%s", t.dir, classifyTempSaid(out))
	}
	return t, nil
}

// classifyTempSaid is why a command that makes a temporary directory failed: what stopped it, or its exit and its own words.
func classifyTempSaid(out base.Out) string {
	if out.Err != nil {
		return ": " + out.Err.Error()
	}
	said := fmt.Sprintf(", exit %d", out.Exit)
	if text := base.TrimSpaceC(string(out.Stderr)); text != "" {
		said += ": " + text
	}
	return said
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
