package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// closedDir makes a directory nothing below can be looked at in, for the length of the test.
func closedDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := os.Stat(dir + "/x"); !os.IsPermission(err) {
		t.Fatalf("a closed directory answers %v", err)
	}
}

func TestScopeSpecFile(t *testing.T) {
	w, _ := basetest.World(t)
	root := w.Root
	mutatePut(t, filepath.Join(root, "d", "f"), "x\n", 0o644)
	if err := os.Symlink("none", filepath.Join(root, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	closedDir(t, filepath.Join(root, "shut"))
	for _, c := range []struct {
		path        string
		there, fail bool
	}{
		{"d/f", true, false}, {"d", false, false}, {"d/g", false, false}, {"e/f", false, false},
		{"d/f/g", false, false}, {"d/f/g/h", false, false}, {"d/f/", false, false}, {"dangling", false, false},
		{"loop", false, true}, {"shut/f", false, true}, {"shut/f/g", false, true},
	} {
		there, err := specFile(w, root+"/"+c.path)
		if there != c.there || (err != nil) != c.fail {
			t.Errorf("%s: %v, %v", c.path, there, err)
		}
	}
}

// A file that could not be looked at is not a file that is not there.
func TestScopeClosedDirectoryIsNotAbsence(t *testing.T) {
	t.Run("evidence", func(t *testing.T) {
		w, _ := falsifyWorld(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), falsifyStory("- **AC1 (x).** ok", "  prior_evidence: shut/run.log"), 0o644)
		closedDir(t, filepath.Join(w.Root, "shut"))
		if res, _, errOut := falsifyRunOnce(w, "s.md"); res.Exit != 2 || !strings.Contains(errOut, "could not be looked at") {
			t.Errorf("exit %d\n%s", res.Exit, errOut)
		}
	})
	t.Run("a retro", func(t *testing.T) {
		w, _ := basetest.World(t)
		mutatePut(t, w.Root+"/docs"+"/retro/s3/retro"+".md", "x\n", 0o644)
		if got, err := adoptRetros(w); err != nil || len(got) != 1 {
			t.Errorf("%v, %v", got, err)
		}
		if err := os.Symlink("retro"+".md", w.Root+"/docs"+"/retro/s3/l"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(w.Root+"/docs"+"/retro/s4", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("retro"+".md", w.Root+"/docs"+"/retro/s4/retro"+".md"); err != nil {
			t.Fatal(err)
		}
		if got, err := adoptRetros(w); err == nil {
			t.Errorf("a retro that could not be looked at gave %v", got)
		}
	})
	t.Run("the retro directory", func(t *testing.T) {
		w, _ := basetest.World(t)
		dir := w.Root + "/docs" + "/retro"
		if got, err := adoptRetros(w); err != nil || got != nil {
			t.Errorf("no directory: %v, %v", got, err)
		}
		mutatePut(t, dir+"/s12/retro"+".md", "x\n", 0o644)
		mutatePut(t, dir+"/s3/retro"+".md", "x\n", 0o644)
		mutatePut(t, dir+"/s5/other"+".md", "x\n", 0o644)
		mutatePut(t, dir+"/s6/retro"+".md/x", "x\n", 0o644)
		mutatePut(t, dir+"/7/retro"+".md", "x\n", 0o644)
		mutatePut(t, dir+"/sx/retro"+".md", "x\n", 0o644)
		mutatePut(t, dir+"/s8", "a file\n", 0o644)
		if got, err := adoptRetros(w); err != nil || strings.Join(got, " ") != "12 3" {
			t.Errorf("%v, %v", got, err)
		}
		for _, shut := range []string{dir + "/s3", dir, w.Root + "/docs"} {
			if err := os.Chmod(shut, 0); err != nil {
				t.Fatal(err)
			}
			got, err := adoptRetros(w)
			os.Chmod(shut, 0o755)
			if err == nil {
				t.Errorf("%s closed gave %v", shut, got)
			}
		}
	})
	t.Run("a compiled copy", func(t *testing.T) {
		w, _ := basetest.World(t)
		mutatePut(t, filepath.Join(w.Root, "a", "__pycache__", "m.pyc"), "x", 0o644)
		if err := mutateClearCache(w.FS, w.Root+"/a"); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(w.Root, "a", "__pycache__")); !os.IsNotExist(err) {
			t.Errorf("the compiled copy is still there: %v", err)
		}
		closedDir(t, filepath.Join(w.Root, "a", "__pycache__"))
		if err := mutateClearCache(w.FS, w.Root+"/a"); err == nil {
			t.Error("a compiled copy that could not be cleared was passed over")
		}
		if err := mutateClearCache(w.FS, w.Root+"/none"); err != nil {
			t.Errorf("a directory that is not there: %v", err)
		}
		// A directory whose names can be listed and not looked at.
		mutatePut(t, filepath.Join(w.Root, "b", "sub", "f"), "x", 0o644)
		if err := os.Chmod(filepath.Join(w.Root, "b"), 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(w.Root, "b"), 0o755) })
		if err := mutateClearCache(w.FS, w.Root+"/b"); err == nil {
			t.Error("a name that could not be looked at was passed over")
		}
	})
}

func TestFalsifyClosedDirectories(t *testing.T) {
	window := falsifyStory("- **AC1 (x).** ok", "  run_not_before: 2026-01-15T00:00:00Z")
	for _, c := range []struct {
		name string
		do   func(t *testing.T, root string)
		says string
	}{
		{"a status view", func(t *testing.T, root string) {
			p := record.SprintViewPath(root, record.SprintViews[0])
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
		}, "could not be read"},
		{"a status view that is not text", func(t *testing.T, root string) {
			mutatePut(t, record.SprintViewPath(root, record.SprintViews[0]), "sprint: 7\n\xff\n", 0o644)
		}, "not UTF-8 text"},
		{"a story's name", func(t *testing.T, root string) {
			if err := os.Symlink("l.md", root+"/st/l.md"); err != nil {
				t.Fatal(err)
			}
		}, "could not be looked at"},
		{"nothing", func(t *testing.T, root string) {}, ""},
	} {
		w, _ := falsifyWorld(t)
		falsifyFloor(t, w, "7")
		for _, v := range record.SprintViews {
			falsifyStatus(t, w, v, "sprint: 7\nplanned_close: 2026-02-01T00:00:00Z\n")
		}
		mutatePut(t, w.Root+"/st/s.md", window, 0o644)
		c.do(t, w.Root)
		want := 2
		if c.says == "" {
			want = 0
		}
		if res, _, errOut := falsifyRunOnce(w, "--stories-dir", "st"); res.Exit != want || !strings.Contains(errOut, c.says) {
			t.Errorf("%s: exit %d %q", c.name, res.Exit, errOut)
		}
	}
}
