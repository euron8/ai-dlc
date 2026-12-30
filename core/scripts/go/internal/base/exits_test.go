package base

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/basetest/routine"
)

func didPanic(f func()) (did bool) {
	defer func() {
		if recover() != nil {
			did = true
		}
	}()
	f()
	return false
}

var exitsSeq atomic.Int64

// fresh is a verb name no other test registers.
func fresh(stem string) string { return fmt.Sprintf("%s%d", stem, exitsSeq.Add(1)) }

// ---- a verb by its exact name ----------------------------------------------------------------------

func TestPickVerbExact(t *testing.T) {
	reg := []string{"round wait", "sprint status", "version"}
	for _, c := range []struct {
		label string
		names []string
		args  string
		want  string
	}{
		{"a two-word name and its arguments", reg, "sprint status --json x", "sprint status"},
		{"a one-word name", reg, "version", "version"},
		{"the first word of a name alone is no verb", reg, "sprint", ""},
		{"the first word and another", reg, "sprint stats", ""},
		{"nothing", reg, "", ""},
		{"a list where one name is the first words of another picks nothing for the longer", []string{"round", "round wait"}, "round wait x", ""},
		{"in that list the shorter still matches alone", []string{"round", "round wait"}, "round x", "round"},
		{"a name listed twice is one name", []string{"version", "version"}, "version", "version"},
	} {
		name, n := pickVerb(c.names, strings.Fields(c.args))
		if name != c.want || n != len(strings.Fields(c.want)) {
			t.Errorf("%s: got %q, %d", c.label, name, n)
		}
	}
}

func TestWordPrefixOf(t *testing.T) {
	for _, c := range []struct {
		label, name string
		names       []string
		want        string
	}{
		{"the new name is the first word of another", "round", []string{"version", "round wait"}, "round wait"},
		{"another is the first word of the new name", "round wait", []string{"round"}, "round"},
		{"two of three words", "a b", []string{"a b c"}, "a b c"},
		{"the same name is not a clash", "round", []string{"round"}, ""},
		{"whole words only", "round", []string{"rounds wait"}, ""},
		{"a longer last word", "paths core", []string{"paths core-list", "paths core-audit"}, ""},
		{"same length, different", "a b", []string{"a c"}, ""},
		{"the words differ before the end", "a b c", []string{"a x"}, ""},
		{"no names", "a", nil, ""},
		{"of two that clash the first by bytes, listed last", "round", []string{"round wait", "version", "round join"}, "round join"},
		{"of three that clash the first by bytes, listed between the others", "round", []string{"round wait", "round join", "round zed"}, "round join"},
		{"of a shorter and a longer the shorter, listed last", "a b", []string{"a b c", "a"}, "a"},
		{"an empty name clashes with none", "", []string{"a b", " a"}, ""},
	} {
		if got := wordPrefixOf(c.name, slices.Values(c.names)); got != c.want {
			t.Errorf("%s: got %q", c.label, got)
		}
	}
}

func TestRegisterRefusesTheFirstWordsOfAnother(t *testing.T) {
	stem := fresh("zzpre")
	run := func(w World, args []string) Result { return Result{} }
	Register(Verb{Name: stem + " one two", Run: run})
	if !didPanic(func() { Register(Verb{Name: stem + " one", Run: run}) }) {
		t.Error("a name that is the first words of a registered one was taken")
	}
	if !didPanic(func() { Register(Verb{Name: stem + " one two three", Run: run}) }) {
		t.Error("a name that has a registered one as its first words was taken")
	}
	if didPanic(func() { Register(Verb{Name: stem + " one twos", Run: run}) }) {
		t.Error("a name that only shares letters was refused")
	}
	if didPanic(func() { Register(Verb{Name: stem + " other", Run: run}) }) {
		t.Error("a name that shares one word was refused")
	}
	if !didPanic(func() { Swap(Verb{Name: stem, Run: run}) }) {
		t.Error("a stand-in whose name is the first word of a registered one was taken")
	}
	if !didPanic(func() { Swap(Verb{Name: stem + " one  two", Run: run}) }) {
		t.Error("a stand-in whose name has doubled spaces was taken")
	}
	// Of two registered names that clash the refusal names the first by bytes, whichever was registered first.
	Register(Verb{Name: stem + " one six", Run: run})
	func() {
		defer func() {
			want := fmt.Sprintf("base.Register: verb %q and verb %q: one name is the first words of the other", stem+" one", stem+" one six")
			if got := recover(); got != want {
				t.Errorf("two names that clash: got %v, want %s", got, want)
			}
		}()
		Register(Verb{Name: stem + " one", Run: run})
	}()
	var restore func()
	if didPanic(func() { restore = Swap(Verb{Name: stem + " one two", Run: run}) }) {
		t.Fatal("a stand-in for a registered name was refused")
	}
	restore()
	for _, n := range Names() {
		if other := wordPrefixOf(n, slices.Values(Names())); other != "" {
			t.Errorf("registered: %q and %q", n, other)
		}
	}
}

// ---- layout ----------------------------------------------------------------------------------------

func TestLayoutOfLooksForTheInstalledFormFirst(t *testing.T) {
	const skill = "/p/.claude/skills/ai-dlc/SKILL.md"
	for _, c := range []struct {
		label string
		paths []string
		want  Layout
	}{
		{"the skill file alone", []string{skill}, Installed},
		{"the core tree alone", []string{"/p/core/skills/ai-dlc/"}, Distribution},
		{"both: a project that also carries a core tree", []string{skill, "/p/core/skills/ai-dlc/"}, Installed},
		{"neither", []string{"/p/.claude/"}, Installed},
		{"the skill directory with no skill file, and the core tree", []string{"/p/.claude/skills/ai-dlc/", "/p/core/skills/ai-dlc/"}, Distribution},
		{"a directory where the skill file belongs, and the core tree", []string{skill + "/", "/p/core/skills/ai-dlc/"}, Distribution},
	} {
		if got := LayoutOf("/p", tree(c.paths...)); got != c.want {
			t.Errorf("%s: got layout %d", c.label, got)
		}
	}
}

// ---- the lock's files ------------------------------------------------------------------------------

func TestHolderFromFiles(t *testing.T) {
	for _, c := range []struct {
		label, pid, start string
		wantPid           int
		wantStart         int64
	}{
		{"both files", "123\n", "456\n", 123, 456},
		{"no start file: the pid alone", "123\n", "", 123, 0},
		{"a shell's pid file, no newline", "123", "", 123, 0},
		{"a two-line pid file is read by its first line; its second is not a start", "123\n456\n", "", 123, 0},
		{"no pid", "", "456\n", 0, 0},
		{"a pid that is not a number", "12x\n", "456\n", 0, 0},
		{"zero", "0\n", "456\n", 0, 0},
		{"a start that is not a number", "123\n", "soon\n", 123, 0},
		{"a pid too long to be one", "99999999999999999999\n", "1\n", 0, 0},
	} {
		pid, start := holderFromFiles(c.pid, c.start)
		if pid != c.wantPid || start != c.wantStart {
			t.Errorf("%s: got %d, %d", c.label, pid, start)
		}
	}
}

// A lock taken through OSLock: the pid file is the pid and a newline, nothing else, so a shell that hands
// the whole file to `kill -0` reads a live holder.
func TestLockPidFileIsOneLine(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the.lock")
	unlock, err := OSLock(os.Getpid(), OSAlive)(LockSpec{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	b, _ := os.ReadFile(filepath.Join(dir, lockPidFile))
	if string(b) != strconv.Itoa(os.Getpid())+"\n" {
		t.Errorf("the pid file holds %q", b)
	}
	out, err := exec.Command("sh", "-c", `kill -0 "$(cat "$1")"`, "sh", filepath.Join(dir, lockPidFile)).CombinedOutput()
	if err != nil {
		t.Errorf("a shell reads the holder as dead: %v: %s", err, out)
	}
	s, _ := os.ReadFile(filepath.Join(dir, lockStartFile))
	if n, _ := strconv.ParseInt(strings.TrimSpace(string(s)), 10, 64); n <= 0 {
		t.Errorf("the start file holds %q", s)
	}
}

// What a lock leaves beside itself: nothing after a clean take and release, and nothing after a break.
func TestLockLeavesNothingBeside(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "the.lock")
	lock := OSLock(os.Getpid(), OSAlive)
	unlock, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if names := listNames(t, parent); len(names) != 0 {
		t.Errorf("after a clean take and release: %v", names)
	}
	plantLock(t, dir, deadPid)
	unlock, err = lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("a dead holder's lock was not broken: %v", err)
	}
	if names := listNames(t, parent); len(names) != 1 || names[0] != "the.lock" {
		t.Errorf("after a break, while held: %v", names)
	}
	unlock()
	if names := listNames(t, parent); len(names) != 0 {
		t.Errorf("after a break and release: %v", names)
	}
}

