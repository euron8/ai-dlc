package state

import (
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestRetroBack(t *testing.T) {
	basetest.Beside(t)
	const none = "\x01"
	b := func(s string) []byte {
		if s == none {
			return nil
		}
		return append([]byte{}, s...)
	}
	for _, c := range []struct{ name, saved, head, trunk, now, how, want string }{
		{"a hook wrote again what was set aside", "ab", "a", "a", "ab", "verbatim+hook-writes", "abb"},
		{"the trunk did not change it", "ab", "a", "a", "a", "verbatim", "ab"},
		{"nor did a rewrite open like HEAD's copy", "xy", "a", "a", "a", "verbatim", "xy"},
		{"a hook added to it", "ab", "a", "a", "aH", "verbatim+hook-writes", "abH"},
		{"the trunk added to it", "ab", "a", "aT", "aT", "appended", "aTb"},
		{"and a hook too", "ab", "a", "aT", "aTH", "appended+hook-writes", "aTbH"},
		{"the trunk changed it, and it was rewritten", "xy", "a", "aT", "aT", "not-restored", ""},
		{"a hook wrote it whole", "ab", "a", "a", "new", "kept-current", ""},
		{"the trunk holds none", "ab", "a", none, none, "not-restored", ""},
		{"the trunk holds none and a hook made one", "ab", "a", none, "H", "kept-current", ""},
		{"it went away", "ab", "a", "a", none, "verbatim", "ab"},
		{"an empty file", "b", "", "", "", "verbatim", "b"},
		{"bytes that are no text", "a\x00\xff", "a\x00", "a\x00", "a\x00", "verbatim", "a\x00\xff"},
	} {
		text, write, how, note := retroBack(b(c.saved), b(c.head), b(c.trunk), b(c.now))
		if how != c.how || string(text) != c.want || write != (c.want != "") || (note != "") != (how == "kept-current" || how == "not-restored") {
			t.Errorf("%s: %q %v %q %q", c.name, text, write, how, note)
		}
	}
	if !retroMayAside(true, b("a"), b("x")) || !retroMayAside(false, b("a"), b("ab")) || retroMayAside(false, b("a"), b("x")) {
		t.Error("which files may be set aside")
	}
}

// landKit is a project on a branch, with a remote whose main is one commit past local main. The commit adds to
// the trunk log, and leaves the other hook-written files alone.
type landKit struct{ *retroKit }

var (
	landLog  = retroStateRel("compaction-log" + ".md")
	landLine = retroStateRel("spawn-ledger" + ".jsonl")
)

// landMade is that project; landBeside has main checked out in the place "second" too.
var landMade, landBeside = retroPrepare(landMake), retroPrepare(func(x *retroMaking) {
	landMake(x)
	x.git("worktree", "add", "-q", x.m.Place("second"), "main")
})

// landBoth is landMade with a second commit on the remote, which changes the other hook-written file; landBothBeside is
// landBeside with it.
var landBoth, landBothBeside = retroPrepare(landMakeBoth), retroPrepare(func(x *retroMaking) {
	landMakeBoth(x)
	x.git("worktree", "add", "-q", x.m.Place("second"), "main")
})

func landMakeBoth(x *retroMaking) {
	landMake(x)
	x.git("checkout", "-q", "main")
	x.git("reset", "-q", "--hard", "origin/main")
	x.put(landLine, "one\ntrunk\n")
	x.commit("both files")
	x.git("push", "-q", "origin", "main")
	x.git("reset", "-q", "--hard", "HEAD^^")
	x.git("checkout", "-q", "other")
}

func landMake(x *retroMaking) {
	x.schema("pipeline-state-paths.json")
	x.put("a", "1\n")
	x.put(landLog, "one\n")
	x.put(landLine, "one\n")
	x.commit("base")
	x.git("branch", "other")
	x.put("a", "2\n")
	x.put("b", "2\n")
	x.put(landLog, "one\ntrunk\n")
	x.commit("merged")
	x.remote()
	x.git("reset", "-q", "--hard", "HEAD^")
	x.git("checkout", "-q", "other")
}

func landNew(t *testing.T, why ...basetest.WhyChange) *landKit {
	t.Helper()
	return landOn(t, landMade, why...)
}

func landOn(t *testing.T, made *basetest.Prepared, why ...basetest.WhyChange) *landKit {
	t.Helper()
	return &landKit{retroFrom(t, made, why, basetest.In("deep"))}
}

func (x *landKit) land(label string, exit int, outcome string, prints ...string) string {
	x.t.Helper()
	return x.want(label, exit, outcome, RetroLand, nil, prints...)
}

func (x *landKit) landed(want bool) {
	x.t.Helper()
	at := x.git("rev-parse", "--abbrev-ref", "HEAD") == "main" && x.git("rev-parse", "HEAD") == x.git("rev-parse", "origin/main")
	if at != want {
		x.t.Errorf("on main at origin/main: %v", at)
	}
}

func (x *landKit) holds(files ...string) {
	x.t.Helper()
	for i := 0; i < len(files); i += 2 {
		if got := x.get(files[i]); got != files[i+1] {
			x.t.Errorf("%s holds %q, want %q", files[i], got, files[i+1])
		}
	}
}

func TestRetroLand(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	if out := x.land("clean", 0, "landed", "LAND: main at origin/main\n"); strings.Contains(out, "LAND-HOOK-DIRT") {
		t.Error(out)
	}
	x.landed(true)
	x.land("again", 0, "landed")

	x = landNew(t, basetest.OnlyThisTest)
	x.put(landLog, "one\nmine\n")
	x.git("add", landLog)
	x.put(landLog, "one\nmine\nmore\n")
	x.put(landLine, "one\nline\n")
	out := x.land("a hook's file the trunk changed", 0, "landed", "LAND-HOOK-DIRT: saving 1 file(s)", landLog+" appended\n", "LAND: main at origin/main\n")
	x.landed(true)
	x.holds(landLog, "one\ntrunk\nmine\nmore\n", landLine, "one\nline\n", "a", "2\n")
	if at := strings.Index(out, "saving 1 file"); at < 0 || at > strings.Index(out, "set aside in") {
		t.Error("the directory is not named before the reset")
	}
	k := x.git("rev-parse", "--git-common-dir")
	if names, err := os.ReadDir(x.w.Root + "/" + k + "/ai-dlc-land-hook-dirt"); err != nil || len(names) != 1 {
		t.Errorf("the saved copies: %v %v", names, err)
	}
	x.want("an argument", 2, "", RetroLand, []string{"x"})
}

func TestRetroLandRefused(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put("b", "mine\n")
	x.land("a file where the trunk has a new one", 1, "on-disk", "LAND: HARD_BLOCK on-disk — ", "\nON-DISK b\n")
	x.holds("b", "mine\n")
	x.landed(false)

	// A file name with a line end prints as one line.
	x = landNew(t, basetest.OnlyThisTest)
	x.git("checkout", "-q", "main")
	x.git("reset", "-q", "--hard", "origin/main")
	x.put("c\nLAND: main at origin/main", "trunk\n")
	x.commit("odd name")
	x.git("push", "-q", "origin", "main")
	x.git("reset", "-q", "--hard", "HEAD^^")
	x.git("checkout", "-q", "other")
	x.put("c\nLAND: main at origin/main", "mine\n")
	if out := x.land("an odd name", 1, "on-disk", `ON-DISK "c\nLAND: main at origin/main"`); strings.Contains(out, "\nLAND: main at") {
		t.Error(out)
	}

	x = landNew(t)
	x.put("a", "1\nmine\n")
	x.put(landLog, "one\nmine\n")
	if out := x.land("a changed file no hook writes", 1, "not-on-main", "LAND: HARD_BLOCK — not on main at origin/main; main is checked out in worktree: none"); strings.Contains(out, "LAND-HOOK-DIRT") {
		t.Error(out)
	}
	x.holds("a", "1\nmine\n", landLog, "one\nmine\n")

	x = landNew(t)
	x.put(landLog, "rewritten\n")
	x.land("a hook's file that could not be put back whole", 1, "not-on-main")
	x.holds(landLog, "rewritten\n")

	// main has a commit of its own: the hook's file is put back on whatever is checked out.
	x = landNew(t, basetest.OnlyThisTest)
	x.git("checkout", "-q", "main")
	x.put("own", "1\n")
	x.commit("own")
	x.git("checkout", "-q", "other")
	x.put(landLog, "one\nmine\n")
	x.land("main went its own way", 1, "not-on-main", "set aside in")
	x.holds(landLog, "one\nmine\n")

	// main is ahead of origin/main: a fast-forward has nothing to do, and main is not at origin/main.
	x = landNew(t, basetest.OnlyThisTest)
	x.git("checkout", "-q", "-B", "main", "origin/main")
	x.put("own", "1\n")
	x.commit("own")
	x.land("main is ahead", 1, "not-on-main", "which origin/main does not hold")

	// Something leaves main between the checkout and the merge: the commit is right, the branch is not.
	x = landNew(t, basetest.OtherChange("another process leaves main while the verb runs"))
	plain := *x.retroKit
	x.hook(func(args []string) {
		if args[0] == "merge" {
			plain.git("checkout", "-q", "--detach")
		}
	})
	x.land("HEAD left main", 1, "not-on-main", "HEAD is not branch main")

	x = landOn(t, landBeside, basetest.BetweenRuns)
	x.land("main is in another work tree", 1, "not-on-main", "worktree: ", "/second (")
	x.git("remote", "remove", "origin")
	x.land("no remote", 2, "")
}

// landHook runs a step before each git command of the verb.
func (x *landKit) hook(step func(args []string)) {
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		step(c.Argv[1:])
		return run(c)
	}
}

