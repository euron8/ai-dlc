package release

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// gateRead is one line of a gate: a package, its exit and its wall, user and system seconds.
func gateRead(gate, pkg string, exit int, wall, user, system float64) goGateReading {
	starts, gits := 10, 4
	return goGateReading{Gate: gate, Width: 4, Package: pkg, Exit: exit, Wall: wall, User: user, System: system, Starts: &starts, GitStarts: &gits}
}

// A package with no pass goes first, then the longest by its last pass. A failed run is no reading of it, however late and long.
func TestGoGateOrder(t *testing.T) {
	t.Parallel()
	all := []goGateReading{gateRead("1", "./a", 0, 9, 1, 1), gateRead("1", "./b", 0, 8, 1, 1), gateRead("1", "./c", 0, 2, 1, 1), gateRead("1", "./red", 1, 99, 1, 1),
		gateRead("2", "./a", 0, 1, 1, 1), gateRead("2", "./c", 1, 99, 1, 1)}
	got := goGateOrder([]string{"./a", "./new", "./c", "./b", "./red"}, all)
	if want := []string{"./new", "./red", "./b", "./c", "./a"}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := goGateOrder([]string{"./z", "./y"}, nil); !slices.Equal(got, []string{"./z", "./y"}) {
		t.Errorf("with no reading: %v", got)
	}
}

func TestGoGateSays(t *testing.T) {
	t.Parallel()
	before := []goGateReading{
		gateRead("1", "./a", 0, 10, 5, 5), gateRead("1", "./b", 0, 20, 5, 5), gateRead("1", "./gone", 0, 1, 50, 50),
		gateRead("2", "./b", 0, 25, 6, 5), gateRead("2", "./a", 1, 90, 70, 70), // ./a failed there
	}
	now := []goGateReading{gateRead("3", "./a", 0, 11, 6, 2), gateRead("3", "./b", 0, 27.5, 6, 6)}
	now[0].Box.Processors = 30
	box := goGateBoxRead{all: []goGateShare{{20, 40, 40}, {25, 66, 9}, {24, 38, 10}, {23, 40, 37}}}
	says := func(now, before []goGateReading) string {
		return strings.Join(goGateSays(now, before, goGateWholeOf(goGateWhole{Box: now[0].Box}, now, 8*time.Second, box), box), "\n")
	}
	want := `the packages took 12.0 s of user time (60%) and 8.0 s of system time (40%); the tests started 20 programs, 8 of them git
the box during the tests, 4 reading(s) of 10 s: 24% idle on average, 9% at the lowest, 1 of them under 10%; 23% user, 46% system
the tests kept 2.5 of 30 processors busy on average
the slowest package was ./b with 27.5 s, +2.5 s against the last gate in which it passed
the packages that passed took +2.0 s of user and -2.0 s of system time against the last gate in which the same ones passed`
	if got := says(now, before); got != want {
		t.Errorf("it says\n%s\nwant\n%s", got, want)
	}
	red, blind := slices.Clone(now), slices.Clone(now)
	red[0].Exit, red[0].Wall, red[0].User = 1, 99, 99 // slower than ./b now, and left out of the change
	blind[1].Starts = nil
	dark := slices.Clone(blind)
	dark[0].GitStarts = nil
	wide := slices.Clone(before) // all but the first gate at another width
	for i := range wide[3:] {
		wide[3+i].Width = 10
	}
	for name, c := range map[string]struct {
		now, before []goGateReading
		want        string
	}{
		"a failed package is told with its last pass":   {red, before, "the slowest package was ./a with 99.0 s, +89.0 s against"},
		"and is no part of the change":                  {red, before, "took +0.0 s of user and +1.0 s of system time"},
		"never passed":                                  {now, before[4:], "the slowest package was ./b with 27.5 s; no gate before this one at 4 at once had it pass"},
		"no gate passed the same ones":                  {now, before[1:], "no gate before this one at 4 at once passed the same packages"},
		"the last pass at this width, not the last one": {now, wide, "./b with 27.5 s, +7.5 s against"},
		"no gate at this width":                         {now, wide[3:], "./b with 27.5 s; no gate before this one at 4 at once had it pass\nno gate before this one at 4 at once passed the same"},
		"no starts are known":                           {dark, before, "(40%); how many programs the tests started is not known\n"},
		"nothing before":                                {now, nil, "no gate before this one at 4 at once passed the same packages"},
		"a package whose starts are not known is told":  {blind, before, "started 10 programs, 4 of them git, without those of 1 package(s)"},
	} {
		if got := says(c.now, c.before); !strings.Contains(got, c.want) {
			t.Errorf("%s: it says\n%s\nwithout %q", name, got, c.want)
		}
	}
	for i := range red {
		red[i].Exit = 1
	}
	if got := says(red, before); !strings.Contains(got, "no gate before this one at 4 at once passed the same packages") {
		t.Errorf("with no package that passed: %s", got)
	}
}