func listNames(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// A breaker that does not know our file lock (a shell's) gets in between a breaker's second look and its
// rename, and a new holder takes the name. What our breaker then renames away is that holder's: it is put
// back, and the lock is not taken.
func TestBreakPutsBackALockRetakenByAnOutsider(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the.lock")
	plantLock(t, dir, deadPid)
	const newcomer = 4242
	alive := func(p int) (time.Time, bool) {
		if p == newcomer || p == os.Getpid() {
			return time.Time{}, true
		}
		return time.Time{}, false
	}
	old := lockBreakPause
	defer func() { lockBreakPause = old }()
	lockBreakPause = func() {
		// the shell's reclaim, then the newcomer's take
		os.Rename(dir, dir+".stale.1")
		os.RemoveAll(dir + ".stale.1")
		plantLock(t, dir, newcomer)
	}
	unlock, err := OSLock(os.Getpid(), alive)(LockSpec{Dir: dir})
	if err == nil {
		unlock()
		t.Fatal("the lock was taken from a holder that came in after the dead one")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, lockPidFile)); string(b) != "4242\n" {
		t.Errorf("the newcomer's lock holds %q", b)
	}
	if names := listNames(t, filepath.Dir(dir)); len(names) != 1 {
		t.Errorf("left beside the lock: %v", names)
	}
}

// ---- exit functions --------------------------------------------------------------------------------

func TestExitsRun(t *testing.T) {
	e := NewExits()
	var order []string
	e.AtExit(func(World) { order = append(order, "first") })
	e.AtExit(func(World) { panic("second broke") })
	e.AtExit(nil)
	e.AtExit(func(World) {
		order = append(order, "third")
		e.AtExit(func(World) { order = append(order, "added by third") })
	})
	panics := e.Run()
	if got := strings.Join(order, ","); got != "third,added by third,first" {
		t.Errorf("order: %s", got)
	}
	if len(panics) != 1 || panics[0] != "second broke" {
		t.Errorf("panics: %v", panics)
	}
	if again := e.Run(); again != nil || len(order) != 3 {
		t.Errorf("a second Run ran something: %v %v", again, order)
	}
}

func TestExitsRunFromTwoSidesRunsEachOnce(t *testing.T) {
	for round := 0; round < 20; round++ {
		e := NewExits()
		var ran atomic.Int64
		var inside atomic.Int64
		for i := 0; i < 50; i++ {
			e.AtExit(func(World) {
				if inside.Add(1) != 1 {
					t.Error("two exit functions ran at once")
				}
				ran.Add(1)
				runtime.Gosched()
				inside.Add(-1)
			})
		}
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.Run()
				if ran.Load() != 50 {
					t.Errorf("Run returned with %d of 50 functions run", ran.Load())
				}
			}()
		}
		wg.Wait()
	}
}

// A step that adds its own undoing is whole: Run does not look at the list in the middle of it.
func TestExitsWholeStep(t *testing.T) {
	for round := 0; round < 50; round++ {
		e := NewExits()
		ran := false
		about := make(chan struct{})
		done := make(chan struct{})
		e.whole(func() {
			go func() {
				close(about)
				e.Run()
				close(done)
			}()
			<-about
			for i := 0; i < 200; i++ {
				runtime.Gosched()
			}
			e.AtExit(func(World) { ran = true })
		})
		<-done
		if !ran {
			t.Fatalf("round %d: Run looked at the list in the middle of a whole step and missed what it added", round)
		}
	}
}

// handWorld is a World built by hand: no AtExit, no Exits.
func handWorld() (World, *bytes.Buffer) {
	var errb bytes.Buffer
	return World{Root: "/nowhere", Stdout: &bytes.Buffer{}, Stderr: &errb}, &errb
}

func TestRunnerRunsExitFunctions(t *testing.T) {
	var ran []string
	ok, boom, bad := fresh("zzexit ok"), fresh("zzexit boom"), fresh("zzexit bad")
	Register(Verb{Name: ok, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { ran = append(ran, "one") })
		w.AtExit(func(World) { ran = append(ran, "two") })
		if len(ran) != 0 {
			t.Error("an exit function ran before the verb returned")
		}
		return Result{Exit: 1}
	}})
	Register(Verb{Name: boom, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { ran = append(ran, "after the panic") })
		panic("boom")
	}})
	Register(Verb{Name: bad, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { ran = append(ran, "still runs") })
		w.AtExit(func(World) { panic("the undoing broke") })
		return Result{}
	}})
	for _, c := range []struct {
		label, name string
		exit        int
		ran, errTxt string
	}{
		{"the verb returns: last added first, the exit is the verb's", ok, 1, "two,one", ""},
		{"the verb panics", boom, 2, "after the panic", "panic: boom"},
		{"an exit function panics: the others run, exit 2", bad, 2, "still runs", "panic at exit: the undoing broke"},
	} {
		ran = nil
		w, errb := handWorld()
		if got := RunProgram(w, "ai-dlc", strings.Fields(c.name)); got != c.exit {
			t.Errorf("%s: exit %d (stderr %q)", c.label, got, errb.String())
		}
		if got := strings.Join(ran, ","); got != c.ran {
			t.Errorf("%s: ran %q", c.label, got)
		}
		if !strings.Contains(errb.String(), c.errTxt) {
			t.Errorf("%s: stderr %q", c.label, errb.String())
		}
	}
	// A program that takes no verb: the same.
	prog := fresh("zzexit-program")
	ran = nil
	SetMain(prog, func(w World, args []string) int {
		w.AtExit(func(World) { ran = append(ran, "func") })
		return 1
	})
	w, _ := handWorld()
	if got := RunFunc(w, prog, nil); got != 1 || strings.Join(ran, ",") != "func" {
		t.Errorf("RunFunc: exit %d, ran %v", got, ran)
	}
}

func TestCallAndExitFunctions(t *testing.T) {
	ran := 0
	name := fresh("zzexit callee")
	Register(Verb{Name: name, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { ran++ })
		return Result{}
	}})
	// A World built by hand has no AtExit: Call gives it one, and runs what the verb added when it returns.
	w, _ := handWorld()
	if res := Call(w, name); res.Exit != 0 || ran != 1 {
		t.Errorf("a hand-built World: exit %d (%s), ran %d", res.Exit, res.PrintedErr, ran)
	}
	// What an exit function of the called verb prints is the call's, like the verb's own output.
	loud := fresh("zzexit loud")
	Register(Verb{Name: loud, Run: func(w World, args []string) Result {
		w.AtExit(func(x World) { fmt.Fprintln(x.Stdout, "bye") })
		return Result{}
	}})
	quiet, _ := handWorld()
	if res := Call(quiet, loud); string(res.Printed) != "bye\n" || quiet.Stdout.(*bytes.Buffer).Len() != 0 {
		t.Errorf("an exit function's output: Printed %q, on the program's output %q", res.Printed, quiet.Stdout.(*bytes.Buffer).String())
	}
	// A called verb whose exit function panics answers exit 2, and what it found still comes back.
	broken := fresh("zzexit broken")
	Register(Verb{Name: broken, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { panic("the callee's undoing broke") })
		return Result{Exit: 1, Findings: []Finding{{Rule: "R", Path: "p", Line: 1, Text: "found"}}, Values: map[string]string{"k": "v"}}
	}})
	hand, _ := handWorld()
	if res := Call(hand, broken); res.Exit != 2 || len(res.Findings) != 1 || res.Values["k"] != "v" ||
		!strings.Contains(string(res.PrintedErr), "the callee's undoing broke") {
		t.Errorf("a called verb whose exit function panics: exit %d, findings %v, values %v, stderr %q", res.Exit, res.Findings, res.Values, res.PrintedErr)
	}
	skipped := fresh("zzexit skipped")
	Register(Verb{Name: skipped, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { panic("broke") })
		return Result{Status: "SKIP", Reason: "nothing-to-check"}
	}})
	hand, _ = handWorld()
	if res := Call(hand, skipped); res.Exit != 2 || res.Status != "" || res.Reason != "" {
		t.Errorf("a called verb that said SKIP and whose exit function panics: exit %d, status %q, reason %q", res.Exit, res.Status, res.Reason)
	}
	// A World that has one: what the called verb added waits for the top verb's end.
	ran = 0
	e := NewExits()
	if res := Call(w.WithExits(e), name); res.Exit != 0 || ran != 0 {
		t.Errorf("a World with exit functions: exit %d, ran %d before the top verb ended", res.Exit, ran)
	}
	if e.Run(); ran != 1 {
		t.Errorf("ran %d after the top verb's end", ran)
	}
}

