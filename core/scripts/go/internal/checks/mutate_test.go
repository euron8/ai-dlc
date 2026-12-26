package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// mutateWorld is a test World with its own temporary directory for backups and a target `lib.txt` of three
// lines where the caller stands.
func mutateWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control, string) {
	t.Helper()
	w, ctl := basetest.World(t, opts...)
	tmp := t.TempDir()
	ctl.SetEnv("TMPDIR", tmp)
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "one\nkeep\nthree\n", 0o644)
	return w, ctl, tmp
}

func mutatePut(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func mutateRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// mutateNoBackup fails the test when the backup directory still holds anything.
func mutateNoBackup(t *testing.T, tmp string) {
	t.Helper()
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("%d entries left in the backup directory, the first %s", len(left), left[0].Name())
	}
}

// keeps is a test command that is green while lib.txt holds the line `keep`.
var keeps = []string{"grep", "-q", "-x", "keep", "lib.txt"}

func TestMutateProven(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	args := append([]string{"lib.txt", "2", "gone or not"}, keeps...)
	res := Mutate(w, args)
	if res.Exit != 0 || res.Values["outcome"] != MutateProven {
		t.Fatalf("exit %d outcome %q\n%s", res.Exit, res.Values["outcome"], ctl.Stderr())
	}
	if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\nkeep\nthree\n" {
		t.Errorf("the target after the run: %q", got)
	}
	mutateNoBackup(t, tmp)
	out := ctl.Stdout()
	c, ok := record.CaptureParseRaw([]byte(out))
	if !ok || !c.Replay || c.DollarLine != 1 || c.ReplayLine != 2 {
		t.Errorf("the capture's head is not a replay head: %+v", c)
	}
	wantCmd := `$ scripts/ai-dlc/go/ai-dlc check mutation-red lib.txt 2 gone\ or\ not grep -q -x keep lib.txt`
	if c.Command != wantCmd {
		t.Errorf("command line:\n%s\nwant:\n%s", c.Command, wantCmd)
	}
	if head, ok := record.CaptureParse([]byte(out)); !ok || head.Command != wantCmd || handoffEdge(head.Command) {
		t.Errorf("the handoff's reader takes the capture for %+v", head)
	}
	for _, line := range []string{
		"\n  head:       ", "\n  cwd:        " + w.Cwd + "\n", "\n  target:     lib.txt:2\n", "\n  was:        keep\n",
		"\n  mutated to: gone or not\n", "\n  test:       grep -q -x keep lib.txt\n", "\n  baseline:   GREEN (exit 0)\n",
		"\n  mutated:    RED (exit 1)\n", "\n  restore:    byte-identical\n",
		"\nPROVEN: lib.txt:2 reproducibly kills the named test.\n",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the capture lacks %q:\n%s", line, out)
		}
	}
}

func TestMutateUnproven(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	res := Mutate(w, []string{"lib.txt", "1", "ONE", "grep", "-q", "-x", "keep", "lib.txt"})
	if res.Exit != 1 || res.Values["outcome"] != MutateUnproven {
		t.Fatalf("exit %d outcome %q", res.Exit, res.Values["outcome"])
	}
	if !strings.Contains(ctl.Stdout(), "\n  mutated:    GREEN (exit 0)\n") || strings.Contains(ctl.Stdout(), "PROVEN") {
		t.Errorf("capture:\n%s", ctl.Stdout())
	}
	if !strings.HasPrefix(ctl.Stderr(), "UNPROVEN: lib.txt:1 ") {
		t.Errorf("stderr:\n%s", ctl.Stderr())
	}
	if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\nkeep\nthree\n" {
		t.Errorf("the target after the run: %q", got)
	}
	mutateNoBackup(t, tmp)
}