// gateIostat is what iostat printed on a box with 10 processors' share for users, 31 for the system and 58 idle in its ten seconds.
const gateIostat = "      cpu    load average\n us sy id   1m   5m   15m\n 14 33 52  20.24 29.07 36.77\n 10 31 58  20.24 29.07 36.77\n"

// gateIostatCut is what iostat printed in a push when it gave its header a second time.
const gateIostatCut = "      cpu    load average\n us sy id   1m   5m   15m\n 15 31 55  4.24 9.27 11.19\n      cpu    load average\n us sy id   1m   5m   15m\n  7  6 88  4.38 9.21 11.16\n"

func TestGoGateIostat(t *testing.T) {
	t.Parallel()
	head, _, _ := strings.Cut(gateIostat, " 10 31")
	pair := strings.Join(strings.SplitAfter(gateIostat, "\n")[:2], "")
	first, last := strings.TrimPrefix(head, pair), " 10 31 58  20.24 29.07 36.77\n"
	line, _, _ := strings.Cut(pair, " us")
	for text, want := range map[string]goGateTaken{
		gateIostat:                                  {goGateShare{10, 31, 58}, false},
		head + "  0100  0 120.24 29.07 36.77\n":     {goGateShare{0, 100, 0}, false},
		head + "  0  0100  0.24 0.07 0.77\n":        {goGateShare{0, 0, 100}, false},
		gateIostatCut:                               {goGateShare{7, 6, 88}, true},
		head + pair + "  0  0100  0.24 0.07 0.77\n": {goGateShare{0, 0, 100}, true},
	} {
		if got, err := goGateIostat([]byte(text)); err != nil || got != want {
			t.Errorf("%q: %v, %v", text, got, err)
		}
	}
	for _, bad := range []string{
		head + pair + pair + last,      // three headers
		head + line + last,             // half of one
		head + pair[len(line):] + last, // its other half
		pair + pair + first + last,     // two before the first row
		head + pair,                    // no second row
		gateIostatCut + last,           // a third row
		head + "          disk0       cpu    load average\n    KB/t  tps  MB/s  us sy id   1m   5m   15m\n" + last,
		strings.Replace(gateIostatCut, "  7  6 88", " \x007  6 88", 1), // a NUL
		strings.Replace(gateIostatCut, "  7  6 88", " \xff7  6 88", 1), // a byte that is not UTF-8
		"", head, strings.TrimSuffix(gateIostat, "\n"), gateIostat + " 10 31 58  20.24 29.07 36.77\n", head + " 10 1 1 58  20.24 29.07 36.77\n",
		"          disk0       cpu    load average\n    KB/t  tps  MB/s  us sy id   1m   5m   15m\n 1 1 1 14 33 52  1 1 1\n 1 1 1 14 33 52  1 1 1\n"} {
		if got, err := goGateIostat([]byte(bad)); err == nil {
			t.Errorf("%q was read as %v", bad, got)
		}
	}
}