// A lock still held when the exit functions run is released by them; one already released is not touched
// again, even when another holder has the name by then.
func TestLockReleasedWithTheExitFunctions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the.lock")
	e := NewExits()
	lock := OSLockExits(os.Getpid(), OSAlive, e)
	if _, err := lock(LockSpec{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	e.Run()
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the lock was not released: %v", err)
	}
	unlock, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("the lock cannot be taken again after its release at exit: %v", err)
	}
	unlock()
	plantLock(t, dir, 4242) // another holder has the name now
	e.Run()
	if b, _ := os.ReadFile(filepath.Join(dir, lockPidFile)); string(b) != "4242\n" {
		t.Errorf("the exit functions removed a lock this process had already released: %q", b)
	}
	// Without an Exits nothing is released for the caller.
	dir2 := filepath.Join(t.TempDir(), "the.lock")
	if _, err := OSLock(os.Getpid(), OSAlive)(LockSpec{Dir: dir2}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir2); err != nil {
		t.Errorf("a lock with no Exits: %v", err)
	}
}

// ---- Cmd.Stdout and Cmd.Stderr ---------------------------------------------------------------------

func TestRunWritesWhereTheCmdSays(t *testing.T) {
	run := OSRun(t.TempDir())
	argv := []string{"sh", "-c", "echo to-out; echo to-err >&2"}
	var o, e bytes.Buffer
	for _, c := range []struct {
		label          string
		cmd            Cmd
		outBuf, errBuf string // what the writers got
		out, err       string // what Out holds
	}{
		{"neither set: all in Out", Cmd{Argv: argv}, "", "", "to-out\n", "to-err\n"},
		{"Stdout set: Out holds only the other", Cmd{Argv: argv, Stdout: &o}, "to-out\n", "", "", "to-err\n"},
		{"Stderr set", Cmd{Argv: argv, Stderr: &e}, "", "to-err\n", "to-out\n", ""},
		{"both set", Cmd{Argv: argv, Stdout: &o, Stderr: &e}, "to-out\n", "to-err\n", "", ""},
		{"both to one writer", Cmd{Argv: argv, Stdout: &o, Stderr: &o}, "to-out\nto-err\n", "", "", ""},
	} {
		o.Reset()
		e.Reset()
		res := run(c.cmd)
		if res.Err != nil || res.Exit != 0 {
			t.Fatalf("%s: %+v", c.label, res)
		}
		if o.String() != c.outBuf || e.String() != c.errBuf || string(res.Stdout) != c.out || string(res.Stderr) != c.err {
			t.Errorf("%s: writers %q %q, Out %q %q", c.label, o.String(), e.String(), res.Stdout, res.Stderr)
		}
	}
}

// ---- SameFile --------------------------------------------------------------------------------------

func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a", "same words")
	write("b", "same words")
	os.Symlink("a", filepath.Join(dir, "link-to-a"))
	os.Link(filepath.Join(dir, "a"), filepath.Join(dir, "hard-a"))
	os.Symlink("nowhere", filepath.Join(dir, "dangling"))
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	fsys := OSFS(dir)
	for _, c := range []struct {
		label, a, b string
		want        bool
	}{
		{"a name and itself", "a", "a", true},
		{"a link to the file", "a", "link-to-a", true},
		{"a second name of the file", "a", "hard-a", true},
		{"through a directory and back", "a", "sub/../a", true},
		{"an absolute and a relative name", filepath.Join(dir, "a"), "a", true},
		{"two files with the same words", "a", "b", false},
		{"a file and a directory", "a", "sub", false},
	} {
		got, err := fsys.SameFile(c.a, c.b)
		if err != nil || got != c.want {
			t.Errorf("%s: got %v, %v", c.label, got, err)
		}
	}
	for _, c := range [][2]string{{"a", "missing"}, {"missing", "a"}, {"a", "dangling"}} {
		if got, err := fsys.SameFile(c[0], c[1]); got || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v: want an error for a name that leads nowhere, got %v, %v", c, got, err)
		}
	}
}

// ---- the parent ------------------------------------------------------------------------------------

func TestRealWorldPpid(t *testing.T) {
	if w := RealWorld(); w.Ppid != os.Getppid() || w.Ppid == w.Pid || w.AtExit == nil {
		t.Errorf("Pid %d Ppid %d (the parent is %d)", w.Pid, w.Ppid, os.Getppid())
	}
}

// ---- a signal, in a real process -------------------------------------------------------------------

