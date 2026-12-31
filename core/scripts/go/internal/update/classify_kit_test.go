package update

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// classifyFiles is a tree for a test: a name to its text. "-" takes the file away from the tree before it.
type classifyFiles map[string]string

func (f classifyFiles) lay(t testing.TB, root string) {
	t.Helper()
	for name, text := range f {
		if text == "-" {
			must(t, os.Remove(filepath.Join(root, name)))
			continue
		}
		put(t, root, name, text)
		if name == incomingGo+"/launch" {
			must(t, os.Chmod(filepath.Join(root, name), 0o755))
		}
	}
}

// classifyPair is one release repository with two commits, the second made from the first by theirs, and one
// project. The World stands in the project. The project's files are not committed.
func classifyPair(t *testing.T, from, theirs, project classifyFiles, opts ...basetest.Option) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	return classifyPairOver(t, classifyPairOwn, from, theirs, project, func() (base.World, *basetest.Control) {
		return basetest.World(t, append(opts, basetest.Installed())...)
	})
}

// classifyPairToChange is classifyPair for a test that then commits the project.
func classifyPairToChange(t *testing.T, why basetest.WhyChange, from, theirs, project classifyFiles) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	return classifyPairOver(t, classifyPairOwn, from, theirs, project, func() (base.World, *basetest.Control) {
		return basetest.WorldToChange(t, why, basetest.Installed())
	})
}

// classifyPairOwn is why classifyPair commits its two releases with git.
var classifyPairOwn = basetest.OtherChange("the two releases are committed from the texts of this call, and no preparation holds them")

// classifyPairOver lays both for them, the project in the World that open gives.
func classifyPairOver(t *testing.T, release basetest.WhyChange, from, theirs, project classifyFiles, open func() (base.World, *basetest.Control)) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	// A stamp names the release's place in one word.
	dw, _ := basetest.WorldToChange(t, release)
	from.lay(t, dw.Root)
	git(t, dw, dw.Root, "add", "-A")
	classifyCommit(t, dw, dw.Root, "-q", "--allow-empty", "-m", "base")
	theirs.lay(t, dw.Root)
	git(t, dw, dw.Root, "add", "-A")
	classifyCommit(t, dw, dw.Root, "-q", "--allow-empty", "-m", "theirs")
	w, c := open()
	project.lay(t, w.Root)
	r, err := ClassifyOpen(w, dw.Root, "HEAD~1", "HEAD", w.Root)
	must(t, err)
	return w, c, r
}

// pair is classifyPair with a shared release, for tests that begin from the same two commits.
func (s *sharedRelease) pair(t *testing.T, project classifyFiles) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	w, c := basetest.World(t, basetest.Installed())
	return w, c, s.over(t, w, project)
}

// classifyKeptList is one list of the shell engine's setup-sites.md, as it stands there.
func classifyKeptList(t *testing.T, key string) (out []string) {
	t.Helper()
	text, err := os.ReadFile(classifyReconcile(t) + "/setup-sites.md")
	must(t, err)
	in := false
	for _, line := range strings.Split(string(text), "\n") {
		if line == key {
			in = true
			continue
		}
		item, is := strings.CutPrefix(line, "  - ")
		if in && !is {
			break
		}
		if in {
			out = append(out, item)
		}
	}
	return out
}

// classifyOut is the directory of a project's records.
const classifyOut = "_bmad-" + "output/"

// classifyDigest is one digest of every file below root: its name, whether it can be read and run, and its bytes, or
// where it leads: for a link out of a test's own directory, whose name is another in each run, the last name, and
// the kind, the mode and the text of what is there. A repository's own directory is left out.
func classifyDigest(t *testing.T, root string) string {
	t.Helper()
	if root == "" {
		return "-"
	}
	sum := sha256.New()
	must(t, filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() == ".git" {
			return cmp.Or(err, skipIf(d.IsDir()))
		}
		rel, err := filepath.Rel(root, at)
		if err != nil || d.IsDir() {
			fmt.Fprintf(sum, "%q\n", rel)
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			to, err := os.Readlink(at)
			if filepath.IsAbs(to) {
				text, err := os.ReadFile(at)
				mode := "none"
				if info, err := os.Stat(at); err == nil {
					mode = fmt.Sprintf("%o", info.Mode()&(fs.ModeType|0o500))
				}
				to = fmt.Sprintf("%s %s %t %s", filepath.Base(to), mode, err == nil, text)
			}
			fmt.Fprintf(sum, "%q -> %q\n", rel, to)
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		text, err := os.ReadFile(at)
		fmt.Fprintf(sum, "%q %o %t %q\n", rel, info.Mode().Perm()&0o500, err == nil, text)
		return nil
	}))
	return fmt.Sprintf("%x", sum.Sum(nil))[:16]
}

func skipIf(dir bool) error {
	if dir {
		return filepath.SkipDir
	}
	return nil
}

// classifyCommit commits what is staged, on a fixed day: the commit's id is then the same in every run.
func classifyCommit(t testing.TB, w base.World, dir string, args ...string) {
	t.Helper()
	const day = "2026-01-02T03:04:05Z"
	out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit"}, args...),
		Env: []string{"GIT_AUTHOR_DATE=" + day, "GIT_COMMITTER_DATE=" + day}})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git commit: %d %v %s", out.Exit, out.Err, out.Stderr)
	}
}

// classifyBoth runs f under each of the two locales the shell engine's answers were taken in.
func classifyBoth(t *testing.T, f func(t *testing.T, env []string)) {
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		t.Run(locale, func(t *testing.T) {
			basetest.Beside(t)
			f(t, []string{"LC_ALL=" + locale})
		})
	}
}

// classifyReconcile is the update skill's directory of lists. The test is skipped in a tree without that directory; a
// list that is missing from it fails the test that reads the list.
func classifyReconcile(t *testing.T) string {
	t.Helper()
	at, err := filepath.Abs("../../../../skills/ai-dlc-update/reconcile")
	must(t, err)
	if _, err := os.Stat(at); errors.Is(err, fs.ErrNotExist) {
		t.Skip("the lists of the update skill are not in this tree: nothing to compare with")
	}
	return at
}
