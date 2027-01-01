package release

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// goTestHeld is the exit by which the lab ends a package that was told to stop.
const goTestHeld = -3

// psLine is one process as the system's ps prints it for goHoldPs: numbers set to the right, and spaces after the year.
func psLine(pid, parent, group, kib int) string {
	return fmt.Sprintf("%5d %5d %5d %6d Fri Jan  1 00:14:36 2027    \n", pid, parent, group, kib)
}

// table is the processes of a box on which each package of tests that runs is a go of 1024 KiB with a test program below it in a group of its own, one
// number on, which holds what the test says, else 1 KiB. Beside them is a child of process 1 that holds more than any run may.
func (l *goTestLab) table(holds map[string]int) base.Out {
	l.mu.Lock()
	defer l.mu.Unlock()
	text := psLine(1, 0, 1, 19312) + psLine(l.w.Pid, 1, l.w.Pid, 9000) + psLine(777, 1, 777, 9000000)
	for pkg, pid := range l.goes {
		text += psLine(pid, l.w.Pid, pid, 1024) + psLine(pid+1, pid, pid+1, max(holds[pkg], 1))
	}
	return base.Out{Stdout: []byte(text)}
}

func (l *goTestLab) haltedNow() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.halted)
}

const goHoldMost = 8388608 // KiB

// A package that holds more than the limit is stopped and has failed, by name and with what it held. The one before it holds exactly the limit and
// passes, as does the one after it, and nothing of theirs is signalled. No lab has a volume in memory, so this is also the run whose volume
// cannot be made: the stop does not hang on the volume.
func TestGoTestStopsAPackageOverItsMemory(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.ps = func() base.Out {
		if len(l.begunNow()) < 2 { // both are in the table that decides
			return l.table(nil)
		}
		return l.table(map[string]int{"./a": goHoldMost - 1024, "./b": goHoldMost - 1024 + 1, "./c": 5})
	}
	l.step = func(int) {
		if l.haltedNow() > 0 {
			l.end("./a", 0)
			l.end("./c", 0)
		}
	}
	got := l.run("./a", "./b", "./c")
	if got.Exit != 1 || got.Values["outcome"] != "T1" || got.Values["passed"] != "2" {
		t.Errorf("exit %d, values %v: %s", got.Exit, got.Values, l.c.Stderr())
	}
	if groups, told := l.halted["./b"]; !told || len(l.halted) != 1 || !slices.Equal(groups, []int{2001}) && !slices.Equal(groups, []int{1001}) {
		t.Errorf("told to stop, with their groups: %v", l.halted)
	}
	group := l.halted["./b"]
	want := "--- NOT ENDED: X\na stack\nMEMORY: ./b held 8388609 KiB in the processes found of its run, over the limit of 8388608 KiB; stopped: its go test and process group(s) " +
		goHoldNumbers(group) + "; not ended: X\n"
	if !strings.Contains(l.c.Stdout(), want) || strings.Count(l.c.Stdout(), "MEMORY: ") != 1 {
		t.Errorf("it says\n%s\nwithout\n%s", l.c.Stdout(), want)
	}
	if says := l.c.Stderr(); !strings.Contains(says, "release go-test: the memory of the tests was read ") || !strings.Contains(says, ", and 0 reading(s) failed; the most that one package held was 8388609 KiB of 8388608\n") {
		t.Errorf("of the readings it says %s", says)
	}
	if slices.ContainsFunc(l.asked, func(a string) bool { return strings.HasPrefix(a, "/bin/df") }) {
		t.Error("it asked for the use of a volume that is not there")
	}
}

// Only base's answer makes a package one that was stopped: this one was told to, and had ended by itself.
func TestGoTestToldToStopTooLate(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.deaf = true
	l.ps = func() base.Out { return l.table(map[string]int{"./b": goHoldMost}) }
	l.step = func(int) {
		if l.haltedNow() > 0 {
			l.end("./b", 0)
		}
	}
	if got := l.run("./b"); got.Exit != 0 || got.Values["passed"] != "1" || !strings.Contains(l.c.Stdout(), "said by ./b, exit 0\n") || strings.Contains(l.c.Stdout(), "MEMORY") {
		t.Errorf("exit %d, values %v: %s%s", got.Exit, got.Values, l.c.Stdout(), l.c.Stderr())
	}
}

