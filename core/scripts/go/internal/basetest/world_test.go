package basetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A command a test World starts sees a home and a temporary directory of the test's own, both there and both
// outside the project, and no two Worlds share them.
func TestCommandsHaveAHomeOfTheirOwn(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		w, _ := World(t)
		out := w.Run(base.Cmd{Argv: []string{"sh", "-c", `printf '%s\n%s\n' "$HOME" "$TMPDIR"`}})
		dirs := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
		if out.Err != nil || len(dirs) != 2 {
			t.Fatalf("%+v", out)
		}
		for j, name := range []string{"HOME", "TMPDIR"} {
			st, err := os.Stat(dirs[j])
			if err != nil || !st.IsDir() {
				t.Errorf("%s=%q is no directory: %v", name, dirs[j], err)
			}
			if dirs[j] == os.Getenv(name) || strings.HasPrefix(dirs[j], w.Root) || seen[dirs[j]] {
				t.Errorf("%s=%q is the caller's, in the project or another World's", name, dirs[j])
			}
			seen[dirs[j]] = true
		}
	}
}

// Each World's repository is what git init makes, and its own: a commit in one is not in the next.
func TestEachWorldHasAnEmptyRepository(t *testing.T) {
	fresh := t.TempDir()
	run := func(w base.World, args ...string) string {
		t.Helper()
		out := w.Run(base.Cmd{Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@t"}, args...)})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q: %+v", args, out)
		}
		return string(out.Stdout)
	}
	for i := 0; i < 2; i++ {
		w, _ := World(t)
		if i == 0 {
			run(w, "-c", "init.defaultBranch=main", "init", "-q", fresh)
		}
		if got := run(w, "rev-parse", "--show-toplevel"); got != w.Root+"\n" {
			t.Errorf("the repository is %q, want %q", got, w.Root)
		}
		if got := run(w, "for-each-ref"); got != "" {
			t.Errorf("World %d starts with refs: %q", i, got)
		}
		if got := run(w, "symbolic-ref", "HEAD"); got != "refs/heads/main\n" {
			t.Errorf("HEAD is %q", got)
		}
		made, err := os.ReadFile(w.Root + "/.git/config")
		want, err2 := os.ReadFile(fresh + "/.git/config")
		if err != nil || err2 != nil || string(made) != string(want) {
			t.Errorf("config %q (%v), git init makes %q (%v)", made, err, want, err2)
		}
		run(w, "fsck", "--strict")
		run(w, "commit", "-q", "--allow-empty", "-m", "one")
	}
}

// The directory for the tests' own directories is this user's alone, or it is not used.
func TestQuietDir(t *testing.T) {
	parent := t.TempDir()
	dir, err := quietDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := quietDir(parent); err != nil || again != dir {
		t.Errorf("again: %q %v, want %q", again, err, dir)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := quietDir(parent); err == nil {
		t.Errorf("a directory open to others: %q", got)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dir); err != nil {
		t.Fatal(err)
	}
	if got, err := quietDir(parent); err == nil {
		t.Errorf("a link: %q", got)
	}
	if got, err := quietDir(parent + "/none"); err == nil {
		t.Errorf("no parent: %q", got)
	}
}

// Stub replaces a verb for the whole process, so a test that stubs cannot run beside another.
func TestStubRefusesAParallelTest(t *testing.T) {
	t.Run("parallel", func(t *testing.T) {
		Beside(t)
		defer func() {
			if recover() == nil {
				t.Error("Stub ran in a parallel test")
			}
		}()
		Stub(t, "no such verb", nil)
	})
}

// A process gets an empty directory of its own; those of processes that are gone go, and nothing else does.
func TestProcessDir(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"11/TestLeft1/001", "12/TestRuns1/001", "13/TestReused1/001", "014/x", "-15/x", "0/x", "TestElsewhere1/001"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "16"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	own, err := processDir(dir, 13, func(pid int) bool { return pid == 12 })
	if err != nil || own != filepath.Join(dir, "13") {
		t.Fatalf("%q, %v", own, err)
	}
	names := func(dir string) (out []string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	if got := strings.Join(names(dir), " "); got != "-15 0 014 12 13 16 TestElsewhere1" {
		t.Errorf("left: %s", got)
	}
	if got := names(own); len(got) != 0 {
		t.Errorf("its own holds %q", got)
	}
	if got := names(filepath.Join(dir, "12")); len(got) != 1 {
		t.Errorf("a running process's holds %q", got)
	}
}

// A copy of a test program that a test starts keeps the temporary directory the test gave it.
func TestACopyKeepsTheDirectoryItIsGiven(t *testing.T) {
	const say = "AI_DLC_TEST_SAY_TMPDIR"
	if os.Getenv(say) != "" {
		fmt.Printf("<%s>\n", os.Getenv("TMPDIR"))
		return
	}
	given := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestACopyKeepsTheDirectoryItIsGiven$")
	cmd.Env = append(CleanEnv(), say+"=1", "TMPDIR="+given)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "<"+given+">\n") {
		t.Errorf("given %s: %v\n%s", given, err, out)
	}
}
