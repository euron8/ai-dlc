package round

import (
	"testing"

	"ai-dlc/internal/basetest"
)

// Must-not 45: the names every caller asks about.
func TestJoinPartyName(t *testing.T) {
	for n, want := range map[string]bool{
		"requirements-party-repair.md": true, "architecture-party-repair-p1.md": true, "architecture-party-repair-p1": true,
		"architecture-party": true, "architecture-party-serial": true, "architecture-party-serial-repair-p12.md": true,
		"stories-repair-p1.md": false, "party-repair-p1.md": false, "a-partyx": false, "a-party-serial-x": false,
		"a-party-repair-px.md": false, "a-party-repair-p.md": false, "a-Party": false, "a-party-elicitation-repair.md": false, "": false,
		"a-party-repair-p1.md.md": true, "a-party-repair-p1-repair.md": true,
	} {
		if got := JoinPartyName(n); got != want {
			t.Errorf("%q: %v", n, got)
		}
	}
}

func TestJoinLaneName(t *testing.T) {
	for _, c := range []struct {
		name, artifact, pass string
		ok                   bool
	}{
		{"stories-repair-p1.md", "stories-serial", "1", true},
		{"requirements-party-repair.md", "requirements-party-serial", "1", true},
		{"a-repair-p1-repair-p12.md", "a-repair-p1-serial", "12", true},
		{"stories-serial-repair-p1.md", "", "", false},
		{"stories-repair-p.md", "", "", false},
		{"stories-repair-px.md", "", "", false},
		{"-repair-p1.md", "", "", false},
		{"-repair.md", "", "", false},
		{"stories-repair-p1", "", "", false},
		{"stories.md", "", "", false},
	} {
		a, p, ok := JoinLaneName(c.name)
		if a != c.artifact || p != c.pass || ok != c.ok {
			t.Errorf("%q: %q %q %v", c.name, a, p, ok)
		}
	}
}

func TestJoinLaneCopiesKept(t *testing.T) {
	w, _ := basetest.World(t)
	put := func(p string) {
		if err := w.FS.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"r/a", "r/b", "r/c", "r/d"} {
		if err := w.FS.Mkdir(d+"-repair-p1/sections", 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("r/a-repair-p1/sections/.manifest")
	put("r/a-repair-p1/sections/2.md")
	put("r/b-repair-p1/sections/.manifest")
	put("r/b-repair-p1/sections/2x.md")
	put("r/c-repair-p1/sections/2.md")
	put("r/d-repair-p1/sections/.manifest")
	if err := w.FS.Mkdir("r/d-repair-p1/sections/3.md", 0o755); err != nil {
		t.Fatal(err)
	}
	for d, want := range map[string]bool{
		"r/a-serial-repair-p1":           true,
		w.Root + "/r/a-serial-repair-p1": true,
		"r/a-serial-repair-p2":           false, // another pass
		"r/a-repair-p1":                  false, // round one's own directory
		"r/a-serial-repair-p1/":          false,
		"a-serial-repair-p1":             false,
		"r/a-serial-repair-p":            false,
		"r/b-serial-repair-p1":           false, // no numbered copy
		"r/c-serial-repair-p1":           false, // no manifest
		"r/d-serial-repair-p1":           false, // the numbered name is a directory
		"r/e-serial-repair-p1":           false,
	} {
		if got := JoinLaneCopiesKept(w, d); got != want {
			t.Errorf("%q: %v", d, got)
		}
	}
}

func TestJoinLaneCopiesDir(t *testing.T) {
	w, _ := basetest.World(t)
	for _, p := range []string{"r/a-repair-p1/sections/.manifest", "r/a-repair-p1/sections/2.md", "r/b-repair-p1/sections/.manifest"} {
		if err := w.FS.Mkdir(p[:len(p)-len(joinBase(p))-1], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		dir, sections string
		kept          bool
	}{
		{"r/a-serial-repair-p1", "r/a-repair-p1/sections", true},
		{w.Root + "/r/a-serial-repair-p1", w.Root + "/r/a-repair-p1/sections", true},
		{"r/b-serial-repair-p1", "", false}, // a manifest and no numbered copy
		{"r/a-repair-p1", "", false},
	} {
		sections, kept := JoinLaneCopiesDir(w, c.dir)
		at, err := JoinLaneCopiesAt(w, c.dir)
		if sections != c.sections || kept != c.kept || kept != JoinLaneCopiesKept(w, c.dir) || at != sections || err != nil {
			t.Errorf("%q: got %q %v; %q %v", c.dir, sections, kept, at, err)
		}
	}
}

// A directory's name is a lane's with a place for its copies, a lane's that cannot be read, or no lane's.
func TestJoinLaneUntold(t *testing.T) {
	for _, c := range []struct {
		dir           string
		place, untold bool
	}{
		{"r/a-serial-repair-p1", true, false},
		{"/r/a-serial-repair-p10", true, false},
		{"r/a-serial-repair-px-serial-repair-p2", true, false}, // the last mark is the one read
		{"r/a-serial-repair-p2-serial-repair-px", false, true},
		{"r/a-serial-repair-p", false, true},
		{"r/a-serial-repair-p1b", false, true},
		{"r/a-serial-repair-p\u0661", false, true},
		{"r/a-serial-repair-p\xff", false, true},
		{"r/a-serial-repair-p1\x00", false, true},
		{"r/a-serial-repair-p1\t", false, true},
		{"r/-serial-repair-p1", false, true},
		{"a-serial-repair-p1", false, true},
		{"r/a-repair-p1", false, false},
		{"r/a-serial-repair-p1/b", false, false}, // the mark is in a directory above
		{"r/a-Serial-repair-px", false, false},
	} {
		_, place := joinNameCopies(c.dir)
		if untold := JoinLaneUntold(c.dir); place != c.place || untold != c.untold {
			t.Errorf("%q: place %v untold %v, want %v %v", c.dir, place, untold, c.place, c.untold)
		}
	}
}
