package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A view's bytes come back as they stand, in a project with no schema. Nothing there is no error; anything there that
// gives no bytes is one.
func TestSprintViewBytes(t *testing.T) {
	for name, c := range map[string]struct {
		make  func(p string) error
		found bool
		data  string
		fails string
	}{
		"absent":                      {func(p string) error { return os.Mkdir(filepath.Dir(p), 0o755) }, false, "", ""},
		"a file where its place goes": {func(p string) error { return os.WriteFile(filepath.Dir(p), nil, 0o644) }, false, "", ""},
		"a link that leads nowhere":   {func(p string) error { return os.Symlink("nowhere", p) }, false, "", ""},
		"a directory":                 {func(p string) error { return os.Mkdir(p, 0o755) }, false, "", "is a directory"},
		"a link to itself":            {func(p string) error { return os.Symlink(p, p) }, false, "", "too many levels"},
		"empty":                       {func(p string) error { return os.WriteFile(p, nil, 0o644) }, true, "", ""},
		"no text":                     {func(p string) error { return os.WriteFile(p, []byte("a\x00\xff\r\n"), 0o644) }, true, "a\x00\xff\r\n", ""},
	} {
		w, _ := basetest.World(t)
		p := SprintViewPath(w.Root, SprintPlanning)
		up := filepath.Dir(p)
		if name == "absent" || strings.HasPrefix(name, "a file") {
			up = filepath.Dir(up)
		}
		if err := os.MkdirAll(up, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := c.make(p); err != nil {
			t.Fatal(err)
		}
		data, found, err := SprintViewBytes(w, w.Root, SprintPlanning)
		if found != c.found || string(data) != c.data || (err != nil) != (c.fails != "") || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: %q %v %v", name, data, found, err)
		}
	}
}