// Nothing was tested: each case is Exit 2, outcome unevaluable, no capture, the target as it was, no backup
// left.
func TestMutateNothingTested(t *testing.T) {
	cases := []struct {
		name string
		args []string
		says string
	}{
		{"too few words", []string{"lib.txt", "2", "x"}, "usage: check mutation-red"},
		{"an unknown flag", []string{"--nope", "lib.txt", "2", "x", "true"}, "unknown flag: --nope"},
		{"no such file", []string{"absent.txt", "2", "x", "true"}, "no such file: absent.txt"},
		{"a directory", []string{".", "2", "x", "true"}, "no such file: ."},
		{"a line past the end", []string{"lib.txt", "4", "x", "true"}, "lib.txt has 3 line(s), so line 4 cannot be mutated."},
		{"the same line", []string{"lib.txt", "2", "keep", "true"}, "the replacement is the line it replaces:"},
		{"a baseline that is red", []string{"lib.txt", "2", "x", "false"}, "is not GREEN before the mutation (exit 1)"},
		{"a test that cannot be started", []string{"lib.txt", "2", "x", "no-such-program-c3"}, "could not be run before the mutation"},
		{"a checker that cannot be started", []string{"--syntax-check", "no-such-program-c3", "lib.txt", "2", "x", "true"}, "could not be run"},
	}
	for _, c := range cases {
		w, ctl, tmp := mutateWorld(t)
		res := Mutate(w, c.args)
		if res.Exit != 2 || res.Values["outcome"] != MutateUnevaluable {
			t.Errorf("%s: exit %d outcome %q", c.name, res.Exit, res.Values["outcome"])
		}
		if !strings.Contains(ctl.Stderr(), c.says) {
			t.Errorf("%s: stderr lacks %q:\n%s", c.name, c.says, ctl.Stderr())
		}
		if ctl.Stdout() != "" {
			t.Errorf("%s: a capture was written:\n%s", c.name, ctl.Stdout())
		}
		if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\nkeep\nthree\n" {
			t.Errorf("%s: the target after the run: %q", c.name, got)
		}
		mutateNoBackup(t, tmp)
	}
}

func TestMutateUnreadableAndUnwritable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the owner of every file may read and write it")
	}
	for _, c := range []struct {
		name string
		mode os.FileMode
		says string
	}{
		{"unreadable", 0o200, "unreadable: lib.txt"},
		{"not writable", 0o444, "not writable, a replay must mutate it: lib.txt"},
	} {
		w, ctl, tmp := mutateWorld(t)
		path := filepath.Join(w.Cwd, "lib.txt")
		if err := os.Chmod(path, c.mode); err != nil {
			t.Fatal(err)
		}
		res := Mutate(w, []string{"lib.txt", "2", "x", "true"})
		if res.Exit != 2 || !strings.Contains(ctl.Stderr(), c.says) {
			t.Errorf("%s: exit %d\n%s", c.name, res.Exit, ctl.Stderr())
		}
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != c.mode {
			t.Errorf("%s: the target's mode moved", c.name)
		}
		mutateNoBackup(t, tmp)
	}
}

// A Python target is judged only with the caller's parser: without the flag nothing runs; with it the handed
// command is run on the file as it is and on the mutant, and a mutant it fails is never run.
func TestMutatePythonTargetNeedsTheCallersParser(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	py := filepath.Join(w.Cwd, "mod.py")
	mutatePut(t, py, "a = 1\nb = 2\n", 0o644)
	res := Mutate(w, []string{"mod.py", "2", "b = 3", "false"})
	if res.Exit != 2 || res.Values["outcome"] != MutateUnevaluable || !strings.Contains(ctl.Stderr(), "--syntax-check") {
		t.Fatalf("without the flag: exit %d\n%s", res.Exit, ctl.Stderr())
	}
	if ctl.Stdout() != "" {
		t.Errorf("without the flag a capture was written")
	}
	mutateNoBackup(t, tmp)

	// The checker counts its runs and fails a file holding the word BROKEN.
	checker := filepath.Join(w.Cwd, "checker")
	mutatePut(t, checker, "#!/bin/sh\necho run >> \"$(dirname \"$0\")/checker.log\"\n! grep -q BROKEN \"$1\"\n", 0o755)
	test := []string{"grep", "-q", "-x", "b = 2", "mod.py"}

	w, ctl, tmp = mutateWorldAt(t, w)
	res = Mutate(w, append([]string{"--syntax-check", checker, "mod.py", "2", "b = 3"}, test...))
	if res.Exit != 0 || res.Values["outcome"] != MutateProven {
		t.Fatalf("with the flag: exit %d\n%s", res.Exit, ctl.Stderr())
	}
	if runs := strings.Count(mutateRead(t, filepath.Join(w.Cwd, "checker.log")), "run\n"); runs != 2 {
		t.Errorf("the checker ran %d times, want 2 (the file as it is, and the mutant)", runs)
	}
	mutateNoBackup(t, tmp)

	w, ctl, tmp = mutateWorldAt(t, w)
	res = Mutate(w, append([]string{"--syntax-check", checker, "mod.py", "2", "BROKEN"}, test...))
	if res.Exit != 2 || res.Values["outcome"] != MutateUnevaluable {
		t.Fatalf("a mutant the checker fails: exit %d outcome %q", res.Exit, res.Values["outcome"])
	}
	if !strings.Contains(ctl.Stdout(), "\n  mutated:    not run (the mutant fails --syntax-check)\n") {
		t.Errorf("capture:\n%s", ctl.Stdout())
	}
	if got := mutateRead(t, py); got != "a = 1\nb = 2\n" {
		t.Errorf("the target after the run: %q", got)
	}
	mutateNoBackup(t, tmp)

	// A Python target the checker fails as it is cannot be judged at all.
	mutatePut(t, py, "BROKEN\nb = 2\n", 0o644)
	w, ctl, tmp = mutateWorldAt(t, w)
	res = Mutate(w, append([]string{"--syntax-check", checker, "mod.py", "2", "b = 3"}, test...))
	if res.Exit != 2 || !strings.Contains(ctl.Stderr(), "so it cannot judge the mutant") || ctl.Stdout() != "" {
		t.Errorf("a baseline the checker fails: exit %d\n%s", res.Exit, ctl.Stderr())
	}
	mutateNoBackup(t, tmp)

	// Any other target with a checker its baseline fails is run, and the capture says the check was not applied.
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "BROKEN\nkeep\nthree\n", 0o644)
	w, ctl, tmp = mutateWorldAt(t, w)
	res = Mutate(w, append([]string{"--syntax-check", checker, "lib.txt", "2", "x"}, keeps...))
	if res.Exit != 0 || !strings.Contains(ctl.Stdout(), "\n  syntax-check: not applied (baseline fails it, exit 1)\n") {
		t.Errorf("another target: exit %d\n%s\n%s", res.Exit, ctl.Stdout(), ctl.Stderr())
	}
	mutateNoBackup(t, tmp)
}