// signalChild is the test binary run as a program of ours: one verb that takes a lock, adds exit functions,
// and does what AI_DLC_SIGNAL_MODE says. It is started by TestSignal.
func signalChild(dir string) {
	note := func(name, text string) {
		f, _ := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		f.WriteString(text)
		f.Close()
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	mode := os.Getenv("AI_DLC_SIGNAL_MODE")
	// No verdict hangs on the grace being long enough for a command's trap to run on a busy machine: a
	// command that will stop when asked is given all the time it needs; only the one that never will is cut.
	termGraceNanos.Store(int64(time.Hour))
	if mode == "deaf" {
		termGraceNanos.Store(int64(200 * time.Millisecond))
	}
	Register(Verb{Name: "zzsignal run", Run: func(w World, args []string) Result {
		if _, err := w.Lock(LockSpec{Dir: filepath.Join(dir, "the.lock")}); err != nil {
			note("error", err.Error())
			return Result{Exit: 2}
		}
		note("ignored", fmt.Sprintf("HUP %v, INT %v", signal.Ignored(syscall.SIGHUP), signal.Ignored(syscall.SIGINT)))
		switch mode {
		case "between":
			// The verb is between two commands when the signal comes, again and again. Each command looks,
			// itself, for the mark the exit function leaves: one that finds it was started after the
			// undoing began.
			verb := routine.Self()
			w.AtExit(func(x World) {
				note("exit-started", "")
				routine.Until(func() bool { return exists("late-start") }, func() bool { return verb.Waits(routine.ForGood) })
				note("order", "the exit function ended; the lock is there: "+fmt.Sprint(exists("the.lock"))+"\n")
			})
			for i := 0; ; i++ {
				w.Run(Cmd{Argv: []string{"sh", "-c", `if [ -e "$1/exit-started" ]; then : > "$1/late-start"; fi`, "sh", dir}})
				if i == 2 {
					note("ready", "")
				}
				time.Sleep(time.Millisecond) // the verb's own work: no World in it
			}
		case "exiting":
			// The verb returns; the signal comes while its exit function's own command runs.
			w.AtExit(func(x World) {
				go func() { // tells the command that this program has taken the signal
					routine.Until(w.exits.stopped)
					note("stopping", "")
				}()
				note("ready", "")
				out := x.Run(Cmd{Argv: []string{"sh", "-c", `while [ ! -e "$1/stopping" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done; echo done`, "sh", dir}})
				note("order", "the exit function's command said "+strings.TrimSpace(string(out.Stdout))+"; the lock is there: "+fmt.Sprint(exists("the.lock"))+"\n")
			})
			return Result{}
		}
		w.AtExit(func(x World) { note("order", "first; the lock is there: "+fmt.Sprint(exists("the.lock"))+"\n") })
		w.AtExit(func(x World) {
			// Is anything of the verb's command left when the exit functions run?
			b, _ := os.ReadFile(filepath.Join(dir, "cmd.pid"))
			pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
			state, group := "stopped", "gone"
			if pid > 0 && syscall.Kill(pid, 0) == nil {
				state = "running"
			}
			if pid > 0 && syscall.Kill(-pid, 0) == nil {
				group = "there"
			}
			note("order", "second: the command is "+state+", its group "+group+"\n")
			// An exit function may start a command of its own and hear its answer.
			out := x.Run(Cmd{Argv: []string{"sh", "-c", "echo from-exit"}})
			note("order", "second: its own command said "+strings.TrimSpace(string(out.Stdout))+"\n")
		})
		// The command says when it was asked to stop; the deaf one cannot be asked.
		// Its child writes ready itself, after it has put TERM back to its default: a TERM that comes from
		// then on ends the child, where one that came earlier would find it still carrying the command's
		// trap. The child holds none of the command's pipes. The command itself does not sit in wait: a
		// TERM that came just before the shell got there would leave its trap unrun for as long as a child
		// lives. It runs one short command after another, and the trap runs between two of them.
		// What does not hear a TERM looks for the test's own process, $2, and ends when that is gone. Not for this program: one it left would
		// end with it, and pass for one it had stopped.
		script := `trap ': > "$1/cmd.term"; exit 0' TERM; echo $$ > "$1/cmd.pid"; (trap - TERM; : > "$1/ready"; exec sleep 600 </dev/null >/dev/null 2>&1) & while kill -0 $PPID 2>/dev/null; do sleep 0.1; done`
		switch mode {
		case "deaf":
			script = `trap '' TERM; echo $$ > "$1/cmd.pid"; (while kill -0 "$2" 2>/dev/null; do sleep 0.1; done) & : > "$1/ready"; wait`
		case "to-end": // the command has ended, and Run still reads what its child holds open
			script = `echo $$ > "$1/cmd.pid"; (while kill -0 $$ 2>/dev/null; do sleep 0.05; done; : > "$1/ready"; exec sleep 600) &`
		case "to-end-own": // and the child is in a group of its own, where no signal of Run's reaches it
			script = `set -m; echo $$ > "$1/cmd.pid"; (while kill -0 $$ 2>/dev/null; do sleep 0.05; done; : > "$1/ready"; while [ -d "$1" ] && kill -0 $PPID 2>/dev/null; do sleep 0.1; done) &`
		case "orphan": // the command stops when asked and leaves a child that does not, and that holds none of its pipes
			script = `(trap '' TERM; while kill -0 "$2"; do sleep 0.1; done) </dev/null >/dev/null 2>&1 & trap ': > "$1/cmd.term"; exit 0' TERM; echo $$ > "$1/cmd.pid"; : > "$1/ready"; while kill -0 $PPID 2>/dev/null; do sleep 0.1; done`
		}
		w.Run(Cmd{ToOutputEnd: strings.HasPrefix(mode, "to-end"), Argv: []string{"sh", "-c", script, "sh", dir, strconv.Itoa(os.Getppid())}})
		note("verb-continued", "the verb got control back\n")
		return Result{}
	}})
	os.Setenv("AI_DLC_PROJECT_ROOT", dir)
	// The process's own way in, the one Main takes: the World, the signals, the runner, the exit.
	os.Exit(runProcess("zzsignal", []string{"zzsignal", "run"}, RunProgram))
}

// signalSet makes INT, QUIT, TERM and HUP what a case of TestSignal asks for, whatever this process inherited (a
// caller started with & hands down an ignored INT), then becomes the program. A signal this process catches
// goes back to its default when the program is started over; one it ignores stays ignored.
func signalSet(ignore string) {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	switch ignore {
	case "HUP":
		signal.Ignore(syscall.SIGHUP)
	case "INT":
		signal.Ignore(syscall.SIGINT)
	case "TERM":
		signal.Ignore(syscall.SIGTERM)
	case "QUIT":
		signal.Ignore(syscall.SIGQUIT)
	}
	os.Unsetenv("AI_DLC_SIGNAL_SET")
	self, err := os.Executable()
	if err == nil {
		err = syscall.Exec(self, os.Args, os.Environ())
	}
	fmt.Fprintln(os.Stderr, "signalSet:", err)
	os.Exit(3)
}

// RunTests runs the tests of this program. The external test package sets it to basetest.RunShared, which removes its shared
// repositories after them: this package cannot import basetest, which imports it.
var RunTests = (*testing.M).Run

func TestMain(m *testing.M) {
	if os.Getenv("AI_DLC_SIGNAL_CHILD")+os.Getenv("AI_DLC_READER_CHILD")+os.Getenv("AI_DLC_GROUP_CHILD")+os.Getenv("AI_DLC_TERMINAL_CHILD") != "" {
		go endWithParent(os.Getppid())
	}
	if set := os.Getenv("AI_DLC_SIGNAL_SET"); set != "" {
		signalSet(set)
	}
	if dir := os.Getenv("AI_DLC_SIGNAL_CHILD"); dir != "" {
		signalChild(dir)
	}
	if dir := os.Getenv("AI_DLC_READER_CHILD"); dir != "" {
		readerChild(dir)
	}
	if dir := os.Getenv("AI_DLC_GROUP_CHILD"); dir != "" {
		groupChild(dir)
	}
	if dir := os.Getenv("AI_DLC_TERMINAL_CHILD"); dir != "" {
		terminalChild(dir)
	}
	// A caller under nohup, or one that started the tests with &, hands down an ignored HUP or INT, which every program
	// started here would inherit, so that rows which end a child by that signal hung or failed. With a handler here the
	// tests still drop the signal, and what they start has the default. It comes after the children above: some rows
	// ignore one on purpose.
	for _, s := range []os.Signal{syscall.SIGHUP, syscall.SIGINT} {
		if signal.Ignored(s) {
			signal.Notify(make(chan os.Signal, 1), s)
		}
	}
	leaveTerminal() // no verdict hangs on where the tests are run; a row about a terminal opens its own
	os.Exit(RunTests(m))
}

// endWithParent ends this program, which a test started, once the test's process is gone: a stop for silence ends a test without its
// clean-up, and what the test started must not stay.
func endWithParent(parent int) {
	for os.Getppid() == parent {
		time.Sleep(100 * time.Millisecond)
	}
	os.Exit(2)
}

// waitForFile returns once the file is there. No clock ends it: `release go-test` stops a package that is silent, and names the test that hangs.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Nothing here is judged on how fast it happened: every wait is for a file or for the program's end, and
// what is asserted afterwards was fixed, in a correct program, before the program ended. Nor on how the
// test itself was started: the program's four signals are set for each case.
func TestSignal(t *testing.T) {
	usual := "second: the command is stopped, its group gone\nsecond: its own command said from-exit\nfirst; the lock is there: true\n"
	for _, c := range []struct {
		name   string
		sig    syscall.Signal
		ignore string // the signal ignored when the program starts; "": none. It is sent first, then sig.
		mode   string
		exit   int
		order  string
		asked  string // "yes": the command was asked to stop; "no": it could not be; "": no such command
	}{
		{"INT", syscall.SIGINT, "", "", 130, usual, "yes"},
		{"TERM", syscall.SIGTERM, "", "", 143, usual, "yes"},
		{"HUP", syscall.SIGHUP, "", "", 129, usual, "yes"},
		{"QUIT", syscall.SIGQUIT, "", "", 131, usual, "yes"},
		{"HUP ignored when the program started, then TERM", syscall.SIGTERM, "HUP", "", 143, usual, "yes"},
		{"INT ignored when the program started, then TERM", syscall.SIGTERM, "INT", "", 143, usual, "yes"},
		{"TERM ignored when the program started is taken all the same", syscall.SIGTERM, "TERM", "", 143, usual, "yes"},
		{"QUIT ignored when the program started is taken all the same", syscall.SIGQUIT, "QUIT", "", 131, usual, "yes"},
		{"a command that ignores TERM is killed", syscall.SIGTERM, "", "deaf", 143, usual, "no"},
		{"a child the command left is killed with it", syscall.SIGTERM, "", "orphan", 143, usual, "yes"},
		{"INT while Run reads on after the command's end", syscall.SIGINT, "", "to-end", 130, usual, "no"},
		{"INT while Run reads on what a child in another group holds", syscall.SIGINT, "", "to-end-own", 130, usual, "no"},
		{"a verb between two commands starts none after the signal", syscall.SIGTERM, "", "between", 143,
			"the exit function ended; the lock is there: true\n", ""},
		{"a signal while an exit function's command runs, the verb having returned", syscall.SIGTERM, "", "exiting", 143,
			"the exit function's command said done; the lock is there: true\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Dir = dir
			set := "none"
			if c.ignore != "" {
				set = c.ignore
			}
			cmd.Env = append(os.Environ(), "AI_DLC_SIGNAL_CHILD="+dir, "AI_DLC_SIGNAL_SET="+set)
			if c.mode != "" {
				cmd.Env = append(cmd.Env, "AI_DLC_SIGNAL_MODE="+c.mode)
			}
			var errb bytes.Buffer
			cmd.Stderr = &errb
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			read := func(name string) string {
				b, _ := os.ReadFile(filepath.Join(dir, name))
				return string(b)
			}
			t.Cleanup(func() {
				cmd.Process.Kill()
				if pid, _ := strconv.Atoi(strings.TrimSpace(read("cmd.pid"))); pid > 0 {
					syscall.Kill(-pid, syscall.SIGKILL)
				}
			})
			waitForFile(t, filepath.Join(dir, "ready"))
			switch c.ignore {
			case "HUP", "INT":
				// An ignored signal is dropped by the system: the program is still there for the TERM. That the
				// program had not taken it is what it wrote itself, below: no time has to pass for that.
				first := map[string]syscall.Signal{"HUP": syscall.SIGHUP, "INT": syscall.SIGINT}[c.ignore]
				cmd.Process.Signal(first)
			}
			cmd.Process.Signal(c.sig)
			err := <-exited
			var ee *exec.ExitError
			if !errors.As(err, &ee) || ee.ExitCode() != c.exit {
				t.Errorf("exit: %v, want %d (stderr %q)", err, c.exit, errb.String())
			}
			if got, want := read("ignored"), fmt.Sprintf("HUP %v, INT %v", c.ignore == "HUP", c.ignore == "INT"); got != want {
				t.Errorf("what the program still ignored while the verb ran: %q, want %q", got, want)
			}
			if got := read("order"); got != c.order {
				t.Errorf("the exit functions: %q, want %q", got, c.order)
			}
			if _, err := os.Stat(filepath.Join(dir, "the.lock")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the lock was left: %v", err)
			}
			// The command was asked to stop (TERM), not only killed; the deaf one never heard.
			if _, err := os.Stat(filepath.Join(dir, "cmd.term")); c.asked != "" && (err == nil) != (c.asked == "yes") {
				t.Errorf("the command was asked to stop: %v", err == nil)
			}
			if got := read("verb-continued"); got != "" {
				t.Errorf("after the signal: %q", got)
			}
			if _, err := os.Stat(filepath.Join(dir, "late-start")); err == nil {
				t.Error("the verb started a command after the exit functions had begun")
			}
			if c.asked != "" {
				pid, _ := strconv.Atoi(strings.TrimSpace(read("cmd.pid")))
				if pid <= 0 {
					t.Fatal("the command never wrote its pid")
				}
				// The whole group is gone when the program ends, a child the command left included.
				if syscall.Kill(-pid, 0) == nil {
					t.Errorf("the command's group %d outlived the program", pid)
				}
			}
			if got := read("error"); got != "" {
				t.Errorf("the verb: %s", got)
			}
		})
	}
}

