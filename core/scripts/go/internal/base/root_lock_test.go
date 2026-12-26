package base

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---- the root ---------------------------------------------------------------------------------------

// tree answers Has from a written list: a path ending "/" is a directory, any other a file.
func tree(paths ...string) func(string) (bool, bool) {
	return func(p string) (bool, bool) {
		for _, have := range paths {
			if have == p+"/" {
				return true, true
			}
			if have == p {
				return true, false
			}
		}
		return false, false
	}
}

func TestResolveRootOrder(t *testing.T) {
	has := tree("/proj/.git/", "/proj/core/skills/ai-dlc/", "/other/.claude/", "/wt/.git", "/home/u/.claude/")
	cases := []struct {
		label string
		in    RootInputs
		want  string
	}{
		{"the override wins over everything", RootInputs{Override: "/forced", EntryDir: "/proj/core/scripts/go", ProjectDir: "/other", Cwd: "/other/x"}, "/forced"},
		{"a relative override is taken where the caller stands", RootInputs{Override: "sub", Cwd: "/c"}, "/c/sub"},
		{"the entry file's directory beats CLAUDE_PROJECT_DIR and the working directory", RootInputs{EntryDir: "/proj/core/scripts/go", ProjectDir: "/other", Cwd: "/other/x"}, "/proj"},
		{"an entry directory with no marker above it falls through", RootInputs{EntryDir: "/tmp/copy/go", ProjectDir: "/other", Cwd: "/proj/a"}, "/other"},
		{"CLAUDE_PROJECT_DIR beats the working directory", RootInputs{ProjectDir: "/other", Cwd: "/proj/a/b"}, "/other"},
		{"the working directory's walk is last", RootInputs{Cwd: "/proj/a/b"}, "/proj"},
		{"a second worktree: .git is a file", RootInputs{Cwd: "/wt/core/scripts"}, "/wt"},
		{"a .claude directory marks a root", RootInputs{Cwd: "/other/docs"}, "/other"},
		{"nothing resolves: never the working directory itself", RootInputs{Cwd: "/tmp/nowhere/deep"}, ""},
		{"nothing at all", RootInputs{}, ""},
	}
	for _, c := range cases {
		c.in.Has = has
		if got := ResolveRoot(c.in); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

func TestWalkUpMarkers(t *testing.T) {
	cases := []struct {
		label string
		has   func(string) (bool, bool)
		from  string
		want  string
	}{
		{".git directory", tree("/a/.git/"), "/a/b/c", "/a"},
		{".git file", tree("/a/.git"), "/a/b", "/a"},
		{".claude directory", tree("/a/.claude/"), "/a/b", "/a"},
		{".claude as a FILE is no marker", tree("/a/.claude"), "/a/b", ""},
		{"core/skills/ai-dlc directory", tree("/a/core/skills/ai-dlc/"), "/a/core/scripts/go", "/a"},
		{"core/skills alone is no marker", tree("/a/core/skills/"), "/a/core/scripts", ""},
		{"the nearest marker wins", tree("/a/.git/", "/a/b/.claude/"), "/a/b/c", "/a/b"},
		{"the filesystem root is never an answer", tree("/.git/"), "/x/y", ""},
	}
	for _, c := range cases {
		if got := walkUp(c.from, c.has); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

func TestLayoutOf(t *testing.T) {
	if LayoutOf("/p", tree("/p/core/skills/ai-dlc/")) != Distribution {
		t.Error("core/skills/ai-dlc under the root is the distribution")
	}
	if LayoutOf("/p", tree("/p/.claude/", "/p/core/skills/")) != Installed {
		t.Error("without core/skills/ai-dlc the tree is installed")
	}
	if LayoutOf("/p", tree("/p/core/skills/ai-dlc")) != Installed {
		t.Error("a FILE named core/skills/ai-dlc does not make a distribution")
	}
	if LayoutName(Distribution) != "distribution" || LayoutName(Installed) != "installed" {
		t.Error("layout words")
	}
}

// The real World, in a real second worktree and under the override: the entry directory resolves the
// worktree it is in, not the main checkout, and the override beats it.
func TestRealWorldRoot(t *testing.T) {
	main, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false", "-c", "maintenance.auto=false"}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git(main, "init", "-q")
	os.MkdirAll(filepath.Join(main, "core/skills/ai-dlc"), 0o755)
	os.MkdirAll(filepath.Join(main, "core/scripts/go"), 0o755)
	os.WriteFile(filepath.Join(main, "core/skills/ai-dlc/x"), nil, 0o644)
	os.WriteFile(filepath.Join(main, "core/scripts/go/x"), nil, 0o644)
	git(main, "add", "-A")
	git(main, "commit", "-q", "-m", "seed")
	second := filepath.Join(filepath.Dir(main), filepath.Base(main)+"-second")
	git(main, "worktree", "add", "-q", "--detach", second)
	t.Cleanup(func() { os.RemoveAll(second) })
	elsewhere := t.TempDir()

	for _, c := range []struct {
		label          string
		override, entr string
		wantRoot       string
		wantLayout     Layout
	}{
		{"from the second worktree's entry directory", "", filepath.Join(second, "core/scripts/go"), second, Distribution},
		{"from the main checkout's entry directory", "", filepath.Join(main, "core/scripts/go"), main, Distribution},
		{"the override beats the entry directory", elsewhere, filepath.Join(main, "core/scripts/go"), filepath.Clean(elsewhere), Installed},
	} {
		t.Setenv("AI_DLC_PROJECT_ROOT", c.override)
		t.Setenv("AI_DLC_ENTRY_DIR", c.entr)
		t.Setenv("CLAUDE_PROJECT_DIR", "")
		w := RealWorld()
		if w.Root != c.wantRoot || w.Layout != c.wantLayout {
			t.Errorf("%s: root %q layout %v, want %q %v", c.label, w.Root, w.Layout, c.wantRoot, c.wantLayout)
		}
		if w.Cwd == "" || w.Pid != os.Getpid() || w.FS == nil || w.Run == nil || w.Lock == nil {
			t.Errorf("%s: the real World is not whole: %+v", c.label, w)
		}
	}
}

func TestOSAlive(t *testing.T) {
	started, ok := OSAlive(os.Getpid())
	if !ok || started.IsZero() || time.Since(started) < 0 || time.Since(started) > 24*time.Hour {
		t.Errorf("this process: started %v ok %v", started, ok)
	}
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if _, ok := OSAlive(cmd.Process.Pid); ok {
		t.Errorf("a process that ended (pid %d) reads as alive", cmd.Process.Pid)
	}
	if _, ok := OSAlive(0); ok {
		t.Error("pid 0")
	}
	// With no ps to run, a live process is alive with a start not known, and a dead one is still dead.
	t.Setenv("PATH", t.TempDir())
	if started, ok := OSAlive(os.Getpid()); !ok || !started.IsZero() {
		t.Errorf("this process, with no ps: started %v ok %v", started, ok)
	}
	if _, ok := OSAlive(cmd.Process.Pid); ok {
		t.Error("a process that ended reads as alive with no ps")
	}
	// A ps that fails because the process ended between the two looks: it is gone.
	victim := exec.Command("/bin/sleep", "300")
	if err := victim.Start(); err != nil {
		t.Fatal(err)
	}
	reaped := make(chan struct{})
	go func() { victim.Wait(); close(reaped) }()
	dir := t.TempDir()
	ps := "#!/bin/sh\nkill -9 \"$4\"\nwhile kill -0 \"$4\" 2>/dev/null; do /bin/sleep 0.02; done\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "ps"), []byte(ps), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if _, ok := OSAlive(victim.Process.Pid); ok {
		t.Error("a process that ended while ps ran reads as alive")
	}
	victim.Process.Kill()
	<-reaped
}

// ---- the lock ---------------------------------------------------------------------------------------

func TestLockAction(t *testing.T) {
	cases := []struct {
		label string
		pid   int
		alive bool
		age   time.Duration
		want  lockMove
	}{
		{"a live holder is waited on", 100, true, time.Hour, lockWait},
		{"a dead holder is broken", 100, false, time.Second, lockBreak},
		{"no pid yet, young: a holder between its mkdir and its write", 0, false, lockNoPidGrace - time.Millisecond, lockWait},
		{"no pid and old: left behind", 0, false, lockNoPidGrace, lockBreak},
	}
	for _, c := range cases {
		if got := lockAction(c.pid, c.alive, c.age); got != c.want {
			t.Errorf("%s: got %v, want %v", c.label, got, c.want)
		}
	}
}

func deadPid(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func plantLock(t *testing.T, dir string, pid int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if pid > 0 {
		os.WriteFile(filepath.Join(dir, lockPidFile), []byte(strconv.Itoa(pid)+"\n"), 0o644)
	}
}

func TestLockOneProcess(t *testing.T) {
	table := map[int]bool{os.Getpid(): true, 4242: true}
	alive := func(p int) (time.Time, bool) { return time.Time{}, table[p] }
	lock := OSLock(os.Getpid(), alive)
	dir := filepath.Join(t.TempDir(), "locks", "snapshot.lock")

	unlock, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("a free lock: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, lockPidFile)); strings.SplitN(string(b), "\n", 2)[0] != strconv.Itoa(os.Getpid()) {
		t.Errorf("the pid file names %q", b)
	}
	if _, err := lock(LockSpec{Dir: dir, Wait: time.Hour}); err == nil || !strings.Contains(err.Error(), "already holds") {
		t.Errorf("taking a lock this process holds must be an immediate error, got %v", err)
	}
	unlock()
	unlock() // a second unlock changes nothing
	if _, err := os.Stat(dir); err == nil {
		t.Error("unlock left the lock directory")
	}
	unlock2, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("after unlock the lock is free: %v", err)
	}
	unlock2()

	// A live holder's lock is kept.
	plantLock(t, dir, 4242)
	if _, err := lock(LockSpec{Dir: dir}); err == nil {
		t.Fatal("a live holder's lock was taken")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, lockPidFile)); strings.TrimSpace(string(b)) != "4242" {
		t.Error("a refused take changed the holder's lock")
	}
	// The same lock once its holder is gone: broken and taken.
	table[4242] = false
	unlock3, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("a dead holder's lock was not broken: %v", err)
	}
	unlock3()

	// A lock directory with no pid: young is a holder still writing; old is left behind.
	plantLock(t, dir, 0)
	if _, err := lock(LockSpec{Dir: dir}); err == nil {
		t.Fatal("a lock whose holder has not written its pid yet was taken")
	}
	old := time.Now().Add(-2 * lockNoPidGrace)
	os.Chtimes(dir, old, old)
	unlock4, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("an old lock with no pid was not broken: %v", err)
	}
	unlock4()
}

