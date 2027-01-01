package release

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// goTestLab is a World whose go is stood in for. A package runs until the test ends it.
type goTestLab struct {
	*testing.T
	w      base.World
	c      *basetest.Control
	marker string

	mu    sync.Mutex
	runs  map[string]chan int          // what runs now: package, and where its exit goes
	begun []string                     // every start, in order
	argv  []string                     // of the last start
	env   []string                     // of the last start
	most  int                          // how many ran at once
	asked []string                     // every command that the lab stands in for or lets through, by its first two words
	looks int                          // how often the verb slept
	step  func(look int)               // what the test does at each sleep
	deps  func() base.Out              // of go list -deps; without it no pass is read or kept
	tools map[string]string            // what the tools say of themselves
	leave func(pkg string, c base.Cmd) // what the tests of a package leave when they end
	goEnv base.Out                     // what `go env GOCACHE` answers, if a test sets it
	cache func(env []string) base.Out  // what it answers else

	ps     func() base.Out  // the table of processes; by default each go that runs holds 1 MiB
	goes   map[string]int   // the process of each go that runs, which the lab names as base does
	mute   bool             // it names none
	deaf   bool             // a stop comes too late: the package ends by itself
	halted map[string][]int // the packages that were told to stop, and the groups that came with it
}

const goTestGate = 4194001

// goTestLabEnv is every variable that a go started in the lab gets.
const goTestLabEnv = "AI_DLC_GO_CACHE=/the/home/.cache/ai-dlc/go-build GOCACHE=/a/build GOENV=off GOFLAGS=-trimpath GOPROXY=off GOTOOLCHAIN=local GOWORK=off HOME=/the/home LANG=en_US.UTF-8 " +
	"PATH=/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

// goTestLabCache is where go says that its cache is: in GOCACHE, else in its place below HOME.
func goTestLabCache(env []string) base.Out {
	said := map[string]string{}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		said[name] = value
	}
	if said["GOCACHE"] == "" {
		said["GOCACHE"] = said["HOME"] + "/Library/Caches/go-build"
	}
	return base.Out{Stdout: []byte(said["GOCACHE"] + "\n")}
}

// The tests are told the build cache that go names under their own variables, for a test may have another HOME. When go does not name one,
// the variable stays as the caller has it.
func TestGoTestTellsWhereTheCacheIs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		caller, want, trim string
		answer             func([]string) base.Out
	}{
		{"/a/build", "/a/build", "/a/build is no absolute path that ends in", goTestLabCache},
		{"", "/the/home/Library/Caches/go-build", "/the/home/Library/Caches/go-build", goTestLabCache},
		{"/a/build", "/a/build", "go env GOCACHE: exit 1", func([]string) base.Out { return base.Out{Exit: 1, Stdout: []byte("/x\n")} }},
		{"", "", "go env GOCACHE: exit 127", func([]string) base.Out { return base.Out{Exit: 127, Stdout: []byte("/x\n")} }},
	} {
		l := newGoTestLab(t)
		l.c.SetEnv("GOCACHE", c.caller)
		l.cache = c.answer
		got := ""
		for _, kv := range goTestWhole(l.w) {
			if value, is := strings.CutPrefix(kv, "GOCACHE="); is {
				got += value
			}
		}
		if got != c.want {
			t.Errorf("the caller's %q: the tests get %q, not %q", c.caller, got, c.want)
		}
		// The trim asks as the tests are told, so that both mean the same cache. It refuses each of these.
		if _, err := (&goTestRun{leadDesk: &leadDesk{W: l.w}}).goCache(); err == nil || !strings.Contains(err.Error(), c.trim) {
			t.Errorf("the caller's %q: the trim says %v, without %q", c.caller, err, c.trim)
		}
	}
}