// mutateWorldAt gives a World over the same tree with fresh output and a fresh backup directory.
func mutateWorldAt(t *testing.T, old base.World) (base.World, *basetest.Control, string) {
	t.Helper()
	w, ctl := basetest.World(t)
	tmp := t.TempDir()
	ctl.SetEnv("TMPDIR", tmp)
	w.Root, w.Cwd = old.Root, old.Cwd
	w.FS = base.OSFS(old.Cwd)
	w.Run = base.OSRunEnv(old.Cwd, basetest.CleanEnv)
	return w, ctl, tmp
}

// A target that cannot be put back: Exit 2, outcome restore-failed, and the backup named holds the bytes.
func TestMutateRestoreFailed(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("no directory refuses its owner")
	}
	w, ctl, tmp := mutateWorld(t, basetest.In("src"))
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "one\nkeep\nthree\n", 0o644)
	t.Cleanup(func() { os.Chmod(w.Cwd, 0o755) })
	// Green while the line is there; once it is gone, the directory is closed to writing and the run is red.
	test := []string{"sh", "-c", "grep -q -x keep lib.txt || { chmod 555 . ; exit 1; }"}
	res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, test...))
	if res.Exit != 2 || res.Values["outcome"] != MutateRestoreFailed {
		t.Fatalf("exit %d outcome %q\n%s", res.Exit, res.Values["outcome"], ctl.Stderr())
	}
	backup := res.Values["backup"]
	if !strings.HasPrefix(backup, tmp+"/") {
		t.Fatalf("backup %q is not under %s", backup, tmp)
	}
	if got := mutateRead(t, backup); got != "one\nkeep\nthree\n" {
		t.Errorf("the backup holds %q", got)
	}
	if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\ngone\nthree\n" {
		t.Errorf("the target is %q, and the answer says it is still mutated", got)
	}
	if ctl.Stdout() != "" {
		t.Errorf("a capture was written over a tree left mutated:\n%s", ctl.Stdout())
	}
	if !strings.Contains(ctl.Stderr(), "HARD") || !strings.Contains(ctl.Stderr(), backup) {
		t.Errorf("stderr:\n%s", ctl.Stderr())
	}
	// A later run, another process, finds the kept backup and changes nothing.
	os.Chmod(w.Cwd, 0o755)
	w.Pid++
	res = Mutate(w, []string{"lib.txt", "1", "x", "true"})
	if res.Exit != 2 || !strings.Contains(ctl.Stderr(), "a backup of an earlier run") {
		t.Errorf("a second run over a kept backup: exit %d", res.Exit)
	}
	if got := mutateRead(t, backup); got != "one\nkeep\nthree\n" {
		t.Errorf("the kept backup was written over: %q", got)
	}
	// Once the bytes are back, the backup that was left holds nobody up.
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "one\nkeep\nthree\n", 0o644)
	if res = Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...)); res.Exit != 0 {
		t.Errorf("a backup equal to the target: exit %d\n%s", res.Exit, ctl.Stderr())
	}
	mutatePut(t, backup, "older\n", 0o600)
	// Another target is not held up by it.
	mutatePut(t, filepath.Join(w.Cwd, "other.txt"), "a\nb\n", 0o644)
	if res = Mutate(w, []string{"other.txt", "1", "x", "grep", "-q", "a", "other.txt"}); res.Exit != 0 {
		t.Errorf("another target beside a kept backup: exit %d\n%s", res.Exit, ctl.Stderr())
	}
}

