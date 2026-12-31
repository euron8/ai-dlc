package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
)

const sessionTestProbe = "AI_DLC_SUITE_ADMISSION_PROBE"

// sessionTestAdmit is a World with a commit, its admission state in a directory of its own, and a probe that
// answers with the number in the file it is returned with.
func sessionTestAdmit(t *testing.T, opts ...basetest.Option) (w base.World, c *basetest.Control, state string, probe func(exit int)) {
	t.Helper()
	w, c = sessionTestWorld(t, opts...)
	state, probe = sessionTestAdmission(t, c)
	return w, c, state, probe
}

func sessionTestAdmission(t *testing.T, c *basetest.Control) (state string, probe func(exit int)) {
	t.Helper()
	state = t.TempDir()
	c.SetEnv("AI_DLC_SUITE_ADMISSION_DIR", state)
	answer := filepath.Join(t.TempDir(), "answer")
	probe = func(exit int) {
		if err := os.WriteFile(answer, []byte(strconv.Itoa(exit)), 0o644); err != nil {
			t.Fatal(err)
		}
		c.SetEnv(sessionTestProbe, "exit $(cat '"+answer+"')")
	}
	return state, probe
}

func sessionTestDirs(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	names, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, n := range names {
		out = append(out, n.Name())
	}
	return strings.Join(out, " ")
}

// An interrupt of the suite's group ends the call also when the suite survives it, but only one that holds the lock.
func TestSessionAdmitGroup(t *testing.T) {
	w, _, _, probe := sessionTestAdmit(t)
	run, got, outlast := w.Run, base.GroupSignals(-1), false
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 2 && c.Argv[2] == `"$@"` {
			got, outlast = c.Group, c.Outlast
		}
		return run(c)
	}
	SessionAdmit(w, []string{"--", "true"})
	if got != base.GroupShared || outlast {
		t.Errorf("with no probe: %d, %v", got, outlast)
	}
	probe(0)
	SessionAdmit(w, []string{"--ticket", "a", "--", "true"})
	if got != base.GroupSharedINT || !outlast {
		t.Errorf("with a probe: %d, %v", got, outlast)
	}
}