// TestLockManyProcesses starts this test binary twenty times against one lock. Each holder checks that no
// other is inside, then adds one to a counter with a read and a write that would lose counts if two ran at
// once. One of the twenty finds a lock left by a process that has ended.
func TestLockManyProcesses(t *testing.T) {
	if dir := os.Getenv("AI_DLC_LOCK_CONTENDER"); dir != "" {
		lockContender(dir)
		return
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "count"), []byte("0"), 0o644)
	plantLock(t, filepath.Join(dir, "the.lock"), deadPid(t))
	const n = 20
	cmds := make([]*exec.Cmd, n)
	for i := range cmds {
		cmds[i] = exec.Command(os.Args[0], "-test.run=^TestLockManyProcesses$")
		cmds[i].Env = append(os.Environ(), "AI_DLC_LOCK_CONTENDER="+dir)
		if err := cmds[i].Start(); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range cmds {
		if err := c.Wait(); err != nil {
			t.Errorf("contender %d: %v", i, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "violation")); len(b) > 0 {
		t.Errorf("two holders at once: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "count")); string(b) != strconv.Itoa(n) {
		t.Errorf("the counter reads %q after %d holders", b, n)
	}
	if _, err := os.Stat(filepath.Join(dir, "the.lock")); err == nil {
		t.Error("the lock directory was left behind")
	}
}

func lockContender(dir string) {
	lock := OSLock(os.Getpid(), OSAlive)
	unlock, err := lock(LockSpec{Dir: filepath.Join(dir, "the.lock"), Wait: 2 * time.Minute})
	if err != nil {
		fmt.Fprintln(os.Stderr, "contender:", err)
		os.Exit(1)
	}
	inside := filepath.Join(dir, "inside")
	f, err := os.OpenFile(inside, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		os.WriteFile(filepath.Join(dir, "violation"), []byte(fmt.Sprintf("pid %d found another holder inside\n", os.Getpid())), 0o644)
		os.Exit(1)
	}
	f.Close()
	b, _ := os.ReadFile(filepath.Join(dir, "count"))
	c, _ := strconv.Atoi(string(b))
	os.WriteFile(filepath.Join(dir, "count"), []byte(strconv.Itoa(c+1)), 0o644)
	os.Remove(inside)
	unlock()
	os.Exit(0)
}

func TestSameProcess(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	cases := []struct {
		label    string
		running  bool
		recorded int64
		started  time.Time
		want     bool
	}{
		{"not running", false, at.Unix(), at, false},
		{"running, started when the holder said", true, at.Unix(), at, true},
		{"one second of slack", true, at.Unix(), at.Add(time.Second), true},
		{"started two seconds later: another process with the same pid", true, at.Unix(), at.Add(2 * time.Second), false},
		{"started days later", true, at.Unix(), at.Add(48 * time.Hour), false},
		{"the holder recorded no start: the pid alone decides", true, 0, at, true},
		{"the running process's start is unknown: the pid alone decides", true, at.Unix(), time.Time{}, true},
	}
	for _, c := range cases {
		if got := sameProcess(c.running, c.recorded, c.started); got != c.want {
			t.Errorf("%s: got %v", c.label, got)
		}
	}
}

// A lock whose pid now belongs to a process that started later is a dead holder's, and is broken; the same
// pid with the recorded start is a live holder's, and is kept.
func TestLockPidGivenToALaterProcess(t *testing.T) {
	holderStart := time.Unix(1_800_000_000, 0)
	now := holderStart
	alive := func(p int) (time.Time, bool) {
		if p == 4242 {
			return now, true
		}
		return time.Unix(1_700_000_000, 0), p == os.Getpid()
	}
	lock := OSLock(os.Getpid(), alive)
	dir := filepath.Join(t.TempDir(), "the.lock")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, lockPidFile), []byte("4242\n"), 0o644)
	os.WriteFile(filepath.Join(dir, lockStartFile), []byte(strconv.FormatInt(holderStart.Unix(), 10)+"\n"), 0o644)
	if _, err := lock(LockSpec{Dir: dir}); err == nil {
		t.Fatal("a live holder's lock was taken")
	}
	now = holderStart.Add(48 * time.Hour) // pid 4242 is now a process that started two days later
	unlock, err := lock(LockSpec{Dir: dir})
	if err != nil {
		t.Fatalf("a lock whose pid was given to a later process was not broken: %v", err)
	}
	// The pid file is the pid alone on one line: a shell that shares a lock hands the whole file to kill -0.
	if b, _ := os.ReadFile(filepath.Join(dir, lockPidFile)); string(b) != strconv.Itoa(os.Getpid())+"\n" {
		t.Errorf("the pid file holds %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, lockStartFile)); string(b) != "1700000000\n" {
		t.Errorf("the start file holds %q", b)
	}
	unlock()
}

// A dead holder's lock that cannot be taken away (its parent directory is not writable) is waited on for
// Wait and then refused: the wait never turns into a spin.
func TestLockThatCannotBeBrokenEndsAtItsWait(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can write anywhere")
	}
	parent := filepath.Join(t.TempDir(), "p")
	dir := filepath.Join(parent, "the.lock")
	plantLock(t, dir, deadPid(t))
	os.Chmod(parent, 0o555)
	t.Cleanup(func() { os.Chmod(parent, 0o755) })
	lock := OSLock(os.Getpid(), OSAlive)
	done := make(chan error, 1)
	go func() {
		_, err := lock(LockSpec{Dir: dir, Wait: 50 * time.Millisecond})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the lock was taken though it could not be broken")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the take never returned: it spins past its Wait")
	}
}

