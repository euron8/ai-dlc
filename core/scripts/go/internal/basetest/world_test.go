package basetest

import (
	"fmt"
	"io/fs"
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

// Each World's repository is made of five entries, with the settings git init makes, and is its own: a commit in one is not in the next.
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
		w, _ := WorldToChange(t, OnlyThisTest)
		var entries []string
		err := filepath.WalkDir(w.Root+"/.git", func(p string, _ fs.DirEntry, err error) error {
			entries = append(entries, strings.TrimPrefix(p, w.Root))
			return err
		})
		if want := "/.git /.git/HEAD /.git/config /.git/objects /.git/refs"; err != nil || strings.Join(entries, " ") != want {
			t.Errorf("the repository is made of %q (%v), want %s", entries, err, want)
		}
		if i == 0 {
			MadeByGit(t, w, "", GitsOwnMaking, "-c", "init.defaultBranch=main", "init", "-q", fresh)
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
	cmd.Dir = given
	cmd.Env = append(CleanEnv(), say+"=1", "TMPDIR="+given)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "<"+given+">\n") {
		t.Errorf("given %s: %v\n%s", given, err, out)
	}
}

func TestOwnedBelow(t *testing.T) {
	running := func(pid int) bool { return pid == 7 }
	for tmp, want := range map[string]bool{"/q/7": true, "/q/7/T/001": true, "/q/8/T/001": false, "/q": false, "/q/": false,
		"/q/x/T": false, "/q/7x/T": false, "/qq/7": false, "/other/7": false, "": false, "/q/-7/T": false,
		"/q//7": false, "/q/../q/7": false, "/q/07/T": false, "/q/+7/T": false} {
		if got := ownedBelow("/q", tmp, running); got != want {
			t.Errorf("%q: %v, want %v", tmp, got, want)
		}
	}
}

// Where a process makes its files: in the directory of a running process that it was given, on the disk or on a volume in memory; else in the
// place it is given, else on the disk. A place that cannot be used is an error and never the disk.
func TestTestDir(t *testing.T) {
	uid := fmt.Sprint(os.Getuid())
	const quiet = "/ai-dlc-go-test-"
	for name, c := range map[string]struct {
		given, tmp string // below the disk's directory; tmp "" is none
		want       string // "": an error
	}{
		"nothing given":                       {"", "", quiet + uid + "/13"},
		"a place":                             {"/place", "", "/place" + quiet + uid + "/13"},
		"a place that is not there":           {"/none", "", ""},
		"a place that is a file":              {"/file", "", ""},
		"a place whose directory is open":     {"/open", "", ""},
		"a running process on the disk":       {"", quiet + uid + "/7/T", quiet + uid + "/7/T"},
		"the same, and a place":               {"/place", quiet + uid + "/7/T", quiet + uid + "/7/T"},
		"the same, and an unusable place":     {"/none", quiet + uid + "/7/T", quiet + uid + "/7/T"},
		"a running process in memory":         {"", "/ai-dlc-go-mem-" + uid + "/5" + quiet + uid + "/7/T", "/ai-dlc-go-mem-" + uid + "/5" + quiet + uid + "/7/T"},
		"a dead process on the disk":          {"/place", quiet + uid + "/8/T", "/place" + quiet + uid + "/13"},
		"a dead process in memory":            {"", "/ai-dlc-go-mem-" + uid + "/5" + quiet + uid + "/8/T", quiet + uid + "/13"},
		"another user's directory in memory":  {"", "/ai-dlc-go-mem-" + uid + "/5" + quiet + uid + "1/7/T", quiet + uid + "/13"},
		"another user's volume":               {"", "/ai-dlc-go-mem-" + uid + "1/5" + quiet + uid + "/7/T", quiet + uid + "/13"},
		"a volume of no process":              {"", "/ai-dlc-go-mem-" + uid + "/05" + quiet + uid + "/7/T", quiet + uid + "/13"},
		"the directory above the volumes":     {"", "/ai-dlc-go-mem-" + uid + quiet + uid + "/7/T", quiet + uid + "/13"},
		"a volume whose directory is open":    {"", "/ai-dlc-go-mem-" + uid + "/6" + quiet + uid + "/7/T", quiet + uid + "/13"},
		"a volume with the number in its uid": {"", "/ai-dlc-go-mem-" + uid + "-5" + quiet + uid + "/7/T", quiet + uid + "/13"},
	} {
		disk := t.TempDir()
		for at, mode := range map[string]os.FileMode{quiet + uid + "/8/left": 0o700, "/place": 0o755, "/open" + quiet + uid: 0o755, "/ai-dlc-go-mem-" + uid + "/5": 0o700,
			"/ai-dlc-go-mem-" + uid + "/05": 0o700, "/ai-dlc-go-mem-" + uid + "1/5": 0o700, "/ai-dlc-go-mem-" + uid + "-5": 0o700, "/ai-dlc-go-mem-" + uid + "/6" + quiet + uid: 0o755} {
			if err := os.MkdirAll(disk+at, mode); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chmod(disk+quiet+uid, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(disk+"/file", nil, 0o644); err != nil {
			t.Fatal(err)
		}
		below := func(at string) string {
			if at != "" {
				at = disk + at
			}
			return at
		}
		got, err := testDir(disk, below(c.given), below(c.tmp), 13, func(pid int) bool { return pid == 7 })
		if got != below(c.want) || (err != nil) != (c.want == "") {
			t.Errorf("%s: %q, %v", name, strings.TrimPrefix(got, disk), err)
		}
		// What a dead process left on the disk goes, unless the process keeps a directory it was given.
		_, err = os.Stat(disk + quiet + uid + "/8")
		if kept := c.tmp != "" && c.want == c.tmp; os.IsNotExist(err) == kept {
			t.Errorf("%s: a dead process's directory: %v", name, err)
		}
	}
}

// Neither a commit nor either side of a push starts git's own maintenance.
func TestNoMaintenance(t *testing.T) {
	w, _ := WorldToChange(t, OnlyThisTest)
	trace := filepath.Join(t.TempDir(), "trace")
	other := EmptyBareAtToChange(t, w, filepath.Join(t.TempDir(), "origin.git"), OnlyThisTest)
	for _, args := range [][]string{{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}, {"push", "-q", other, "HEAD:main"}} {
		out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...), Env: []string{"GIT_TRACE=" + trace}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q: %v %d %s", args, out.Err, out.Exit, out.Stderr)
		}
	}
	text, err := os.ReadFile(trace)
	if err != nil || !strings.Contains(string(text), "receive-pack") || strings.Contains(string(text), "maintenance run") {
		t.Errorf("%v\n%s", err, text)
	}
}

