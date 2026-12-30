package base

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/basetest/routine"
)

// idleSeam puts the idle clock and timer in the test's hands: the clock reads what the test set, and a timer
// goes off only when the test fires it. armed holds what each timer was asked for, in order.
type idleSeam struct {
	mu    sync.Mutex
	now   time.Time
	fire  chan time.Time
	armed chan time.Duration
}

func newIdleSeam(t *testing.T) *idleSeam {
	s := &idleSeam{now: time.Unix(1_700_000_000, 0), armed: make(chan time.Duration, 16)}
	oldNow, oldAfter := idleNow, idleAfter
	idleNow = func() time.Time {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.now
	}
	idleAfter = func(d time.Duration) <-chan time.Time {
		c := make(chan time.Time, 1)
		s.mu.Lock()
		s.fire = c
		s.mu.Unlock()
		s.armed <- d
		return c
	}
	t.Cleanup(func() { idleNow, idleAfter = oldNow, oldAfter })
	return s
}

func (s *idleSeam) advance(d time.Duration) {
	s.mu.Lock()
	s.now = s.now.Add(d)
	s.mu.Unlock()
}

// goOff fires the timer that was armed last.
func (s *idleSeam) goOff() {
	s.mu.Lock()
	c := s.fire
	s.mu.Unlock()
	c <- time.Time{}
}

// wantArmed waits for the next timer and fails unless it was asked for d.
func (s *idleSeam) wantArmed(t *testing.T, what string, d time.Duration) {
	t.Helper()
	if got := <-s.armed; got != d {
		t.Fatalf("%s: the idle timer was set for %s, want %s", what, got, d)
	}
}

// endIfLeft kills the group of a test's command when its Run did not return, so that a failed test leaves no
// loop behind. The command writes its own id, which is its group's, to the file "main" first of all.
func endIfLeft(t *testing.T, dir string, returned *atomic.Bool) {
	t.Cleanup(func() {
		if returned.Load() {
			return // ended and collected: the id may be another process's by now
		}
		var pid int
		if b, err := os.ReadFile(filepath.Join(dir, "main")); err == nil {
			if fmt.Sscan(string(b), &pid); pid > 1 {
				syscall.Kill(-pid, syscall.SIGKILL)
			}
		}
	})
}

// idleLasts is the end of a script that runs until it is stopped, or until the test's process, which started it, is gone: a test that
// is stopped for its silence runs no clean-up.
const idleLasts = `while kill -0 $PPID 2>/dev/null; do sleep 0.1; done`

// runIdle starts c in dir on a goroutine of its own and gives where its answer comes.
func runIdle(t *testing.T, dir string, c Cmd) <-chan Out {
	var returned atomic.Bool
	endIfLeft(t, dir, &returned)
	res := make(chan Out, 1)
	go func() {
		out := OSRun(dir)(c)
		returned.Store(true)
		res <- out
	}()
	return res
}

// tellWriter passes on what it is given and says so.
type tellWriter struct{ got chan struct{} }

func (w tellWriter) Write(p []byte) (int, error) {
	w.got <- struct{}{}
	return len(p), nil
}

