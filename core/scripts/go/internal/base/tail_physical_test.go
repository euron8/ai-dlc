package base_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestReadTail(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	body := "first line\nsecond line\nthird\n"
	if err := w.FS.WriteFile("log", []byte(body), 0o644); err != nil { // relative: against Cwd
		t.Fatal(err)
	}
	cases := []struct {
		label string
		max   int64
		want  string
	}{
		{"max larger than the file: the whole file", 1000, body},
		{"max exactly the file", int64(len(body)), body},
		{"a tail that starts mid-line drops the partial line", 10, "third\n"},
		{"a tail that starts exactly on a line boundary keeps its first line", 18, "second line\nthird\n"},
		{"one byte short of the boundary: that line is partial", 17, "third\n"},
		{"a tail inside the last line holds no whole line", 3, ""},
		{"the last line alone", 6, "third\n"},
		{"zero", 0, ""},
	}
	for _, c := range cases {
		got, err := w.FS.ReadTail("log", c.max)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.label, got, err, c.want)
		}
	}
	if _, err := w.FS.ReadTail("missing", 10); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: %v", err)
	}
	// A file whose last line has no newline: the unfinished line is still the end of the tail.
	w.FS.WriteFile("open", []byte("aaaa\nbbbb\ncc"), 0o644)
	if got, _ := w.FS.ReadTail("open", 8); string(got) != "bbbb\ncc" {
		t.Errorf("an unfinished last line: %q", got)
	}
	big := strings.Repeat("0123456789abcdef0123456789abcde\n", 40000) // 1.28 MB of 32-byte lines
	w.FS.WriteFile("big", []byte(big), 0o644)
	got, err := w.FS.ReadTail("big", 100)
	if err != nil || len(got) != 96 || !strings.HasPrefix(string(got), "0123") {
		t.Errorf("a large file: %d bytes, %v", len(got), err)
	}
}

func TestPhysicalPath(t *testing.T) {
	w, _ := basetest.World(t)
	r := w.Root
	os.MkdirAll(filepath.Join(r, "real/deep"), 0o755)
	os.WriteFile(filepath.Join(r, "real/deep/f"), nil, 0o644)
	os.Symlink("real", filepath.Join(r, "rel-link"))                   // relative target
	os.Symlink(filepath.Join(r, "real/deep"), filepath.Join(r, "abs")) // absolute target
	os.Symlink("../real/deep", filepath.Join(r, "real/up"))            // a target that climbs
	os.Symlink("loop-b", filepath.Join(r, "loop-a"))
	os.Symlink("loop-a", filepath.Join(r, "loop-b"))
	cases := []struct {
		label, in, want string
		bad             bool
	}{
		{"no link", r + "/real/deep/f", r + "/real/deep/f", false},
		{"a relative link in the middle", r + "/rel-link/deep/f", r + "/real/deep/f", false},
		{"an absolute link", r + "/abs/f", r + "/real/deep/f", false},
		{"a link whose target climbs", r + "/real/up/f", r + "/real/deep/f", false},
		{"dot-dot after a link is taken physically", r + "/abs/../deep/f", r + "/real/deep/f", false},
		{"a relative path, from where the caller stands", "rel-link/deep", r + "/real/deep", false},
		{"the last component may be missing", r + "/rel-link/deep/new.md", r + "/real/deep/new.md", false},
		{"a missing directory above is an error", r + "/rel-link/nope/new.md", "", true},
		{"a loop is an error", r + "/loop-a/x", "", true},
	}
	for _, c := range cases {
		got, err := base.PhysicalPath(w.FS, w.Cwd, c.in)
		if (err != nil) != c.bad || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.label, got, err, c.want)
		}
	}
}