// Readings follow one another until the tests are over. One that fails is left out; three in a row
// end the readings. The one that runs when the tests end is left out where there is another. One that is cut short is counted alone.
func TestGoGateWatch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		looks string // g: a reading, x: one that fails, c: one cut short, 90 and more idle; the tests end during the last
		want  string
		says  string
	}{
		"one":                           {"g", "g", "1 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 1 of them under 10%; 0% user, 0% system"},
		"the last is left out":          {"ggg", "ggg", "2 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 2 of them under 10%; 0% user, 0% system"},
		"the last one failed":           {"ggx", "ggx", "2 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 2 of them under 10%; 0% user, 0% system; 1 more failed, the first: look 2"},
		"the third failure is the last": {"gxxx", "gxxx", "0% system; 3 more failed, the first: look 1"},
		"some fail":                     {"gxxgxxg", "gxxgxxg", "2 reading(s) of 10 s: 2% idle on average, 0% at the lowest, 2 of them under 10%; 0% user, 0% system; 4 more failed, the first: look 1"},
		"three failures in a row":       {"gxxxg", "gxxx", "1 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 1 of them under 10%; 0% user, 0% system; 3 more failed, the first: look 1; no more were taken after three failures in a row"},
		"a cut one is not weighed":      {"gcgg", "gcgg", "2 reading(s) of 10 s: 1% idle on average, 0% at the lowest, 2 of them under 10%; 0% user, 0% system; 1 more cut short by a disk that came or went"},
		"the last one was cut short":    {"ggc", "ggc", "2 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 2 of them under 10%; 0% user, 0% system; 1 more cut short by a disk that came or went"},
		"three cut short in a row":      {"gcccg", "gcccg", "1 reading(s) of 10 s: 0% idle on average, 0% at the lowest, 1 of them under 10%; 0% user, 0% system; 3 more cut short by a disk that came or went"},
		"a cut one between failures":    {"gxxcxxg", "gxxcxxg", "0% system; 4 more failed, the first: look 1; 1 more cut short by a disk that came or went"},
		"every one cut short":           {"cccc", "cccc", "no box reading: each of the 4 was cut short by a disk that came or went"},
		"none but failed and cut ones":  {"cxc", "cxc", "no box reading: look 1; 2 more cut short by a disk that came or went"},
		"none":                          {"xxxg", "xxx", "no box reading: look 0; no more were taken after three failures in a row"},
	} {
		over, did := make(chan struct{}), ""
		got := goGateWatch(over, func() (goGateTaken, error) {
			n := len(did)
			if n >= len(c.looks) {
				panic(name + ": a reading after the tests")
			}
			did += c.looks[n : n+1]
			if len(did) == len(c.looks) {
				close(over)
			}
			switch c.looks[n] {
			case 'x':
				return goGateTaken{}, fmt.Errorf("look %d", n)
			case 'c':
				return goGateTaken{goGateShare{Idle: 90 + n}, true}, nil
			}
			return goGateTaken{goGateShare{Idle: n}, false}, nil
		})
		now := []goGateReading{gateRead("1", "./a", 0, 1, 1, 1)}
		whole := goGateWholeOf(goGateWhole{Gate: "1"}, now, 0, got)
		line, err := json.Marshal(whole)
		if err != nil {
			t.Fatal(err)
		}
		cut := ""
		if n := strings.Count(did, "c"); n > 0 {
			cut = fmt.Sprintf(`,"cut_readings":%d`, n)
		}
		dark := strings.HasPrefix(c.says, "no box reading")
		if !strings.Contains(string(line), fmt.Sprintf(`"failed_readings":%d%s,"readings_ended_early":`, strings.Count(did, "x"), cut)) || strings.Contains(string(line), `"load":null`) != dark {
			t.Errorf("%s: the record holds %s", name, line)
		}
		if all, bad := goGateReadings(line); len(all) != 0 || bad != 0 {
			t.Errorf("%s: read as %v, %d bad line(s): %s", name, all, bad, line)
		}
		says := goGateSays(now, nil, whole, got)
		if whole.Failed != strings.Count(did, "x") || got.cut != strings.Count(did, "c") || whole.Ended != strings.Contains(c.says, "no more") {
			t.Errorf("%s: %d cut short, the line of the gate: %+v", name, got.cut, whole)
		}
		if did != c.want || !strings.HasSuffix(says[1], c.says) || says[2] != "how many processors the tests kept busy is not known" {
			t.Errorf("%s: %s, it says %q", name, did, says[1:3])
		}
	}
}