func TestTailFromWholeLine(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"\nabc\ndef\n", "abc\ndef\n"}, // the byte before the tail ends a line
		{"xabc\ndef\n", "def\n"},       // it does not: the first, partial line goes
		{"xabcdef", ""},                // no newline at all: nothing whole
		{"\n", ""},
		{"", ""},
	} {
		if got := string(tailFromWholeLine([]byte(c.in))); got != c.want {
			t.Errorf("tailFromWholeLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The break under a forced interleaving. Each breaker is held, between its second look at the dead holder
// and its removal of the lock, a little longer than the breaker before it; a taker stays inside longer than
// all of those holds together. Without the file lock around the break every breaker has looked before any
// has removed, so the second removes the lock the first one took in the meantime, and two are inside. With
// it, one breaker at a time looks and removes, and the next one's look finds a live holder.
// A breaker is held a second time after its rename, while the lock's name is free: without the file lock a
// late breaker renames away a live holder's lock, another taker gets the free name, and what the late
// breaker took cannot be put back.
func TestLockBreakHeldAtItsWorstPoint(t *testing.T) {
	var calls int32
	old := lockBreakPause
	lockBreakPause = func() {
		n := atomic.AddInt32(&calls, 1)
		time.Sleep(time.Duration(n-1) * 20 * time.Millisecond)
	}
	oldTook := lockTookPause
	lockTookPause = func() { time.Sleep(60 * time.Millisecond) } // longer than a waiter's poll: the name is free meanwhile
	t.Cleanup(func() { lockBreakPause, lockTookPause = old, oldTook })
	dead := deadPid(t)
	dir := filepath.Join(t.TempDir(), "the.lock")
	const takers = 4
	for r := 0; r < 3; r++ {
		atomic.StoreInt32(&calls, 0)
		plantLock(t, dir, dead)
		var inside, worst int32
		var mu sync.Mutex
		var wg sync.WaitGroup
		for i := 0; i < takers; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				lock := OSLock(100000+i, func(p int) (time.Time, bool) { return time.Time{}, p >= 100000 })
				unlock, err := lock(LockSpec{Dir: dir, Wait: time.Minute})
				if err != nil {
					t.Errorf("round %d taker %d: %v", r, i, err)
					return
				}
				mu.Lock()
				inside++
				if inside > worst {
					worst = inside
				}
				mu.Unlock()
				time.Sleep(200 * time.Millisecond) // longer than every breaker's two holds together
				mu.Lock()
				inside--
				mu.Unlock()
				unlock()
			}(i)
		}
		wg.Wait()
		if worst != 1 {
			t.Fatalf("round %d: %d holders were inside at once", r, worst)
		}
	}
}

func TestEnvWithout(t *testing.T) {
	env := []string{"GIT_DIR=/x", "GIT_DIRECTORY=/y", "HOME=/h", "EMPTY=", "GIT_DIR=/again"}
	for _, c := range []struct {
		label string
		names []string
		want  string
	}{
		{"no names: untouched", nil, "GIT_DIR=/x GIT_DIRECTORY=/y HOME=/h EMPTY= GIT_DIR=/again"},
		{"a name goes, every time it appears; a longer name that starts with it stays", []string{"GIT_DIR"}, "GIT_DIRECTORY=/y HOME=/h EMPTY="},
		{"a name that is not there", []string{"NOPE"}, "GIT_DIR=/x GIT_DIRECTORY=/y HOME=/h EMPTY= GIT_DIR=/again"},
		{"two names, one with an empty value", []string{"EMPTY", "HOME"}, "GIT_DIR=/x GIT_DIRECTORY=/y GIT_DIR=/again"},
	} {
		if got := strings.Join(envWithout(env, c.names), " "); got != c.want {
			t.Errorf("%s: got %q", c.label, got)
		}
	}
}
