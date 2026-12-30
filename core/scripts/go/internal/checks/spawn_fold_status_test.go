package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// spawnCountFS counts the reads of one path.
type spawnCountFS struct {
	base.FS
	at string
	n  *int
}

func (c spawnCountFS) ReadFile(p string) ([]byte, error) {
	if p == c.at {
		*c.n++
	}
	return c.FS.ReadFile(p)
}

// What stands in the place of the sprint status, and what the fold rule says of it. Only one that is not there, and that
// nobody named, is no status, and then no schema is asked for.
func TestSpawnFoldStatusRead(t *testing.T) {
	const good = "sprint: 7\nvariant: bug\nstatus: in_progress\n"
	file := func(text string) func(*testing.T, base.World, string) {
		return func(t *testing.T, w base.World, p string) {
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	does := func(f func(p string) error) func(*testing.T, base.World, string) {
		return func(t *testing.T, w base.World, p string) {
			if err := f(p); err != nil {
				t.Fatal(err)
			}
		}
	}
	type row struct {
		make    func(*testing.T, base.World, string)
		schema  bool   // the sprint status's schema is whole
		outcome string // "" is exit 2
		says    string // <at> is the path
		named   string // what it says of a file that was named, where that is another thing
	}
	for name, c := range map[string]row{
		"a status":                  {file(good), true, SpawnOutcomeNotOwed, "", ""},
		"absent":                    {does(func(string) error { return nil }), true, SpawnOutcomePass, "", "the sprint status: <at> is not there"},
		"absent, a broken schema":   {does(func(string) error { return nil }), false, SpawnOutcomePass, "", "the sprint status: <at> is not there"},
		"a directory":               {does(func(p string) error { return os.Mkdir(p, 0o755) }), true, "", "the sprint status: <at> is no file that can be read", ""},
		"a link that leads nowhere": {does(func(p string) error { return os.Symlink("nowhere", p) }), true, "", "the sprint status: <at> is no file that can be read", ""},
		"a link to itself":          {does(func(p string) error { return os.Symlink(filepath.Base(p), p) }), true, "", "the sprint status: <at> cannot be read: ", ""},
		"unreadable": {func(t *testing.T, w base.World, p string) {
			file(good)(t, w, p)
			spawnUnreadable(t, w, strings.TrimPrefix(p, w.Root+"/"))
		}, true, "", "the sprint status: <at> cannot be read: open ", ""},
		"a NUL byte":      {file(good + "x: \x00\n"), true, "", "the sprint status: <at>: it holds a NUL byte at line 4", ""},
		"not UTF-8":       {file(good + "x: \xff\n"), true, "", "the sprint status: <at> is not UTF-8 text", ""},
		"a broken schema": {file(good), false, "", "the sprint status <at> ", ""},
	} {
		for _, named := range []bool{false, true} {
			w, ctl := basetest.World(t)
			spawnSchemas(t, w)
			if !c.schema {
				spawnPut(t, w, "core/schemas/sprint-status.json", "{")
			}
			for p, text := range spawnFoldGood() {
				spawnPut(t, w, p, text)
			}
			at, args := w.Root+"/"+spawnFoldStatus(), spawnFoldArgs()
			outcome, says := c.outcome, c.says
			if named {
				at = w.Root + "/other.yaml"
				args = spawnFoldArgs("--sprint-status", at)
				if c.named != "" {
					outcome, says = "", c.named
				}
			}
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				t.Fatal(err)
			}
			c.make(t, w, at)
			reads := 0
			w.FS = spawnCountFS{FS: w.FS, at: at, n: &reads}
			got := SpawnFold(w, args)
			exit := 0
			if outcome == "" {
				exit = 2
			}
			if got.Exit != exit || got.Values["outcome"] != outcome || !strings.Contains(ctl.Stderr(), strings.ReplaceAll(says, "<at>", at)) {
				t.Errorf("%s, named %v: %+v %q", name, named, got, ctl.Stderr())
			}
			if reads > 1 || outcome == SpawnOutcomeNotOwed && reads != 1 {
				t.Errorf("%s, named %v: it was read %d times", name, named, reads)
			}
		}
	}
}
