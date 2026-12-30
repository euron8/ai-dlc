package release

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// goTestLab is a World whose go, ps and kill are stood in for. A package runs until the test ends it, or a TERM does.
type goTestLab struct {
	*testing.T
	w      base.World
	c      *basetest.Control
	marker string

	mu      sync.Mutex
	runs    map[string]chan int // what runs now: package, and where its exit goes
	pids    map[string]int
	begun   []string       // every start, in order
	argv    []string       // of the last start
	env     []string       // of the last start
	kills   []string       // every kill's words
	under   map[int]string // a process below a run, which outlives the TERM: its pid and its line for ps
	goEnv   base.Out       // what `go env GOCACHE` answers
	psFails atomic.Bool
	looks   int            // how often the verb slept
	step    func(look int) // what the test does at each sleep
}

const goTestGate = 4194001

func newGoTestLab(t *testing.T) *goTestLab {
	l := &goTestLab{T: t, runs: map[string]chan int{}, pids: map[string]int{}, under: map[int]string{}, step: func(int) {}}
	l.goEnv.Stdout = []byte("/the/own/cache\n") // a name the trim refuses: no test reaches the real cache
	l.w, l.c = basetest.World(t)
	l.c.SetEnv(leadHomeEnv, t.TempDir())
	l.c.SetEnv("HOME", "/the/home")
	l.marker = l.w.Root + "/.git/" + leadGateMarker + itoa(goTestGate)
	real := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		switch c.Argv[0] + " " + c.Argv[1] {
		case "go list":
			return base.Out{Stdout: []byte(strings.Join(c.Argv[2:], "\n") + "\n")}
		case "go env":
			return l.goEnv
		case "go test":
			return l.goTest(c)
		case "ps -axww":
			if l.psFails.Load() {
				return base.Out{Exit: 1}
			}
			return base.Out{Stdout: []byte(l.ps())}
		case "kill -TERM":
			l.kill(c.Argv)
			return base.Out{}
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
	l.runs[pkg], l.pids[pkg] = end, 100+int(pkg[2]-'a')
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

func (l *goTestLab) ps() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	const at = " Wed Jan  2 03:04:05 2030 "
	out := fmt.Sprintf("1 0 1%slaunchd\n%d 1 %d%sthe verb\n90 %d 90%s%s\n91 1 91%sgo test -count=1 -p 1 ./of-another-session\n",
		at, l.w.Pid, l.w.Pid, at, l.w.Pid, at, strings.Join(goTestPS, " "), at)
	for pkg := range l.runs {
		out += fmt.Sprintf("%d %d %d%sgo test -count=1 -p 1 %s\n", l.pids[pkg], l.w.Pid, l.pids[pkg], at, pkg)
	}
	for _, line := range l.under {
		out += line + "\n"
	}
	return out
}

func (l *goTestLab) kill(argv []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kills = append(l.kills, strings.Join(argv, " "))
	for pkg, end := range l.runs {
		if argv[len(argv)-1] == "-"+itoa(l.pids[pkg]) {
			end <- 143
			delete(l.runs, pkg) // gone for ps at once, whenever its goroutine gets its turn
		}
	}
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

// A gate that starts while two packages run: both get TERM and run again after it, the one that had passed does not, nothing starts
// while a process that was under a run is still there, and no other process is sent anything.
func TestGoTestGivesWayToAPush(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	const child, late = 300, 301
	phase, since := 0, 0
	l.step = func(look int) {
		begun := l.begunNow()
		next := func() { phase++; since = look }
		switch phase {
		case 0:
			if l.end("./a", 0) {
				next()
			}
		case 1:
			if len(begun) == 3 {
				l.mu.Lock()
				l.under[child] = fmt.Sprintf("%d %d 299 Wed Jan  2 03:04:05 2030 a test's own program", child, l.pids["./b"])
				l.mu.Unlock()
				l.gate(true)
				next()
			}
		case 2: // both are stopped, the gate ends, and the child is still there
			if strings.Count(l.c.Stderr(), "not failed: it runs again") == 2 {
				l.gate(false)
				l.mu.Lock()
				l.under[late] = fmt.Sprintf("%d %d %d Wed Jan  2 03:04:05 2030 started after the gate", late, child, late)
				l.mu.Unlock()
				next()
			}
		case 3:
			if look > since+40 {
				if len(begun) != 3 {
					t.Errorf("started beside a process of a stopped run: %v", begun)
				}
				l.mu.Lock()
				delete(l.under, child)
				delete(l.under, late)
				l.mu.Unlock()
				next()
			}
		default:
			l.end("./b", 0)
			l.end("./c", 0)
		}
	}
	got := l.run("-run=^TestX$", "./a", "./b", "./c")
	if got.Exit != 0 || got.Values["passed"] != "3" || got.Values["stopped"] != "2" {
		t.Errorf("exit %d, values %v\n%s", got.Exit, got.Values, l.c.Stderr())
	}
	slices.Sort(l.begun[3:])
	if want := []string{"./b", "./c"}; len(l.begun) != 5 || !slices.Equal(l.begun[3:], want) {
		t.Errorf("starts: %v", l.begun)
	}
	want := []string{"kill -TERM -- -" + itoa(101), "kill -TERM -- -" + itoa(102), "kill -TERM -- -299", "kill -TERM -- -" + itoa(late)} // the child's own group, and that of what it starts later
	if slices.Sort(l.kills); !slices.Equal(l.kills, want) {
		t.Errorf("sent %v, want %v", l.kills, want)
	}
	if out := l.c.Stdout(); strings.Count(out, "exit 0\n") != 3 || strings.Contains(out, "143") {
		t.Errorf("standard output holds a stopped run or lacks a passed one: %s", out)
	}
	if !strings.Contains(l.c.Stderr(), "30 s after the stop these are still there: ["+itoa(child)+" "+itoa(late)+"]") {
		t.Errorf("the slow stop is not told: %s", l.c.Stderr())
	}
	if argv := strings.Join(l.argv[:6], " "); argv != "go test -count=1 -p 1 -run=^TestX$" || !slices.Equal(l.env, []string{"AI_DLC_GO_CACHE=/the/home/.cache/ai-dlc/go-build", "GOFLAGS=-trimpath"}) {
		t.Errorf("started %v with %v", l.argv, l.env)
	}
}

// A gate that runs already is waited for; the marker of a process that is gone, or of one that got its number later, is not.
func TestGoTestWaitsForALiveGateAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set   func(l *goTestLab)
		waits bool
	}{
		"live":      {func(l *goTestLab) { l.gate(true) }, true},
		"dead":      {func(l *goTestLab) { l.gate(true); l.c.SetDead(goTestGate) }, false},
		"later pid": {func(l *goTestLab) { l.gate(true); l.c.SetAlive(goTestGate, basetest.Start.Add(time.Hour)) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoTestLab(t)
			c.set(l)
			before := -1
			l.step = func(look int) {
				if look == 10 && c.waits {
					before = len(l.begunNow())
					l.gate(false)
				}
				l.end("./a", 0)
			}
			if got := l.run("./a"); got.Exit != 0 || got.Values["stopped"] != "0" || c.waits && before != 0 {
				t.Errorf("exit %d, values %v, %d started beside the gate", got.Exit, got.Values, before)
			}
			if told := strings.Contains(l.c.Stderr(), "a push gate runs (pid "+itoa(goTestGate)+")"); told != c.waits {
				t.Errorf("told: %s", l.c.Stderr())
			}
		})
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

func TestGoTestReadsPS(t *testing.T) {
	t.Parallel()
	const line = "  12     1    12 Wed Jan  2 03:04:05 2030     /bin/a b  c\n"
	got, err := goTestProcs([]byte(line + "\n"))
	if want := (goTestProc{12, 1, 12, "Wed Jan 2 03:04:05 2030", "/bin/a b c"}); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{"", "\n", line + "12 1 12 Wed Jan\n", line + "12 x 12 Wed Jan  2 03:04:05 2030 a\n"} {
		if got, err := goTestProcs([]byte(bad)); err == nil {
			t.Errorf("%q was read as %v", bad, got)
		}
	}
	// The number of a process that ended, given to a later one, is not waited for.
	s := goTestStop{Groups: map[int]bool{}, Listed: map[int]string{12: "Wed Jan 2 03:04:05 2030", 13: "Wed Jan 2 03:04:06 2030"}}
	if left := s.left([]goTestProc{{12, 1, 12, "Wed Jan 2 03:04:05 2030", "a"}, {13, 1, 13, "Wed Jan 2 04:04:05 2030", "b"}}); !slices.Equal(left, []int{12}) {
		t.Errorf("left: %v", left)
	}
}

// A test's command has a group of its own, and one that it starts may have another: each gets the TERM, once, and one that comes to be
// seen later gets it then. The groups of the verb, of another session and of a process that is not under a run get none.
func TestGoTestStopsEveryGroupUnderARun(t *testing.T) {
	t.Parallel()
	const start = "Wed Jan 2 03:04:05 2030"
	proc := func(pid, parent, group int, command string) goTestProc {
		return goTestProc{pid, parent, group, start, command}
	}
	run := "go " + strings.Join(goTestWords, " ") + " ./a"
	procs := []goTestProc{
		proc(1, 0, 1, "launchd"), proc(50, 1, 50, "a shell"), proc(60, 50, 55, "the verb"), // whose leader has ended
		proc(70, 60, 70, "ps"), proc(80, 1, 80, run), // another child of the verb; another session's run
		proc(141, 140, 140, "awk"), proc(140, 101, 140, "bash"), // the child is listed before its parent
		proc(100, 60, 100, run), proc(101, 100, 100, "a.test"),
		proc(151, 101, 150, "its leader has ended"),
		proc(161, 101, 55, "in the verb's group"), proc(162, 101, 80, "in a group of another session"),
	}
	s := goTestStop{Groups: map[int]bool{}, Listed: map[int]string{}}
	if got := s.add(procs, 60, false); len(got) != 0 || len(s.Listed) != 0 {
		t.Errorf("with no gate: groups %v, listed %v", got, s.Listed)
	}
	if got, want := s.add(procs, 60, true), []int{100, 140, 150}; !slices.Equal(got, want) {
		t.Errorf("groups %v, want %v", got, want)
	}
	if got, want := s.left(procs), []int{100, 101, 140, 141, 151, 161, 162}; !slices.Equal(got, want) {
		t.Errorf("left %v, want %v", got, want)
	}
	// The run and its test have ended. What the bash starts now is found, and a run that the gate did not stop is not.
	later := []goTestProc{procs[0], procs[1], procs[2], proc(140, 1, 140, "bash"), proc(171, 140, 171, "started later"), proc(102, 60, 102, run)}
	if got, want := s.add(later, 60, false), []int{171}; !slices.Equal(got, want) {
		t.Errorf("later: groups %v, want %v", got, want)
	}
}

// While ps cannot be read nothing is stopped, and the verb ends all the same: with its answer when it had sent nothing, and with
// exit 2 when it had, for it cannot know that a stopped run left nothing.
func TestGoTestWithoutPS(t *testing.T) {
	t.Parallel()
	for name, sent := range map[string]bool{"from the start": false, "after a TERM": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoTestLab(t)
			at := 0
			l.step = func(look int) {
				switch {
				case at == 0 && len(l.begunNow()) == 1:
					at = look
					l.psFails.Store(!sent)
					l.gate(true)
				case at > 0 && look == at+3:
					l.psFails.Store(true)
				case at > 0 && look == at+5:
					l.end("./a", 0)
				case at > 0 && look == at+20:
					l.gate(false)
				}
			}
			if sent { // the run is collected only once ps fails: what was under it stays
				l.under[300] = "300 1 100 Wed Jan  2 03:04:05 2030 its own program"
			}
			got := l.run("./a")
			if want := map[bool]int{false: 0, true: 2}[sent]; got.Exit != want || len(l.kills) > 0 != sent {
				t.Errorf("exit %d, want %d, sent %v: %s", got.Exit, want, l.kills, l.c.Stderr())
			}
		})
	}
}