// A command's idle time runs from its last byte of output, on either stream; when it has passed Alive is
// asked, true starts it again, and anything else stops the command's group with ErrIdle. Clock and timer are
// the test's, so nothing here hangs on how fast the command writes.
func TestIdleStopsACommandThatWritesNothing(t *testing.T) {
	const idle = 10 * time.Minute
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run("a byte on "+stream+" starts the time again", func(t *testing.T) {
			s := newIdleSeam(t)
			dir := t.TempDir()
			// Silent until the test says so, then one line, then silent for good. The child is the proof
			// that the stop reaches the group.
			script := `echo $$ > "$1/main"
(` + idleLasts + `) </dev/null >/dev/null 2>&1 & echo $! > "$1/child"
while [ ! -e "$1/go" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done
echo x`
			if stream == "stderr" {
				script += " >&2"
			}
			script += "\nwait"
			var mu sync.Mutex
			asked := 0
			answers := []bool{true, false}
			tw := tellWriter{make(chan struct{}, 16)}
			c := Cmd{Argv: []string{"sh", "-c", script, "sh", dir}, Idle: idle, Alive: func() bool {
				mu.Lock()
				defer mu.Unlock()
				asked++
				return answers[asked-1]
			}}
			if stream == "stdout" {
				c.Stdout = tw
			} else {
				c.Stderr = tw
			}
			calls := func() int {
				mu.Lock()
				defer mu.Unlock()
				return asked
			}
			res := runIdle(t, dir, c)

			s.wantArmed(t, "at the start", idle)
			// The whole time passes in silence: Alive is asked, says yes, and the time starts again.
			s.advance(idle)
			s.goOff()
			s.wantArmed(t, "after Alive said yes", idle)
			if calls() != 1 {
				t.Fatalf("Alive was asked %d times, want 1", calls())
			}
			// Four minutes on, the command writes.
			s.advance(4 * time.Minute)
			os.WriteFile(filepath.Join(dir, "go"), nil, 0o644)
			<-tw.got
			// The timer set before that byte goes off six minutes after it: nobody is asked, and the
			// timer is set for the four minutes the command still has.
			s.advance(6 * time.Minute)
			s.goOff()
			s.wantArmed(t, "after a byte", 4*time.Minute)
			if calls() != 1 {
				t.Fatalf("Alive was asked %d times after a byte inside the idle time, want 1", calls())
			}
			// Those pass in silence too: Alive is asked, says no, and the command is stopped.
			s.advance(4 * time.Minute)
			s.goOff()
			out := <-res
			if !errors.Is(out.Err, ErrIdle) || out.Exit != -1 {
				t.Errorf("want ErrIdle and exit -1, got %+v", out)
			}
			if calls() != 2 {
				t.Errorf("Alive was asked %d times, want 2", calls())
			}
			b, err := os.ReadFile(filepath.Join(dir, "child"))
			if err != nil {
				t.Fatal(err)
			}
			var child int
			fmt.Sscan(string(b), &child)
			for alive := true; alive; time.Sleep(5 * time.Millisecond) { // a killed child is there until the system has collected it
				_, alive = OSAlive(child)
			}
		})
	}

	t.Run("no Alive: the first silent idle time stops it", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		res := runIdle(t, dir, Cmd{Argv: []string{"sh", "-c", `echo $$ > "$1/main"; ` + idleLasts, "sh", dir}, Idle: idle})
		s.wantArmed(t, "at the start", idle)
		s.advance(idle)
		s.goOff()
		if out := <-res; !errors.Is(out.Err, ErrIdle) || out.Exit != -1 {
			t.Errorf("want ErrIdle and exit -1, got %+v", out)
		}
	})

	// With IdleQuit the first word is QUIT. What the command says then is in Out, and only one that has not ended by it gets the TERM. No
	// verdict is about speed: the first row waits an hour for the end, and in the second nothing else ends the command.
	for _, row := range []struct {
		name, onQuit, says string
		most               time.Duration
	}{
		{"QUIT comes first and is enough", `echo stood here; exit 3`, "stood here\n", time.Hour},
		{"TERM comes after it", `echo stood here`, "stood here\nasked again\n", 500 * time.Millisecond},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := newIdleSeam(t)
			dir := t.TempDir()
			old := termGraceNanos.Swap(int64(time.Hour))
			t.Cleanup(func() { termGraceNanos.Store(old) })
			script := `trap "` + row.onQuit + `" QUIT; trap "echo asked again; exit" TERM; echo $$ > "$1/main"; : > "$1/ready"; ` + idleLasts
			res := runIdle(t, dir, Cmd{Argv: []string{"sh", "-c", script, "sh", dir}, Idle: idle, IdleQuit: row.most})
			s.wantArmed(t, "at the start", idle)
			waitForFile(t, filepath.Join(dir, "ready"))
			s.advance(idle)
			s.goOff()
			if out := <-res; !errors.Is(out.Err, ErrIdle) || out.Exit != -1 || string(out.Stdout) != row.says {
				t.Errorf("exit %d, %v, said %q", out.Exit, out.Err, out.Stdout)
			}
		})
	}

	t.Run("the stop asks the whole group to end, not the command alone", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		// The command ends on TERM only once its child has been asked too, and neither is cut short: the
		// grace is as long as they need, so the verdict is the child's mark and nothing about speed.
		old := termGraceNanos.Swap(int64(time.Hour))
		t.Cleanup(func() { termGraceNanos.Store(old) })
		script := `sh -c 'trap ": > \"$1/child.term\"; exit 0" TERM; echo $$ > "$1/child"; while kill -0 $2 2>/dev/null; do sleep 0.1; done' sh "$1" $PPID </dev/null >/dev/null 2>&1 &
trap 'while [ ! -e "$1/child.term" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done; exit 0' TERM
echo $$ > "$1/main.tmp"; mv "$1/main.tmp" "$1/main"
while [ ! -e "$1/child" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done
: > "$1/ready"
` + idleLasts
		res := runIdle(t, dir, Cmd{Argv: []string{"sh", "-c", script, "sh", dir}, Idle: idle})
		s.wantArmed(t, "at the start", idle)
		waitForFile(t, filepath.Join(dir, "ready"))
		s.advance(idle)
		s.goOff()
		if out := <-res; !errors.Is(out.Err, ErrIdle) { // it returns only once the child was asked to end
			t.Errorf("want ErrIdle, got %+v", out)
		}
		if _, err := os.Stat(filepath.Join(dir, "child.term")); err != nil {
			t.Error("the command's child was not asked to end")
		}
	})

	// Alive may take a while to answer. What the command did meanwhile counts, whatever Alive says.
	t.Run("a byte written while Alive is asked starts the time again", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		tw := tellWriter{make(chan struct{}, 16)}
		var asked atomic.Int32
		c := Cmd{Argv: []string{"sh", "-c", `echo $$ > "$1/main"
while [ ! -e "$1/go" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done
echo x
` + idleLasts, "sh", dir}, Idle: idle, Stdout: tw, Alive: func() bool {
			if asked.Add(1) == 1 {
				s.advance(time.Minute)
				os.WriteFile(filepath.Join(dir, "go"), nil, 0o644)
				<-tw.got
			}
			return false
		}}
		res := runIdle(t, dir, c)
		s.wantArmed(t, "at the start", idle)
		s.advance(idle)
		s.goOff()
		s.wantArmed(t, "after a byte while Alive was asked", idle)
		s.advance(idle)
		s.goOff()
		if out := <-res; !errors.Is(out.Err, ErrIdle) || asked.Load() != 2 {
			t.Errorf("want ErrIdle after Alive was asked twice, got %+v after %d", out, asked.Load())
		}
	})
	t.Run("a command that ends while Alive is asked is not stopped", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		waited := make(chan struct{})
		var once sync.Once
		old := runWaited
		runWaited = func() { once.Do(func() { close(waited) }) }
		t.Cleanup(func() { runWaited = old })
		// It ends without a byte, so that only its end can be what keeps it from being called idle.
		c := Cmd{Argv: []string{"sh", "-c", `echo $$ > "$1/main"
while [ ! -e "$1/go" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done
exit 7`, "sh", dir}, Idle: idle, Alive: func() bool {
			os.WriteFile(filepath.Join(dir, "go"), nil, 0o644)
			<-waited
			return false
		}}
		res := runIdle(t, dir, c)
		s.wantArmed(t, "at the start", idle)
		s.advance(idle)
		s.goOff()
		if out := <-res; out.Err != nil || out.Exit != 7 {
			t.Errorf("want exit 7 and no error, got %+v", out)
		}
	})

	for _, how := range []string{"panics", "ends its goroutine"} {
		t.Run("an Alive that "+how+" does not leave the command running, nor its group listed", func(t *testing.T) {
			s := newIdleSeam(t)
			dir := t.TempDir()
			e := NewExits()
			var returned atomic.Bool
			endIfLeft(t, dir, &returned)
			c := Cmd{Argv: []string{"sh", "-c", `echo $$ > "$1/main"; : > "$1/ready"; ` + idleLasts, "sh", dir}, Idle: idle, Alive: func() bool {
				// The command is there first, so that "gone" below is the kill and nothing else.
				waitForFile(t, filepath.Join(dir, "ready"))
				if how == "panics" {
					panic("boom")
				}
				runtime.Goexit()
				return true
			}}
			got := make(chan any, 1)
			go func() {
				defer func() {
					returned.Store(true)
					got <- recover()
				}()
				OSRunExits(dir, os.Environ, e)(c)
				t.Error("Run returned")
			}()
			s.wantArmed(t, "at the start", idle)
			s.advance(idle)
			s.goOff()
			if p := <-got; (how == "panics") != (p == "boom") {
				t.Fatalf("what came out of Run: %v", p)
			}
			b, err := os.ReadFile(filepath.Join(dir, "main"))
			if err != nil {
				t.Fatal(err)
			}
			var pid int
			fmt.Sscan(string(b), &pid)
			if syscall.Kill(-pid, 0) == nil {
				t.Errorf("the command's group %d outlived Alive", pid)
			}
			if live, _ := e.waiting(); len(live) != 0 {
				t.Errorf("the command's group is still listed as running: %v", live)
			}
		})
	}
	t.Run("an Alive that panics after a signal: the group is unlisted and the verb does not go on", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		w := RealWorld()
		asked, verb, back := make(chan struct{}), make(chan routine.ID, 1), make(chan struct{})
		go func() {
			defer func() { recover(); close(back) }()
			verb <- routine.Self()
			w.Run(Cmd{Dir: dir, Argv: []string{"sleep", "600"}, Idle: idle, Alive: func() bool {
				close(asked)
				for !w.exits.stopped() { // the signal comes while Alive is being asked
					time.Sleep(time.Millisecond)
				}
				panic("late")
			}})
		}()
		s.wantArmed(t, "at the start", idle)
		s.advance(idle)
		s.goOff()
		<-asked
		if code := EndOnSignal(w, "p", 15); code != 143 { // the runner itself gives up on a group left listed, in the end
			t.Errorf("exit %d, want 143", code)
		}
		if live, _ := w.exits.waiting(); len(live) != 0 {
			t.Errorf("still listed after the signal: %v", live)
		}
		if !(<-verb).StopsBefore(back) {
			t.Error("the verb went on with the panic after a signal")
		}
	})

	// The nearest quiet cases.
	t.Run("a command that ends inside its idle time is not stopped, and its output is whole", func(t *testing.T) {
		s := newIdleSeam(t)
		out := OSRun(t.TempDir())(Cmd{Argv: []string{"sh", "-c", "echo out; echo err >&2; exit 3"}, Idle: idle})
		if out.Err != nil || out.Exit != 3 || string(out.Stdout) != "out\n" || string(out.Stderr) != "err\n" {
			t.Errorf("got %+v", out)
		}
		s.wantArmed(t, "at the start", idle)
	})
	t.Run("no Idle: no timer is set and Alive is never asked", func(t *testing.T) {
		s := newIdleSeam(t)
		out := OSRun(t.TempDir())(Cmd{Argv: []string{"true"}, Alive: func() bool {
			t.Error("Alive was asked with no Idle")
			return true
		}})
		if out.Err != nil || out.Exit != 0 {
			t.Errorf("got %+v", out)
		}
		select {
		case d := <-s.armed:
			t.Errorf("an idle timer was set for %s with no Idle", d)
		default:
		}
	})
	t.Run("a Timeout that passes first is a timeout", func(t *testing.T) {
		s := newIdleSeam(t)
		out := OSRun(t.TempDir())(Cmd{Argv: []string{"sleep", "600"}, Idle: idle, Timeout: 100 * time.Millisecond})
		if !errors.Is(out.Err, ErrTimeout) {
			t.Errorf("want ErrTimeout, got %+v", out)
		}
		s.wantArmed(t, "at the start", idle)
	})
}

