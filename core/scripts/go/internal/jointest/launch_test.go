package jointest

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
)

// moduleRoot is the directory that holds go.mod, found by walking up from this package.
func moduleRoot(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			t.Fatal("no go.mod above the test's directory")
		}
		d = filepath.Dir(d)
	}
}

// tree is a private place for the module, with its own build cache and a `go` that counts its builds.
type tree struct {
	t      *testing.T
	src    string // the copied module, the entry files' directory; not there after newEmptyTree
	cache  string // AI_DLC_GO_CACHE
	gobin  string // a directory whose `go` logs one line per build, then runs the real one
	golog  string
	realGo string
	gover  string // when this file exists, the stand-in go reports its text as GOVERSION
	home   string // an empty home directory: nothing the test starts reaches the real one
	tmp    string // TMPDIR
	goc    string // the Go build cache of the machine, named outright because the home is not the real one

	held *os.File // open in everything a call of this tree starts: see newEmptyTree
}

// newTree is a tree with the module in it.
func newTree(t *testing.T) *tree {
	t.Helper()
	tr := newEmptyTree(t)
	tr.copyModule()
	return tr
}

// newEmptyTree is a tree whose src is not there yet: for a test that brings its own files, or none.
func newEmptyTree(t *testing.T) *tree {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tr := &tree{t: t, src: filepath.Join(base, "src"), cache: filepath.Join(base, "cache"), gobin: filepath.Join(base, "bin"), golog: filepath.Join(base, "go.log"), realGo: realGo, gover: filepath.Join(base, "go.version")}
	tr.home, tr.tmp = filepath.Join(base, "home"), filepath.Join(base, "tmp")
	// launch starts some builds behind the call and does not wait for them. Every call made through runEnv is given
	// the write end of this pipe, and whatever it starts holds it until it ends, so the read below returns when
	// nothing those calls started runs any more. It runs before the tree is removed: a build still waiting for
	// another one would look for a program in a directory that is gone, and can do that for ten minutes.
	left, held, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	tr.held = held
	t.Cleanup(func() {
		held.Close()
		io.Copy(io.Discard, left)
		left.Close()
	})
	goc, err := exec.Command(realGo, "env", "GOCACHE").Output()
	if err != nil || strings.TrimSpace(string(goc)) == "" {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	tr.goc = strings.TrimSpace(string(goc))
	if err := os.MkdirAll(tr.tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	// A build in a new home would start Go's telemetry child there, still writing when the directory is
	// removed: its mode file says off, in the place each system keeps it.
	for _, d := range []string{filepath.Join(tr.home, "Library", "Application Support"), filepath.Join(tr.home, ".config")} {
		tel := filepath.Join(d, "go", "telemetry")
		if err := os.MkdirAll(tel, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tel, "mode"), []byte("off\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(tr.gobin, 0o755)
	// The stand-in go: reports the version in the file gover when that file exists, logs one line per
	// `go build`, and otherwise is the real go.
	wrapper := "#!/bin/sh\nif [ \"$1\" = env ] && [ -f '" + tr.gover + "' ]; then cat '" + tr.gover + "'; exit 0; fi\n" +
		"[ \"$1\" != build ] || echo build >> '" + tr.golog + "'\nexec '" + realGo + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(tr.gobin, "go"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	return tr
}

// copyModule writes the module to src without its tests: no _test.go file and no testdata directory. Neither can change what a
// call does. go build puts neither into a program, and launch looks for .go files, go.mod and directories newer than one it built,
// which is made after this copy.
func (tr *tree) copyModule() {
	tr.t.Helper()
	from := moduleRoot(tr.t)
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		to := filepath.Join(tr.src, rel)
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return os.MkdirAll(to, 0o755)
		}
		if strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		st, _ := d.Info()
		return os.WriteFile(to, b, st.Mode().Perm())
	})
	if err != nil {
		tr.t.Fatal(err)
	}
}

// env is the environment of one call: the counting go first on the path, or no go at all.
func (tr *tree) env(withGo bool) []string {
	path := "/usr/bin:/bin"
	if withGo {
		path = tr.gobin + ":" + filepath.Dir(tr.realGo) + ":" + path
	}
	env := []string{"PATH=" + path, "AI_DLC_GO_CACHE=" + tr.cache, "HOME=" + tr.home, "TMPDIR=" + tr.tmp, "GOCACHE=" + tr.goc}
	for _, k := range []string{"GOPATH", "GOROOT", "GOMODCACHE"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

type ran struct {
	exit           int
	stdout, stderr string
}

func (tr *tree) run(withGo bool, stdin string, argv ...string) ran {
	tr.t.Helper()
	return tr.runEnv(tr.env(withGo), stdin, argv...)
}

func (tr *tree) runEnv(env []string, stdin string, argv ...string) ran {
	tr.t.Helper()
	cmd := exec.Command(filepath.Join(tr.src, argv[0]), argv[1:]...)
	cmd.Env = env
	cmd.Dir = tr.src
	cmd.Stdin = strings.NewReader(stdin)
	cmd.ExtraFiles = []*os.File{tr.held}
	out, errb := newCapture(tr.t), newCapture(tr.t)
	cmd.Stdout, cmd.Stderr = out.File, errb.File
	err := cmd.Run()
	r := ran{stdout: out.String(), stderr: errb.String()}
	if ee, ok := err.(*exec.ExitError); ok {
		r.exit = ee.ExitCode()
	} else if err != nil {
		tr.t.Fatalf("%v: %v", argv, err)
	}
	return r
}

func (tr *tree) builds() int {
	b, _ := os.ReadFile(tr.golog)
	return strings.Count(string(b), "\n")
}

// bin is where launch keeps a program: the cache, the sha256 of the source's full path, the program.
func (tr *tree) bin(program string) string {
	sum := sha256.Sum256([]byte(tr.src))
	return filepath.Join(tr.cache, hex.EncodeToString(sum[:]), program)
}

// makeNewer gives a path a time one millisecond after the built program's (later than the program, and
// earlier than any build that starts afterwards): what an edit, or for a directory a
// deletion or rename inside it, leaves. The test sets the time itself so that it never depends on how
// fine the clock of the file system is.
func (tr *tree) makeNewer(path, program string) {
	tr.t.Helper()
	st, err := os.Stat(tr.bin(program))
	if err != nil {
		tr.t.Fatal(err)
	}
	when := st.ModTime().Add(time.Millisecond)
	if err := os.Chtimes(path, when, when); err != nil {
		tr.t.Fatal(err)
	}
}

func TestLaunchBuildsOnceAndRebuildsWhenTheSourceMoves(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	first := tr.run(true, "", "ai-dlc", "verbs")
	if first.exit != 0 || !strings.Contains(first.stdout, "version\n") {
		t.Fatalf("the first call: %+v", first)
	}
	if tr.builds() != 1 {
		t.Fatalf("the first call built %d times", tr.builds())
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(tr.bin("ai-dlc")), "source")); strings.TrimSpace(string(b)) != tr.src {
		t.Errorf("the `source` file holds %q", b)
	}
	if again := tr.run(true, "", "ai-dlc", "verbs"); again.exit != 0 || tr.builds() != 1 {
		t.Fatalf("a second call with nothing changed built again (builds %d): %+v", tr.builds(), again)
	}
	// A verb's exit and standard input pass through the entry file untouched.
	if r := tr.run(true, "", "ai-dlc", "no-such-verb"); r.exit != 2 || tr.builds() != 1 {
		t.Errorf("a verb's exit 2: %+v", r)
	}

	extra := filepath.Join(tr.src, "internal", "base", "zz_added.go")
	steps := []struct {
		label string
		do    func()
	}{
		{"a new source file", func() {
			os.WriteFile(extra, []byte("package base\n"), 0o644)
			tr.makeNewer(extra, "ai-dlc")
		}},
		{"an edited source file", func() {
			os.WriteFile(extra, []byte("package base\n\n// edited\n"), 0o644)
			tr.makeNewer(extra, "ai-dlc")
		}},
		{"a renamed source file: only its directory's time moves", func() {
			moved := filepath.Join(tr.src, "internal", "base", "zz_moved.go")
			st, _ := os.Stat(extra)
			os.Rename(extra, moved)
			os.Chtimes(moved, st.ModTime().Add(-time.Hour), st.ModTime().Add(-time.Hour))
			extra = moved
			tr.makeNewer(filepath.Dir(moved), "ai-dlc")
		}},
		{"a deleted source file: only its directory's time moves", func() {
			os.Remove(extra)
			tr.makeNewer(filepath.Dir(extra), "ai-dlc")
		}},
		{"go.mod", func() { tr.makeNewer(filepath.Join(tr.src, "go.mod"), "ai-dlc") }},
	}
	for i, s := range steps {
		s.do()
		if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 {
			t.Fatalf("%s: %+v", s.label, r)
		}
		if got, want := tr.builds(), 2+i; got != want {
			t.Fatalf("%s: %d builds so far, want %d", s.label, got, want)
		}
		if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 || tr.builds() != 2+i {
			t.Fatalf("%s: the call after the rebuild built again", s.label)
		}
	}
	// The nearest quiet case: a file that is not source does not rebuild.
	note := filepath.Join(tr.src, "internal", "base", "notes.txt")
	os.WriteFile(note, []byte("x"), 0o644)
	dirTime, _ := os.Stat(tr.bin("ai-dlc"))
	os.Chtimes(filepath.Dir(note), dirTime.ModTime().Add(-time.Hour), dirTime.ModTime().Add(-time.Hour))
	tr.makeNewer(note, "ai-dlc")
	before := tr.builds()
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 || tr.builds() != before {
		t.Errorf("a newer file that is not source rebuilt the program")
	}
}

func TestLaunchTwoCallsAtOnceBuildOnce(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	var wg sync.WaitGroup
	results := make([]ran, 6)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = tr.run(true, "", "ai-dlc", "verbs")
		}(i)
	}
	wg.Wait()
	for i, r := range results {
		if r.exit != 0 || !strings.Contains(r.stdout, "version\n") {
			t.Errorf("call %d: %+v", i, r)
		}
	}
	if tr.builds() != 1 {
		t.Errorf("%d calls at once built %d times", len(results), tr.builds())
	}
	ents, _ := os.ReadDir(filepath.Dir(tr.bin("ai-dlc")))
	for _, e := range ents {
		if n := e.Name(); n != "ai-dlc" && n != "source" {
			t.Errorf("the cache holds a leftover: %s", n)
		}
	}
}

func TestLaunchABuildThatFails(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 {
		t.Fatalf("%+v", r)
	}
	broken := filepath.Join(tr.src, "internal", "base", "zz_broken.go")
	os.WriteFile(broken, []byte("package base\n\nfunc zzBroken() { return 1 }\n"), 0o644)
	tr.makeNewer(broken, "ai-dlc")
	r := tr.run(true, "", "ai-dlc", "verbs")
	if r.exit != 2 || !strings.Contains(r.stderr, "zz_broken.go") || !strings.Contains(r.stderr, "cannot be built") || r.stdout != "" {
		t.Fatalf("a source that does not compile must be exit 2 with the compiler's words, and the earlier build must not answer: %+v", r)
	}
	failed := tr.bin("ai-dlc") + ".failed"
	if b, err := os.ReadFile(failed); err != nil || !strings.Contains(string(b), "zz_broken.go") {
		t.Errorf("the .failed file: %q %v", b, err)
	}
	if _, err := os.Stat(tr.bin("ai-dlc") + ".building"); err == nil {
		t.Error("a failed build left its .building file")
	}
	// Fixed: the next call builds, answers, and the .failed file is gone.
	os.Remove(broken)
	tr.makeNewer(filepath.Dir(broken), "ai-dlc")
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 {
		t.Fatalf("after the fix: %+v", r)
	}
	if _, err := os.Stat(failed); err == nil {
		t.Error("a good build left the .failed file")
	}
}

func TestLaunchWithoutGo(t *testing.T) {
	basetest.Beside(t)
	if _, err := os.Stat("/usr/bin/go"); err == nil {
		t.Skip("go is in /usr/bin here, so a path without it cannot be made this way")
	}
	if _, err := os.Stat("/bin/go"); err == nil {
		t.Skip("go is in /bin here")
	}
	tr := newTree(t)
	r := tr.run(false, "", "ai-dlc", "verbs")
	if r.exit != 2 || !strings.Contains(r.stderr, "Go 1.27 or newer is not on the path") {
		t.Fatalf("no go: %+v", r)
	}
	if _, err := os.Stat(tr.bin("ai-dlc") + ".failed"); err == nil {
		t.Error("a missing go wrote a .failed file: the first call after Go is installed must build")
	}
	// Go arrives: the same call builds and answers.
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 {
		t.Fatalf("with go: %+v", r)
	}
	// A current build answers even with go gone again.
	if r := tr.run(false, "", "ai-dlc", "verbs"); r.exit != 0 {
		t.Errorf("a current build needs no go: %+v", r)
	}
}

func TestLaunchRefusesWhatIsNoProgram(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	for _, argv := range [][]string{{"launch"}, {"launch", "sprint-status"}, {"launch", "--build"}, {"launch", "../x"}} {
		if r := tr.run(true, "", argv...); r.exit != 2 || tr.builds() != 0 {
			t.Errorf("%v: %+v (builds %d)", argv, r, tr.builds())
		}
	}
}

// The hook program's entry, under the operator's choice A: with no program to run, a PreToolUse call is
// refused (exit 2) and any other event exits 1; an earlier build answers while the source is ahead of it.
func TestLaunchHookMode(t *testing.T) {
	basetest.Beside(t)
	if _, err := os.Stat("/usr/bin/go"); err == nil {
		t.Skip("go is in /usr/bin here")
	}
	tr := newTree(t)
	// No build and no go: nothing can be built, so nothing is started in the background.
	r := tr.run(false, `{"hook_event_name":"PreToolUse"}`, "launch", "ai-dlc-hook", "PreToolUse")
	if r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc hooks cannot run: Go 1.27 or newer is not on the path") {
		t.Fatalf("PreToolUse with no program: %+v", r)
	}
	for _, event := range []string{"Stop", "PostToolUse", "SessionStart", ""} {
		r := tr.run(false, "{}", "launch", "ai-dlc-hook", event)
		if r.exit != 1 || !strings.Contains(r.stderr, "ai-dlc hooks cannot run") {
			t.Errorf("event %q with no program: want exit 1, got %+v", event, r)
		}
	}
	// SessionStart builds in the foreground, then runs the program. This copy of the module stands in no
	// project, so the program itself answers "no project root", exit 2: a line opening with the PROGRAM's
	// name is proof that it ran.
	r = tr.run(true, "{}", "launch", "ai-dlc-hook", "SessionStart")
	if r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc-hook: ") || tr.builds() != 1 {
		t.Fatalf("SessionStart builds first: %+v (builds %d)", r, tr.builds())
	}
	// A current build: the payload and the arguments reach the program. Stand a script in for the program
	// (with the program's own time) to see them.
	bin := tr.bin("ai-dlc-hook")
	st, _ := os.Stat(bin)
	echo := "#!/bin/sh\nprintf 'args=%s note=%s entry=%s stdin=' \"$*\" \"$AI_DLC_HOOK_NOTE\" \"$AI_DLC_ENTRY_DIR\"; cat\n"
	if err := os.WriteFile(bin, []byte(echo), 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(bin, st.ModTime(), st.ModTime())
	r = tr.run(false, "PAYLOAD", "launch", "ai-dlc-hook", "PreToolUse")
	if want := "args=PreToolUse note= entry=" + tr.src + " stdin=PAYLOAD"; r.exit != 0 || r.stdout != want {
		t.Fatalf("a current build: got %+v, want stdout %q", r, want)
	}
	// The source moves ahead and cannot be rebuilt (no go): the earlier build answers, with the note.
	tr.makeNewer(filepath.Join(tr.src, "go.mod"), "ai-dlc-hook")
	r = tr.run(false, "P2", "launch", "ai-dlc-hook", "PreToolUse")
	if !strings.Contains(r.stdout, "note=ai-dlc hooks are out of date: Go 1.27 or newer is not on the path ") || !strings.HasSuffix(r.stdout, "stdin=P2") || r.exit != 0 {
		t.Fatalf("an earlier build with no go: %+v", r)
	}
	// The same source already failed to build: the earlier build answers with the compiler's first error
	// line and no second build of that source is started.
	failed := bin + ".failed"
	os.WriteFile(failed, []byte("# ai-dlc/internal/base\ninternal/base/x.go:3:9: too many return values\n"), 0o644)
	tr.makeNewer(failed, "ai-dlc-hook")
	now, _ := os.Stat(failed)
	later := now.ModTime().Add(time.Second)
	os.Chtimes(failed, later, later) // newer than everything under the source
	before := tr.builds()
	r = tr.run(true, "P3", "launch", "ai-dlc-hook", "PreToolUse")
	if !strings.Contains(r.stdout, "note=ai-dlc hooks are out of date: internal/base/x.go:3:9: too many return values ") || tr.builds() != before {
		t.Fatalf("a source that already failed: %+v (builds %d -> %d)", r, before, tr.builds())
	}
	// With no earlier build, the same failed source refuses the tool call with that line.
	os.Remove(bin)
	r = tr.run(true, "P4", "launch", "ai-dlc-hook", "PreToolUse")
	if r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc hooks cannot run: internal/base/x.go:3:9: too many return values") || tr.builds() != before {
		t.Fatalf("no program and a failed source: %+v", r)
	}
	// The source is ahead, go is there, the event is not SessionStart: the build goes to the background and
	// this call is refused with "building; retry". `launch --build` then waits for that build (or does it),
	// and the next call runs the program. The build waits while the file `hold` is there, so it cannot end before the
	// refused call has looked for the program; it does not outlive this process.
	hold := filepath.Join(filepath.Dir(tr.gobin), "hold")
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(hold) }) // a test that failed leaves no build waiting
	stub, err := os.ReadFile(filepath.Join(tr.gobin, "go"))
	if err != nil {
		t.Fatal(err)
	}
	wait := "#!/bin/sh\nwhile [ \"$1\" = build ] && [ -e '" + hold + "' ] && kill -0 " + strconv.Itoa(os.Getpid()) + " 2>/dev/null; do sleep 0.05; done\n"
	if err := os.WriteFile(filepath.Join(tr.gobin, "go"), []byte(strings.Replace(string(stub), "#!/bin/sh\n", wait, 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	os.Remove(failed)
	r = tr.run(true, "P5", "launch", "ai-dlc-hook", "PreToolUse")
	if r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc hooks are building; retry") {
		t.Fatalf("no program, build started behind: %+v", r)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	if r := tr.run(true, "", "launch", "--build", "ai-dlc-hook"); r.exit != 0 {
		t.Fatalf("launch --build: %+v", r)
	}
	r = tr.run(true, "{}", "launch", "ai-dlc-hook", "PreToolUse")
	if r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc-hook: ") {
		t.Fatalf("the retry runs the built program: %+v", r)
	}
}

// A test ends only when the build a call left behind has ended: here one that ends once the tree's clean-up is seen to wait for it,
// and writes a file outside the tree then.
func TestLaunchTreeWaitsForWhatACallLeavesBehind(t *testing.T) {
	basetest.Beside(t)
	outside := t.TempDir()
	ended, end := filepath.Join(outside, "ended"), filepath.Join(outside, "end")
	over, told, waited := make(chan struct{}), make(chan struct{}), false
	if !t.Run("the call", func(t *testing.T) {
		t.Cleanup(func() { close(over) }) // the last of the clean-ups: the tree's are done
		tr := newTree(t)
		t.Cleanup(func() { // before the tree's, on the goroutine that runs them all
			cleaner := routine.Self()
			go func() {
				defer close(told)
				routine.Until(func() bool { waited = cleaner.In("io.Copy"); return waited }, func() bool {
					select {
					case <-over:
						return true
					default:
						return false
					}
				})
				os.WriteFile(end, nil, 0o644)
			}()
		})
		slow := "#!/bin/sh\n[ \"$1\" != env ] || { echo go1.99; exit 0; }\nwhile [ ! -e '" + end + "' ] && kill -0 " + strconv.Itoa(os.Getpid()) + " 2>/dev/null; do sleep 0.05; done\necho x > '" + ended + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(tr.gobin, "go"), []byte(slow), 0o755); err != nil {
			t.Fatal(err)
		}
		if r := tr.run(true, "{}", "launch", "ai-dlc-hook", "PreToolUse"); r.exit != 2 || !strings.Contains(r.stderr, "ai-dlc hooks are building; retry") {
			t.Fatalf("the build goes behind the call: %+v", r)
		}
	}) {
		return // it has said why, and may have ended before anything could close told
	}
	_, err := os.Stat(ended)
	if <-told; err != nil || !waited {
		t.Errorf("the test ended before the build it had started: %v; its clean-up waited: %v", err, waited)
	}
}

