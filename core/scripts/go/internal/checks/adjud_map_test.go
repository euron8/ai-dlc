package checks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

const adjudMapFile = "core/skills/ai-dlc/enforcement-map.yaml"

// adjudRepo is this repository's root: the first directory above the test's that holds the map.
func adjudRepo(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, adjudMapFile)); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatal("no enforcement map above the test's directory")
		}
	}
}

func checksPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAdjudReadMapDefaultPlace(t *testing.T) {
	for dir, opts := range map[string][]basetest.Option{"core": nil, ".claude": {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		p := w.Root + "/" + dir + "/skills/ai-dlc/enforcement-map.yaml"
		if _, err := checks.AdjudReadMap(w, ""); err == nil || !strings.Contains(err.Error(), "cannot be read") {
			t.Errorf("%s: a missing map was read", dir)
		}
		checksPut(t, p, "")
		if _, err := checks.AdjudReadMap(w, ""); err == nil || !strings.Contains(err.Error(), "cannot be parsed") {
			t.Errorf("%s: an empty map was read", dir)
		}
		checksPut(t, p, "checks:\n  - id: \"1\"\n    gate_types: [story]\n")
		m, err := checks.AdjudReadMap(w, "")
		if err != nil || m.Path != p || len(m.Checks) != 1 {
			t.Errorf("%s: %+v, %v", dir, m, err)
		}
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := checks.AdjudReadMap(w, ""); err == nil && os.Getuid() != 0 {
			t.Errorf("%s: an unreadable map was read", dir)
		}
		if _, err := checks.AdjudReadMap(w, filepath.Dir(p)); err == nil || !strings.Contains(err.Error(), "not a plain file") {
			t.Errorf("%s: a directory was read as a map", dir)
		}
	}
}
