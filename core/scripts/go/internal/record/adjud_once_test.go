package record

import (
	"errors"
	"os"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// adjudLookFS calls between once, after the first look at a name and before what follows it.
type adjudLookFS struct {
	base.FS
	between func()
}

func (f *adjudLookFS) Lstat(p string) (base.Info, error) {
	st, err := f.FS.Lstat(p)
	if b := f.between; b != nil {
		f.between = nil
		b()
	}
	return st, err
}

// A second writer that comes between the first one's look and its write waits, and then finds the file.
func TestAdjudWriteOnceTwoWriters(t *testing.T) {
	first, _ := basetest.World(t)
	second := first
	second.Lock = base.OSLock(second.Pid, second.Alive)
	path := first.Root + "/x"
	other := make(chan error, 1)
	var late error
	came := false
	first.FS = &adjudLookFS{FS: first.FS, between: func() {
		go func() { other <- AdjudWriteOnce(second, path, []byte("second")) }()
		select {
		case late = <-other:
			came = true
		case <-time.After(300 * time.Millisecond):
		}
	}}
	if err := AdjudWriteOnce(first, path, []byte("first")); err != nil {
		t.Errorf("the first writer: %v", err)
	}
	if !came {
		late = <-other
	}
	if !errors.Is(late, ErrAdjudExists) {
		t.Errorf("the second writer: %v", late)
	}
	if b, _ := os.ReadFile(path); string(b) != "first" {
		t.Errorf("the file holds %q", b)
	}
	if _, err := os.Lstat(path + ".lock"); err == nil {
		t.Error("the lock stays")
	}
}
