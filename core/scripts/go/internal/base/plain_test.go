package base_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// ReadPlain gives a plain file's bytes and hands on the file system's own error for what is absent or a directory.
// What else is there is an error that names it, is not taken for absence, and is never opened.
func TestReadPlain(t *testing.T) {
	w, _ := basetest.World(t)
	artifactPut(t, w.Root, "d/file", "the text\n")
	basetest.Pipe(t, w.Root+"/d/pipe")
	for name, to := range map[string]string{"link": "file", "pipelink": "pipe", "null": os.DevNull} {
		if err := os.Symlink(to, w.Root+"/d/"+name); err != nil {
			t.Fatal(err)
		}
	}
	watched, opened := basetest.PlainOnly(w)
	for _, c := range []struct {
		name, path string
		text       string // what is read, "" for an error
		missing    bool   // the error is one of fs.ErrNotExist
		nothing    bool   // the error says that nothing is there
		says       string // the error holds it
	}{
		{name: "a plain file", path: "d/file", text: "the text\n"},
		{name: "a link to a plain file", path: "d/link", text: "the text\n"},
		{name: "nothing", path: "d/none", missing: true, nothing: true, says: "d/none"},
		{name: "nothing, below a file", path: "d/file/none", nothing: true, says: "d/file/none"},
		{name: "a directory", path: "d", says: "is a directory"},
		{name: "a pipe", path: "d/pipe", says: "d/pipe is neither a plain file nor a directory"},
		{name: "a link to a pipe", path: "d/pipelink", says: "d/pipelink is neither a plain file nor a directory"},
		{name: "a link to a device", path: "d/null", says: "d/null is neither a plain file nor a directory"},
	} {
		got, err := base.ReadPlain(watched.FS, c.path)
		if c.text != "" {
			if err != nil || string(got) != c.text {
				t.Errorf("%s: %q %v, want %q", c.name, got, err, c.text)
			}
			continue
		}
		if err == nil || len(got) != 0 || !strings.Contains(err.Error(), c.says) ||
			errors.Is(err, fs.ErrNotExist) != c.missing || base.NothingThere(err) != c.nothing {
			t.Errorf("%s: %q %v, missing %v, nothing there %v", c.name, got, err, errors.Is(err, fs.ErrNotExist), base.NothingThere(err))
		}
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
	// the control: a read that does not ask is written down
	if _, err := watched.FS.ReadFile("d/pipe"); err == nil || !slices.Equal(opened(), []string{"d/pipe"}) {
		t.Errorf("a read that does not ask: %v, opened %q", err, opened())
	}
}
