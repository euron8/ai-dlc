package checks

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// errorsFS answers "permission denied" for some paths: each of shut and all below it, for Lstat alone each path in
// lstat, and for ReadDir alone each path in list.
type errorsFS struct {
	base.FS
	shut, lstat, list []string
}

func (f errorsFS) fails(p string) error {
	for _, at := range f.shut {
		if p == at || strings.HasPrefix(p, at+"/") {
			return &fs.PathError{Op: "look", Path: p, Err: fs.ErrPermission}
		}
	}
	return nil
}

func (f errorsFS) Stat(p string) (base.Info, error) {
	if err := f.fails(p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Stat(p)
}

func (f errorsFS) Lstat(p string) (base.Info, error) {
	if slices.Contains(f.lstat, p) {
		return base.Info{}, &fs.PathError{Op: "look", Path: p, Err: fs.ErrPermission}
	}
	if err := f.fails(p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Lstat(p)
}

func (f errorsFS) ReadDir(p string) ([]string, error) {
	if slices.Contains(f.list, p) {
		return nil, &fs.PathError{Op: "list", Path: p, Err: fs.ErrPermission}
	}
	if err := f.fails(p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f errorsFS) ReadFile(p string) ([]byte, error) {
	if err := f.fails(p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f errorsFS) ReadTail(p string, most int64) ([]byte, error) {
	if err := f.fails(p); err != nil {
		return nil, err
	}
	return f.FS.ReadTail(p, most)
}

// errorsGit is a World whose git fails, with 128, each command whose words hold the text given.
func errorsGit(w base.World, words string) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), words) {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	return w
}

// Nothing is there, or it is not known what is.
func TestChecksStat(t *testing.T) {
	w, _ := basetest.World(t)
	stubPut(t, w, "d/a.txt", "x")
	stubPut(t, w, "shut/a.txt", "x")
	if err := os.Symlink("loop", w.Root+"/loop"); err != nil {
		t.Fatal(err)
	}
	w.FS = errorsFS{FS: w.FS, shut: []string{w.Root + "/shut"}}
	long := strings.Repeat("n", 300)
	for _, c := range []struct {
		path         string
		there, known bool
	}{
		{"d/a.txt", true, true},
		{"d", true, true},
		{"d/none", false, true},
		{"none/none", false, true},
		{"d/a.txt/x", false, true},
		{"d/a.txt/x/y", false, true},
		{"d/" + long, false, true},
		{"d/" + long + "/x", false, true},
		{"d/a\x00b", false, true},
		{"d/a\xffb", false, true},
		{"shut/a.txt", false, false},
		{"shut/" + long, false, false},
		{"loop", false, false},
		{"loop/x", false, false},
	} {
		if there, err := stubThere(w, w.Root+"/"+c.path); c.known && len(c.path) < 300 && !strings.Contains(c.path, "\x00") && (err != nil || there != (c.path == "d/a.txt")) || !c.known && err == nil {
			t.Errorf("%.40s: a plain file %v, error %v", c.path, there, err)
		}
		_, there, err := checksStat(w, w.Root+"/"+c.path)
		if there != c.there || (err == nil) != c.known {
			t.Errorf("%.40s: there %v, error %v", c.path, there, err)
		}
	}
}