func TestRetroLandHookWrites(t *testing.T) {
	basetest.Beside(t)
	add := func(x *landKit, text string) {
		f, err := os.OpenFile(x.w.Root+"/"+landLog, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	// Into the window between the reset and the checkout.
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	plain, fetches := *x.retroKit, 0
	x.hook(func(args []string) {
		if args[0] == "fetch" {
			if fetches++; fetches == 2 {
				add(x, "hook\n")
			}
		}
	})
	x.land("a write in the window", 1, "hook-dirt", "LAND: HARD_BLOCK hook-dirt — a hook wrote "+landLog+" while", landLog+" verbatim+hook-writes")
	x.retroKit = &plain
	x.landed(false)
	x.holds(landLog, "one\nmine\nhook\n")

	// Between the checkout and the putting back.
	x = landNew(t)
	x.put(landLog, "one\nmine\n")
	x.hook(func(args []string) {
		if args[0] == "symbolic-ref" {
			add(x, "hook\n")
		}
	})
	x.land("a write after the checkout", 0, "landed", landLog+" appended+hook-writes")
	x.holds(landLog, "one\ntrunk\nmine\nhook\n")
}

// landEnd runs the verb and waits for the exit functions of a signal that comes where arrive puts end. A verb that
// is over before it got there fails the test. over is closed when the verb's call has ended; one that a signal
// stopped never ends.
func landEnd(t *testing.T, x *landKit, arrive func(end func(), over <-chan struct{}) base.World) {
	t.Helper()
	w := x.w
	var reached atomic.Bool
	ended, over := make(chan int, 1), make(chan struct{})
	run := arrive(func() {
		reached.Store(true)
		ended <- base.EndOnSignal(w, "ai-dlc", 15)
	}, over)
	go func() {
		defer close(over)
		RetroLand(run, nil)
	}()
	var exit int
	select {
	case exit = <-ended:
	case <-over:
		// The verb can be over while end still runs.
		if !reached.Load() {
			t.Fatalf("the verb was over before the signal step\nstdout:\n%s\nstderr:\n%s", x.c.Stdout(), x.c.Stderr())
		}
		exit = <-ended
	}
	if exit != 143 {
		t.Errorf("exit %d", exit)
	}
}

func TestRetroLandSignal(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name   string
		before string // the git command the signal comes before
		log    string
	}{
		{"between the reset and the fetch", "hash-object", "one\nmine\n"},
		{"before the checkout", "checkout", "one\nmine\n"},
		{"after the checkout", "symbolic-ref", "one\ntrunk\nmine\n"},
	} {
		x := landNew(t)
		x.put(landLog, "one\nmine\n")
		plain := *x.retroKit
		landEnd(t, x, func(end func(), _ <-chan struct{}) base.World {
			w := x.w
			run := w.Run
			w.Run = func(cmd base.Cmd) base.Out {
				for _, a := range cmd.Argv[1:] {
					if a == c.before {
						end()
						select {} // the verb's own command never answers
					}
				}
				return run(cmd)
			}
			return w
		})
		x.retroKit = &plain
		if got := x.get(landLog); got != c.log {
			t.Errorf("%s: %q, want %q", c.name, got, c.log)
		}
		if out := x.c.Stdout(); strings.Count(out, "LAND-HOOK-DIRT: set aside in ") != 1 {
			t.Errorf("%s: %s", c.name, out)
		}
	}
}

// landFS runs a step before a write of the trunk log.
type landFS struct {
	base.FS
	step func()
}

func (f landFS) WriteFile(p string, data []byte, mode uint32) error {
	if strings.HasSuffix(p, "/"+landLog) && !strings.Contains(p, "/.git/") {
		f.step()
	}
	return f.FS.WriteFile(p, data, mode)
}

// A signal while a file is being put back: one path writes it, and it is whole.
func TestRetroLandSignalMidRestore(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	landEnd(t, x, func(end func(), _ <-chan struct{}) base.World {
		w, writes := x.w, 0
		w.FS = landFS{w.FS, func() {
			if writes++; writes == 2 { // the first is the reset
				started := make(chan bool)
				x.w.AtExit(func(base.World) { close(started) }) // the last registered runs first
				go end()
				<-started
			}
		}}
		return w
	})
	x.holds(landLog, "one\ntrunk\nmine\n")
	if out := x.c.Stdout(); strings.Count(out, "LAND-HOOK-DIRT: set aside in ") != 1 || !strings.Contains(out, landLog+" appended\n") {
		t.Error(out)
	}
}

func TestRetroHookOwned(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.schema("pipeline-state-paths.json")
	s, err := record.StatefileSchemaRead(k.w)
	if err != nil {
		t.Fatal(err)
	}
	owned := retroHookOwned(s)
	for path, want := range map[string]bool{landLog: true, landLine: true, retroStateRel("arm-log" + ".jsonl"): true, retroStateRel("operator-answers-history" + ".md"): true, retroStateRel("pipeline-snapshot" + ".md"): true, "a": false, retroStateRel("sprint-status" + ".yaml"): false} {
		if owned[path] != want {
			t.Errorf("%s: %v", path, owned[path])
		}
	}
}

// landStatFS runs a step before a file of the project is looked at to be set aside.
type landStatFS struct {
	base.FS
	step func(p string)
}

func (f landStatFS) Mkdir(p string, mode uint32) error {
	f.step(p)
	return f.FS.Mkdir(p, mode)
}

// A signal whose exit functions have all run while files are still being set aside: no further file is reset, and
// those that were are back.
func TestRetroLandSignalWhileSettingAside(t *testing.T) {
	basetest.Beside(t)
	for _, at := range []int{1, 2} { // before the first file is reset, before the second
		x := landOn(t, landBoth)
		x.put(landLog, "one\nmine\n")
		x.put(landLine, "one\nline\n")
		plain := *x.retroKit
		w, saves, ended := x.w, 0, 0
		verb := make(chan bool, 1) // told when the verb returns or asks for a command after the signal
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			if ended != 0 {
				verb <- true
				select {} // after a signal the verb's own commands never answer
			}
			return run(c)
		}
		w.FS = landStatFS{w.FS, func(p string) {
			if !strings.Contains(p, "/ai-dlc-land-hook-dirt/") || !strings.HasSuffix(p, "/"+record.OutputName) {
				return
			}
			if saves++; saves == at {
				ended = base.EndOnSignal(x.w, "ai-dlc", 15)
			}
		}}
		go func() {
			RetroLand(w, nil)
			verb <- true
		}()
		<-verb // every file write it still made is behind it
		if ended != 143 {
			t.Errorf("exit %d", ended)
		}
		x.retroKit = &plain
		x.holds(landLog, "one\nmine\n", landLine, "one\nline\n")
	}
}

