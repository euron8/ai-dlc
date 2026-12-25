package state

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// syncTestPut writes a file under the World's root, making its directories.
func syncTestPut(t *testing.T, w base.World, rel, content string) {
	t.Helper()
	p := filepath.Join(w.Root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// syncTestGet reads a file under the World's root; ok is false when it is not there.
func syncTestGet(t *testing.T, w base.World, rel string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(w.Root, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func syncTestMust(t *testing.T, w base.World, rel string) string {
	t.Helper()
	s, ok := syncTestGet(t, w, rel)
	if !ok {
		t.Fatalf("%s is not there", rel)
	}
	return s
}

func syncTestExists(w base.World, rel string) bool {
	_, err := os.Lstat(filepath.Join(w.Root, filepath.FromSlash(rel)))
	return err == nil
}

func syncTestSum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// syncTestRules is the rule of every finding, in order, joined by spaces.
func syncTestRules(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

// syncTestWant fails unless the result has that exit, that status and exactly those rules in that order.
func syncTestWant(t *testing.T, label string, r base.Result, exit int, status, rules string) {
	t.Helper()
	if r.Exit != exit || r.Status != status || syncTestRules(r) != rules {
		t.Errorf("%s: exit %d status %q rules %q, want exit %d status %q rules %q (findings %v)",
			label, r.Exit, r.Status, syncTestRules(r), exit, status, rules, r.Findings)
	}
}

// syncTestTree lists every file under a directory of the root with its bytes' sha256, sorted: what a run
// that must write nothing is compared by.
func syncTestTree(t *testing.T, w base.World, rel string) string {
	t.Helper()
	var out []string
	root := filepath.Join(w.Root, filepath.FromSlash(rel))
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if p != root && info.IsDir() && info.Name() == ".git" {
			return filepath.SkipDir
		}
		if info.IsDir() {
			out = append(out, p+"/")
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			to, _ := os.Readlink(p)
			out = append(out, p+" -> "+to)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			out = append(out, p+" "+info.Mode().String()+" unreadable")
			return nil
		}
		out = append(out, p+" "+info.Mode().String()+" "+syncTestSum(string(data)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

// syncTestTime is a file's modification time.
func syncTestTime(t *testing.T, p string) time.Time {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime()
}

// syncTestWorlds runs a test in both layouts.
func syncTestWorlds(t *testing.T, run func(t *testing.T, w base.World, c *basetest.Control)) {
	t.Helper()
	t.Run("distribution", func(t *testing.T) {
		w, c := basetest.World(t)
		run(t, w, c)
	})
	t.Run("installed", func(t *testing.T) {
		w, c := basetest.World(t, basetest.Installed())
		run(t, w, c)
	})
}

// syncTestPath is where a path from the World's root is on disk.
func syncTestPath(w base.World, rel string) string {
	return filepath.Join(w.Root, filepath.FromSlash(rel))
}

// syncTestLink makes a symbolic link at a path from the World's root, making its directories.
func syncTestLink(t *testing.T, w base.World, to, rel string) {
	t.Helper()
	p := syncTestPath(w, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, p); err != nil {
		t.Fatal(err)
	}
}

// syncTestChmod sets a file's mode, and gives it back a mode the clean-up can work with when the test ends.
func syncTestChmod(t *testing.T, w base.World, rel string, mode os.FileMode) {
	t.Helper()
	p := syncTestPath(w, rel)
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(p, 0o755) })
}

// syncTestMode is the permission bits of the file a path leads to.
func syncTestMode(t *testing.T, w base.World, rel string) os.FileMode {
	t.Helper()
	st, err := os.Stat(syncTestPath(w, rel))
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode().Perm()
}

func syncTestIsLink(w base.World, rel string) bool {
	st, err := os.Lstat(syncTestPath(w, rel))
	return err == nil && st.Mode()&os.ModeSymlink != 0
}
