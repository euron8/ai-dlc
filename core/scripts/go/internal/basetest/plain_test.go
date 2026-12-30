package basetest

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Both opens of a pipe are refused and written down; a plain file, a directory and a missing name get the answer of
// the file system below, and are not written down.
func TestPlainOnly(t *testing.T) {
	bare, _ := World(t)
	if err := os.WriteFile(bare.Root+"/file", []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pipe := bare.Root + "/made/with/it/pipe"
	Pipe(t, pipe)
	if st, err := bare.FS.Stat(pipe); err != nil || st.IsRegular || st.IsDir {
		t.Fatalf("no pipe was made: %+v %v", st, err)
	}
	w, opened := PlainOnly(bare)
	for name, read := range map[string]func(f base.FS, path string) ([]byte, error){
		"ReadFile": func(f base.FS, path string) ([]byte, error) { return f.ReadFile(path) },
		"ReadTail": func(f base.FS, path string) ([]byte, error) { return f.ReadTail(path, 4) },
	} {
		before := opened()
		if got, err := read(w.FS, "file"); err != nil || !strings.HasSuffix(string(got), "two\n") {
			t.Errorf("%s of a plain file: %q %v", name, got, err)
		}
		if _, err := read(w.FS, "none"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s of a missing name: %v", name, err)
		}
		_, want := read(bare.FS, bare.Root)
		if _, err := read(w.FS, bare.Root); want == nil || err == nil || err.Error() != want.Error() {
			t.Errorf("%s of a directory: %v, want %v", name, err, want)
		}
		if got := opened(); !slices.Equal(got, before) {
			t.Errorf("%s wrote down %q", name, got)
		}
		if got, err := read(w.FS, pipe); err == nil || got != nil {
			t.Errorf("%s of a pipe: %q %v", name, got, err)
		}
		if got := opened(); !slices.Equal(got, append(before, pipe)) {
			t.Errorf("%s of a pipe: opened %q", name, got)
		}
	}
}