// The runner with commands that wait for one another: each ends when as many run as may, and a run that let fewer in would not end. At
// every width all run, no more at once than that, and the answers are the same.
func TestGoTestRunnerWidth(t *testing.T) {
	t.Parallel()
	const packages = 48
	for _, width := range []int{1, 2, 24} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Parallel()
			looks := 0
			w := base.World{Now: time.Now, Stdout: io.Discard, Stderr: io.Discard, Sleep: func(time.Duration) {
				if looks++; looks > 20000 {
					panic("the runner does not end")
				}
				time.Sleep(time.Millisecond)
			}}
			var queue []string
			for i := range packages {
				queue = append(queue, fmt.Sprintf("p%02d", i))
			}
			var mu sync.Mutex
			met := sync.NewCond(&mu)
			runs, most, came := 0, 0, map[int]int{}
			r := newGoTestRun(&leadDesk{W: w, Verb: "v"}, slices.Clone(queue), width, func(pkg string) base.Out {
				i := slices.Index(queue, pkg)
				mu.Lock()
				defer mu.Unlock()
				runs++
				most = max(most, runs)
				came[i/width]++
				met.Broadcast()
				for came[i/width] < width {
					met.Wait()
				}
				runs--
				return base.Out{Exit: map[bool]int{true: 1}[i%5 == 3]}
			})
			var ran []string
			r.ended = func(e goTestEnd) { ran = append(ran, e.pkg) }
			if err := r.all(); err != nil {
				t.Fatal(err)
			}
			slices.Sort(ran)
			slices.Sort(r.failed)
			if most != width || !slices.Equal(ran, queue) || r.passed != 39 || len(r.failed) != 9 || r.failed[0] != "p03" || r.failed[8] != "p43" {
				t.Errorf("%d at once, ran %v, passed %d, failed %v", most, ran, r.passed, r.failed)
			}
		})
	}
}

// goGateLab is a goTestLab with the other commands of the gate stood in for. Each package counts three starts, one of them git.
type goGateLab struct {
	*goTestLab
	packages     []string
	list, macos  base.Out
	iostat       base.Out
	reads        atomic.Int32 // how many iostat run now
	cache, file  string
	startsHanded int
}

func newGoGateLab(t *testing.T, packages ...string) *goGateLab {
	l := &goGateLab{goTestLab: newGoTestLab(t), packages: packages, iostat: base.Out{Stdout: []byte(gateIostat)}, macos: base.Out{Stdout: []byte("27.4\n")}, cache: t.TempDir()}
	l.c.SetEnv(goTestCacheEnv, l.cache)
	l.c.SetEnv(goGateWidthEnv, "1") // so that the order is seen
	l.file = l.w.Root + "/.git/" + goGateFile
	l.step = l.ends()
	l.tools["go version"] = "go version go9 x/y"
	inner := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		argv := c.Argv
		if argv[0] == "/usr/bin/env" {
			argv = argv[2+slices.IndexFunc(argv[2:], func(a string) bool { return !strings.Contains(a, "=") }):]
		}
		switch strings.Join(argv, " ") {
		case "go list ./...":
			if l.list.Exit != 0 {
				return l.list
			}
			return base.Out{Stdout: []byte(strings.Join(l.packages, "\n") + "\n")}
		case "sw_vers -productVersion":
			return l.macos
		case "iostat -n 0 -w 10 -c 2":
			l.reads.Add(1)
			defer l.reads.Add(-1)
			time.Sleep(time.Millisecond)
			return l.iostat
		}
		out := inner(c)
		if len(argv) > 1 && argv[1] == "test" {
			out.User, out.System = 2*time.Second, time.Second
			for _, kv := range c.Argv {
				if at, named := strings.CutPrefix(kv, base.StartsFileEnv+"="); named {
					l.mu.Lock()
					l.startsHanded++
					l.mu.Unlock()
					if text, err := os.ReadFile(at); err != nil || string(text) != "tree "+l.w.Root+"\n" || filepath.Dir(at) != l.cache {
						l.Errorf("the starts file %s: %q, %v", at, text, err)
					}
					os.WriteFile(at, append(base.StartsHead(l.w.Root), ".g."...), 0o644)
				}
			}
		}
		return out
	}
	return l
}

// keep writes the record that the gates before this one left.
func (l *goGateLab) keep(all ...goGateReading) {
	l.Helper()
	var text []byte
	for _, r := range all {
		line, err := json.Marshal(r)
		if err != nil {
			l.Fatal(err)
		}
		text = append(append(text, line...), '\n')
	}
	if err := os.WriteFile(l.file, text, 0o644); err != nil {
		l.Fatal(err)
	}
}

