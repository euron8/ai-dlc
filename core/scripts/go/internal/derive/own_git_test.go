package derive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// twoCommitsAndAClone is a project whose data.txt is committed twice, and a clone of it beside it.
var twoCommitsAndAClone = basetest.Prepare(func(m *basetest.Making) error {
	for _, data := range []string{"alpha\nbeta\nalpha gamma\n", "omega\n"} {
		if err := prepCommit(m, map[string]string{"data.txt": data}); err != nil {
			return err
		}
	}
	return prepGit(m, m.World.Root, "clone", "-q", m.World.Root, m.Place("third"))
})

// A derivation is judged on the root's own repository. A GIT_DIR of another gives no verdict, exit 2; the names
// beside it reach no git, bash's own included.
func TestDerivationAsksTheRootsRepository(t *testing.T) {
	x, places := copyWorld(t, twoCommitsAndAClone)
	first := x.git(x.w.Root, "rev-parse", "HEAD~1")
	twin := basetest.Twin(t, x.w)
	third := places["third"]
	own := x.put("own.md", doc("git show HEAD:data.txt", "omega"))
	foreign := x.put("foreign.md", doc("git -C "+third+" show HEAD:data.txt", "omega"))
	plain := x.w
	x.c.SetEnv("GIT_DIR", "")
	for _, r := range []struct {
		name, value, doc string
		exit             int
		says             string
	}{
		{"", "", own, 0, ""},
		{"", "", foreign, 1, "refuses to run"},
		{"GIT_DIR", x.w.Root + "/.git", own, 0, ""},
		{"GIT_DIR", x.w.Root + "/.git", foreign, 1, "refuses to run"},
		{"GIT_DIR", twin, own, 2, "GIT_DIR names"},
		{"GIT_DIR", twin, foreign, 2, "GIT_DIR names"},
		{"GIT_DIR", twin + "/nowhere", own, 2, "names no git repository"},
		{"GIT_REFERENCE_BACKEND", basetest.Refs(t, x.w, x.w.Root+"/.git", first), own, 0, ""},
		{"GIT_OBJECT_DIRECTORY", t.TempDir(), own, 0, ""},
	} {
		if x.w = plain; r.name != "" {
			x.w = basetest.Inherit(plain, r.name, r.value)
		}
		got, out, errOut := x.run(CheckVerb, r.doc)
		text := out + errOut
		for _, f := range got.Findings {
			text += f.Text
		}
		if got.Exit != r.exit || !strings.Contains(text, r.says) {
			t.Errorf("%s=%s %s: exit %d, want %d: %s", r.name, r.value, filepath.Base(r.doc), got.Exit, r.exit, text)
		}
	}
}

// A project in no repository still has its derivations that ask git nothing checked.
func TestDerivationOutsideARepository(t *testing.T) {
	x := newWorld(t)
	twin := basetest.Twin(t, x.w)
	if err := os.RemoveAll(x.abs(".git")); err != nil {
		t.Fatal(err)
	}
	d := x.put("d.md", doc("grep -c alpha data.txt", "2"))
	if got, out, errOut := x.run(CheckVerb, d); got.Exit != 0 {
		t.Errorf("exit %d: %s%s", got.Exit, out, errOut)
	}
	x.w = basetest.Inherit(x.w, "GIT_DIR", twin)
	if got, _, errOut := x.run(CheckVerb, d); got.Exit != 2 {
		t.Errorf("GIT_DIR names a repository: exit %d: %s", got.Exit, errOut)
	}
}