// cacheNamed is the cache directory launch would use for a source directory: the sha256 of its path.
func (tr *tree) cacheNamed(source string) string {
	sum := sha256.Sum256([]byte(source))
	return filepath.Join(tr.cache, hex.EncodeToString(sum[:]))
}

// After a build, a sibling cache whose source directory no longer exists is removed. A sibling is a cache
// of ours only when its name is the sha256 of the path its `source` file holds: any other directory under
// the cache root is left alone, whatever it holds.
func TestLaunchSweepsCachesOfDeletedSources(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	missing := filepath.Join(tr.cache, "no-such-source-dir")
	gone := tr.cacheNamed(missing)                 // ours, its source is gone
	kept := tr.cacheNamed(tr.gobin)                // ours, its source is still there
	stray := filepath.Join(tr.cache, "0000stray")  // no `source` file
	theirs := filepath.Join(tr.cache, "myproject") // a `source` file naming nothing, not our name
	wrongName := tr.cacheNamed("some other path")  // 64 hex, but not the hash of its `source`
	for _, d := range []string{gone, kept, stray, theirs, wrongName} {
		os.MkdirAll(filepath.Join(d, "src"), 0o755)
		os.WriteFile(filepath.Join(d, "src", "precious"), []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(gone, "source"), []byte(missing+"\n"), 0o644)
	os.WriteFile(filepath.Join(kept, "source"), []byte(tr.gobin+"\n"), 0o644)
	os.WriteFile(filepath.Join(theirs, "source"), []byte(missing+"\n"), 0o644)
	os.WriteFile(filepath.Join(wrongName, "source"), []byte(missing+"\n"), 0o644)
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("the cache of a deleted source was kept")
	}
	for _, d := range []string{kept, stray, theirs, wrongName, filepath.Dir(tr.bin("ai-dlc"))} {
		if _, err := os.Stat(filepath.Join(d, "src", "precious")); err != nil && d != filepath.Dir(tr.bin("ai-dlc")) {
			t.Errorf("%s was removed: it is not a cache of a deleted source", d)
		}
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s was removed", d)
		}
	}
}