// mutateReads is a file layer that counts the readings of one file.
type mutateReads struct {
	base.FS
	path string
	n    *int
}

func (r mutateReads) ReadFile(path string) ([]byte, error) {
	if path == r.path {
		*r.n++
	}
	return r.FS.ReadFile(path)
}

// Two runs on one target: the second refuses before it reads the file, which the first holds mutated, and
// the first still puts its own bytes back.
func TestMutateTwoRunsOnOneTarget(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	phys, err := base.PhysicalPath(w.FS, w.Cwd, "lib.txt")
	if err != nil {
		t.Fatal(err)
	}
	second := func() (base.Result, string, int) {
		w2, ctl2, _ := mutateWorldAt(t, w)
		ctl2.SetEnv("TMPDIR", tmp)
		reads := 0
		w2.FS = mutateReads{w2.FS, phys, &reads}
		res := Mutate(w2, []string{"lib.txt", "1", "x", "grep", "-q", "one", "lib.txt"})
		return res, ctl2.Stderr(), reads
	}
	inner, ran := w.Run, 0
	w.Run = func(c base.Cmd) base.Out {
		if mutateRead(t, phys) == "one\ngone\nthree\n" {
			ran++
			res, says, reads := second()
			if res.Exit != 2 || res.Values["outcome"] != MutateUnevaluable || !strings.Contains(says, "cannot be held for this run alone") || reads != 0 {
				t.Errorf("the second run: exit %d, %d readings of the target\n%s", res.Exit, reads, says)
			}
			if got := mutateRead(t, phys); got != "one\ngone\nthree\n" {
				t.Errorf("the second run changed the target: %q", got)
			}
		}
		return inner(c)
	}
	if res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...)); res.Exit != 0 || ran != 1 {
		t.Errorf("the first run: exit %d, the second started %d times\n%s", res.Exit, ran, ctl.Stderr())
	}
	if got := mutateRead(t, phys); got != "one\nkeep\nthree\n" {
		t.Errorf("the target after both: %q", got)
	}
	// Once the first is over, the same second run reads the file and gives its answer.
	if res, says, reads := second(); res.Exit != 0 || reads == 0 {
		t.Errorf("a run after the first: exit %d, %d readings\n%s", res.Exit, reads, says)
	}
	mutateNoBackup(t, tmp)
}

// A target named through a link is mutated and put back where the link leads; the link stays a link and the
// file keeps its mode.
func TestMutateLinkedTargetAndMode(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	real := filepath.Join(w.Cwd, "real", "lib.txt")
	mutatePut(t, real, "one\nkeep\nthree\n", 0o640)
	link := filepath.Join(w.Cwd, "via.txt")
	if err := os.Symlink(filepath.Join("real", "lib.txt"), link); err != nil {
		t.Fatal(err)
	}
	res := Mutate(w, []string{"via.txt", "2", "gone", "grep", "-q", "-x", "keep", "real/lib.txt"})
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, ctl.Stderr())
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is no longer a link")
	}
	if st, err := os.Lstat(real); err != nil || st.Mode().Perm() != 0o640 || !st.Mode().IsRegular() {
		t.Errorf("the file behind the link: %v %v", st.Mode(), err)
	}
	if got := mutateRead(t, real); got != "one\nkeep\nthree\n" {
		t.Errorf("the target after the run: %q", got)
	}
	mutateNoBackup(t, tmp)
}

// A compiled-copy directory beside the target or below it is gone before each run; one above it stays.
func TestMutateClearsCompiledCopies(t *testing.T) {
	w, ctl, tmp := mutateWorld(t, basetest.In("pkg"))
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "one\nkeep\nthree\n", 0o644)
	cache := "__py" + "cache__"
	beside := filepath.Join(w.Cwd, cache, "lib.pyc")
	below := filepath.Join(w.Cwd, "sub", cache, "deep", "x.pyc")
	above := filepath.Join(w.Root, cache, "y.pyc")
	for _, p := range []string{beside, below, above} {
		mutatePut(t, p, "stale", 0o644)
	}
	res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, ctl.Stderr())
	}
	for _, p := range []string{filepath.Dir(beside), filepath.Dir(filepath.Dir(below))} {
		if _, err := os.Lstat(p); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	if _, err := os.Lstat(above); err != nil {
		t.Errorf("a directory above the target's was removed")
	}
	mutateNoBackup(t, tmp)
}