func TestRetroLandOwned(t *testing.T) {
	basetest.Beside(t)
	got := retroHookOwned(record.StatefileSchema{Entries: []record.StatefileEntry{
		{Path: "hook", Inside: true, Producer: "core/hooks/a"},
		{Path: "step", Inside: true, Producer: "core/scripts/a"},
		{Path: "other", Inside: true, Producer: "x/core/hooks/a"},
		{Path: "outside", Producer: "core/hooks/a"},
	}})
	if len(got) != 1 || !got["hook"] {
		t.Errorf("%v", got)
	}
}

// landWriter looks at the files at each print.
type landWriter struct{ see func() }

func (l landWriter) Write(p []byte) (int, error) { l.see(); return len(p), nil }

// A print can end the process, when the reader of the output is gone: at every print each file is whole.
func TestRetroLandPrintsWhole(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name string
		step func(x *landKit, plain retroKit) // before a git command, once a file is reset
		at   string

		changes bool // the step changes the repository with git
	}{
		{"the checkout fails", nil, "", false},
		{"a hook rewrote the first file", func(x *landKit, _ retroKit) { x.put(landLog, "whole\n") }, "fetch", false},
		{"git fails", func(x *landKit, plain retroKit) { plain.git("remote", "remove", "origin") }, "fetch", true},
	} {
		made := landBoth
		if c.step == nil {
			made = landBothBeside
		}
		var why []basetest.WhyChange
		if c.changes {
			why = []basetest.WhyChange{basetest.OtherChange("another process removes the remote while the verb runs")}
		}
		x := landOn(t, made, why...)
		x.put(landLog, "one\nmine\n")
		x.put(landLine, "one\nmine\n")
		plain, prints, seen := *x.retroKit, 0, 0
		x.hook(func(args []string) {
			if args[0] == c.at {
				if seen++; seen == 2 {
					c.step(x, plain)
				}
			}
		})
		w := x.w
		see := landWriter{func() {
			prints++
			if got := x.get(landLine); got != "one\nmine\n" {
				t.Errorf("%s: at print %d the file holds %q", c.name, prints, got)
			}
			if got := x.get(landLog); got == "one\n" {
				t.Errorf("%s: at print %d the first file is reset", c.name, prints)
			}
		}}
		w.Stdout, w.Stderr = see, see
		if r := RetroLand(w, nil); r.Exit == 0 || prints < 2 {
			t.Errorf("%s: exit %d after %d prints", c.name, r.Exit, prints)
		}
	}
}

