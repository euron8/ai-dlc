package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// anotherName is a name that is not the stored one and opens the same entry; it skips the row on a disk that
// has none.
func anotherName(t *testing.T, dir, stored string) string {
	t.Helper()
	want, err := os.Lstat(dir + "/" + stored)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return string(b)
			}
		}
	}
	t.Skip("on this disk a name opens by its stored name alone, so no other name can be asked for")
	return ""
}

// A path that leaves the checkout by its text is out of it, whatever the directory holds it as.
func TestBacklogScorePlaceAnotherName(t *testing.T) {
	w, _ := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
	s := &backlogScorer{r: scoreRunOf(t, w)}
	up, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := up + "/Checkout" // a name of letters: one of digits alone may have no other name
	if err := os.MkdirAll(dir+"/src", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/src/a.txt", []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	other := up + "/" + anotherName(t, up, "Checkout")
	for link, to := range map[string]string{"same": dir + "/src/a.txt", "way": other + "/src/a.txt"} {
		if err := os.Symlink(to, dir+"/"+link); err != nil {
			t.Fatal(err)
		}
	}
	if file, why := s.place(dir, "same"); why != "" || file != dir+"/src/a.txt" {
		t.Errorf("a link that stays in the checkout: %q %q", file, why)
	}
	if file, why := s.place(dir, "way"); !strings.Contains(why, "leads out of the checkout") {
		t.Errorf("a link that names the checkout by another name: %q %q", file, why)
	}
}

// A temporary directory inside a git directory is refused by the name asked for and by the stored one.
func TestBacklogWorkRootAnotherName(t *testing.T) {
	w, c := scoreRepo(t, map[string]string{ledgerRel: pre + entry("1", "verify: manual")})
	held := t.TempDir()
	os.Mkdir(held+"/.git", 0o755)
	other := anotherName(t, held, ".git")
	apart := t.TempDir()
	os.Mkdir(apart+"/"+other, 0o755)
	for what, tmp := range map[string]string{"asked for by another name": held + "/" + other, "stored by another name": apart + "/.git"} {
		c.SetEnv("TMPDIR", tmp)
		if got, err := backlogWorkRoot(w, w.Root+"/.git"); err == nil {
			t.Errorf("a git directory %s was taken: %s", what, got)
		}
	}
	c.SetEnv("TMPDIR", held)
	if _, err := backlogWorkRoot(w, w.Root+"/.git"); err != nil {
		t.Errorf("a directory outside one: %v", err)
	}
}

// A plan is passed over as archived only where the path asked for, followed, says so.
func TestPlanShapeArchiveAnotherName(t *testing.T) {
	w, _ := planWorld(t)
	planPut(t, w, planArchDir+"p.md", planAnd("isolation: remo"+"te"))
	dir := filepath.Join(w.Root, filepath.Dir(filepath.Clean(planArchDir)))
	other := anotherName(t, dir, filepath.Base(filepath.Clean(planArchDir)))
	if err := os.Symlink("../"+other+"/p.md", w.Root+"/"+planArchDir+"way.md"); err != nil {
		t.Fatal(err)
	}
	if res := planShape(w, []string{planArchDir + "p.md"}); res.Exit != 0 {
		t.Errorf("an archived plan: %+v", res)
	}
	if res := planShape(w, []string{planArchDir + "way.md"}); res.Exit != 1 || !strings.Contains(planRulesOf(res.Findings), "P15") {
		t.Errorf("a link whose text names the archive by another name: %+v", res)
	}
}