// A caller standing below the root names the target from where it stands.
func TestMutateFromASubdirectory(t *testing.T) {
	w, ctl, tmp := mutateWorld(t, basetest.In("deep/er"))
	mutatePut(t, filepath.Join(w.Cwd, "lib.txt"), "one\nkeep\nthree\n", 0o644)
	if _, err := os.Lstat(filepath.Join(w.Root, "lib.txt")); err == nil {
		t.Fatal("the root holds a file of the same name: the test would not tell the two apart")
	}
	res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if res.Exit != 0 || !strings.Contains(ctl.Stdout(), "\n  cwd:        "+w.Cwd+"\n") {
		t.Errorf("exit %d\n%s\n%s", res.Exit, ctl.Stdout(), ctl.Stderr())
	}
	mutateNoBackup(t, tmp)
}

// mutatePytest writes a stand-in runner named pytest: green with summary $1 while lib.txt holds `keep`,
// otherwise exit $2 with summary $3.
func mutatePytest(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "bin", "pytest")
	mutatePut(t, p, "#!/bin/sh\nif grep -q -x keep lib.txt; then printf '%b\\n' \"$1\"; exit 0; fi\nprintf '%b\\n' \"$3\"\nexit \"$2\"\n", 0o755)
	return p
}

func TestMutateUnderPytest(t *testing.T) {
	cases := []struct {
		name            string
		green, red      string
		redExit         string
		exit            int
		outcome         string
		stdout, stderr  string
		captureExpected bool
	}{
		{"a failed test", "1 passed in 0.01s", "1 failed in 0.01s", "1", 0, MutateProven, "\n  mutated:    RED (exit 1)\n", "", true},
		{"a baseline that ran no test", "2 skipped in 0.01s", "1 failed in 0.01s", "1", 2, MutateUnevaluable, "", "UNEVALUABLE (no test ran) — the baseline is not GREEN", false},
		{"a mutated run that ran no test", "1 passed in 0.01s", "1 skipped in 0.01s", "1", 2, MutateUnevaluable, "ran no test", "UNEVALUABLE (no test ran) — the mutated run ran no test", true},
		{"an exit that is no test failure", "1 passed in 0.01s", "1 error in 0.01s", "2", 2, MutateUnevaluable, "\n  mutated:    exit 2 (not a pytest test failure)\n", "UNEVALUABLE (pytest exit)", true},
		{"no summary line", "ok", "bad", "1", 0, MutateProven, "\n  skip-check: not applied (no pytest summary line)\n", "", true},
		{"a baseline whose output holds a NUL byte", `1 skipped in 0.01s\0junk`, "1 failed in 0.01s", "1", 2, MutateUnevaluable, "", "the output of the run before the mutation holds a NUL byte", false},
		{"a mutated run whose output holds a NUL byte", "1 passed in 0.01s", `1 skipped in 0.01s\0junk`, "1", 2, MutateUnevaluable, "\n  mutated:    exit 1, output not read (it holds a NUL byte)\n", "the output of the mutated run holds a NUL byte", true},
	}
	for _, c := range cases {
		w, ctl, tmp := mutateWorld(t)
		runner := mutatePytest(t, w.Cwd)
		res := Mutate(w, []string{"lib.txt", "2", "gone", runner, c.green, c.redExit, c.red})
		if res.Exit != c.exit || res.Values["outcome"] != c.outcome {
			t.Errorf("%s: exit %d outcome %q\n%s", c.name, res.Exit, res.Values["outcome"], ctl.Stderr())
		}
		if !strings.Contains(ctl.Stdout(), c.stdout) || !strings.Contains(ctl.Stderr(), c.stderr) {
			t.Errorf("%s:\n%s\n%s", c.name, ctl.Stdout(), ctl.Stderr())
		}
		if (ctl.Stdout() != "") != c.captureExpected {
			t.Errorf("%s: capture written: %v", c.name, ctl.Stdout() != "")
		}
		if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\nkeep\nthree\n" {
			t.Errorf("%s: the target after the run: %q", c.name, got)
		}
		mutateNoBackup(t, tmp)
	}
	// The same red exit from a runner that is not pytest is a red run.
	w, ctl, _ := mutateWorld(t)
	res := Mutate(w, []string{"lib.txt", "2", "gone", "sh", "-c", "grep -q -x keep lib.txt || exit 2"})
	if res.Exit != 0 || !strings.Contains(ctl.Stdout(), "\n  mutated:    RED (exit 2)\n") {
		t.Errorf("another runner's exit 2: exit %d\n%s", res.Exit, ctl.Stdout())
	}
}