// With no place for the cache (neither variable set) nothing can be built or found. A PreToolUse hook call
// is still refused with exit 2, another event exits 1, and a plain program exits 2.
func TestLaunchWithNoHomeAndNoCacheDirectory(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	env := []string{"PATH=" + tr.gobin + ":" + filepath.Dir(tr.realGo) + ":/usr/bin:/bin"}
	for _, c := range []struct {
		argv []string
		want int
	}{
		{[]string{"launch", "ai-dlc-hook", "PreToolUse"}, 2},
		{[]string{"launch", "ai-dlc-hook", "Stop"}, 1},
		{[]string{"launch", "ai-dlc-hook", "SessionStart"}, 1},
		{[]string{"ai-dlc", "verbs"}, 2},
	} {
		r := tr.runEnv(env, "{}", c.argv...)
		if r.exit != c.want || !strings.Contains(r.stderr, "neither AI_DLC_GO_CACHE nor HOME is set") {
			t.Errorf("%v: want exit %d and the reason, got %+v", c.argv, c.want, r)
		}
	}
	if tr.builds() != 0 {
		t.Errorf("%d builds", tr.builds())
	}
}

// A program that is in place and current but cannot be started (here: not executable) is this file's
// failure, with this file's exits: never the shell's 126, which would let a PreToolUse call through.
func TestLaunchProgramThatCannotBeStarted(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	for _, p := range []string{"ai-dlc", "ai-dlc-hook"} {
		if r := tr.run(true, "", "launch", "--build", p); r.exit != 0 {
			t.Fatalf("%s: %+v", p, r)
		}
		st, _ := os.Stat(tr.bin(p))
		os.Chmod(tr.bin(p), 0o644)
		os.Chtimes(tr.bin(p), st.ModTime(), st.ModTime())
	}
	for _, c := range []struct {
		argv []string
		want int
	}{
		{[]string{"launch", "ai-dlc-hook", "PreToolUse"}, 2},
		{[]string{"launch", "ai-dlc-hook", "Stop"}, 1},
		{[]string{"ai-dlc", "verbs"}, 2},
	} {
		r := tr.run(true, "{}", c.argv...)
		if r.exit != c.want || !strings.Contains(r.stderr, "cannot be started") {
			t.Errorf("%v: want exit %d, got %+v", c.argv, c.want, r)
		}
	}
}

