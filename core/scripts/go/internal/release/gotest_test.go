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
	runs  map[string]chan int // what runs now: package, and where its exit goes
	begun []string            // every start, in order
	argv  []string            // of the last start
	env   []string            // of the last start
	most  int                 // how many ran at once
	goEnv base.Out            // what `go env GOCACHE` answers
	asked []string            // every command that the lab stands in for or lets through, by its first two words
	looks int                 // how often the verb slept
	step  func(look int)      // what the test does at each sleep
}

const goTestGate = 4194001

func newGoTestLab(t *testing.T) *goTestLab {
	l := &goTestLab{T: t, runs: map[string]chan int{}, step: func(int) {}}
	l.goEnv.Stdout = []byte("/the/own/cache\n") // a name the trim refuses: no test reaches the real cache
	l.w, l.c = basetest.World(t)
	l.c.SetEnv(leadHomeEnv, t.TempDir())
	l.c.SetEnv("HOME", "/the/home")
	l.marker = l.w.Root + "/.git/" + leadGateMarker + itoa(goTestGate)
	real := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		name := strings.Join(c.Argv[:min(len(c.Argv), 2)], " ")
		l.mu.Lock()
		l.asked = append(l.asked, name)
		l.mu.Unlock()
		switch name {
		case "go list":
			return base.Out{Stdout: []byte(strings.Join(c.Argv[2:], "\n") + "\n")}
		case "go env":
			return l.goEnv
		case "go test":
			return l.goTest(c)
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
	pkg, end := c.Argv[len(c.Argv)-1], make(chan int, 2)
	l.mu.Lock()
	l.begun = append(l.begun, pkg)
	l.argv, l.env = c.Argv, c.Env
	l.runs[pkg] = end
	l.most = max(l.most, len(l.runs))
	l.mu.Unlock()
	exit := <-end
	if exit < 0 {
		return base.Out{Exit: -1, Err: errors.New("no such program")}
	}
	l.mu.Lock()
	delete(l.runs, pkg)
	l.mu.Unlock()
	return base.Out{Exit: exit, Stdout: []byte(fmt.Sprintf("said by %s, exit %d\n", pkg, exit))}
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
		if !strings.HasPrefix(name, "git ") && name != "go list" && name != "go test" && name != "go env" {
			t.Errorf("it started %s", name)
		}
	}
	if argv := strings.Join(l.argv[:6], " "); argv != "go test -count=1 -p 1 -run=^TestX$" || !slices.Equal(l.env, []string{"AI_DLC_GO_CACHE=/the/home/.cache/ai-dlc/go-build", "GOFLAGS=-trimpath"}) {
		t.Errorf("started %v with %v", l.argv, l.env)
	}
}

func TestGoTestSaysWhatFailed(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.step = func(int) { l.end("./a", 1); l.end("./b", 0) }
	if got := l.run("./a", "./b"); got.Exit != 1 || got.Values["outcome"] != "T1" || !strings.Contains(l.c.Stderr(), "1 package(s) passed, 1 failed") || !strings.Contains(l.c.Stdout(), "said by ./a, exit 1") {
		t.Errorf("exit %d, values %v: %s", got.Exit, got.Values, l.c.Stderr())
	}
	for _, args := range [][]string{nil, {"-v"}, {"./a", "-args", "x"}, {"./a", ""}} {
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
		if c.Argv[1] == "list" {
			return base.Out{Exit: 1, Stderr: []byte("no such package")}
		}
		return run(c)
	}
	if got := l.run("./zz"); got.Exit != 2 || !strings.Contains(l.c.Stderr(), "no such package") {
		t.Errorf("exit %d: %s", got.Exit, l.c.Stderr())
	}
}