// The guard: once closed it writes no mutant; the bytes are put back once however often they are asked for.
func TestMutateGuard(t *testing.T) {
	w, _, _ := mutateWorld(t)
	target := filepath.Join(w.Cwd, "lib.txt")
	newGuard := func() *mutateGuard {
		dir := t.TempDir()
		g := &mutateGuard{target: target, orig: []byte("one\nkeep\nthree\n"), mode: 0o644, dir: dir, backup: dir + "/backup"}
		mutatePut(t, g.backup, "one\nkeep\nthree\n", 0o600)
		return g
	}

	g := newGuard()
	if err := g.back(w.FS); err != nil {
		t.Fatal(err)
	}
	written, err := g.write(w.FS, []byte("MUTANT\n"))
	if written || err != nil || mutateRead(t, target) != "one\nkeep\nthree\n" {
		t.Errorf("a closed guard wrote: %v %v %q", written, err, mutateRead(t, target))
	}
	if g.restore != 0 {
		t.Errorf("a target never written was written back %d times", g.restore)
	}

	g = newGuard()
	if written, err := g.write(w.FS, []byte("MUTANT\n")); !written || err != nil || mutateRead(t, target) != "MUTANT\n" {
		t.Fatalf("an open guard did not write: %v %v", written, err)
	}
	for i := 0; i < 2; i++ {
		if err := g.back(w.FS); err != nil {
			t.Fatal(err)
		}
	}
	if g.restore != 1 || mutateRead(t, target) != "one\nkeep\nthree\n" {
		t.Errorf("written back %d times, target %q", g.restore, mutateRead(t, target))
	}
	if _, err := os.Lstat(g.backup); err == nil {
		t.Errorf("the backup is still there after the bytes are back")
	}
	// With the backup gone, one more call still does nothing and does not fail.
	if err := g.back(w.FS); err != nil || g.restore != 1 {
		t.Errorf("a third call: %v, written back %d times", err, g.restore)
	}
	if written, _ := g.write(w.FS, []byte("MUTANT\n")); written {
		t.Errorf("the mutant was written after the bytes were put back")
	}

	// A restore that fails keeps the backup and is tried again by the next call.
	if os.Getuid() != 0 {
		g = newGuard()
		g.write(w.FS, []byte("MUTANT\n"))
		os.Chmod(w.Cwd, 0o555)
		err := g.back(w.FS)
		os.Chmod(w.Cwd, 0o755)
		if err == nil {
			t.Fatal("a restore into a closed directory did not fail")
		}
		if _, serr := os.Lstat(g.backup); serr != nil {
			t.Errorf("a failed restore removed the backup")
		}
		if err := g.back(w.FS); err != nil || mutateRead(t, target) != "one\nkeep\nthree\n" {
			t.Errorf("the next call: %v, target %q", err, mutateRead(t, target))
		}
	}
}

// A signal during the baseline run: the exit function runs, and the verb, going on, writes no mutant. The
// target holds its bytes at every moment after, and the test is run once.
func TestMutateSignalDuringTheBaseline(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	target := filepath.Join(w.Cwd, "lib.txt")
	var exits []func(base.World)
	w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
	realRun := w.Run
	runs := 0
	w.Run = func(c base.Cmd) base.Out {
		out := realRun(c)
		if len(c.Argv) > 0 && c.Argv[0] == "grep" {
			runs++
			if runs == 1 {
				for _, f := range exits {
					f(w)
				}
			}
		}
		return out
	}
	res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if len(exits) != 1 {
		t.Fatalf("%d exit functions were added, want 1", len(exits))
	}
	if res.Exit != 2 || res.Values["outcome"] != MutateUnevaluable {
		t.Errorf("exit %d outcome %q", res.Exit, res.Values["outcome"])
	}
	if runs != 1 {
		t.Errorf("the test was run %d times, want 1: the mutant was written after the exit function", runs)
	}
	if got := mutateRead(t, target); got != "one\nkeep\nthree\n" {
		t.Errorf("the target: %q", got)
	}
	if ctl.Stdout() != "" {
		t.Errorf("a capture was written")
	}
	mutateNoBackup(t, tmp)
	// The exit function run once more, as the runner would at the verb's return, changes nothing.
	exits[0](w)
	if got := mutateRead(t, target); got != "one\nkeep\nthree\n" {
		t.Errorf("the target after the second exit function: %q", got)
	}
}