// realSides is a verb's World with real commands and locks under dir, and its Exits.
func realSides(dir string) (World, *Exits, *bytes.Buffer) {
	e := NewExits()
	var errb bytes.Buffer
	w := World{
		Root: dir, Cwd: dir, Pid: os.Getpid(),
		Run:    OSRunExits(dir, os.Environ, e),
		Lock:   OSLockExits(os.Getpid(), OSAlive, e),
		Sleep:  time.Sleep,
		Stdout: &bytes.Buffer{}, Stderr: &errb,
	}
	return w.WithExits(e), e, &errb
}

// Before a signal the verb's side goes on at once. After one it stops for good wherever it would go on: no
// command of its starts, a command that was running does not answer, no lock is taken, no sleep ends, and
// its return is not the process's exit; and the exit function's own World still works.
func TestVerbSideStopsAfterASignal(t *testing.T) {
	dir := t.TempDir()
	w, e, _ := realSides(dir)
	// With no signal the verb's side goes on: were it held here, the test would not get past these lines.
	e.hold()
	atExit(w, "t")
	w.Sleep(0)
	if out := w.Run(Cmd{Argv: []string{"sh", "-c", "echo before"}}); string(out.Stdout) != "before\n" {
		t.Fatalf("before a signal: %+v", out)
	}
	// A command of the verb's is running when the signal comes.
	answered := make(chan Out, 1)
	go func() { answered <- w.Run(Cmd{Argv: []string{"sleep", "600"}}) }()
	for {
		if groups, _ := e.waiting(); len(groups) == 1 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	var said string
	lockDir := filepath.Join(dir, "exit.lock")
	w.AtExit(func(x World) {
		out := x.Run(Cmd{Argv: []string{"sh", "-c", "echo from the exit function"}})
		said = string(out.Stdout)
		x.Sleep(time.Millisecond)
		unlock, err := x.Lock(LockSpec{Dir: lockDir})
		if err != nil {
			said += "lock: " + err.Error()
			return
		}
		unlock()
	})
	if got := EndOnSignal(w, "t", 15); got != 143 {
		t.Fatalf("EndOnSignal: %d", got)
	}
	if said != "from the exit function\n" {
		t.Errorf("the exit function's own World: %q", said)
	}
	if groups, _ := e.waiting(); len(groups) != 0 {
		t.Errorf("commands still counted as running: %v", groups)
	}
	select {
	case out := <-answered:
		t.Errorf("the verb heard how its command ended: %+v", out)
	default:
	}
	mark := filepath.Join(dir, "started-after")
	for label, f := range map[string]func(){
		"Run":         func() { w.Run(Cmd{Argv: []string{"sh", "-c", `: > "$1"`, "sh", mark}}) },
		"Lock":        func() { w.Lock(LockSpec{Dir: filepath.Join(dir, "verb.lock")}) },
		"Sleep":       func() { w.Sleep(0) },
		"the return":  func() { atExit(w, "t") },
		"hold itself": e.hold,
	} {
		if !routine.Stops(f) {
			t.Errorf("after a signal, %s went on", label)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("after a signal the verb's World started a command")
	}
	if _, err := os.Stat(filepath.Join(dir, "verb.lock")); err == nil {
		t.Error("after a signal the verb's World took a lock")
	}
	if _, first := e.stop(); first {
		t.Error("a second signal was taken for the first")
	}
	var nobody *Exits
	nobody.hold() // a World with no Exits is never held
}

// A signal that lands while a command is being started either sees it or comes first: the command is never
// left running unseen. environ is called by Run before the command starts, which is where the signal lands.
func TestSignalWhileACommandStarts(t *testing.T) {
	dir := t.TempDir()
	e := NewExits()
	mark := filepath.Join(dir, "ran")
	seen := make(chan []int, 1)
	run := OSRunExits(dir, func() []string {
		groups, _ := e.stop()
		seen <- groups
		return os.Environ()
	}, e)
	if !routine.Stops(func() { run(Cmd{Argv: []string{"sh", "-c", `: > "$1"`, "sh", mark}}) }) {
		t.Error("the call returned")
	}
	groups := <-seen
	if _, err := os.Stat(mark); err == nil || len(groups) != 0 {
		t.Errorf("a command started as the signal landed, unseen by it (ran: %v, groups the signal saw: %v)", err == nil, groups)
	}
}

// An exit function is handed a World and must use it. One that uses the verb's World instead panics when
// the verb has returned, which the runner reports: a test of the verb fails, where after a signal the
// process would wait for ever.
func TestExitFunctionAndTheVerbsWorld(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "the.lock")
	var said string
	var lockThere bool
	good, bad := fresh("zzworld good"), fresh("zzworld bad")
	Register(Verb{Name: good, Run: func(w World, args []string) Result {
		if _, err := w.Lock(LockSpec{Dir: lockDir}); err != nil {
			return Refuse(w, "%v", err)
		}
		w.AtExit(func(x World) {
			said = string(x.Run(Cmd{Argv: []string{"sh", "-c", "echo handed"}}).Stdout)
			_, err := os.Stat(lockDir)
			lockThere = err == nil
			if _, err := x.Lock(LockSpec{Dir: lockDir}); err == nil || !strings.Contains(err.Error(), "already holds") {
				said += fmt.Sprintf("the verb's lock, asked for again: %v", err)
			}
		})
		return Result{}
	}})
	Register(Verb{Name: bad, Run: func(w World, args []string) Result {
		w.AtExit(func(World) { said = string(w.Run(Cmd{Argv: []string{"sh", "-c", "echo the verb's"}}).Stdout) })
		return Result{}
	}})
	w, _, errb := realSides(dir)
	if exit := RunProgram(w, "ai-dlc", strings.Fields(good)); exit != 0 || said != "handed\n" || !lockThere {
		t.Errorf("the handed World: exit %d, said %q, the verb's lock there while the function ran: %v (stderr %q)", exit, said, lockThere, errb.String())
	}
	if _, err := os.Stat(lockDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the lock was not released after the exit functions: %v", err)
	}
	said = ""
	w, _, errb = realSides(dir)
	if exit := RunProgram(w, "ai-dlc", strings.Fields(bad)); exit != 2 || said != "" || !strings.Contains(errb.String(), "panic at exit: "+errVerbWorld) {
		t.Errorf("the verb's World in an exit function: exit %d, said %q, stderr %q", exit, said, errb.String())
	}
	// The same for the verb's Lock and Sleep.
	for _, use := range []struct {
		label string
		f     func(w World)
	}{
		{"Lock", func(w World) { w.Lock(LockSpec{Dir: filepath.Join(dir, "other.lock")}) }},
		{"Sleep", func(w World) { w.Sleep(0) }},
	} {
		name := fresh("zzworld " + strings.ToLower(use.label))
		Register(Verb{Name: name, Run: func(w World, args []string) Result {
			w.AtExit(func(World) { use.f(w) })
			return Result{}
		}})
		w, _, errb = realSides(dir)
		if exit := RunProgram(w, "ai-dlc", strings.Fields(name)); exit != 2 || !strings.Contains(errb.String(), "panic at exit: "+errVerbWorld) {
			t.Errorf("the verb's %s in an exit function: exit %d, stderr %q", use.label, exit, errb.String())
		}
	}
	// The verb's World works again for the next verb: the refusal lasts only while a function runs.
	if out := w.Run(Cmd{Argv: []string{"sh", "-c", "echo next"}}); string(out.Stdout) != "next\n" {
		t.Errorf("after the exit functions: %+v", out)
	}
}

// The file breakers take turns on is removed by the breaker that holds it. One that was waiting for it then
// holds a file the name no longer leads to: it must start over on the name, behind whoever holds it now.
func TestGateRemovedWhileABreakerWaits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "the.lock.break")
	first := openGate(path)
	if first == nil {
		t.Fatal("no gate")
	}
	got, waiter := make(chan *os.File, 1), make(chan routine.ID, 1)
	go func() { waiter <- routine.Self(); got <- openGate(path) }()
	id := <-waiter
	// It has the first breaker's file open, and waits behind it.
	routine.Until(func() bool { return id.In("syscall.Flock") }, func() bool { return len(got) == 1 })
	if len(got) == 1 {
		t.Fatal("the second breaker did not wait for the first")
	}
	os.Remove(path)         // the first breaker is done: it removes the name while still holding it
	third := openGate(path) // a new breaker makes the name anew and holds it
	if third == nil {
		t.Fatal("no gate for the third breaker")
	}
	first.Close()
	third.Close()
	g := <-got
	if g == nil {
		t.Fatal("the waiting breaker never got the gate")
	}
	defer g.Close()
	mine, err1 := g.Stat()
	named, err2 := os.Stat(path)
	if err1 != nil || err2 != nil || !os.SameFile(mine, named) {
		t.Errorf("the waiting breaker went ahead on the removed file, which the breaker that holds the name does not see (%v, %v)", err1, err2)
	}
}

