package basetest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// ownDir makes a directory of the test's own at a path below one that is only this test's.
func ownDir(t *testing.T, below string) (top, dir string) {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(top, below)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return top, dir
}

// asItIs judges no command of a World.
func asItIs(run func(base.Cmd) base.Out) func(base.Cmd) base.Out { return run }

// The way down to a World's own directory is not asked of the system: it resolves through a directory that the system
// may not list. Another name in that directory is asked, and refused.
func TestAWorldKnowsTheWayDown(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root lists every directory")
	}
	top, own := ownDir(t, "closed/own")
	root, beside := own+"/proj", top+"/closed/beside"
	for _, dir := range []string{root, beside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w, _, err := worldOver(root, t.TempDir(), config{}, base.NewExits(), asItIs, own)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(top+"/closed", 0o755) })
	if err := os.Chmod(top+"/closed", 0o311); err != nil {
		t.Fatal(err)
	}
	if got, err := base.PhysicalPath(base.OSFS(root), "", root); err == nil {
		t.Fatalf("the system lists a directory it may not: %q", got)
	}
	if got, err := base.PhysicalPath(w.FS, "", root); err != nil || got != root {
		t.Errorf("the way down: %q, %v", got, err)
	}
	if got, err := base.PhysicalPath(w.FS, "", beside); err == nil {
		t.Errorf("another name beside the way down is answered: %q", got)
	}
}

// Where the path above one of a test's own directories is spelled in other letters, the system is asked as before, by the
// first to ask and by the next.
func TestAWayDownInOtherLettersIsAsked(t *testing.T) {
	top, own := ownDir(t, "Heron/own/proj")
	_, plain := ownDir(t, "plain/own")
	other := top + "/heron/own/proj"
	if _, err := os.Stat(other); err != nil {
		t.Skip("on this disk a name opens by its stored letters alone")
	}
	for _, who := range []string{"the first", "the next"} {
		fsys := namesAbove(base.OSFS("/"), []string{plain, filepath.Dir(other)})
		if got, err := base.PhysicalPath(fsys, "", other); err != nil || got != own {
			t.Errorf("%s: %q, %v; want %q", who, got, err, own)
		}
	}
	w, _, err := worldOver(other, t.TempDir(), config{}, base.NewExits(), asItIs, plain, filepath.Dir(other))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := base.PhysicalPath(w.FS, "", other); err != nil || got != own {
		t.Errorf("a World: %q, %v; want %q", got, err, own)
	}
}

// listsFS lists directories, counts how often, and fails where it is told to.
type listsFS struct {
	base.FS
	asked map[string]int
	fail  string
}

func (f *listsFS) ReadDir(p string) ([]string, error) {
	f.asked[p]++
	if p == f.fail {
		return nil, errors.New("input/output error")
	}
	return f.FS.ReadDir(p)
}

// Whether the way down is spelled as stored is asked once for each directory that holds an own one. An error is not kept,
// and until it is gone the system is asked.
func TestTheWayDownIsAskedOnce(t *testing.T) {
	top, own := ownDir(t, "a/own")
	if err := os.MkdirAll(own+"/in/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	system := &listsFS{FS: base.OSFS("/"), asked: map[string]int{}, fail: top}
	for _, row := range []struct {
		what       string
		fail       string
		made, down int // how often top is listed while the file system is made, and while own is resolved
		refused    bool
	}{
		{"it cannot be told", top, 1, 1, true},
		{"it still cannot", top, 1, 1, true},
		{"it can", "", 1, 0, false},
		{"it is known", "", 0, 0, false},
	} {
		system.fail = row.fail
		clear(system.asked)
		fsys := namesAbove(system, []string{own + "/in/deep", own})
		made := system.asked[top]
		clear(system.asked)
		got, err := base.PhysicalPath(fsys, "", own)
		if down := system.asked[top]; made != row.made || down != row.down {
			t.Errorf("%s: %s listed %d and %d times, want %d and %d", row.what, top, made, down, row.made, row.down)
		}
		if (err != nil) != row.refused || err == nil && got != own {
			t.Errorf("%s: %q, %v", row.what, got, err)
		}
	}
	storedPaths.Range(func(path, _ any) bool {
		if strings.HasPrefix(path.(string), own) {
			t.Errorf("a directory below the test's own was asked for: %s", path)
		}
		return true
	})
}