// A signal during the mutated run: the exit function puts the bytes back and the backup goes.
func TestMutateExitFunctionRestores(t *testing.T) {
	w, _, tmp := mutateWorld(t)
	target := filepath.Join(w.Cwd, "lib.txt")
	var exits []func(base.World)
	w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
	realRun := w.Run
	runs := 0
	during := ""
	w.Run = func(c base.Cmd) base.Out {
		out := realRun(c)
		if len(c.Argv) > 0 && c.Argv[0] == "grep" {
			runs++
			if runs == 2 {
				during = mutateRead(t, target)
				exits[0](w)
				if got := mutateRead(t, target); got != "one\nkeep\nthree\n" {
					t.Errorf("after the exit function the target is %q", got)
				}
			}
		}
		return out
	}
	Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if during != "one\ngone\nthree\n" {
		t.Errorf("during the mutated run the target was %q", during)
	}
	if got := mutateRead(t, target); got != "one\nkeep\nthree\n" {
		t.Errorf("the target: %q", got)
	}
	mutateNoBackup(t, tmp)
}

// The commit in the capture is the one of the repository the target is in, whatever a hook exported.
func TestMutateHeadLine(t *testing.T) {
	w, ctl, _ := mutateWorld(t)
	head := gitCommit(t, w.Root, "2026-01-01T00:00:00Z")
	other, _ := basetest.World(t)
	gitCommit(t, other.Root, "2026-01-02T00:00:00Z")
	gitAway(t, &w, other.Root)
	res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if res.Exit != 0 {
		t.Fatalf("exit %d\n%s", res.Exit, ctl.Stderr())
	}
	if !strings.Contains(ctl.Stdout(), "\n  head:       "+head+"\n") {
		t.Errorf("head line, want %q:\n%s", head, ctl.Stdout())
	}
}

// Each thing that can fail around the run, one at a time: Exit 2 with its own words, and the target holds its
// bytes. The first case is the neighbour that passes.
func TestMutateWhatFailsAroundTheRun(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("no directory refuses its owner")
	}
	cache := "__py" + "cache__"
	shut := func(t *testing.T, dir string, mode os.FileMode) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
	}
	sh := func(script string) []string { return []string{"sh", "-c", script} }
	for _, c := range []struct {
		name    string
		setup   func(t *testing.T, w base.World, tmp string)
		flags   []string
		test    []string
		outcome string
		says    string
	}{
		{"nothing fails", nil, nil, keeps, MutateProven, ""},
		{"the backup place cannot be looked at", func(t *testing.T, w base.World, tmp string) { shut(t, tmp+"/"+mutateBackupOf(t, w), 0) }, nil, keeps, MutateUnevaluable, "cannot tell whether a backup"},
		{"no backup directory can be made", func(t *testing.T, w base.World, tmp string) { shut(t, tmp, 0o555) }, nil, keeps, MutateUnevaluable, "cannot be held for this run alone"},
		{"the backup cannot be written", func(t *testing.T, w base.World, tmp string) {
			shut(t, tmp+"/"+mutateBackupOf(t, w), 0o555)
		}, nil, keeps, MutateUnevaluable, "cannot back up lib.txt"},
		{"a compiled copy that stays, before the first run", func(t *testing.T, w base.World, tmp string) { shut(t, filepath.Join(w.Cwd, cache), 0) }, nil, keeps, MutateUnevaluable, "could not be cleared"},
		{"a compiled copy that stays, and a test that clears it", func(t *testing.T, w base.World, tmp string) { shut(t, filepath.Join(w.Cwd, cache), 0) }, nil, sh("chmod 755 " + cache + " && rmdir " + cache + "; grep -q -x keep lib.txt"), MutateUnevaluable, "could not be cleared"},
		{"a directory that cannot be searched for one", func(t *testing.T, w base.World, tmp string) { shut(t, filepath.Join(w.Cwd, "sub"), 0) }, nil, keeps, MutateUnevaluable, "could not be cleared"},
		{"a compiled copy that stays, before the second run", nil, nil, sh("mkdir " + cache + " && chmod 0 " + cache + "; grep -q -x keep lib.txt"), MutateUnevaluable, "could not be cleared"},
		{"a mutant that cannot be written", func(t *testing.T, w base.World, tmp string) {
			t.Cleanup(func() { os.Chmod(w.Cwd, 0o755) })
		}, nil, sh("chmod 555 ."), MutateUnevaluable, "cannot write lib.txt"},
		{"a test that is gone at the second run", func(t *testing.T, w base.World, tmp string) {
			mutatePut(t, filepath.Join(w.Cwd, "once"), "#!/bin/sh\nrm once\n", 0o755)
		}, nil, []string{"./once"}, MutateUnevaluable, "could not be run on the mutant"},
		{"a checker that is gone at the second run", func(t *testing.T, w base.World, tmp string) {
			mutatePut(t, filepath.Join(w.Cwd, "once"), "#!/bin/sh\nrm once\n", 0o755)
		}, []string{"--syntax-check", "./once"}, keeps, MutateUnevaluable, "could not be run on the mutant"},
		{"a test that changes the target itself", nil, nil, sh("echo more >> lib.txt; exit 1"), MutateUnevaluable, "is not GREEN before the mutation"},
		{"a test that removes the target", nil, nil, sh("rm lib.txt; exit 1"), MutateUnevaluable, "is not GREEN before the mutation"},
		{"a test that changes the target and closes its directory", func(t *testing.T, w base.World, tmp string) {
			t.Cleanup(func() { os.Chmod(w.Cwd, 0o755) })
		}, nil, sh("echo more >> lib.txt; chmod 555 .; exit 1"), MutateRestoreFailed, "did NOT restore byte-identical"},
		{"a target with a NUL byte", func(t *testing.T, w base.World, tmp string) {
			mutatePut(t, filepath.Join(w.Cwd, "nul.txt"), "one\nke\x00ep\n", 0o644)
		}, []string{"nul.txt", "2", "ke", "true"}, nil, MutateUnevaluable, "nul.txt holds a NUL byte"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl, tmp := mutateWorld(t)
			if c.setup != nil {
				c.setup(t, w, tmp)
			}
			t.Cleanup(func() { os.Chmod(filepath.Join(w.Cwd, cache), 0o755) })
			args := c.flags // the whole command line where no test is named
			if c.test != nil {
				args = append(append(append([]string{}, c.flags...), "lib.txt", "2", "gone"), c.test...)
			}
			res := Mutate(w, args)
			want := 2
			if c.outcome == MutateProven {
				want = 0
			}
			if res.Exit != want || res.Values["outcome"] != c.outcome || !strings.Contains(ctl.Stderr(), c.says) {
				t.Errorf("exit %d %v\n%s", res.Exit, res.Values, ctl.Stderr())
			}
			got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt"))
			if c.outcome == MutateRestoreFailed {
				if b := mutateRead(t, res.Values["backup"]); b != "one\nkeep\nthree\n" {
					t.Errorf("the backup holds %q", b)
				}
			} else if got != "one\nkeep\nthree\n" {
				t.Errorf("the target: %q", got)
			}
		})
	}
}

