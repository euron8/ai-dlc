package basetest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
)

// PlainOnly gives the World with a file layer that writes down and refuses each open (ReadFile, ReadTail) of what is
// there and is neither a plain file nor a directory. It never waits. opened is the paths it refused, in order.
func PlainOnly(w base.World) (watched base.World, opened func() []string) {
	f := &plainFS{FS: w.FS}
	w.FS = base.FSOver(f, w.FS)
	return w, func() []string {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.Clone(f.opened)
	}
}

type plainFS struct {
	base.FS
	mu     sync.Mutex
	opened []string
}

func (f *plainFS) refuses(path string) error {
	if st, err := f.FS.Stat(path); err != nil || st.IsDir || st.IsRegular {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, path)
	return errors.New("the test refused to open " + path)
}

func (f *plainFS) ReadFile(path string) ([]byte, error) {
	if err := f.refuses(path); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(path)
}

func (f *plainFS) ReadTail(path string, max int64) ([]byte, error) {
	if err := f.refuses(path); err != nil {
		return nil, err
	}
	return f.FS.ReadTail(path, max)
}

// Pipe makes a pipe at path, its directories too. It ends the test when it cannot.
func Pipe(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatalf("no pipe can be made at %s: %v", path, err)
	}
}
