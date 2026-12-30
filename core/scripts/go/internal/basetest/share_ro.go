package basetest

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
)

// Shared is one repository for the tests of a package, which none of them writes (docs/go-unit-standards.md 5.10, degree 2). It is made as a
// Prepared is and laid down once, outside every test's own directory, where nothing can be written.
type Shared struct {
	laid func() (laidDown, error)
}

type laidDown struct {
	dir       string
	places    Places
	installed bool
}

// Share keeps build for the first test that asks. What Prepare says of build and of the options holds here.
func Share(build func(m *Making) error, opts ...Option) *Shared {
	state := Prepare(build, opts...)
	return &Shared{laid: sync.OnceValues(func() (laidDown, error) { return layShared(state) })}
}

var (
	sharedRun  atomic.Bool
	sharedMu   sync.Mutex
	sharedDirs []string
)

var errNoSharedRun = errors.New("the package has a shared repository, which goes at its end: its TestMain ends with os.Exit(basetest.RunShared(m))")

// RunShared runs the tests of a package that has a Shared, and then removes what was laid down. Its TestMain ends with it.
func RunShared(m *testing.M) int {
	sharedRun.Store(true)
	code := m.Run()
	sharedMu.Lock()
	defer sharedMu.Unlock()
	for _, dir := range sharedDirs {
		if err := removeLocked(dir); err != nil {
			os.Stderr.WriteString("basetest: a shared repository stays behind: " + err.Error() + "\n")
			code = max(code, 1)
		}
	}
	return code
}

func layShared(state *Prepared) (laidDown, error) {
	if !sharedRun.Load() {
		return laidDown{}, errNoSharedRun
	}
	p, err := state.made()
	if err != nil {
		return laidDown{}, err
	}
	dir, err := os.MkdirTemp(processTemp, "shared")
	if err != nil {
		return laidDown{}, err
	}
	sharedMu.Lock()
	sharedDirs = append(sharedDirs, dir)
	sharedMu.Unlock()
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return laidDown{}, err
	}
	places, err := p.write(dir, nil, true)
	if err == nil {
		err = setWrites(dir, false)
	}
	return laidDown{dir: dir, places: places, installed: p.cfg.installed}, err
}

// ReadOnly gives a World of the test's own over the shared project, with a HOME and a TMPDIR that can be written. The options are Ppid and
// In, which names a directory that is there. A subject that writes there gets an error, one that stores an object among them: its
// test takes a copy.
func (s *Shared) ReadOnly(t *testing.T, opts ...Option) (base.World, *Control, Places) {
	t.Helper()
	cfg := configOf(opts)
	if cfg.installed || cfg.named != "" || cfg.at != nil {
		t.Fatal("basetest: Installed, Named and At are not for a reader of a shared repository")
	}
	laid, err := s.laid()
	if err != nil {
		t.Fatalf("basetest: %v", err)
	}
	cfg.installed = laid.installed
	if st, err := os.Stat(filepath.Join(laid.places[Project], cfg.subdir)); err != nil || !st.IsDir() {
		t.Fatalf("basetest: the shared project has no directory %q: %v", cfg.subdir, err)
	}
	places := maps.Clone(laid.places) // the caller's own: a map handed on could be changed
	w, c := worldOf(t, places[Project], cfg, laid.dir)
	return w, c, places
}

// setWrites gives or takes the owner's leave to write all below dir, and takes everyone else's with it. With the leave a directory can be listed and
// entered too. It follows no link: what a link names may stand outside.
func setWrites(dir string, may bool) error {
	return filepath.WalkDir(dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return err
		}
		st, err := os.Lstat(at)
		if err != nil {
			return err
		}
		mode := st.Mode().Perm() &^ 0o222
		if may {
			mode = st.Mode().Perm() | 0o200
			if d.IsDir() {
				mode |= 0o700 // a closed one can be neither listed nor emptied
			}
		}
		if mode == st.Mode().Perm() { // even the same mode, set again, tells git of a change
			return nil
		}
		return os.Chmod(at, mode)
	})
}

// removeLocked removes a directory that may hold some that cannot be written or listed.
func removeLocked(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	return errors.Join(setWrites(dir, true), os.RemoveAll(dir))
}
