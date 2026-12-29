package basetest

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// NoPipe makes the test fail when w's file system is asked to open a named pipe, answers that with an error and takes the
// pipe away. To open one is to wait for a program at its other end, for ever: with this a test says so at once, and no clock has to.
func NoPipe(t testing.TB, w *base.World) {
	w.FS = base.FSOver(pipeFS{w.FS, t, w.Cwd}, w.FS)
}

type pipeFS struct {
	base.FS
	t   testing.TB
	cwd string
}

func (f pipeFS) opens(p string) error {
	if !strings.HasPrefix(p, "/") {
		p = f.cwd + "/" + p
	}
	if st, err := os.Stat(p); err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return nil
	}
	f.t.Errorf("the pipe %s was opened", p)
	os.Remove(p) // the World's own clean-up may read it too, past this stand-in
	return errors.New("a pipe was opened")
}

func (f pipeFS) ReadFile(p string) ([]byte, error) {
	if err := f.opens(p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f pipeFS) ReadTail(p string, max int64) ([]byte, error) {
	if err := f.opens(p); err != nil {
		return nil, err
	}
	return f.FS.ReadTail(p, max)
}

func (f pipeFS) Append(p string, data []byte, mode uint32) error {
	if err := f.opens(p); err != nil {
		return err
	}
	return f.FS.Append(p, data, mode)
}