// What the gate does with a package that is stopped: it is red, its line in the record has exit -1, it is not run again, and no pass is kept,
// though all that a pass is made of is there, as the same gate shows once the package holds less.
func TestGoGateStopsAPackageOverItsMemory(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	l.tools["go list ./..."], l.tools["sw_vers -productVersion"] = "ai-dlc/internal/a", "27.4"
	l.tools["iostat -n 0 -w 10 -c 2"] = strings.TrimSuffix(gateIostat, "\n")
	gate := &goGateLab{goTestLab: l.goTestLab, file: l.w.Root + "/.git/" + goGateFile}
	over := map[string]int{"ai-dlc/internal/a": goHoldMost}
	for i, c := range []struct {
		holds         map[string]int
		exit, one, to int // of the verb, of the line in the record, and how many passes are kept then
	}{{over, 1, -1, 0}, {nil, 0, 0, 1}} {
		l.ps = func() base.Out { return l.table(c.holds) }
		l.step = func(int) {
			if c.holds == nil {
				l.end("ai-dlc/internal/a", 0)
			}
		}
		got := LeadGoGate(l.w, nil)
		all := gate.kept()
		if got.Exit != c.exit || (got.Values["outcome"] == "T1") != (c.exit == 1) || len(all) != i+1 || all[i].Exit != c.one || len(l.begun) != i+1 {
			t.Errorf("run %d: exit %d, values %v, started %v, lines %+v: %s", i, got.Exit, got.Values, l.begun, all, l.c.Stderr())
		}
		if kept := len(l.records("a")); kept != c.to {
			t.Errorf("run %d: %d pass(es) kept, want %d", i, kept, c.to)
		}
	}
	if strings.Count(l.c.Stdout(), "MEMORY: ai-dlc/internal/a held 8389632 KiB") != 1 {
		t.Errorf("it says %s", l.c.Stdout())
	}
}

// A reading that fails stops nothing and is named once. A package of which every reading failed keeps no pass, by name; one of which a later reading
// worked keeps it, and so does one that no reading met. No case changes the exit.
func TestGoTestMemoryNotRead(t *testing.T) {
	t.Parallel()
	const pkg, unkept = "ai-dlc/internal/a", "the pass of ai-dlc/internal/a is not kept: its memory was not read while it ran: each reading failed\n"
	no := base.Out{Exit: 1, Stderr: []byte("ps: no")}
	for name, c := range map[string]struct {
		answers []base.Out // what ps gives, in order; the table after the last
		reads   int        // how many readings there are before the package ends
		kept    int
		says    string
	}{
		"each fails":          {[]base.Out{no, no}, 2, 0, "was read 0 time(s), and 2 reading(s) failed (the first: /bin/ps -axo pid=,ppid=,pgid=,rss=,lstart=: exit 1: ps: no)\n"},
		"a table with a gap":  {[]base.Out{{Stdout: []byte(psLine(1, 0, 1, 9000000) + " 12 1\n")}}, 1, 0, "was read 0 time(s), and 1 reading(s) failed (the first: the line of ps is not understood: \" 12 1\\n\")\n"},
		"an empty table":      {[]base.Out{{}}, 1, 0, "was read 0 time(s), and 1 reading(s) failed (the first: ps lists no process)\n"},
		"the second works":    {[]base.Out{no}, 2, 1, "was read 1 time(s), and 1 reading(s) failed (the first: /bin/ps -axo pid=,ppid=,pgid=,rss=,lstart=: exit 1: ps: no); the most that one package held was 1025 KiB of 8388608\n"},
		"it ends before them": {nil, 0, 1, "was not read: each package ended before the first reading\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newPassLab(t)
			asked := 0
			var on atomic.Int64 // the clock goes on with the verb's sleeps alone, and stands once the package is to end: no reading comes by chance
			from, sleep := time.Now(), l.w.Sleep
			l.w.Sleep = func(d time.Duration) {
				if asked < c.reads {
					on.Add(int64(d))
				}
				sleep(d)
			}
			l.w.Now = func() time.Time { return from.Add(time.Duration(on.Load())) }
			l.mute = c.reads == 0
			l.ps = func() base.Out {
				if asked++; asked <= len(c.answers) {
					return c.answers[asked-1]
				}
				return l.table(nil)
			}
			l.step = func(int) {
				if asked >= c.reads {
					l.end(pkg, 0)
				}
			}
			got := l.run(pkg)
			says := l.c.Stderr()
			if got.Exit != 0 || got.Values["passed"] != "1" || asked != c.reads || !strings.Contains(says, "the memory of the tests "+c.says) {
				t.Errorf("exit %d, values %v, %d readings: %s", got.Exit, got.Values, asked, says)
			}
			if kept := len(l.records("a")); kept != c.kept || strings.Count(says, unkept) != 1-c.kept {
				t.Errorf("%d pass(es) kept, want %d: %s", kept, c.kept, says)
			}
			if n := strings.Count(says, "how much memory the tests hold cannot be read, and no package is stopped for it until it can: "); n != min(len(c.answers), 1) {
				t.Errorf("the failure is told %d times: %s", n, says)
			}
			if c.kept == 1 { // a run in which no package runs reads nothing and says nothing of it
				l.run(pkg)
				if again := strings.TrimPrefix(l.c.Stderr(), says); !strings.Contains(again, "1 did not run") || strings.Contains(again, "the memory of the tests") || asked != c.reads {
					t.Errorf("with nothing to run: %d readings, %s", asked-c.reads, again)
				}
			}
		})
	}
}

