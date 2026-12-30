package shard

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestMain(m *testing.M) { os.Exit(basetest.RunShared(m)) }

// prepared is a state that several tests, or several rows of one, begin from: ReadOnly for a test that writes nothing there, nor asks whether the program did,
// Copy for any other. Each form is made when it is first asked for.
type prepared struct {
	*basetest.Prepared
	*basetest.Shared
}

func prepare(lay func(s *seeder), opts ...basetest.Option) prepared {
	build := func(m *basetest.Making) error {
		s := &seeder{w: m.World, place: m.Place}
		lay(s)
		return s.err
	}
	return prepared{basetest.Prepare(build, opts...), basetest.Share(build, opts...)}
}

// seedAlone lays out, in a World of the test's own, a state that no other test begins from.
func seedAlone(t *testing.T, lay func(s *seeder), opts ...basetest.Option) base.World {
	t.Helper()
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest, opts...)
	s := &seeder{w: w}
	if lay(s); s.err != nil {
		t.Fatal(s.err)
	}
	return w
}

// seeder lays a state out. It keeps the first error and does nothing after it: a preparation has no test to fail.
type seeder struct {
	w     base.World
	place func(name string) string
	err   error
}

func (s *seeder) gitIn(dir, stdin string, args ...string) string {
	if s.err != nil {
		return ""
	}
	out := s.w.Run(base.Cmd{Dir: dir, Stdin: []byte(stdin), Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@invalid",
		"-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false",
		"-c", "protocol.file.allow=always"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		s.err = errors.Join(errors.New("git "+strings.Join(args, " ")+": "+string(out.Stderr)), out.Err)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

func (s *seeder) git(args ...string) string { return s.gitIn(s.w.Root, "", args...) }

func (s *seeder) commit() {
	s.git("add", "-A")
	s.git("commit", "-q", "--allow-empty", "-m", "c")
}

// put writes a file below the root.
func (s *seeder) put(rel, text string) { s.putAt(filepath.Join(s.w.Root, rel), text) }

func (s *seeder) putAt(path, text string) {
	if s.err == nil {
		s.err = os.MkdirAll(filepath.Dir(path), 0o755)
	}
	if s.err == nil {
		s.err = os.WriteFile(path, []byte(text), 0o644)
	}
}

func (s *seeder) link(to, rel string) {
	if s.err == nil {
		s.err = os.MkdirAll(filepath.Dir(filepath.Join(s.w.Root, rel)), 0o755)
	}
	if s.err == nil {
		s.err = os.Symlink(to, filepath.Join(s.w.Root, rel))
	}
}

func (s *seeder) read(path string) string {
	if s.err != nil {
		return ""
	}
	b, err := os.ReadFile(path)
	s.err = err
	return string(b)
}

// branchesOf is the full id of each branch, read from the files of the repository at root: git is not started for it.
func branchesOf(root string) (map[string]string, error) {
	refs, heads := map[string]string{}, filepath.Join(root, ".git", "refs", "heads")
	packed, err := os.ReadFile(filepath.Join(root, ".git", "packed-refs"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, l := range strings.Split(string(packed), "\n") {
		if sha, name, ok := strings.Cut(l, " refs/heads/"); ok {
			refs[name] = sha
		}
	}
	err = filepath.WalkDir(heads, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		sha, err := os.ReadFile(p)
		refs[strings.TrimPrefix(p, heads+"/")] = strings.TrimSpace(string(sha))
		return err
	})
	if err == nil && len(refs) == 0 {
		err = errors.New("no branch in " + root)
	}
	return refs, err
}

func branches(t *testing.T, w base.World) map[string]string {
	t.Helper()
	refs, err := branchesOf(w.Root)
	if err != nil {
		t.Fatal(err)
	}
	return refs
}