// ---- the group word --------------------------------------------------------------------------------

type groupFixture struct {
	saw   map[string]string // what each verb read on its standard input
	order []string
}

func TestRunnerGroupWord(t *testing.T) {
	// Before any verb is in the group, `check` is a word that starts no verb.
	w, errb := handWorld()
	if got := RunProgram(w, "ai-dlc-release", []string{GroupWord}); got != 2 || !strings.Contains(errb.String(), "no verb starts `check`") {
		t.Fatalf("no verb in the group: exit %d, stderr %q", got, errb.String())
	}
	var listing bytes.Buffer
	if RunProgram(World{Root: "/nowhere", Stdout: &listing, Stderr: &listing}, "ai-dlc-release", []string{VerbsWord}); strings.Contains("\n"+listing.String(), "\n"+GroupWord+"\n") {
		t.Errorf("`verbs` lists the group word with no verb in the group: %q", listing.String())
	}
	fx := &groupFixture{saw: map[string]string{}}
	stem := fresh("zzgroup")
	add := func(name, group string, res Result, boom bool) {
		Register(Verb{Name: name, Group: group, Run: func(w World, args []string) Result {
			b := make([]byte, 0, 64)
			buf := make([]byte, 5) // short reads: the whole input must still arrive
			for {
				n, err := w.Stdin.Read(buf)
				b = append(b, buf[:n]...)
				if err != nil {
					break
				}
			}
			fx.saw[name] = string(b) + fmt.Sprint(args)
			fx.order = append(fx.order, name)
			if boom {
				panic("boom")
			}
			return res
		}})
	}
	add(stem+" b-pass", GroupReleasePush, Result{}, false)
	add(stem+" a-finds", GroupReleasePush, Result{Exit: 1, Findings: []Finding{{Rule: "RA", Path: "p", Line: 1, Text: "wrong"}}}, false)
	add(stem+" c-outside", "", Result{Exit: 2}, false)
	add(stem+" d-skips", GroupReleasePush, Result{Status: "SKIP", Reason: "nothing-pushed"}, false)
	t.Cleanup(func() { // take them out again: other tests count on an empty group
		regMu.Lock()
		for _, n := range []string{" b-pass", " a-finds", " c-outside", " d-skips", " e-panics"} {
			delete(verbs, stem+n)
		}
		regMu.Unlock()
	})
	const pushed = "refs/heads/x 1111 refs/heads/x 0000\nrefs/heads/y 2222 refs/heads/y 0000\n"
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		fx.saw, fx.order = map[string]string{}, nil
		w := World{Root: "/nowhere", Stdin: strings.NewReader(pushed), Stdout: &out, Stderr: &errb}
		return RunProgram(w, "ai-dlc-release", args), out.String(), errb.String()
	}
	if _, out, _ := run(VerbsWord); !strings.Contains("\n"+out, "\n"+GroupWord+"\n") {
		t.Errorf("`verbs` does not list the group word once a verb is in the group: %q", out)
	}
	exit, out, _ := run(GroupWord)
	if exit != 1 {
		t.Errorf("the highest exit among the group is 1, got %d", exit)
	}
	if got := strings.Join(fx.order, ","); got != stem+" a-finds,"+stem+" b-pass,"+stem+" d-skips" {
		t.Errorf("ran, in order: %s", got)
	}
	for _, n := range fx.order {
		if fx.saw[n] != pushed+"[]" {
			t.Errorf("%s read %q with its arguments", n, fx.saw[n])
		}
	}
	if out != "RA: p:1: wrong\nSKIP nothing-pushed\n" {
		t.Errorf("printed %q", out)
	}
	// A verb outside the group still runs by its name, and more words after `check` are a verb's name.
	if exit, _, _ := run(strings.Fields(stem + " c-outside")...); exit != 2 || len(fx.order) != 1 {
		t.Errorf("a verb outside the group by its own name: exit %d, ran %v", exit, fx.order)
	}
	if exit, _, errTxt := run(GroupWord, "more"); exit != 2 || len(fx.order) != 0 || !strings.Contains(errTxt, "no verb starts") {
		t.Errorf("`check more`: exit %d, ran %v, stderr %q", exit, fx.order, errTxt)
	}
	// One that panics is exit 2, and the ones after it still run.
	add(stem+" b-panics-early", GroupReleasePush, Result{}, true)
	defer func() { regMu.Lock(); delete(verbs, stem+" b-panics-early"); regMu.Unlock() }()
	exit, _, errTxt := run(GroupWord)
	if exit != 2 || !strings.Contains(errTxt, "b-panics-early: panic: boom") || len(fx.order) != 4 {
		t.Errorf("a panic in the group: exit %d, ran %v, stderr %q", exit, fx.order, errTxt)
	}
	// No root: refused before any verb runs.
	var out2, err2 bytes.Buffer
	fx.order = nil
	if got := RunProgram(World{Stdout: &out2, Stderr: &err2}, "ai-dlc-release", []string{GroupWord}); got != 2 || len(fx.order) != 0 {
		t.Errorf("no root: exit %d, ran %v", got, fx.order)
	}
	// The word alone is no verb's name, and a group has one name.
	nop := func(w World, args []string) Result { return Result{} }
	if !didPanic(func() { Register(Verb{Name: GroupWord, Run: nop}) }) {
		t.Error("a verb named `check` alone was registered")
	}
	if !didPanic(func() { Register(Verb{Name: fresh("zzgroup-bad"), Group: "release", Run: nop}) }) {
		t.Error("a verb in a group that does not exist was registered")
	}
}

// Each verb of the group is undone when it returns: what it gave AtExit has run and a lock it left held is
// free before the next verb starts.
func TestGroupVerbsAreUndoneOneByOne(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "the.lock")
	var seen []string
	saved := verbs
	regMu.Lock()
	verbs = map[string]Verb{}
	regMu.Unlock()
	t.Cleanup(func() {
		regMu.Lock()
		verbs = saved
		regMu.Unlock()
	})
	for _, n := range []string{"zzundo a", "zzundo b"} {
		Register(Verb{Name: n, Group: GroupReleasePush, Run: func(w World, args []string) Result {
			if _, err := w.Lock(LockSpec{Dir: lockDir}); err != nil {
				return Refuse(w, "%v", err)
			}
			seen = append(seen, n+" runs")
			w.AtExit(func(World) { seen = append(seen, n+" undone") })
			return Result{}
		}})
	}
	w, _, errb := realSides(dir)
	w.Stdin = strings.NewReader("")
	exit := RunProgram(w, "ai-dlc-release", []string{GroupWord})
	if got := strings.Join(seen, ", "); exit != 0 || got != "zzundo a runs, zzundo a undone, zzundo b runs, zzundo b undone" {
		t.Errorf("exit %d, %s (stderr %q)", exit, got, errb.String())
	}
}