func TestSessionAdmitArguments(t *testing.T) {
	w, _, state, probe := sessionTestAdmit(t)
	probe(0)
	for _, args := range [][]string{{}, {"true"}, {"--"}, {"--ticket", "a"}, {"--ticket", "--", "true"}, {"--ticket", "", "--", "true"}, {"--ticket", "a/b", "--", "true"},
		{"--ticket", "a b", "--", "true"}, {"--ticket", "a\u00a0b", "--", "true"}, {"--ticket", "a\nb", "--", "true"}, {"--sprint", "7a", "--", "true"},
		{"--sprint", "\u0667", "--", "true"}, {"--probe" + "-only", "--", "true"}, {"--capture", "gone/c.txt", "--", "true"}, {"--capture", ".", "--", "true"}} {
		if r := SessionAdmit(w, args); r.Exit != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	if got := sessionTestDirs(t, state); got != "" && got != "logs" {
		t.Errorf("a refused call made %s", got)
	}
}

// With no probe the suite runs at once: no ticket, no lock, no wait, and its exit is told apart.
func TestSessionAdmitNoProbe(t *testing.T) {
	w, c, state, _ := sessionTestAdmit(t, basetest.In("sub"))
	w.Sleep = func(time.Duration) { t.Error("it waited") }
	w.Lock = func(base.LockSpec) (func(), error) { t.Error("it took a lock"); return nil, os.ErrExist }
	r := SessionAdmit(w, []string{"--ticket", "t1", "--sprint", "7", "--", "sh", "-c", "pwd; echo err >&2"})
	sessionTestWant(t, "passed", r, 0, "passed")
	if c.Stdout() != w.Cwd+"\nSUITE-ADMISSION: SUITE-EXIT 0\n" || c.Stderr() != "err\n" || r.Values["ticket"] != "" {
		t.Errorf("%q %q %v", c.Stdout(), c.Stderr(), r.Values)
	}
	for _, x := range []struct {
		argv []string
		exit string
	}{{[]string{"sh", "-c", "exit 75"}, "75"}, {[]string{"sh", "-c", "exit 2"}, "2"}, {[]string{"no-such-command-here"}, "127"}, {[]string{"sh", "-c", "kill -9 $$"}, "137"}} {
		r := SessionAdmit(w, append([]string{"--"}, x.argv...))
		sessionTestWant(t, "failed", r, 1, "failed")
		if r.Values["suite_exit"] != x.exit || !strings.HasSuffix(c.Stdout(), "SUITE-EXIT "+x.exit+"\n") {
			t.Errorf("%v: %v", x.argv, r.Values)
		}
	}
	if got := sessionTestDirs(t, state); got != "" {
		t.Errorf("it made %s", got)
	}
}

func TestSessionAdmitQueue(t *testing.T) {
	w, c, state, probe := sessionTestAdmit(t)
	probe(3)
	mark := filepath.Join(t.TempDir(), "ran")
	call := func(more ...string) base.Result {
		return SessionAdmit(w, append(append([]string{"--ticket", "t1"}, more...), "--", "touch", mark, "it's"))
	}
	ticketFirst := true
	sleep := w.Sleep
	w.Sleep = func(d time.Duration) {
		ticketFirst = ticketFirst && strings.HasPrefix(c.Stdout(), "SUITE-ADMISSION: TICKET t1\n")
		if pid, _ := os.ReadFile(state + "/lock/pid"); string(pid) == strconv.Itoa(w.Pid)+"\n" {
			t.Error("it sleeps with the lock held")
		}
		sleep(d)
	}
	for i := 1; i < SessionMaxRefusals; i++ {
		start := w.Now()
		sessionTestWant(t, "queued", call(), 1, "queued")
		if d := w.Now().Sub(start); d != sessionSliceDefault {
			t.Errorf("a slice lasted %v", d)
		}
		sessionTestHas(t, "queued", c.Stdout(), "QUEUED ticket=t1 reason=refused refusals="+strconv.Itoa(i)+"/6")
	}
	if !ticketFirst {
		t.Error("the ticket line came after a wait")
	}

	// A lock another process holds spends nothing.
	c.SetAlive(4242, basetest.Start)
	hold := func() {
		if err := os.MkdirAll(state+"/lock", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state+"/lock/pid", []byte("4242\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hold()
	probe(0)
	sessionTestWant(t, "busy", call(), 1, "queued")
	sessionTestHas(t, "busy", c.Stdout(), "reason=busy refusals=5/6")
	if _, err := os.Lstat(mark); err == nil {
		t.Fatal("the suite ran beside another one")
	}
	c.SetDead(4242)

	// The sixth refusal escalates, but not without a sprint; nothing is probed from then on.
	probe(3)
	if r := call(); r.Exit != 2 || !strings.Contains(c.Stderr(), "needs --sprint") {
		t.Errorf("no sprint: %+v", r)
	}
	probe(0)
	at := len(c.Stdout())
	sessionTestWant(t, "escalate", call("--sprint", "7"), 1, "escalate")
	want := "SUITE-ADMISSION: TICKET t1\n## [SUITE-ADMISSION] [S7] [t1] - "
	sessionTestHas(t, "the verb that queued", c.Stdout()[at:], "Running the suite through "+sessionProgram+"session admit; ")
	if said := c.Stdout()[at:]; !strings.HasPrefix(said, want) || !strings.Contains(said, "command: touch "+mark+" it\\'s \n") {
		t.Errorf("the entry:\n%s", said)
	}
	at = len(c.Stdout())
	r := SessionAdmit(w, []string{"--ticket", "t1", "--sprint", "7", "--", "true"})
	if sessionTestWant(t, "the same ticket again", r, 1, "escalate"); !strings.Contains(c.Stdout()[at:], "**Status:** HARD_BLOCK") {
		t.Error("the ticket that holds the entry did not get it again")
	}

	// Another ticket gets a reference to it, and an admitted run closes it.
	if err := os.WriteFile(state+"/tickets/t2.refusals", []byte("5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	probe(3)
	at = len(c.Stdout())
	sessionTestWant(t, "a second ticket", SessionAdmit(w, []string{"--ticket", "t2", "--sprint", "8", "--", "true"}), 1, "escalate")
	if said := c.Stdout()[at:]; strings.Contains(said, "HARD_BLOCK") || !strings.Contains(said, "[S7] [t1] stands") {
		t.Errorf("a second entry:\n%s", said)
	}
	probe(0)
	sessionTestWant(t, "admitted", SessionAdmit(w, []string{"--ticket", "t3", "--", "touch", mark}), 0, "passed")
	if got := sessionTestDirs(t, state); got != "tickets" {
		t.Errorf("after an admitted run: %s", got)
	}
}

// A lock that cannot be made is no other suite's: refused at once, with no refusal spent.
func TestSessionAdmitNoLock(t *testing.T) {
	w, c, state, probe := sessionTestAdmit(t)
	probe(0)
	if err := os.MkdirAll(state+"/tickets", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(state, 0o755) })
	w.Sleep = func(time.Duration) { t.Fatal("it waited") }
	if r := SessionAdmit(w, []string{"--ticket", "t1", "--", "echo", "ran"}); r.Exit != 2 || strings.Contains(c.Stdout(), "ran") || strings.Contains(c.Stdout(), "QUEUED") {
		t.Errorf("%+v %q", r, c.Stdout())
	}
	sessionTestHas(t, "why", c.Stderr(), "lock cannot be taken", "permission denied")
}

func TestSessionAdmitAdmitted(t *testing.T) {
	w, c, state, probe := sessionTestAdmit(t)
	probe(3)
	SessionAdmit(w, []string{"--ticket", "t1", "--", "true"})
	// Refused at first, admitted later in the slice; the lock is held while the suite runs, under this pid.
	sleeps := 0
	sleep := w.Sleep
	w.Sleep = func(d time.Duration) {
		if sleeps++; sleeps == 2 {
			probe(0)
		}
		sleep(d)
	}
	r := SessionAdmit(w, []string{"--ticket", "t1", "--", "cat", state + "/lock/pid"})
	sessionTestWant(t, "admitted", r, 0, "passed")
	sessionTestHas(t, "the lock", c.Stdout(), "\n"+strconv.Itoa(w.Pid)+"\n")
	if sleeps != 2 || r.Values["ticket"] != "t1" {
		t.Errorf("%d sleeps, %v", sleeps, r.Values)
	}
	if got := sessionTestDirs(t, state) + "|" + sessionTestDirs(t, state+"/tickets"); got != "tickets|" {
		t.Errorf("left %s", got)
	}

	probe(1)
	if r := SessionAdmit(w, []string{"--", "true"}); r.Exit != 2 || !strings.Contains(c.Stderr(), "PROBE-ERROR rc=1") {
		t.Errorf("a probe error: %+v", r)
	}
	if got := sessionTestDirs(t, state); got != "tickets" {
		t.Errorf("a probe error left %s", got)
	}
	probe(0)
	for _, name := range []string{"SLICE", "POLL"} {
		c.SetEnv("AI_DLC_SUITE_ADMISSION_"+name, "5m")
		if r := SessionAdmit(w, []string{"--", "true"}); r.Exit != 2 {
			t.Errorf("%s: %+v", name, r)
		}
		c.SetEnv("AI_DLC_SUITE_ADMISSION_"+name, "")
	}
	at := len(c.Stdout())
	SessionAdmit(w, []string{"--", "true"})
	if said := c.Stdout()[at:]; !strings.HasPrefix(said, "SUITE-ADMISSION: TICKET t2030") {
		t.Errorf("no ticket of its own: %q", said)
	}
}

// A signal stops the suite before the lock is free. The exit functions run between the two: one of the test's own looks there. The suite
// ends once the call is seen to wait for it, or is killed when its time is up: which of the two decides nothing.
func TestSessionAdmitSignal(t *testing.T) {
	w, _, state, probe := sessionTestAdmit(t)
	probe(0)
	e := base.NewExits()
	w.Run = base.OSRunExits(w.Cwd, basetest.CleanEnv, e)
	alive := func(int) (time.Time, bool) { return time.Time{}, true }
	w.Lock = base.OSLockExits(w.Pid, alive, e)
	w = w.WithExits(e)
	started, end := state+"/started", state+"/end"
	var looking atomic.Bool
	w.AtExit(func(x base.World) {
		looking.Store(true)
		if data, err := os.ReadFile(state + "/lock/pid"); err != nil || strings.TrimSpace(string(data)) != strconv.Itoa(w.Pid) {
			t.Errorf("when the exit functions ran the lock held %q (%v)", data, err)
		}
		pid, err := os.ReadFile(started)
		if err != nil {
			t.Error(err)
		}
		suite, own, answers := strings.TrimSpace(string(pid)), strconv.Itoa(os.Getpid()), false
		out := x.Run(base.Cmd{Argv: []string{"ps", "-o", "pid=,state=", "-p", suite + "," + own}})
		for _, l := range strings.Split(string(out.Stdout), "\n") {
			switch f := strings.Fields(l); {
			case len(f) != 2:
			case f[0] == own: // asked for beside the suite: without it ps has told nothing
				answers = true
			case f[0] == suite && !strings.HasPrefix(f[1], "Z"): // Z: ended, and not collected yet
				t.Errorf("when the exit functions ran the suite was in state %s", f[1])
			}
		}
		if !answers || suite == "" {
			t.Errorf("ps did not tell of the suite, %q: %+v", suite, out)
		}
	})
	go SessionAdmit(w, []string{"--", "sh", "-c", `trap '' TERM; echo $$ > "$1.new"; mv "$1.new" "$1"; while [ ! -e "$2" ] && kill -0 "$3" 2>/dev/null; do sleep 0.05; done`, "x", started, end, strconv.Itoa(os.Getpid())})
	routine.Until(func() bool { _, err := os.Lstat(started); return err == nil })
	caller, over, told := routine.Self(), make(chan struct{}), make(chan struct{})
	go func() { // a call that does not wait has its exit functions run, or is over, with the suite running
		defer close(told)
		routine.Until(func() bool {
			waits := caller.Waits(routine.Select) || caller.Waits(routine.Receive)
			return waits && !looking.Load() // asked last: a wait of the exit function's own is none for the suite
		}, func() bool {
			select {
			case <-over:
				return true
			default:
				return false
			}
		})
		os.WriteFile(end, nil, 0o644)
	}()
	defer func() { <-told }()
	defer close(over)
	if exit := base.EndOnSignal(w, "t", 15); exit != 143 {
		t.Errorf("exit %d", exit)
	}
	if !looking.Load() {
		t.Error("the exit functions did not run")
	}
	if _, err := os.Lstat(state + "/lock"); !os.IsNotExist(err) {
		t.Error("the lock outlives the call")
	}
}

func TestSessionProbeNoTrace(t *testing.T) {
	w, c, state, probe := sessionTestAdmit(t)
	w.Lock = func(base.LockSpec) (func(), error) { t.Error("it took a lock"); return nil, os.ErrExist }
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Timeout != sessionProbeLimit {
			t.Errorf("the probe's limit is %v", c.Timeout)
		}
		return run(c)
	}
	sessionTestWant(t, "none", SessionProbe(w), 0, "no-probe")
	for exit, want := range map[int]struct {
		exit    int
		outcome string
	}{0: {0, "admit"}, 3: {1, "refused"}, 1: {2, "probe-error"}, 2: {2, "probe-error"}, 127: {2, "probe-error"}} {
		probe(exit)
		r := SessionProbe(w)
		sessionTestWant(t, strconv.Itoa(exit), r, want.exit, want.outcome)
		if want.exit == 2 && r.Values["probe_exit"] != strconv.Itoa(exit) {
			t.Errorf("%d: %v", exit, r.Values)
		}
	}
	c.SetEnv(sessionTestProbe, "echo out; echo err >&2")
	SessionProbe(w)
	if c.Stdout() != "" || c.Stderr() != "" || sessionTestDirs(t, state) != "" {
		t.Errorf("it printed or made something: %q %q", c.Stdout(), c.Stderr())
	}
}

// The capture: the seat's own worktree and commit, the tree as it was before the run, the log outside it.
func TestSessionAdmitCapture(t *testing.T) {
	sessionTestHome(t)
	w, c, places := sessionTestStory.CopyToChange(t, basetest.OnlyThisTest)
	w = sessionTestNamed(w)
	state, _ := sessionTestAdmission(t, c)
	tree := places["story"]
	seat := w
	seat.Root = tree
	syncTestPut(t, seat, "story.txt", "x\n")
	sessionTestGit(t, seat, "add", "-A")
	sessionTestGit(t, seat, "commit", "-q", "-m", "story")
	head := sessionTestGit(t, seat, "rev-parse", "HEAD")
	seat.Root, seat.Cwd, seat.FS = w.Root, tree, base.OSFS(tree)

	run := []string{"--capture", "run.txt", "--", "sh", "-c", "echo 3 passed, 1 failed; seq 1 50; echo new > made; printf last; exit 4"}
	sessionTestWant(t, "a failed run", SessionAdmit(seat, run), 1, "failed")
	data, err := os.ReadFile(tree + "/run.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	log := strings.TrimPrefix(lines[len(lines)-2], "full log: ")
	if len(lines) != 45 || lines[1] != "head: "+head || lines[2] != "3 passed, 1 failed" || lines[3] != "12" || lines[42] != "last" ||
		filepath.Dir(log) != sessionTestReal(t, state)+"/logs" {
		t.Errorf("%d lines:\n%s", len(lines), data)
	}
	if c.Stdout() != string(data)+"SUITE-ADMISSION: SUITE-EXIT 4\n" {
		t.Errorf("printed %q", c.Stdout())
	}
	again := strings.TrimPrefix(lines[0], "$ ")
	if out := seat.Run(base.Cmd{Dir: tree, Argv: []string{"bash", "-c", again}}); out.Exit != 4 || !strings.HasPrefix(string(out.Stdout), "3 passed") {
		t.Errorf("the command does not run again: %q: %+v", again, out)
	}
	hides := seat
	hides.Run = sessionTestHides(seat.Run)
	sessionTestWant(t, "a dirty run", SessionAdmit(hides, []string{"--capture", "run.txt", "--", "true"}), 0, "passed")
	if data, _ := os.ReadFile(tree + "/run.txt"); !strings.HasPrefix(string(data), "$ true\nhead: "+head+" (+dirty)\nexit=0 lines=0\nfull log: ") {
		t.Errorf("%s", data)
	}
	// Through a link the file it leads to is written, and a directory is taken as the system resolves it.
	far := t.TempDir()
	for name, to := range map[string]string{"far": far + "/in", "link.txt": far + "/in/real.txt"} {
		if err := os.MkdirAll(far+"/in", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(far+"/in/real.txt", []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, tree+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	for name, at := range map[string]string{"link.txt": far + "/in/real.txt", "far/../up.txt": far + "/up.txt"} {
		sessionTestWant(t, name, SessionAdmit(seat, []string{"--capture", name, "--", "true"}), 0, "passed")
		if data, _ := os.ReadFile(at); !strings.HasPrefix(string(data), "$ true\n") {
			t.Errorf("%s: %s holds %q", name, at, data)
		}
	}
	if st, err := os.Lstat(tree + "/link.txt"); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced")
	}
	bare := seat
	bare.Cwd = t.TempDir()
	bare.FS = base.OSFS(bare.Cwd)
	SessionAdmit(bare, []string{"--capture", "run.txt", "--", "true"})
	if data, _ := os.ReadFile(bare.Cwd + "/run.txt"); !strings.Contains(string(data), "\nhead: unknown\n") {
		t.Errorf("no repository: %s", data)
	}
}

func sessionTestReal(t *testing.T, p string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func TestSessionCaptureText(t *testing.T) {
	for name, c := range map[string]struct{ log, counts string }{
		"the last counts line":   {"1 passed\n2 failed\nx\n", "2 failed"},
		"tests":                  {"ran 12 tests in 1s\n", "ran 12 tests in 1s"},
		"tests at a line's end":  {"ran 12 tests\n", "exit=1 lines=1"},
		"none":                   {"a\nb\n", "exit=1 lines=2"},
		"other digits":           {"\u0663 passed\n", "exit=1 lines=1"},
		"bytes that are no text": {"\xff 3 passed \x00\n", "\xff 3 passed \x00"},
	} {
		if got := strings.Split(sessionCaptureText("c", "h", false, 1, []byte(c.log), "/l"), "\n"); got[2] != c.counts {
			t.Errorf("%s: %q", name, got[2])
		}
	}
}

func TestSessionCaptureTail(t *testing.T) {
	for n, first := range map[int]string{1: "1", 40: "1", 41: "2", 60: "21"} {
		var log strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintln(&log, i)
		}
		if got := strings.Split(sessionCaptureText("c", "h", false, 0, []byte(log.String()), "/l"), "\n"); got[3] != first || got[len(got)-3] != strconv.Itoa(n) {
			t.Errorf("%d lines: from %q to %q", n, got[3], got[len(got)-3])
		}
	}
}

// sessionTestNoLog is a file system that cannot read a suite's log.
type sessionTestNoLog struct{ base.FS }

func (s sessionTestNoLog) ReadFile(p string) ([]byte, error) {
	if strings.Contains(p, "/logs/suite-") {
		return nil, errors.New("input/output error")
	}
	return s.FS.ReadFile(p)
}

// A log that cannot be read is no evidence: the suite's exit is said and no capture is written.
func TestSessionAdmitLogUnread(t *testing.T) {
	w, c, _, _ := sessionTestAdmit(t)
	w.FS = sessionTestNoLog{w.FS}
	r := SessionAdmit(w, []string{"--capture", "run.txt", "--", "echo", "x"})
	if r.Exit != 2 || !strings.Contains(c.Stdout(), "SUITE-EXIT 0") || !strings.Contains(c.Stderr(), "input/output error") {
		t.Errorf("%+v %q %q", r, c.Stdout(), c.Stderr())
	}
	if syncTestExists(w, "run.txt") {
		t.Error("a capture was written")
	}
}

// Bash writes the command, and under either locale what it writes is one line that gives the words back.
func TestSessionQuote(t *testing.T) {
	sessionTestHome(t)
	w, _ := basetest.World(t)
	argv := []string{"sh", "it's a \"b\" $c", "one\ntwo", "caf\u00e9", "\xff", "", "a\tb", "\u00a0"}
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		run := w.Run
		lw := w
		lw.Run = func(c base.Cmd) base.Out {
			c.Env = append(c.Env, "LC_ALL="+locale)
			return run(c)
		}
		line, err := sessionQuote(lw, argv)
		if err != nil || strings.Contains(line, "\n") || !strings.HasSuffix(line, " ") {
			t.Fatalf("%s: %q, %v", locale, line, err)
		}
		out := lw.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + line}})
		if string(out.Stdout) != strings.Join(argv, "\x00")+"\x00" {
			t.Errorf("%s: %q gives back %q", locale, line, out.Stdout)
		}
	}
}

// Whose repository the caller stands in is asked again after the probe, which is the project's own command: a capture
// never names a commit of a repository that is not the caller's any more.
func TestSessionAdmitProbeMovesTheRepository(t *testing.T) {
	for _, c := range []struct {
		name, probe, outcome string
		exit                 int
	}{
		{"the repository stays", "true", "passed", 0},
		{"another repository", "echo gitdir: $PWD/other.git > .git", "", 2},
	} {
		w, k, _, _ := sessionTestAdmit(t)
		k.SetEnv(sessionTestProbe, "unset GIT_DIR; "+c.probe)
		kept := t.TempDir() + "/kept.git"
		if err := os.Rename(w.Root+"/.git", kept); err != nil {
			t.Fatal(err)
		}
		syncTestPut(t, w, ".git", "gitdir: "+kept+"\n")
		if err := os.CopyFS(w.Root+"/other.git", os.DirFS(kept)); err != nil {
			t.Fatal(err)
		}
		r := SessionAdmit(basetest.Inherit(w, "GIT_DIR", kept), []string{"--capture", "run.txt", "--", "true"})
		if r.Exit != c.exit || r.Values[sessionOutcome] != c.outcome {
			t.Errorf("%s: %+v %s", c.name, r, k.Stderr())
		}
	}
}

// The mark is set on the suite of an admitted run alone. A call that finds it runs its command at once, also while the
// lock is held; without it that call queues.
func TestSessionAdmitNested(t *testing.T) {
	w, c, state, probe := sessionTestAdmit(t)
	var env []string
	run := w.Run
	w.Run = func(k base.Cmd) base.Out {
		if len(k.Argv) > 2 && k.Argv[2] == `"$@"` {
			env = k.Env
		}
		return run(k)
	}
	marked := func() bool { return slices.Contains(env, sessionAdmittedEnv+"=1") }
	SessionAdmit(w, []string{"--", "true"})
	if marked() {
		t.Errorf("with no probe: %q", env)
	}
	probe(0)
	SessionAdmit(w, []string{"--", "true"})
	if !marked() {
		t.Errorf("an admitted run: %q", env)
	}

	c.SetAlive(4242, basetest.Start)
	if err := errors.Join(os.MkdirAll(state+"/lock", 0o755), os.WriteFile(state+"/lock/pid", []byte("4242\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	sessionTestWant(t, "without the mark", SessionAdmit(w, []string{"--ticket", "t1", "--", "echo", "ran"}), 1, "queued")
	if strings.Contains(c.Stdout(), "ran\n") {
		t.Errorf("it ran beside the holder:\n%s", c.Stdout())
	}
	c.SetEnv(sessionAdmittedEnv, "1")
	at := len(c.Stdout())
	sessionTestWant(t, "with the mark", SessionAdmit(w, []string{"--ticket", "t1", "--", "echo", "ran"}), 0, "passed")
	if got := c.Stdout()[at:]; got != "ran\nSUITE-ADMISSION: SUITE-EXIT 0\n" {
		t.Errorf("with the mark: %q", got)
	}
}
