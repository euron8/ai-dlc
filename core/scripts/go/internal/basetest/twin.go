package basetest

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Twin is the git directory of another repository that holds what w's project's holds now: a verb misled into it
// finds every commit, branch and file it asks for, so only a check of GIT_DIR tells the two apart.
func Twin(t *testing.T, w base.World) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "twin", ".git")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join(w.Root, ".git"))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Held is every file under the directories with its content, so that two of it are equal only when nothing changed.
func Held(t *testing.T, dirs ...string) string {
	t.Helper()
	var b strings.Builder
	for _, dir := range dirs {
		n := 0
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			n++
			data := []byte("not a plain file")
			if d.Type().IsRegular() {
				if data, err = os.ReadFile(p); err != nil {
					return err
				}
			}
			fmt.Fprintf(&b, "%s %x\n", p, sha256.Sum256(data))
			return nil
		})
		if err != nil || n == 0 {
			t.Fatalf("%s: %d files, %v", dir, n, err)
		}
	}
	return b.String()
}