// A go older than go.mod asks for is not a fault of the source: the call is refused, nothing is recorded
// as a failed build, and the first call after Go is upgraded builds.
func TestLaunchGoTooOld(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	os.WriteFile(tr.gover, []byte("go1.26.4\n"), 0o644)
	r := tr.run(true, "", "ai-dlc", "verbs")
	if r.exit != 2 || !strings.Contains(r.stderr, "Go 1.27 or newer is not on the path") || tr.builds() != 0 {
		t.Fatalf("an old go: %+v (builds %d)", r, tr.builds())
	}
	if r := tr.run(true, "{}", "launch", "ai-dlc-hook", "SessionStart"); r.exit != 1 || !strings.Contains(r.stderr, "ai-dlc hooks cannot run: Go 1.27 or newer") {
		t.Errorf("SessionStart with an old go: %+v", r)
	}
	if r := tr.run(true, "{}", "launch", "ai-dlc-hook", "PreToolUse"); r.exit != 2 || tr.builds() != 0 {
		t.Errorf("PreToolUse with an old go: %+v (builds %d)", r, tr.builds())
	}
	for _, p := range []string{"ai-dlc", "ai-dlc-hook"} {
		if _, err := os.Stat(tr.bin(p) + ".failed"); err == nil {
			t.Errorf("an old go was recorded as a failed build of %s", p)
		}
	}
	// Nearest quiet cases: the same minor version, and a newer one, build.
	os.WriteFile(tr.gover, []byte("go1.27.0\n"), 0o644)
	if r := tr.run(true, "", "ai-dlc", "verbs"); r.exit != 0 || tr.builds() != 1 {
		t.Fatalf("go 1.27.0: %+v (builds %d)", r, tr.builds())
	}
	os.Remove(tr.gover) // the upgrade: the hook program builds on its next SessionStart
	if r := tr.run(true, "{}", "launch", "ai-dlc-hook", "SessionStart"); !strings.Contains(r.stderr, "ai-dlc-hook: ") || tr.builds() != 2 {
		t.Fatalf("after the upgrade: %+v (builds %d)", r, tr.builds())
	}
}