// With the real clock and timer: a command that never writes is stopped, however slow the machine, and Alive
// is asked once per idle time until it says no.
func TestIdleOnTheRealClock(t *testing.T) {
	asked := 0
	out := OSRun(t.TempDir())(Cmd{Argv: []string{"sleep", "600"}, Idle: 30 * time.Millisecond, Alive: func() bool {
		asked++
		return asked < 3
	}})
	if !errors.Is(out.Err, ErrIdle) || asked != 3 {
		t.Errorf("want ErrIdle after Alive was asked 3 times, got %+v after %d", out, asked)
	}
}

// Stat and Lstat give a file's access time: Stat the one of the file a link leads to, Lstat the link's own.
func TestInfoAccessTime(t *testing.T) {
	dir := t.TempDir()
	fsys := OSFS(dir)
	read := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	written := time.Date(2005, 6, 7, 8, 9, 10, 0, time.UTC)
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(dir, "f"), read, written); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what string
		stat func(string) (Info, error)
		name string
		same bool
	}{
		{"Stat of the file", fsys.Stat, "f", true},
		{"Lstat of the file", fsys.Lstat, "f", true},
		{"Stat of a link to it", fsys.Stat, "l", true},
		{"Lstat of a link to it", fsys.Lstat, "l", false}, // the link's own, made a moment ago
	} {
		st, err := c.stat(c.name)
		if err != nil {
			t.Fatal(err)
		}
		if st.AccessTime.IsZero() {
			t.Errorf("%s: no access time", c.what)
		}
		if st.AccessTime.Equal(read) != c.same {
			t.Errorf("%s: access time %s; the file's is %s", c.what, st.AccessTime.UTC(), read)
		}
		if c.same && !st.ModTime.Equal(written) {
			t.Errorf("%s: the time it was written changed: %s", c.what, st.ModTime.UTC())
		}
	}
	// What the system says in a form this package does not know is no access time, not a wrong one.
	for _, sys := range []any{nil, 7, struct{ Atim int }{1}, (*struct{ Atim int })(nil), &struct{ Other string }{"x"}} {
		if got := accessTime(sys); !got.IsZero() {
			t.Errorf("accessTime(%#v) = %s", sys, got)
		}
	}
}

