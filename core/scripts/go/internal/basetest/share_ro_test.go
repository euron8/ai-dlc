package basetest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

var atMain starter // who started it, asked in TestMain

func TestMain(m *testing.M) {
	atMain = startedBy(nil, nil)
	os.Exit(RunShared(m))
}

var oneShared = Share(func(m *Making) error {
	at := filepath.Join(m.World.Root, "docs")
	if err := errors.Join(os.Mkdir(at, 0o755), os.WriteFile(filepath.Join(at, "a"), []byte("a\n"), 0o644)); err != nil {
		return err
	}
	return making(m, "", "add", "-A").and("", "commit", "-q", "-m", "one").err
}, Installed())

func TestASharedRepositoryIsNotWritten(t *testing.T) {
	w, _, places := oneShared.ReadOnly(t, In("docs"), Ppid(7))
	other, _, _ := oneShared.ReadOnly(t)
	if w.Root != other.Root || w.Root != places[Project] || w.Layout != base.Installed || w.Ppid != 7 || w.Cwd != w.Root+"/docs" {
		t.Fatalf("%q %q %q, layout %v, parent %d, in %q", w.Root, other.Root, places[Project], w.Layout, w.Ppid, w.Cwd)
	}
	if strings.HasPrefix(w.Root, filepath.Dir(t.TempDir())) {
		t.Errorf("%q goes with this test", w.Root)
	}
	if names, err := w.FS.ReadDir(filepath.Dir(w.Root)); err != nil || len(names) != 1 {
		t.Errorf("beside the project: %q, %v", names, err)
	}
	test := strings.Split(strings.TrimPrefix(t.TempDir(), processTemp+"/"), "/")[0]
	want := []string{test, filepath.Base(filepath.Dir(w.Root))}
	slices.Sort(want)
	if names, err := w.FS.ReadDir(filepath.Dir(filepath.Dir(w.Root))); err != nil || !slices.Equal(names, want) {
		t.Errorf("above the project and the test: %q, %v; want %q", names, err, want)
	}
	for _, c := range []struct {
		argv  string
		sound bool
	}{
		{"git diff-files --quiet", true},
		{"test -z \"$(find a -newercm ../.git/index)\"", true}, // no file was changed after the index was made to fit
		{"git log -1", true},
		{`echo x > "$HOME/x" && echo x > "$TMPDIR/x"`, true},
		{"echo x > a", false},
		{"echo x > new", false},
		{"rm a", false},
		{"echo x | git hash-object -w --stdin", false},
		{"git update-ref refs/heads/new HEAD", false},
		{"git config a.b c", false},
	} {
		out := w.Run(base.Cmd{Argv: []string{"sh", "-c", c.argv}})
		if out.Err != nil || (out.Exit == 0) != c.sound {
			t.Errorf("%s: %+v", c.argv, out)
		}
	}
}

// A package that does not remove what it lays down gets none.
func TestASharedRepositoryNeedsItsEnd(t *testing.T) {
	sharedRun.Store(false)
	defer sharedRun.Store(true)
	if _, err := layShared(Prepare(func(*Making) error { return nil })); err != errNoSharedRun {
		t.Errorf("%v", err)
	}
	p := &preparation{}
	if _, err := p.forCopy(config{}); err != nil {
		t.Errorf("a copy that names no shared repository: %v", err)
	}
	p.borrows = true
	if _, err := p.forCopy(config{}); err != errNoSharedRun {
		t.Errorf("a copy that names one: %v", err)
	}
}

// What a verb left for its exit still finds the test's HOME.
func TestExitFunctionsHaveAHome(t *testing.T) {
	ran := false
	t.Run("a test that ends", func(t *testing.T) {
		w, _, _ := oneShared.ReadOnly(t)
		w.AtExit(func(w base.World) {
			ran = true
			if out := w.Run(base.Cmd{Argv: []string{"sh", "-c", `test -d "$HOME" && test -d "$TMPDIR"`}}); out.Err != nil || out.Exit != 0 {
				t.Errorf("%+v", out)
			}
		})
	})
	if !ran {
		t.Error("the exit function did not run")
	}
}

func TestWhatASharedRepositoryLeaves(t *testing.T) {
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestASharedRepositoryIsNotWritten$", "-test.v")
	cmd.Dir, cmd.Env = tmp, append(CleanEnv(), "TMPDIR="+tmp)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: TestASharedRepositoryIsNotWritten") {
		t.Fatalf("%v\n%s", err, out)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "shared*")); len(left) > 0 {
		t.Errorf("left: %q", left)
	}
}

// What a killed process left is removed though it cannot be written, or holds a directory that is closed to its owner, and no link is followed on
// the way.
func TestLockedDirectoriesGo(t *testing.T) {
	dir, outside := t.TempDir(), filepath.Join(t.TempDir(), "outside")
	dead := filepath.Join(dir, "5", "shared")
	if err := errors.Join(os.MkdirAll(dead, 0o755), os.WriteFile(outside, nil, 0o640), os.Symlink(outside, dead+"/link"),
		os.WriteFile(dead+"/file", nil, 0o640), setWrites(filepath.Dir(dead), false)); err != nil {
		t.Fatal(err)
	}
	closed := filepath.Join(dir, "6", "closed")
	if err := errors.Join(os.MkdirAll(closed+"/below", 0o755), os.WriteFile(closed+"/below/file", nil, 0o640), os.Chmod(closed+"/below", 0), os.Chmod(closed, 0)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(closed, 0o700); os.Chmod(closed+"/below", 0o700) }) // for a run that fails
	mode := func(at string) os.FileMode {
		st, err := os.Stat(at)
		if err != nil {
			t.Fatal(err)
		}
		return st.Mode().Perm()
	}
	if mode(outside) != 0o640 || mode(dead+"/file") != 0o440 || mode(dead) != 0o555 {
		t.Errorf("outside %o, file %o, directory %o", mode(outside), mode(dead+"/file"), mode(dead))
	}
	if _, err := processDir(dir, 9, func(int) bool { return false }); err != nil {
		t.Fatal(err)
	}
	for _, dead := range []string{"5", "6"} {
		if _, err := os.Lstat(filepath.Join(dir, dead)); !os.IsNotExist(err) {
			t.Errorf("the directory of dead process %s stands: %v", dead, err)
		}
	}
	if mode(outside) != 0o640 {
		t.Errorf("outside %o", mode(outside))
	}
}