func (l *goGateLab) kept() []goGateReading {
	text, err := os.ReadFile(l.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	all, bad := goGateReadings(text)
	if err != nil || bad != 0 {
		l.Errorf("%v, %d bad line(s): %s", err, bad, text)
	}
	return all
}

// ends lets every package that runs pass, but for those named.
func (l *goGateLab) ends(failed ...string) func(int) {
	return func(int) {
		for _, p := range l.packages {
			l.end(p, map[bool]int{true: 1}[slices.Contains(failed, p)])
		}
	}
}

// A gate from its first word to its last, with one package that fails beside two that pass. Each has its line in the record as soon as
// it ended, so that a gate that is stopped keeps them.
func TestGoGate(t *testing.T) {
	t.Parallel()
	l := newGoGateLab(t, "./a", "./b", "./c")
	git(t, l.w, "commit", "-q", "--allow-empty", "-m", "one")
	l.keep(gateRead("1", "./a", 0, 5, 1, 1), gateRead("1", "./b", 0, 9, 1, 1))
	ends, early := l.ends("./b"), 0
	l.step = func(look int) {
		if begun := l.begunNow(); len(begun) > 0 {
			if kept := l.kept(); len(kept) != 2+len(begun)-1 && len(kept) != 2+len(begun) {
				t.Errorf("%d started and %d lines are kept", len(begun), len(kept))
			} else if len(begun) < 3 && len(kept) > 2 {
				early++
			}
		}
		ends(look)
	}
	got := LeadGoGate(l.w, nil)
	if got.Exit != 1 || got.Values["outcome"] != "T1" || got.Values["passed"] != "2" || l.most != 1 || !slices.Equal(l.begun, []string{"./c", "./b", "./a"}) {
		t.Fatalf("exit %d, values %v, started %v, %d at once: %s", got.Exit, got.Values, l.begun, l.most, l.c.Stderr())
	}
	if out := l.c.Stdout(); strings.Count(out, "said by ") != 3 {
		t.Errorf("standard output: %s", out)
	}
	if argv := strings.Join(l.argv, " "); !strings.HasPrefix(argv, "go test -count=1 -p 1 -timeout=0 -json ./a -args -test.testlogfile="+l.cache+"/run-") || early == 0 {
		t.Errorf("started %q, a line was seen %d times before the last package began", argv, early)
	}
	if left, err := os.ReadDir(l.cache); err != nil || len(left) != 0 || l.startsHanded != 3 {
		t.Errorf("starts files that stay: %v %v; %d were handed out", left, err, l.startsHanded)
	}
	all := l.kept()
	if len(all) != 5 {
		t.Fatalf("%d lines are kept", len(all))
	}
	head := strings.TrimSpace(git(t, l.w, "rev-parse", "HEAD"))
	for i, pkg := range l.begun {
		r := all[2+i]
		if r.Package != pkg || r.Width != 1 || r.Exit != map[string]int{"./b": 1}[pkg] || r.User != 2 || r.System != 1 || r.Wall < 0 || *r.Starts != 3 || *r.GitStarts != 1 ||
			r.Gate != all[2].Gate || !strings.HasSuffix(r.Gate, " "+itoa(l.w.Pid)) || r.Commit != head || r.Box != (goGateBox{runtime.NumCPU(), "27.4", "go version go9 x/y"}) {
			t.Errorf("the line of %s: %+v", pkg, r)
		}
	}
	for _, want := range []string{
		"1 package(s) at a time: from AI_DLC_FIXTURE_JOBS\n",
		"2 package(s) passed, 1 failed, 0 did not run for they passed before\n",
		"6.0 s of user time (67%) and 3.0 s of system time (33%); the tests started 9 programs, 3 of them git\n",
		" reading(s) of 10 s: 58% idle on average, 58% at the lowest, 0 of them under 10%; 10% user, 31% system\n",
		fmt.Sprintf(" of %d processors busy on average\n", runtime.NumCPU()),
	} {
		if strings.Count(l.c.Stderr(), want) != 1 {
			t.Errorf("it does not say %q once: %s", want, l.c.Stderr())
		}
	}
	t.Logf("%s", l.c.Stderr())

	text, err := os.ReadFile(l.file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
	var whole goGateWhole
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &whole); err != nil || len(lines) != 6 || whole.Load == nil || whole.Load.Readings < 1 {
		t.Fatalf("%v, the last of %d lines: %s", err, len(lines), lines[len(lines)-1])
	}
	if whole.Gate != all[2].Gate || whole.Commit != head || whole.Width != 1 || whole.Packages != 3 || whole.User != 6 || whole.System != 3 || whole.Wall <= 0 || whole.Box != all[2].Box || whole.Load.Lowest != 58 {
		t.Errorf("the line of the gate: %s", lines[len(lines)-1])
	}
}

// What keeps the tests from being run, and what is only told.
func TestGoGateFaults(t *testing.T) {
	t.Parallel()
	dir := func(l *goGateLab, at string) {
		if err := os.Mkdir(at, 0o755); err != nil {
			l.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		set    func(l *goGateLab)
		args   []string
		exit   int
		row    string
		starts int
		says   []string // each once
		kept   int      // -1: not looked at
	}{
		"nothing wrong, and no record yet": {set: func(l *goGateLab) {}, starts: 2, kept: 2, says: []string{"started 6 programs, 2 of them git\n", "58% idle"}},
		"an argument":                      {set: func(l *goGateLab) {}, args: []string{"./a"}, exit: 2, says: []string{"it takes no argument"}},
		"a module that go cannot read": {set: func(l *goGateLab) { l.list = base.Out{Exit: 1, Stderr: []byte("expected 'package'\n")} }, exit: 2,
			says: []string{"cannot run: go list: exit 1", "expected 'package'"}},
		"a test does not start": {set: func(l *goGateLab) { l.step = func(int) { l.end("./a", -1) } }, exit: 2, starts: 1,
			says: []string{"no such program"}},
		"iostat is not understood": {set: func(l *goGateLab) { l.iostat.Stdout = []byte("cpu\n") }, starts: 2, says: []string{"no box reading: iostat: not understood: ", "2 package(s) passed, 0 failed"}, kept: 2},
		"iostat is cut short every time": {set: func(l *goGateLab) { l.iostat.Stdout = []byte(gateIostatCut) }, starts: 2,
			says: []string{"no box reading: each of the ", " was cut short by a disk that came or went\n", "2 package(s) passed, 0 failed"}, kept: 2},
		"iostat does not start": {set: func(l *goGateLab) { l.iostat = base.Out{Exit: -1, Err: errors.New("no such program")} }, starts: 2,
			says: []string{"no box reading: iostat: exit -1, no such program", "2 package(s) passed, 0 failed"}, kept: 2},
		"iostat fails":            {set: func(l *goGateLab) { l.iostat.Exit = 1 }, starts: 2, says: []string{"no box reading: iostat: exit 1, "}, kept: 2},
		"the system is not known": {set: func(l *goGateLab) { l.macos = base.Out{Exit: 1} }, starts: 2, says: []string{"sw_vers -productVersion: exit 1"}, kept: 2},
		"no place to count in": {set: func(l *goGateLab) { l.c.SetEnv(goTestCacheEnv, l.file+"/none") }, starts: 2,
			says: []string{"how many programs the tests started is not known\n"}, kept: -1},
		"no record can be there": {set: func(l *goGateLab) { dir(l, l.file) }, starts: 2, says: []string{"it counts as empty", "is not written down"}, kept: -1},
		"lines that are none": {set: func(l *goGateLab) {
			if err := os.WriteFile(l.file, []byte("half a li\n{}\nnull\n{\"gate\":\"1\"}\n"), 0o644); err != nil {
				l.Fatal(err)
			}
		}, starts: 2, says: []string{"4 line(s) cannot be read"}, kept: -1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newGoGateLab(t, "./a", "./b")
			c.set(l)
			got := LeadGoGate(l.w, c.args)
			if n := l.reads.Load(); n != 0 {
				t.Errorf("the verb has ended and %d iostat run", n)
			}
			if got.Exit != c.exit || got.Values["outcome"] != c.row || len(l.begun) != c.starts {
				t.Errorf("exit %d, values %v, started %v: %s", got.Exit, got.Values, l.begun, l.c.Stderr())
			}
			for _, says := range c.says {
				if strings.Count(l.c.Stderr(), says) != 1 {
					t.Errorf("it does not say %q once: %s", says, l.c.Stderr())
				}
			}
			if c.kept >= 0 {
				if all := l.kept(); len(all) != c.kept {
					t.Errorf("kept: %+v", all)
				}
			}
		})
	}
}

// How many packages run at once: the default, or the variable's number. The packages end only when as many run as may.
func TestGoGateWidth(t *testing.T) {
	t.Parallel()
	const none = "the default, for AI_DLC_FIXTURE_JOBS is no number above 0"
	for _, c := range []struct {
		text string
		want int
		from string
	}{{"", 12, "the default"}, {"2", 2, "from AI_DLC_FIXTURE_JOBS"}, {"12", 12, "from AI_DLC_FIXTURE_JOBS"}, {"many", 12, none}, {"0", 12, none}, {"-1", 12, none}, {"99", 99, "from AI_DLC_FIXTURE_JOBS"}} {
		t.Run(c.text, func(t *testing.T) {
			t.Parallel()
			packages := strings.Fields("./a ./b ./c ./d ./e ./f ./g ./h ./i ./j ./k ./l ./m ./n") // more than the default
			l := newGoGateLab(t, packages...)
			l.c.SetEnv(goGateWidthEnv, c.text)
			atOnce, inner := min(c.want, len(packages)), l.w.Run
			var given []string
			l.w.Run = func(cmd base.Cmd) base.Out {
				if slices.Contains(cmd.Argv, "test") {
					l.mu.Lock()
					given = append(given, fmt.Sprint(cmd.Env, strings.Contains(strings.Join(cmd.Argv, " "), goGateWidthEnv)))
					l.mu.Unlock()
				}
				return inner(cmd)
			}
			full := false
			ends := l.step
			l.step = func(look int) {
				l.mu.Lock()
				full = full || len(l.runs) >= atOnce
				now := full
				l.mu.Unlock()
				if now {
					ends(look)
				}
			}
			got := LeadGoGate(l.w, nil)
			if says := fmt.Sprintf("release go-gate: %d package(s) at a time: %s\n", c.want, c.from); strings.Count(l.c.Stderr(), says) != 1 {
				t.Errorf("it does not say %q once: %s", says, l.c.Stderr())
			}
			if got.Exit != 0 || got.Values["passed"] != "14" || l.most != atOnce {
				t.Errorf("exit %d, values %v, %d at once, want %d", got.Exit, got.Values, l.most, atOnce)
			}
			if want := slices.Repeat([]string{"[] false"}, 14); !slices.Equal(given, want) {
				t.Errorf("the variable is given: %v", given)
			}
		})
	}
}

// The push hook adds a line of its own to the record. It is no reading and no fault, with go-gate's name in it and without; one that holds
// no stage is a fault.
func TestGoGateReadingsPassOverTheHook(t *testing.T) {
	t.Parallel()
	pkg := `{"gate":"1","commit":"c","width":4,"package":"./a","exit":0,"wall":5,"user":1,"system":1}` + "\n"
	stages := `"stages":[{"stage":"go vet","exit":0,"wall":3,"user":1.250,"system":null}]}` + "\n"
	for line, want := range map[string]int{
		`{"hook":"2 7","gate":"2 9","commit":"c","width":4,` + stages:             0,
		`{"hook":"2 7","gate":null,"commit":"c","width":null,` + stages:           0,
		`{"hook":"2 7","gate":null,"commit":"c","width":null,"stages":[]}` + "\n": 1,
	} {
		if all, bad := goGateReadings([]byte(pkg + line + pkg)); len(all) != 2 || bad != want {
			t.Errorf("%d readings and %d bad line(s), want 2 and %d: %s", len(all), bad, want, line)
		}
	}
}

// A record that ends inside a line, as a full disk leaves it, loses that line and none after it.
func TestGoGateAfterACutLine(t *testing.T) {
	t.Parallel()
	l := newGoGateLab(t, "./a", "./b")
	l.keep(gateRead("1", "./a", 0, 5, 1, 1), gateRead("1", "./b", 0, 9, 1, 1))
	text, err := os.ReadFile(l.file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.file, text[:len(text)-9], 0o644); err != nil {
		t.Fatal(err)
	}
	got := LeadGoGate(l.w, nil)
	text, err = os.ReadFile(l.file)
	if all, bad := goGateReadings(text); got.Exit != 0 || err != nil || len(all) != 3 || bad != 1 || strings.Contains(string(text), "\n\n") {
		t.Errorf("exit %d, %v, %d readings and %d bad line(s):\n%s", got.Exit, err, len(all), bad, text)
	}
}

// The verb as the program itself, ended by a signal while a package's tests and iostat run, both of which would run on: neither is left,
// and the record has no line for the gate.
func TestGoGateEndedByASignal(t *testing.T) {
	t.Parallel()
	// A program cannot take a signal that was ignored when it started: with a handler here, no child starts so.
	ints := make(chan os.Signal, 1)
	signal.Notify(ints, os.Interrupt)
	t.Cleanup(func() { signal.Stop(ints) })
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			w, _ := basetest.World(t)
			dir := t.TempDir()
			// iostat is found on the caller's PATH. go is the real one, for the verb looks for it in no other place than its own.
			stand := testSh + "echo $$ > '" + dir + "/iostat.new'; mv '" + dir + "/iostat.new' '" + dir + "/iostat.pid'; exec sleep 600\n"
			if err := os.WriteFile(dir+"/iostat", []byte(stand), 0o755); err != nil {
				t.Fatal(err)
			}
			put(t, w, "core/scripts/go/go.mod", "module x\n\ngo 1.27\n")
			put(t, w, "core/scripts/go/a/a_test.go", fmt.Sprintf(`package a

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func TestA(t *testing.T) {
	if os.WriteFile(%[1]q, []byte(strconv.Itoa(os.Getpid())), 0o644) != nil || os.Rename(%[1]q, %[2]q) != nil {
		t.Fatal("the pid is not written down")
	}
	time.Sleep(9 * time.Minute)
}
`, dir+"/go.new", dir+"/go.pid"))
			cmd := exec.Command(os.Args[0], "-test.run=^TestLeadProgram$", "--", "release", "go-gate")
			cmd.Dir = w.Root
			cmd.Env = append(basetest.CleanEnv(), "AI_DLC_LEAD_PROGRAM=yes", "PATH="+dir+":"+os.Getenv("PATH"), leadHomeEnv+"="+t.TempDir(), "AI_DLC_PROJECT_ROOT="+w.Root, goTestCacheEnv+"="+dir)
			var out bytes.Buffer
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			there := func(name string) bool { _, err := os.Stat(dir + "/" + name + ".pid"); return err == nil }
			for limit := time.Now().Add(5 * time.Minute); !there("iostat") || !there("go"); {
				if time.Now().After(limit) {
					cmd.Process.Signal(syscall.SIGTERM)
					<-ended
					t.Fatalf("after five minutes iostat runs: %v, the tests run: %v\n%s", there("iostat"), there("go"), out.String())
				}
				select {
				case err := <-ended:
					t.Fatalf("it ended before the signal: %v\n%s", err, out.String())
				case <-time.After(5 * time.Millisecond):
				}
			}
			if err := cmd.Process.Signal(sig); err != nil {
				t.Fatal(err)
			}
			if err := <-ended; err == nil {
				t.Errorf("it ended with exit 0: %s", out.String())
			}
			for _, name := range []string{"iostat", "go"} {
				text, _ := os.ReadFile(dir + "/" + name + ".pid")
				pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
				if err != nil {
					t.Fatal(err)
				}
				// A process that has ended answers until its parent, or the system, has collected it.
				err = syscall.Kill(pid, 0)
				for limit := time.Now().Add(time.Minute); err != syscall.ESRCH && time.Now().Before(limit); err = syscall.Kill(pid, 0) {
					time.Sleep(5 * time.Millisecond)
				}
				if err != syscall.ESRCH {
					t.Errorf("%s runs on: %v", name, err)
					syscall.Kill(pid, syscall.SIGKILL)
				}
			}
			if text, err := os.ReadFile(w.Root + "/.git/" + goGateFile); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the record: %q %v", text, err)
			}
		})
	}
}