// With a volume in memory both are read, the processes first; without one, for it could not be made, the processes alone.
func TestGoHoldBesideTheVolume(t *testing.T) {
	t.Parallel()
	ps := strings.Join(goHoldPs, " ")
	for _, made := range []bool{true, false} {
		t.Run(fmt.Sprint(made), func(t *testing.T) {
			t.Parallel()
			l := newGoMemLab(t)
			want := []string{ps}
			if made {
				want = append(want, "/bin/df -k "+l.at)
			} else {
				l.swap["/usr/bin/hdiutil attach -nomount ram://8388608 #1"] = base.Out{Exit: 1}
			}
			r := l.twoPackages(3)
			run := r.held.begin("a")
			run.started <- 4000
			r.useMemory()
			if r.look != nil || len(l.did) != 0 {
				t.Errorf("a verb in a test made a volume: %v", l.did)
			}
			r.onMemory()
			made := len(l.did)
			if err := r.all(); err != nil || r.passed != 1 || !slices.Equal(l.did[made:], want) {
				t.Errorf("%v, passed %d, it read %q, not %q", err, r.passed, l.did[made:], want)
			}
		})
	}
}

// The system's own ps, read by the function that the verbs read it with: this test is there, as a child of its parent.
func TestGoHoldTable(t *testing.T) {
	t.Parallel()
	w, _ := basetest.World(t)
	text, err := goMemRunFor(w, goMemLimit, nil, goHoldPs...) // as the verbs do, but for their limit, which a busy box can pass
	if err != nil {
		t.Fatal(err)
	}
	rows, err := goHoldTable(text)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(rows, func(r goHoldRow) bool { return r.pid == os.Getpid() })
	if at < 0 || rows[at].parent != os.Getppid() || rows[at].kib <= 0 || len(strings.Split(rows[at].start, " ")) != 5 {
		t.Errorf("of %d processes this one is number %d: %+v", len(rows), at, rows[max(at, 0)])
	}
	for _, line := range []string{"5 1 5 10 Fri Jan 1 00:14:36", "5 1 5 10 Fri Jan 1 00:14:36 2027 x", "5 1 -5 10 Fri Jan 1 00:14:36 2027", "\xff 1 5 10 Fri Jan 1 00:14:36 2027",
		"5\x00 1 5 10 Fri Jan 1 00:14:36 2027", "5\u00a01 5 10 Fri Jan 1 00:14:36 2027 x", "5 1 5 - Fri Jan 1 00:14:36 2027"} {
		if rows, err := goHoldTable([]byte(psLine(1, 0, 1, 1) + line + "\n" + psLine(2, 1, 2, 1))); err == nil {
			t.Errorf("%q is read as %+v", line, rows)
		}
	}
}

// holdRow is a process that started at s.
func holdRow(pid, parent, group, kib int, s string) goHoldRow {
	return goHoldRow{goHoldID{pid, s}, parent, group, kib}
}