// What a copy of this program starts with: its temporary directory, and git's configuration file. A copy is given
// both, and says what it made of them.
func TestWhatACopyStartsWith(t *testing.T) {
	const say = "AI_DLC_TEST_SAY_START"
	if later := os.Getenv(say); later != "" {
		began := os.Getenv("TMPDIR")
		os.Setenv("TMPDIR", later) // the first test to ask may have one that goes with it; the file must not
		text, err := os.ReadFile(GitConfig())
		fmt.Printf("<%s|%s|%s|%q|%v>\n", began, processTemp, GitConfig(), text, err == nil)
		return
	}
	quiet, err := quietDir("/private/tmp")
	if err != nil {
		t.Skipf("no shared directory here: %v", err)
	}
	given, later, place := t.TempDir(), t.TempDir(), t.TempDir()
	file := func(name, text string) string {
		at := filepath.Join(later, name)
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return at
	}
	ours, other := file("ours", quietGit), file("other", "[user]\n\tname = leaked\n")
	for _, c := range []struct {
		name, tmp, config string
		place             string // PlaceEnv
		keepsTmp          bool
		keepsConfig       bool
	}{
		{"a directory of a running test, the kit's file", given, ours, "", true, true},
		{"no file", given, "", "", true, false},
		{"a file that is gone", given, later + "/none", "", true, false},
		{"a person's file", given, other, "", true, false},
		{"a directory no process owns", quiet + "/x/T", "", "", false, false},
		{"a place", "", "", place, false, false},
		{"a place, and a directory of a running test", given, "", place, true, false},
		{"a place that cannot be used", "", "", later + "/none", false, false},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestWhatACopyStartsWith$")
		cmd.Dir = t.TempDir()
		cmd.Env = append(CleanEnv(), "GIT_CONFIG_GLOBAL="+c.config, say+"="+later, "TMPDIR="+c.tmp, PlaceEnv+"="+c.place)
		out, err := cmd.CombinedOutput()
		_, line, _ := strings.Cut(string(out), "<")
		line, _, _ = strings.Cut(line, ">")
		said := strings.Split(line, "|")
		if c.place == later+"/none" {
			if cmd.ProcessState.ExitCode() != 2 || !strings.Contains(string(out), "cannot make their files in "+c.place) || len(said) != 1 {
				t.Errorf("%s: %v\n%s", c.name, err, out)
			}
			continue
		}
		if err != nil || len(said) != 5 {
			t.Errorf("%s: %v\n%s", c.name, err, out)
			continue
		}
		if in := strings.HasPrefix(said[0], c.place+"/ai-dlc-go-test-"); c.place != "" && in == c.keepsTmp {
			t.Errorf("%s: given the place %s, it began in %s", c.name, c.place, said[0])
		}
		if said[0] != said[1] || (said[0] == c.tmp) != c.keepsTmp {
			t.Errorf("%s: given %s, it began in %s and keeps %s", c.name, c.tmp, said[0], said[1])
		}
		if (said[2] == c.config) != c.keepsConfig || !c.keepsConfig && filepath.Dir(said[2]) != said[1] {
			t.Errorf("%s: given %s, git's configuration is %s", c.name, c.config, said[2])
		}
		if said[3] != fmt.Sprintf("%q", quietGit) || said[4] != "true" {
			t.Errorf("%s: the file holds %s, read: %s", c.name, said[3], said[4])
		}
	}
}

// A command that is to inherit none of the variables gets none, not all of this process's.
func TestCommandWithNothingLeftToInherit(t *testing.T) {
	const marker = "AI_DLC_NOT_HANDED_ON"
	t.Setenv(marker, "seen")
	w, _ := World(t)
	all, others := []string{"HOME", "TMPDIR"}, []string{"HOME", "TMPDIR"}
	for _, kv := range CleanEnv() {
		name, _, _ := strings.Cut(kv, "=")
		all = append(all, name)
		if name != marker {
			others = append(others, name)
		}
	}
	for _, c := range []struct {
		label string
		unset []string
		want  string
	}{
		{"every variable is dropped", all, "none none"},
		{"every variable but one is dropped", others, "seen none"},
	} {
		out := w.Run(base.Cmd{Argv: []string{"/bin/sh", "-c", `echo "${AI_DLC_NOT_HANDED_ON-none} ${HOME-none}"`}, Unset: c.unset})
		if got := strings.TrimSpace(string(out.Stdout)); out.Err != nil || got != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.label, got, out.Err, c.want)
		}
	}
}