// deadPid is the id of a process that has ended.
func deadPid(t *testing.T) string {
	t.Helper()
	c := exec.Command("true")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	return strconv.Itoa(c.Process.Pid)
}

// A .building file whose process id now belongs to some other live process (this test's) is a dead
// builder's: the start time beside the id says so, and the call builds instead of waiting for it.
func TestLaunchBuildingFileOfAnIdGivenToAnotherProcess(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	os.MkdirAll(filepath.Dir(tr.bin("ai-dlc")), 0o755)
	os.WriteFile(tr.bin("ai-dlc")+".building", []byte(strconv.Itoa(os.Getpid())+" Thu Jan  1 00:00:00 1970\n"), 0o644)
	cmd := exec.Command(filepath.Join(tr.src, "ai-dlc"), "verbs")
	cmd.Env, cmd.Dir = tr.env(true), tr.src
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "version\n") || tr.builds() != 1 {
		t.Fatalf("the call waited for a builder that is not one, or failed: %v %q (builds %d)", err, out, tr.builds())
	}
}

// Many calls at once on a .building file a dead builder left: exactly one of them builds. Each sees the
// dead builder; only one takes its file away, and a new builder's file is never the one removed.
func TestLaunchManyCallsOnADeadBuildersFile(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	os.MkdirAll(filepath.Dir(tr.bin("ai-dlc")), 0o755)
	os.WriteFile(tr.bin("ai-dlc")+".building", []byte(deadPid(t)+" Thu Jan  1 00:00:00 1970\n"), 0o644)
	var wg sync.WaitGroup
	results := make([]ran, 12)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = tr.run(true, "", "ai-dlc", "verbs")
		}(i)
	}
	wg.Wait()
	for i, r := range results {
		if r.exit != 0 || !strings.Contains(r.stdout, "version\n") {
			t.Errorf("call %d: %+v", i, r)
		}
	}
	if tr.builds() != 1 {
		t.Errorf("%d calls on a dead builder's file built %d times", len(results), tr.builds())
	}
	ents, _ := os.ReadDir(filepath.Dir(tr.bin("ai-dlc")))
	for _, e := range ents {
		if n := e.Name(); n != "ai-dlc" && n != "source" {
			t.Errorf("the cache holds a leftover: %s", n)
		}
	}
}

