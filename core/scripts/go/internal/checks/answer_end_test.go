package checks

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A git that fails has not said that there is no repository: no floor is declared. A repository with no commit yet, and a
// directory in none, are declared at no-git as before.
func TestAdoptDeclareGitFails(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name string
		make func(w *base.World)
		exit int
	}{
		{"no commit yet", func(*base.World) {}, 0},
		{"no repository", func(w *base.World) { os.RemoveAll(w.Root + "/.git") }, 0},
		{"a damaged repository", func(w *base.World) { os.Remove(w.Root + "/.git/HEAD") }, 2},
		{"a branch git cannot read", func(w *base.World) {
			head, err := os.ReadFile(w.Root + "/.git/HEAD")
			ref := w.Root + "/.git/" + strings.TrimSpace(strings.TrimPrefix(string(head), "ref: "))
			if err == nil {
				err = errors.Join(os.MkdirAll(filepath.Dir(ref), 0o755), os.WriteFile(ref, nil, 0o644))
			}
			if err != nil {
				t.Fatal(err)
			}
		}, 2},
		{"settings git cannot read", func(w *base.World) { os.WriteFile(w.Root+"/.git/config", []byte("[core\n"), 0o644) }, 2},
	} {
		w, ctl := basetest.World(t)
		c.make(&w)
		res := AdoptDeclare(w, []string{"5"})
		f, _, err := record.AdoptFileRead(w)
		if res.Exit != c.exit || (err == nil) != (c.exit == 0) || c.exit == 0 && f.Sha != "no-git" || c.exit == 2 && !strings.Contains(ctl.Stderr(), "git did not name the commit") {
			t.Errorf("%s: exit %d, declared at %q (%v)\n%s", c.name, res.Exit, f.Sha, err, ctl.Stderr())
		}
	}
}