func TestVerbsLinesAndTheGroupWord(t *testing.T) {
	names := []string{"check escalation-resolution", "paths core", "version"}
	if got := strings.Join(verbsLines(names, false), "|"); got != "check escalation-resolution|paths core|version" {
		t.Errorf("no verb in the group: %s", got)
	}
	if got := strings.Join(verbsLines(names, true), "|"); got != "check|check escalation-resolution|paths core|version" {
		t.Errorf("with the group: %s", got)
	}
	if got := strings.Join(verbsLines([]string{"audit"}, true), "|"); got != "audit|check" {
		t.Errorf("the word after every name: %s", got)
	}
	// What a reader of that list is told: the word alone is a command only where it is listed, and listing
	// it does not hide a verb whose name starts with it.
	listed := verbsLines(names, true)
	for _, c := range []struct {
		label string
		names []string
		words string
		want  bool
	}{
		{"the word alone, listed", listed, "check", true},
		{"the word alone, not listed", names, "check", false},
		{"a verb whose name starts with the word, where the word is listed", listed, "check escalation-resolution accepted", true},
		{"the word and something that is no verb", listed, "check nothing", false},
		{"another verb", listed, "paths core x", true},
	} {
		if got := StartsWithVerb(c.names, strings.Fields(c.words)); got != c.want {
			t.Errorf("%s: got %v", c.label, got)
		}
	}
}

// The verb waits for a lock another process holds when the signal comes; the holder then lets go. The verb's
// side must not take the lock: the undoing is over and nothing would release it.
func TestVerbWaitingForALockWhenTheSignalComes(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "the.lock")
	plantLock(t, lockDir, 4242)
	e := NewExits()
	looked := make(chan struct{}, 1000)
	alive := func(pid int) (time.Time, bool) {
		if pid == 4242 {
			select {
			case looked <- struct{}{}:
			default:
			}
			return time.Time{}, true // the holder is alive
		}
		return OSAlive(pid)
	}
	lock := OSLockExits(os.Getpid(), alive, e)
	w := World{Root: dir, Lock: lock, Stderr: &bytes.Buffer{}}.WithExits(e)
	verb, ended := make(chan routine.ID, 1), make(chan struct{})
	go func() {
		defer close(ended)
		verb <- routine.Self()
		w.Lock(LockSpec{Dir: lockDir, Wait: time.Hour})
	}()
	<-looked // the verb is waiting
	// An exit function asks for the same lock at once, while the verb's wait has not yet noticed the
	// signal: the lock is another process's, not this one's, and the answer must say so.
	var asked error
	w.AtExit(func(x World) { _, asked = x.Lock(LockSpec{Dir: lockDir}) })
	defer func() {
		if asked == nil || !strings.Contains(asked.Error(), "held by pid 4242") {
			t.Errorf("an exit function asking for a lock its verb only waited for: %v", asked)
		}
	}()
	if exit := EndOnSignal(w, "t", 15); exit != 143 {
		t.Fatalf("EndOnSignal: %d", exit)
	}
	if err := os.RemoveAll(lockDir); err != nil {
		t.Fatal(err)
	}
	if !(<-verb).StopsBefore(ended) {
		t.Error("the verb's Lock returned after the signal")
	}
	if _, err := os.Stat(lockDir); err == nil {
		t.Error("the verb's side took the lock after the undoing was over")
	}
	// The exit side can take it: the verb's wait did not leave the name marked as held.
	side := e.side
	unlock, err := side.Lock(LockSpec{Dir: lockDir})
	if err != nil {
		t.Fatalf("the exit side: %v", err)
	}
	unlock()
}

// A lock's mkdir and the note that undoes it are one step: an undoing that starts between the two waits for
// the note, and releases the lock.
func TestLockMkdirAndItsNoteAreOneStep(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "the.lock")
	e := NewExits()
	done := make(chan struct{})
	lockMadePause = func() {
		undoing := make(chan routine.ID, 1)
		go func() {
			undoing <- routine.Self()
			e.Run()
			close(done)
		}()
		(<-undoing).WaitsBefore(routine.RWMutex, done) // an undoing that does not wait finishes here
	}
	defer func() { lockMadePause = func() {} }()
	if _, err := OSLockExits(os.Getpid(), OSAlive, e)(LockSpec{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	<-done
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the undoing ran between the mkdir and its note, and left the lock: %v", err)
	}
}

// A sleep the verb is in when the signal comes does not end.
func TestSleepDoesNotEndAfterASignal(t *testing.T) {
	e := NewExits()
	gate := make(chan struct{})
	w := World{Sleep: func(time.Duration) { <-gate }, Stderr: &bytes.Buffer{}}.WithExits(e)
	verb, ended := make(chan routine.ID, 1), make(chan struct{})
	go func() {
		defer close(ended)
		verb <- routine.Self()
		w.Sleep(time.Second)
	}()
	e.stop()
	close(gate) // the real sleep is over
	if !(<-verb).StopsBefore(ended) {
		t.Error("the verb's sleep ended after the signal")
	}
}

// The verb's own release of a lock does nothing once a signal has come: the lock stays until the exit
// functions have run, whatever a verb still running between two commands does.
func TestVerbsUnlockAfterASignal(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "the.lock")
	w, e, _ := realSides(dir)
	unlock, err := w.Lock(LockSpec{Dir: lockDir})
	if err != nil {
		t.Fatal(err)
	}
	e.stop()
	unlock()
	if _, err := os.Stat(lockDir); err != nil {
		t.Errorf("the verb dropped its lock after the signal, under the exit functions: %v", err)
	}
	e.Run()
	if _, err := os.Stat(lockDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the undoing did not release the lock: %v", err)
	}
	// With no signal the verb's release releases.
	w, _, _ = realSides(dir)
	if unlock, err = w.Lock(LockSpec{Dir: lockDir}); err != nil {
		t.Fatal(err)
	}
	unlock()
	if _, err := os.Stat(lockDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("with no signal the verb's release left the lock: %v", err)
	}
}

// A command that has been waited for stays listed, once a signal has come, until what is left of its group
// is gone: the signal's side never finds the list empty too early.
func TestFinishKeepsTheGroupListedAfterASignal(t *testing.T) {
	e := NewExits()
	begin := func(pgid int) func() (int, error) { return func() (int, error) { return pgid, nil } }
	e.start(begin(111))
	if e.finish(111) {
		t.Error("with no signal, finish reported one")
	}
	if groups, _ := e.waiting(); len(groups) != 0 {
		t.Errorf("with no signal, finish left the group listed: %v", groups)
	}
	e.start(begin(222))
	e.stop()
	if !e.finish(222) {
		t.Error("after a signal, finish did not report it")
	}
	groups, idle := e.waiting()
	if len(groups) != 1 || groups[0] != 222 {
		t.Fatalf("after a signal, finish took the group out before it was gone: %v", groups)
	}
	e.ended(222)
	select {
	case <-idle:
	default:
		t.Error("ended did not say that nothing is running")
	}
}

// Locks are released the last taken first, after the functions.
func TestExitsReleaseOrder(t *testing.T) {
	e := NewExits()
	var order []string
	e.addLock(func() { order = append(order, "lock a") })
	e.AtExit(func(World) { order = append(order, "function") })
	e.addLock(func() { order = append(order, "lock b") })
	e.Run()
	if got := strings.Join(order, ", "); got != "function, lock b, lock a" {
		t.Errorf("order: %s", got)
	}
}

// A lock an exit function takes and leaves held is released with the rest; what an exit function panics
// with on the signal's path is printed.
func TestExitFunctionsOwnLockAndPanicOnASignal(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "taken-at-exit.lock")
	w, _, errb := realSides(dir)
	var took error
	w.AtExit(func(x World) { _, took = x.Lock(LockSpec{Dir: lockDir}) })
	w.AtExit(func(World) { panic("the undoing broke") })
	if exit := EndOnSignal(w, "prog", 2); exit != 130 {
		t.Errorf("exit %d", exit)
	}
	if took != nil {
		t.Fatalf("the exit function's lock: %v", took)
	}
	if _, err := os.Stat(lockDir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a lock an exit function left held was not released: %v", err)
	}
	if !strings.Contains(errb.String(), "prog: panic at exit: the undoing broke") {
		t.Errorf("stderr: %q", errb.String())
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("the pipe broke") }