// A failure that a stop hid is found by the run after it.
func TestGoTestFindsAFailureAfterAStop(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.step = func(int) {
		switch n := len(l.begunNow()); {
		case strings.Contains(l.c.Stderr(), "not failed: it runs again"):
			l.gate(false)
			if n == 2 {
				l.end("./a", 1)
			}
		case n == 1:
			l.gate(true)
		}
	}
	if got := l.run("./a"); got.Exit != 1 || got.Values["stopped"] != "1" || got.Values["outcome"] != "T1" {
		t.Errorf("exit %d, values %v: %s", got.Exit, got.Values, l.c.Stderr())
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

// A run that could not be stopped while the gate ran is let go on once the gate has ended.
func TestGoTestStopsNothingAfterTheGate(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	at := 0
	l.step = func(look int) {
		switch {
		case at == 0 && len(l.begunNow()) == 1:
			at = look
			l.psFails.Store(true)
			l.gate(true)
		case at > 0 && look == at+3:
			l.gate(false)
			l.psFails.Store(false)
		case at > 0 && look == at+8:
			l.end("./a", 0)
		}
	}
	if got := l.run("./a"); got.Exit != 0 || got.Values["passed"] != "1" || len(l.kills) != 0 || !strings.Contains(l.c.Stderr(), "the processes cannot be listed") {
		t.Errorf("exit %d, values %v, sent %v: %s", got.Exit, got.Values, l.kills, l.c.Stderr())
	}
}