// landEndWriter ends the process at the print that says what was put back, as a reader that is gone does.
type landEndWriter struct {
	io.Writer
	end func()
}

func (l landEndWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "set aside in ") {
		l.end()
	}
	return l.Writer.Write(p)
}

func TestRetroLandEndsAtAPrint(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	landEnd(t, x, func(end func(), _ <-chan struct{}) base.World {
		w := x.w
		w.Stdout = landEndWriter{w.Stdout, end}
		return w
	})
	x.holds(landLog, "one\ntrunk\nmine\n")
}

// landSaveFS runs a step after each copy that is saved.
type landSaveFS struct {
	base.FS
	step func()
}

func (f landSaveFS) WriteFile(p string, data []byte, mode uint32) error {
	err := f.FS.WriteFile(p, data, mode)
	if strings.Contains(p, "/ai-dlc-land-hook-dirt/") {
		f.step()
	}
	return err
}

// A hook that writes under every attempt: the file is never reset, so it is left as the hook leaves it.
func TestRetroLandCrossed(t *testing.T) {
	basetest.Beside(t)
	for attempts, want := range map[int]string{1: "one\ntrunk\nmine\nh\n", 3: "one\nmine\nh\nh\nh\n"} {
		x := landNew(t)
		x.put(landLog, "one\nmine\n")
		left := attempts
		x.w.FS = landSaveFS{x.w.FS, func() {
			if left--; left >= 0 {
				x.put(landLog, x.get(landLog)+"h\n")
			}
		}}
		if r := RetroLand(x.w, nil); (r.Exit == 0) != (attempts == 1) {
			t.Errorf("%d: exit %d", attempts, r.Exit)
		}
		x.holds(landLog, want)
	}
}

// landLateFS fails the first write of the trunk log after it was made.
type landLateFS struct {
	base.FS
	failed *bool
}

func (f landLateFS) WriteFile(p string, data []byte, mode uint32) error {
	err := f.FS.WriteFile(p, data, mode)
	if err == nil && !*f.failed && strings.HasSuffix(p, "/"+landLog) && !strings.Contains(p, "/ai-dlc-land-hook-dirt/") {
		*f.failed = true
		return os.ErrInvalid
	}
	return err
}

func TestRetroLandLateFailure(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	failed := false
	x.w.FS = landLateFS{x.w.FS, &failed}
	x.land("a write that fails once it is made", 2, "", landLog+" verbatim\n")
	x.holds(landLog, "one\nmine\n")
}