// A relative cache directory would put the build under the source, where nothing built may go: refused,
// with the hook's exits, and nothing is written.
func TestLaunchRelativeCacheDirectory(t *testing.T) {
	basetest.Beside(t)
	tr := newTree(t)
	env := []string{"AI_DLC_GO_CACHE=rel-cache"}
	for _, kv := range tr.env(true) {
		if !strings.HasPrefix(kv, "AI_DLC_GO_CACHE=") {
			env = append(env, kv)
		}
	}
	for _, c := range []struct {
		argv []string
		want int
	}{
		{[]string{"launch", "ai-dlc-hook", "PreToolUse"}, 2},
		{[]string{"launch", "ai-dlc-hook", "SessionStart"}, 1},
		{[]string{"ai-dlc", "verbs"}, 2},
	} {
		r := tr.runEnv(env, "{}", c.argv...)
		if r.exit != c.want || !strings.Contains(r.stderr, "must be an absolute path") {
			t.Errorf("%v: want exit %d and the reason, got %+v", c.argv, c.want, r)
		}
	}
	if _, err := os.Stat(filepath.Join(tr.src, "rel-cache")); err == nil {
		t.Error("a cache was written under the source")
	}
	if tr.builds() != 0 {
		t.Errorf("%d builds", tr.builds())
	}
}