// What the tables show of runs whose go are 100 and 200, children of the verb 10. Each case is the tables of a run in order, and what the last gives.
// Process 900 is a child of process 1 in no group of theirs, and is never counted.
func TestGoHoldNext(t *testing.T) {
	t.Parallel()
	box := []goHoldRow{holdRow(1, 0, 1, 7, "s"), holdRow(900, 1, 900, 5000, "s"), holdRow(10, 1, 9, 7, "s")}
	first := []goHoldRow{holdRow(100, 10, 100, 1, "s"), holdRow(101, 100, 100, 10, "s"), holdRow(102, 101, 102, 100, "s"), holdRow(103, 102, 103, 1000, "s")}
	goes := first[:2]
	type gives struct {
		held                int
		groups, stop, leave []int
	}
	for name, c := range map[string]struct {
		tables [][]goHoldRow
		want   []gives
	}{
		"what is below it, at any depth": {[][]goHoldRow{first}, []gives{{1111, []int{100, 102, 103}, []int{102, 103}, nil}}},
		// 103 lost its parent and started 104, which did too; only their group says whose they are.
		"orphans in a recorded group": {[][]goHoldRow{first, append(slices.Clone(goes), holdRow(103, 1, 103, 1000, "s"), holdRow(104, 1, 103, 2000, "t"))},
			[]gives{{3011, []int{100, 103}, []int{103}, nil}}},
		// Every member of 102 is unknown by number and start, and none is below 100: it is a stranger's. 103 stands beside it unchanged.
		"a number that came to a stranger": {[][]goHoldRow{first, append(slices.Clone(goes), holdRow(102, 1, 102, 9000, "later"), holdRow(105, 102, 102, 9000, "later"), holdRow(103, 1, 103, 1000, "s"))},
			[]gives{{1011, []int{100, 102, 103}, []int{103}, []int{102}}}},
		"the same, seen empty between": {[][]goHoldRow{first, goes, append(slices.Clone(goes), holdRow(102, 1, 102, 9000, "later"))},
			[]gives{{11, []int{100}, nil, nil}}},
		"its number is another's process": {[][]goHoldRow{{holdRow(100, 1, 100, 9000, "s"), holdRow(101, 100, 101, 9000, "s")}}, []gives{{0, nil, nil, nil}}},
		"the verb's own group is no run's": {[][]goHoldRow{append(slices.Clone(goes), holdRow(106, 101, 9, 50, "s"))},
			[]gives{{61, []int{100}, nil, nil}}},
		"the second run, and not the first": {[][]goHoldRow{append(slices.Clone(first), holdRow(200, 10, 200, 2, "s"), holdRow(201, 200, 201, 20, "s"))},
			[]gives{{1111, []int{100, 102, 103}, []int{102, 103}, nil}, {22, []int{200, 201}, []int{201}, nil}}},
		// The first had 102, which then came to a program of the second.
		"a number that stands in two runs": {[][]goHoldRow{append(slices.Clone(first), holdRow(200, 10, 200, 2, "s")),
			append(slices.Clone(goes), holdRow(103, 1, 103, 1000, "s"), holdRow(200, 10, 200, 2, "s"), holdRow(102, 200, 102, 20, "later"), holdRow(203, 200, 203, 30, "s"))},
			[]gives{{1011, []int{100, 102, 103}, []int{103}, []int{102}}, {52, []int{200, 102, 203}, []int{203}, []int{102}}}},
	} {
		runs := []goHoldRoot{{root: 100}, {root: 200}}[:len(c.want)]
		for _, table := range c.tables {
			runs = goHoldNext(runs, append(slices.Clone(box), table...), 10)
		}
		for i, want := range c.want {
			got := runs[i]
			if got.held != want.held || !slices.Equal(got.groups, want.groups) || !slices.Equal(got.stop, want.stop) || !slices.Equal(got.leave, want.leave) {
				t.Errorf("%s, run %d: held %d, groups %v, stops %v, leaves %v; want %+v", name, i, got.held, got.groups, got.stop, got.leave, want)
			}
		}
	}
}

// The line names what was signalled and what was left, and no more than that.
func TestGoHoldLine(t *testing.T) {
	t.Parallel()
	const head, end = "MEMORY: m/p held 9000000 KiB in the processes found of its run, over the limit of 8388608 KiB; stopped: its go test", "; its test program had not started\n"
	for want, r := range map[string]goHoldRoot{
		head + end: {held: 9000000},
		head + " and process group(s) 51, 52" + end: {held: 9000000, stop: []int{51, 52}},
		head + " and process group(s) 51; not signalled, for they may be another's by now: process group(s) 53" + end: {held: 9000000, stop: []int{51}, leave: []int{53}},
	} {
		if got := goTestRead(nil, time.Time{}).over("m/p", r); got != want {
			t.Errorf("it says %q, not %q", got, want)
		}
	}
}
