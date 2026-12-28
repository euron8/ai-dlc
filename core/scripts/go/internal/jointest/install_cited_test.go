package jointest

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// installCitedRE is a path under the installed Go tree as prose writes one.
var installCitedRE = regexp.MustCompile(`scripts/ai-dlc/go/[A-Za-z0-9_./-]*[A-Za-z0-9_]`)

// installCitedAbsent says which paths under the Go tree the Markdown files under dir name and dir does not hold, one
// line each: the file, then the path. It returns the number of files read and of paths they name as well.
func installCitedAbsent(t *testing.T, dir string) (absent []string, prose, cited int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		prose++
		found := installCitedRE.FindAllString(string(b), -1)
		slices.Sort(found)
		for _, c := range slices.Compact(found) {
			cited++
			if _, err := os.Stat(filepath.Join(dir, c)); err != nil {
				absent = append(absent, strings.TrimPrefix(p, dir+"/")+" names "+c)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading the prose under %s: %v", dir, err)
	}
	return absent, prose, cited
}

// TestInstallCited: a source path that prose names and the project lacks is reported, and one that is there is not.
func TestInstallCited(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"scripts/ai-dlc/go/internal/round/there.go": "package round\n",
		"roles/adversary.md": "See `scripts/ai-dlc/go/internal/round/there.go`, and scripts/ai-dlc/go/internal/round/gone.go.\n" +
			"Run `scripts/ai-dlc/go/ai-dlc verbs`.\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"roles/adversary.md names scripts/ai-dlc/go/ai-dlc", "roles/adversary.md names scripts/ai-dlc/go/internal/round/gone.go"}
	if got, read, cited := installCitedAbsent(t, dir); read != 1 || cited != 3 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("read %d files naming %d paths, got %q, want %q", read, cited, got, want)
	}
}