// An exit function that cannot put the bytes back says where they are.
func TestMutateExitFunctionThatCannotRestore(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("no directory refuses its owner")
	}
	w, ctl, tmp := mutateWorld(t)
	t.Cleanup(func() { os.Chmod(w.Cwd, 0o755) })
	var exits []func(base.World)
	w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
	realRun, runs, said := w.Run, 0, ""
	w.Run = func(c base.Cmd) base.Out {
		out := realRun(c)
		if len(c.Argv) > 0 && c.Argv[0] == "grep" {
			if runs++; runs == 2 {
				os.Chmod(w.Cwd, 0o555)
				exits[0](w)
				said = ctl.Stderr()
				os.Chmod(w.Cwd, 0o755)
			}
		}
		return out
	}
	Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...))
	if !strings.Contains(said, "The tree is left MUTATED") || !strings.Contains(said, tmp+"/") {
		t.Errorf("the exit function said %q", said)
	}
	if got := mutateRead(t, filepath.Join(w.Cwd, "lib.txt")); got != "one\nkeep\nthree\n" {
		t.Errorf("the verb's own restore after it: %q", got)
	}
}

// mutateBackupOf is the name of the backup directory of `lib.txt`.
func mutateBackupOf(t *testing.T, w base.World) string {
	t.Helper()
	phys, err := base.PhysicalPath(w.FS, w.Cwd, "lib.txt")
	if err != nil {
		t.Fatal(err)
	}
	return MutateBackupName(phys)
}

// mutateNoMkdir is a file layer that makes no directory and says which one was asked for.
type mutateNoMkdir struct {
	base.FS
	asked *string
}

func (f mutateNoMkdir) Mkdir(p string, mode uint32) error {
	*f.asked = p
	return os.ErrPermission
}

// With no TMPDIR the backup goes under the system's temporary directory.
func TestMutateBackupPlace(t *testing.T) {
	w, ctl, tmp := mutateWorld(t)
	asked := ""
	w.FS = mutateNoMkdir{w.FS, &asked}
	for env, want := range map[string]string{tmp: tmp, "": "/tmp"} {
		ctl.SetEnv("TMPDIR", env)
		if res := Mutate(w, append([]string{"lib.txt", "2", "gone"}, keeps...)); res.Exit != 2 {
			t.Errorf("exit %d", res.Exit)
		}
		if asked != want+"/"+mutateBackupOf(t, w) || !strings.Contains(asked, "/ai-dlc-mutation-red.") {
			t.Errorf("TMPDIR %q: the backup goes to %q", env, asked)
		}
	}
}