func newGoTestLab(t *testing.T) *goTestLab {
	l := &goTestLab{T: t, runs: map[string]chan int{}, step: func(int) {}, deps: func() base.Out { return base.Out{Exit: 1} }, leave: func(string, base.Cmd) {}, cache: goTestLabCache, goes: map[string]int{}, halted: map[string][]int{},
		tools: map[string]string{"go version": "go9", "git version": "git 1", "sw_vers -buildVersion": "1A", "uname -m": "x", "id -u": "501"}}
	l.ps = func() base.Out { return l.table(nil) }
	l.w, l.c = basetest.World(t)
	l.c.SetEnv(leadHomeEnv, t.TempDir())
	l.c.SetEnv("HOME", "/the/home")
	l.c.SetEnv("GOCACHE", "/a/build")
	l.marker = l.w.Root + "/.git/" + leadGateMarker + itoa(goTestGate)
	real := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "/usr/bin/env" { // as env does: what follows its variables is the command, and it gets nothing else
			at := 2 + slices.IndexFunc(c.Argv[2:], func(a string) bool { return !strings.Contains(a, "=") })
			c.Env, c.Argv = c.Argv[2:at], c.Argv[at:]
		}
		name := strings.Join(c.Argv[:min(len(c.Argv), 2)], " ")
		l.mu.Lock()
		l.asked = append(l.asked, name)
		l.mu.Unlock()
		if said, tool := l.tools[strings.Join(c.Argv, " ")]; tool {
			return base.Out{Stdout: []byte(said + "\n")}
		}
		switch name {
		case "go list":
			if c.Argv[2] == "-deps" {
				return l.deps()
			}
			return base.Out{Stdout: []byte(strings.Join(c.Argv[2:], "\n") + "\n")}
		case "go env":
			if l.goEnv.Exit == 0 && l.goEnv.Err == nil && l.goEnv.Stdout == nil {
				return l.cache(c.Env) // a name the trim refuses: no test reaches the real cache
			}
			return l.goEnv
		case "go test":
			return l.goTest(c)
		case "/bin/ps -axo":
			return l.ps()
		}
		return real(c)
	}
	l.w.Sleep = func(d time.Duration) {
		l.c.Advance(d)
		l.looks++
		if l.looks > 20000 {
			panic("the verb does not end")
		}
		l.step(l.looks)
		time.Sleep(time.Millisecond) // the runs are goroutines: they get their turn
	}
	return l
}

func (l *goTestLab) goTest(c base.Cmd) base.Out {
	pkg, end := goTestOf(c), make(chan int, 2)
	l.mu.Lock()
	l.begun = append(l.begun, pkg)
	l.argv, l.env = c.Argv, c.Env
	l.runs[pkg] = end
	l.most = max(l.most, len(l.runs))
	l.goes[pkg] = 1000 * len(l.begun)
	if !l.mute {
		c.Started <- l.goes[pkg]
	}
	l.mu.Unlock()
	exit, stop := 0, c.Stop
	for waits := true; waits; {
		select {
		case exit = <-end:
			waits = false
		case groups := <-stop:
			l.mu.Lock()
			l.halted[pkg] = groups
			l.mu.Unlock()
			exit, waits, stop = goTestHeld, l.deaf, nil
		}
	}
	if exit == -1 {
		return base.Out{Exit: -1, Err: errors.New("no such program")}
	}
	l.leave(pkg, c)
	l.mu.Lock()
	delete(l.runs, pkg)
	delete(l.goes, pkg)
	l.mu.Unlock()
	switch exit {
	case goTestSilent:
		return l.silent(c)
	case goTestHeld:
		return base.Out{Exit: -1, Err: base.ErrStopped, Stdout: l.within()}
	}
	return base.Out{Exit: exit, Stdout: []byte(fmt.Sprintf("said by %s, exit %d\n", pkg, exit))}
}

// goTestOf is the package that a go test names: the word before those of the test program.
func goTestOf(c base.Cmd) string {
	if at := slices.Index(c.Argv, "-args"); at > 0 {
		return c.Argv[at-1]
	}
	return c.Argv[len(c.Argv)-1]
}