// IsRegular is true for a plain file only: a walk that reads what it finds must not open a fifo.
func TestInfoIsRegular(t *testing.T) {
	dir := t.TempDir()
	fsys := OSFS(dir)
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("f", filepath.Join(dir, "l")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "p"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what string
		stat func(string) (Info, error)
		name string
		want bool
	}{
		{"Stat of a file", fsys.Stat, "f", true},
		{"Lstat of a file", fsys.Lstat, "f", true},
		{"Stat of a link to a file", fsys.Stat, "l", true},
		{"Lstat of a link to a file", fsys.Lstat, "l", false},
		{"Stat of a directory", fsys.Stat, "d", false},
		{"Stat of a fifo", fsys.Stat, "p", false},
		{"Lstat of a fifo", fsys.Lstat, "p", false},
	} {
		st, err := c.stat(c.name)
		if err != nil {
			t.Fatal(err)
		}
		if st.IsRegular != c.want {
			t.Errorf("%s: IsRegular %v, want %v", c.what, st.IsRegular, c.want)
		}
	}
	if st, _ := fsys.Stat("p"); st.IsDir || st.IsLink {
		t.Errorf("a fifo is neither a directory nor a link: %+v", st)
	}
}

// A command that writes its output file by itself is at work when the file's size has moved since the last look, and is
// stopped with its group when it has not. Clock and timer are the test's.
func TestIdleWithAnOutputFile(t *testing.T) {
	const idle = 10 * time.Minute
	// Silent until the test says so, then one line, then silent for good. The child ignores TERM, so that it is gone
	// only if the stop goes on to KILL its group.
	const script = `echo $$ > "$1/main"
sh -c 'trap "" TERM; echo $$ > "$1/child.tmp"; mv "$1/child.tmp" "$1/child"; while kill -0 $2 2>/dev/null; do sleep 0.1; done' sh "$1" $PPID &
while [ ! -e "$1/go" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done
echo x
: > "$1/wrote"
` + idleLasts
	write := func(t *testing.T, dir string) {
		if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o644); err != nil {
			t.Error(err)
		}
		waitForFile(t, filepath.Join(dir, "wrote"))
	}
	stopped := func(t *testing.T, dir string, out Out) {
		t.Helper()
		if !errors.Is(out.Err, ErrIdle) || out.Exit != -1 {
			t.Errorf("want ErrIdle and exit -1, got %+v", out)
		}
		if text := outputFileText(t, dir+"/out"); text != "x\n" {
			t.Errorf("the file holds %q", text)
		}
		b, err := os.ReadFile(filepath.Join(dir, "child"))
		if err != nil {
			t.Fatal(err)
		}
		var child int
		fmt.Sscan(string(b), &child)
		for alive := true; alive; time.Sleep(5 * time.Millisecond) { // a killed child is there until the system has collected it
			_, alive = OSAlive(child)
		}
	}
	command := func(dir string) Cmd {
		return Cmd{Argv: []string{"sh", "-c", script, "sh", dir}, OutputFile: "out", Idle: idle, OwnGroup: true}
	}

	t.Run("a file that grew starts the time again, one that did not ends it", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		var asked atomic.Int32
		c := command(dir)
		c.Alive = func() bool { asked.Add(1); return false }
		res := runIdle(t, dir, c)
		s.wantArmed(t, "at the start", idle)
		waitForFile(t, filepath.Join(dir, "child"))
		write(t, dir)
		s.advance(idle)
		s.goOff()
		s.wantArmed(t, "after the file grew", idle)
		if asked.Load() != 0 {
			t.Error("Alive was asked though the file grew")
		}
		s.advance(idle)
		s.goOff()
		stopped(t, dir, <-res)
	})

	t.Run("what it wrote while Alive was asked counts, whatever Alive says", func(t *testing.T) {
		s := newIdleSeam(t)
		dir := t.TempDir()
		var asked atomic.Int32
		c := command(dir)
		c.Alive = func() bool {
			if asked.Add(1) == 1 {
				write(t, dir)
			}
			return false
		}
		res := runIdle(t, dir, c)
		s.wantArmed(t, "at the start", idle)
		waitForFile(t, filepath.Join(dir, "child"))
		s.advance(idle)
		s.goOff()
		s.wantArmed(t, "after the file grew", idle)
		s.advance(idle)
		s.goOff()
		stopped(t, dir, <-res)
		if asked.Load() != 2 {
			t.Errorf("Alive was asked %d times, want 2", asked.Load())
		}
	})
}