// The group word: a verb whose exit function panics answers exit 2 and its findings are still printed; a
// signal that comes while one verb is undone keeps the next from starting; standard input that cannot be
// read is a refusal, and no verb runs on part of it.
func TestGroupWordEdges(t *testing.T) {
	dir := t.TempDir()
	saved := verbs
	regMu.Lock()
	verbs = map[string]Verb{}
	regMu.Unlock()
	t.Cleanup(func() {
		regMu.Lock()
		verbs = saved
		regMu.Unlock()
	})
	var mu sync.Mutex // the last run below never returns: its goroutine is still there when the test reads
	var ran []string
	var e *Exits
	signalInA := false
	signalTaken := make(chan struct{})
	note := func(name string) {
		mu.Lock()
		ran = append(ran, name)
		mu.Unlock()
	}
	names := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(ran, ",")
	}
	reset := func(signal bool) {
		mu.Lock()
		ran, signalInA = nil, signal
		mu.Unlock()
	}
	Register(Verb{Name: "zzedge a", Group: GroupReleasePush, Run: func(w World, args []string) Result {
		note("a")
		w.AtExit(func(World) {
			mu.Lock()
			signal, exits := signalInA, e
			mu.Unlock()
			if signal {
				exits.stop() // the signal lands while a is undone
				close(signalTaken)
				return
			}
			panic("a's undoing broke")
		})
		return Result{Exit: 1, Findings: []Finding{{Rule: "R", Path: "p", Line: 1, Text: "a real finding"}}}
	}})
	Register(Verb{Name: "zzedge b", Group: GroupReleasePush, Run: func(w World, args []string) Result {
		note("b")
		return Result{}
	}})
	// c says SKIP and its undoing breaks: the exit is 2, and no SKIP line stands beside it.
	Register(Verb{Name: "zzedge c", Group: GroupReleasePush, Run: func(w World, args []string) Result {
		note("c")
		w.AtExit(func(World) { panic("c's undoing broke") })
		return Result{Status: "SKIP", Reason: "nothing-to-check"}
	}})
	var w World
	var errb *bytes.Buffer
	w, e, errb = realSides(dir)
	out := w.Stdout.(*bytes.Buffer)
	w.Stdin = strings.NewReader("")
	if exit := RunProgram(w, "ai-dlc-release", []string{GroupWord}); exit != 2 || names() != "a,b,c" || strings.Contains(out.String(), "SKIP") ||
		!strings.Contains(out.String(), "R: p:1: a real finding") || !strings.Contains(errb.String(), "panic at exit: a's undoing broke") {
		t.Errorf("an exit function that panics: exit %d, ran %s, stdout %q, stderr %q", exit, names(), out.String(), errb.String())
	}
	reset(false)
	w, e, errb = realSides(dir)
	w.Stdin = brokenReader{}
	if exit := RunProgram(w, "ai-dlc-release", []string{GroupWord}); exit != 2 || names() != "" || !strings.Contains(errb.String(), "the pipe broke") {
		t.Errorf("standard input that cannot be read: exit %d, ran %s, stderr %q", exit, names(), errb.String())
	}
	reset(true)
	held, signalled, _ := realSides(dir)
	mu.Lock()
	e = signalled
	mu.Unlock()
	held.Stdin = strings.NewReader("")
	runner, returned := make(chan routine.ID, 1), make(chan struct{})
	go func() {
		defer close(returned)
		runner <- routine.Self()
		RunProgram(held, "ai-dlc-release", []string{GroupWord})
	}()
	<-signalTaken // a ran and its undoing took the signal: from here on b must not start
	if !(<-runner).StopsBefore(returned) {
		t.Error("after a signal the group's runner returned")
	}
	if names() != "a" {
		t.Errorf("after a signal during a's undoing, ran %s", names())
	}
}

// The verb's release of a lock is one step against the undoing: an undoing that starts in the middle of it
// waits, and no exit function runs while the verb is still dropping the lock.
func TestVerbsUnlockIsOneStep(t *testing.T) {
	dir := t.TempDir()
	w, e, _ := realSides(dir)
	unlock, err := w.Lock(LockSpec{Dir: filepath.Join(dir, "the.lock")})
	if err != nil {
		t.Fatal(err)
	}
	var dropping, ranInside atomic.Bool
	w.AtExit(func(World) { ranInside.Store(dropping.Load()) })
	done := make(chan struct{})
	lockDropPause = func() {
		dropping.Store(true)
		undoing := make(chan routine.ID, 1)
		go func() {
			undoing <- routine.Self()
			e.Run()
			close(done)
		}()
		(<-undoing).WaitsBefore(routine.RWMutex, done) // an undoing that does not wait runs its function here
		dropping.Store(false)
	}
	defer func() { lockDropPause = func() {} }()
	unlock()
	<-done
	if ranInside.Load() {
		t.Error("an exit function ran while the verb was dropping its lock")
	}
}

// A signal that comes while the verb waits for a lock another process holds: the verb does not hear that
// its wait ran out. alive is asked about the holder between the failed mkdir and the look at the deadline,
// which is where the signal lands here.
func TestVerbsLockDoesNotAnswerAfterASignal(t *testing.T) {
	dir := t.TempDir()
	lockDir := filepath.Join(dir, "the.lock")
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, lockPidFile), []byte("4242\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := NewExits()
	alive := func(pid int) (time.Time, bool) {
		if pid == 4242 {
			e.stop()
		}
		return time.Time{}, true
	}
	if !routine.Stops(func() { osLock(os.Getpid(), alive, e, newLockSet(), true)(LockSpec{Dir: lockDir}) }) {
		t.Error("after a signal the verb's Lock answered")
	}
}

// One process asks once for a name: a second ask while the first still waits is refused at once, for a
// verb's side and for a World with no exit functions alike; and a name whose take failed is free again.
func TestLockSecondAskAndAFailedTake(t *testing.T) {
	for _, kind := range []string{"a verb's side", "no exit functions"} {
		dir := t.TempDir()
		lockDir := filepath.Join(dir, "the.lock")
		if err := os.MkdirAll(lockDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lockDir, lockPidFile), []byte("4242\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		waiting := make(chan struct{})
		var once sync.Once
		alive := func(pid int) (time.Time, bool) {
			if pid == 4242 {
				once.Do(func() { close(waiting) }) // the first ask found the name taken, and waits
			}
			return time.Time{}, true
		}
		lock := osLock(os.Getpid(), alive, nil, newLockSet(), false)
		if kind == "a verb's side" {
			lock = osLock(os.Getpid(), alive, NewExits(), newLockSet(), true)
		}
		first := make(chan error, 1)
		go func() {
			unlock, err := lock(LockSpec{Dir: lockDir, Wait: time.Hour})
			if err == nil {
				unlock()
			}
			first <- err
		}()
		<-waiting
		if _, err := lock(LockSpec{Dir: lockDir, Wait: time.Hour}); err == nil || !strings.Contains(err.Error(), "already holds it") {
			t.Errorf("%s: a second ask while the first waits: %v", kind, err)
		}
		os.RemoveAll(lockDir) // the other holder is done: the first ask gets the lock
		if err := <-first; err != nil {
			t.Errorf("%s: the first ask: %v", kind, err)
		}
		// The parent of the lock is a plain file: the take fails. Once it is a directory the same name is taken.
		parent := filepath.Join(dir, "parent")
		if err := os.WriteFile(parent, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		under := filepath.Join(parent, "x.lock")
		if _, err := lock(LockSpec{Dir: under}); err == nil {
			t.Fatalf("%s: a lock under a plain file was taken", kind)
		}
		os.Remove(parent)
		unlock, err := lock(LockSpec{Dir: under})
		if err != nil {
			t.Fatalf("%s: after a failed take the name stayed refused: %v", kind, err)
		}
		unlock()
		// The lock's directory cannot be made (its parent takes no entry): the take fails, the name is free again.
		closed := filepath.Join(dir, "closed")
		if err := os.Mkdir(closed, 0o555); err != nil {
			t.Fatal(err)
		}
		in := filepath.Join(closed, "y.lock")
		if _, err := lock(LockSpec{Dir: in}); err == nil {
			if os.Geteuid() != 0 {
				t.Fatalf("%s: a lock in a directory that takes no entry was taken", kind)
			}
			continue // root writes anywhere: this part shows nothing
		}
		os.Chmod(closed, 0o755)
		if unlock, err = lock(LockSpec{Dir: in}); err != nil {
			t.Fatalf("%s: after a mkdir that failed the name stayed refused: %v", kind, err)
		}
		unlock()
	}
}