// end ends a package that runs; it says whether one did.
func (l *goTestLab) end(pkg string, exit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	end, runs := l.runs[pkg]
	if runs && len(end) == 0 {
		end <- exit
	}
	return runs
}

func (l *goTestLab) begunNow() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.begun)
}

// gate writes the marker of a push gate that runs, or ends that gate.
func (l *goTestLab) gate(on bool) {
	if !on {
		l.c.SetDead(goTestGate)
		return
	}
	l.c.SetAlive(goTestGate, basetest.Start)
	if err := os.WriteFile(l.marker, []byte(itoa(goTestGate)+" Wed Jan  2 03:04:05 2030\n"), 0o644); err != nil {
		l.Error(err)
	}
}

func (l *goTestLab) run(args ...string) base.Result { return LeadGoTest(l.w, args) }

// A push gate that runs is no reason to wait: the packages start beside it, two at a time, and run to their end, and nothing is sent to
// them.
func TestGoTestRunsBesideAPush(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.gate(true)
	l.step = func(int) {
		if begun := l.begunNow(); len(begun) > 1 {
			l.end("./a", 0)
		}
		if begun := l.begunNow(); len(begun) > 2 {
			l.end("./b", 0)
			l.end("./c", 0)
		}
	}
	got := l.run("-run=^TestX$", "./a", "./b", "./c")
	if got.Exit != 0 || got.Values["passed"] != "3" || len(l.begun) != 3 || l.most != 2 || strings.Count(l.c.Stdout(), "exit 0\n") != 3 {
		t.Errorf("exit %d, values %v, started %v, %d at once\n%s", got.Exit, got.Values, l.begun, l.most, l.c.Stderr())
	}
	if live, _, err := (&leadDesk{W: l.w, Common: l.w.Root + "/.git"}).liveGates(); err != nil || len(live) != 1 {
		t.Errorf("the gate has not run all the time: %v %v", live, err)
	}
	for _, name := range l.asked {
		if !strings.HasPrefix(name, "git ") && name != "go list" && name != "go test" && name != "go env" && name != "/bin/ps -axo" {
			t.Errorf("it started %s", name)
		}
	}
	if argv := strings.Join(l.argv[:8], " "); argv != "go test -count=1 -p 1 -timeout=0 -json -run=^TestX$" || strings.Join(l.env, " ") != goTestLabEnv {
		t.Errorf("started %v with %v", l.argv, l.env)
	}
}

func TestGoTestSaysWhatFailed(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.step = func(int) { l.end("./a", 1); l.end("./b", 0) }
	if got := l.run("./a", "./b"); got.Exit != 1 || got.Values["outcome"] != "T1" || !strings.Contains(l.c.Stderr(), "1 package(s) passed, 1 failed, 0 did not run") || !strings.Contains(l.c.Stdout(), "said by ./a, exit 1") {
		t.Errorf("exit %d, values %v: %s", got.Exit, got.Values, l.c.Stderr())
	}
	for _, args := range [][]string{{"-v"}, {"./a", "-args", "x"}, {"./a", ""}} {
		if got := l.run(args...); got.Exit != 2 {
			t.Errorf("%q: exit %d, want 2", args, got.Exit)
		}
	}
	if len(l.begun) != 2 {
		t.Errorf("a refused call started a test: %v", l.begun)
	}
}

func TestGoTestThatCannotStart(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.step = func(int) { l.end("./a", -1); l.end("./b", 0); l.end("./c", 0) } // ./c starts when ./b ends first
	if got := l.run("./a", "./b", "./c"); got.Exit != 2 || !strings.Contains(l.c.Stderr(), "go test ./a: no such program") {
		t.Errorf("exit %d: %s", got.Exit, l.c.Stderr())
	}
	run := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "list") {
			return base.Out{Exit: 1, Stderr: []byte("no such package")}
		}
		return run(c)
	}
	if got := l.run("./zz"); got.Exit != 2 || !strings.Contains(l.c.Stderr(), "no such package") {
		t.Errorf("exit %d: %s", got.Exit, l.c.Stderr())
	}
}
