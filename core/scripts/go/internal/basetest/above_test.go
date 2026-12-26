package basetest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A World lists a directory above the test's own as holding the way down and nothing else; every other listing is the
// system's.
func TestOnlyTheWayDownIsListedAbove(t *testing.T) {
	w, _ := World(t)
	test := filepath.Dir(w.Root)
	other, err := os.MkdirTemp(filepath.Dir(test), filepath.Base(test)+"-other")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	for _, p := range []string{test + "/beside.txt", w.Root + "/a.txt", w.Root + "/sub/b.txt", w.Root + "/sub/c.txt", other + "/d.txt"} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for dir, below := "/", strings.Split(test[1:], "/"); len(below) > 0; dir, below = filepath.Join(dir, below[0]), below[1:] {
		if got, err := w.FS.ReadDir(dir); err != nil || !slices.Equal(got, below[:1]) {
			t.Errorf("%s holds %q, %v; want %q alone", dir, got, err, below[0])
		}
	}
	for _, dir := range []string{test, w.Root, w.Root + "/sub", other, "."} {
		at := dir
		if dir == "." {
			at = w.Cwd
		}
		entries, err := os.ReadDir(at)
		if err != nil || len(entries) == 0 {
			t.Fatalf("%s: %d entries, %v", at, len(entries), err)
		}
		var want []string
		for _, e := range entries {
			want = append(want, e.Name())
		}
		if got, err := w.FS.ReadDir(dir); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s holds %q, %v; want %q", dir, got, err, want)
		}
	}
	if _, err := w.FS.ReadDir(filepath.Dir(test) + "/no-such-directory"); !os.IsNotExist(err) {
		t.Errorf("a directory that is not there: %v", err)
	}

	// Through a wrapped file system a path of the test resolves, and one into another test's directory is refused.
	wrapped := struct{ base.FS }{w.FS}
	if got, err := base.PhysicalPath(wrapped, w.Cwd, w.Root+"/sub/b.txt"); err != nil || got != w.Root+"/sub/b.txt" {
		t.Errorf("a file of the test: %q, %v", got, err)
	}
	if got, err := base.PhysicalPath(wrapped, w.Cwd, other+"/d.txt"); err == nil {
		t.Errorf("a file of another test is answered: %q", got)
	}
	if got, err := base.PhysicalPath(w.FS, w.Cwd, other+"/d.txt"); err != nil || got != other+"/d.txt" {
		t.Errorf("the same file through the World's own file system: %q, %v", got, err)
	}
}
