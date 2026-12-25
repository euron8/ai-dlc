package prov

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// readLog is the World's file system with every ReadFile written down. A path in refuse is never handed on:
// the read fails at once instead, so a walk that tries to open a pipe shows in the log and cannot hang the
// test. sized gives a path the size it is to report, for a pipe on a system that reports one.
type readLog struct {
	base.FS
	read   []string
	refuse map[string]bool
	sized  map[string]int64
}

func (l *readLog) ReadFile(p string) ([]byte, error) {
	l.read = append(l.read, p)
	if l.refuse[p] {
		return nil, errors.New("the test does not open this path")
	}
	return l.FS.ReadFile(p)
}

func (l *readLog) Lstat(p string) (base.Info, error) {
	st, err := l.FS.Lstat(p)
	if n, ok := l.sized[p]; ok && err == nil {
		st.Size = n
	}
	return st, err
}

func (l *readLog) opened(p string) bool {
	for _, r := range l.read {
		if r == p {
			return true
		}
	}
	return false
}

// fifo makes a real pipe under the root and returns its path.
func fifo(t *testing.T, root, rel string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Skipf("SKIP no-fifo-here: %v", err)
	}
	return p
}

func TestStraysWalkOpensOnlyPlainFiles(t *testing.T) {
	fine := doc(skillBlock("bmad-prd").block())

	for name, size := range map[string]int64{
		"a pipe as the system reports it": -1,
		"a pipe that reports a size":      4096,
	} {
		t.Run(name, func(t *testing.T) {
			w, c := distWorld(t)
			put(t, w.Root, "src/story.md", fine)
			deep := fifo(t, w.Root, "src/queue")
			top := fifo(t, w.Root, "queue")
			log := &readLog{FS: w.FS, refuse: map[string]bool{deep: true, top: true}, sized: map[string]int64{}}
			if size >= 0 {
				log.sized[deep], log.sized[top] = size, size
			}
			w.FS = log
			for _, p := range []string{deep, top} {
				st, err := w.FS.Lstat(p)
				if err != nil || st.IsRegular || st.IsDir || st.IsLink || (size >= 0 && st.Size != size) {
					t.Fatalf("the seeded pipe %s reads as %+v, %v", p, st, err)
				}
			}
			wantExit(t, "strays", Strays(w, nil), 0)
			if log.opened(deep) || log.opened(top) {
				t.Errorf("a pipe was opened; reads: %v", log.read)
			}
			if !log.opened(filepath.Join(w.Root, "src", "story.md")) {
				t.Errorf("the control file was not read, so the log proves nothing; reads: %v", log.read)
			}
			if strings.Contains(c.Stderr(), "could not be read") {
				t.Errorf("a pipe was counted as unread: %s", c.Stderr())
			}
		})
	}

	t.Run("a root that holds only a pipe has nothing to walk", func(t *testing.T) {
		w, c := basetest.World(t)
		c.SetEnv(entryEnv, elsewhere(t, func(d obj) { d["stray_scan"].(obj)["homes"] = []string{"core/**"} }))
		top := fifo(t, w.Root, "queue")
		log := &readLog{FS: w.FS, refuse: map[string]bool{top: true}}
		w.FS = log
		wantExit(t, "strays", Strays(w, nil), 2)
		if log.opened(top) || !strings.Contains(c.Stderr(), "nothing to walk") {
			t.Errorf("reads: %v; stderr: %s", log.read, c.Stderr())
		}
		put(t, w.Root, "plain.md", "text\n")
		wantExit(t, "a plain file beside the pipe is a walk", Strays(w, nil), 0)
		if log.opened(top) || !log.opened(filepath.Join(w.Root, "plain.md")) {
			t.Errorf("reads: %v", log.read)
		}
	})

	t.Run("an empty plain file is read and holds nothing", func(t *testing.T) {
		w, c := distWorld(t)
		empty := put(t, w.Root, "src/empty.md", "")
		log := &readLog{FS: w.FS}
		w.FS = log
		wantExit(t, "strays", Strays(w, nil), 0)
		if !log.opened(empty) {
			t.Errorf("the empty file was not read; reads: %v", log.read)
		}
		if !strings.Contains(c.Stdout(), "1 file(s) carried the envelope") {
			t.Errorf("stdout: %s", c.Stdout())
		}
	})

	t.Run("an empty plain file that cannot be read is not judged", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("SKIP root-reads-everything: a file cannot be made unreadable for this user")
		}
		w, c := basetest.World(t)
		c.SetEnv(entryEnv, elsewhere(t, nil))
		locked := put(t, w.Root, "src/locked.md", "")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "no carrier was found", Strays(w, nil), 2)
		put(t, w.Root, "src/story.md", fine)
		wantExit(t, "a carrier was found", Strays(w, nil), 0)
		if !strings.Contains(c.Stderr(), "could not be read and were not judged (first: src/locked.md)") {
			t.Errorf("stderr: %s", c.Stderr())
		}
	})
}
