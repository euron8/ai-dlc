package base

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/basetest/routine"
)

// untilGo ends the child of a command once the test has written the file go, or removed the directory, or is gone itself.
const untilGo = `while [ -d "$1" ] && [ ! -f "$1/go" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done`

func outputEndGo(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go"), nil, 0o644); err != nil {
		t.Error(err)
	}
}

func TestToOutputEnd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// The children print once the grace of their commands is over: a Run that stops reading then has only the command's own line.
	const leaves = `(while kill -0 $$ 2>/dev/null; do sleep 0.05; done; : > "$1/ended$2"; ` + untilGo + `; echo late; echo later >&2) & echo own; exit 4`
	limits := []time.Duration{0, time.Hour}
	outs := make([]chan Out, len(limits))
	for i, limit := range limits {
		outs[i] = make(chan Out, 1)
		late := Cmd{ToOutputEnd: true, Timeout: limit, Argv: []string{"/bin/sh", "-c", leaves, "sh", dir, strconv.Itoa(i)}}
		go func() { outs[i] <- OSRun(dir)(late) }()
	}
	for i := range limits {
		waitForFile(t, filepath.Join(dir, "ended"+strconv.Itoa(i)))
	}
	// This one starts after those commands have ended and returns when its own grace is over. By then theirs is over too, but on a very
	// busy computer a grace of theirs can have begun later: a fault is missed then, and a correct Run never fails. Its child ends only
	// after Run has returned, so a Run that waited for it would never return.
	held := Cmd{Argv: []string{"/bin/sh", "-c", "(" + untilGo + "; echo late) & echo own; exit 4", "sh", dir}}
	out := OSRun(dir)(held)
	outputEndGo(t, dir)
	if out.Err != nil || out.Exit != 4 || string(out.Stdout) != "own\n" {
		t.Errorf("without it: %+v", out)
	}
	for i, limit := range limits {
		if out := <-outs[i]; out.Err != nil || out.Exit != 4 || string(out.Stdout) != "own\nlate\n" || string(out.Stderr) != "later\n" {
			t.Errorf("to the output's end, Timeout %v: %+v", limit, out)
		}
	}
	for _, c := range []Cmd{{OutputFile: "out"}, {Idle: time.Hour}} {
		c.ToOutputEnd, c.Argv = true, []string{"touch", "started"}
		if out := OSRun(dir)(c); out.Err == nil {
			t.Errorf("%+v: %+v", c, out)
		}
	}
	if _, err := OSFS(dir).Lstat("started"); !NothingThere(err) {
		t.Errorf("a refused command was started: %v", err)
	}
}

// A child that never closes the output does not outlast the Timeout, though the command itself ended with 0: one in
// the command's group is stopped, one in a group of its own (set -m) is left running and no longer read. The child
// says when the command has ended, and the command says when the Timeout ended it: such a run, on a slow start, is made
// again with twice the time.
func TestToOutputEndTimeout(t *testing.T) {
	t.Parallel()
	for _, own := range []string{"", "set -m; "} {
		dir, limit := "", time.Second/2
		for out, ended := (Out{}), false; !ended; limit *= 2 {
			dir = t.TempDir()
			script := `trap ': > "$1/asked"; exit 1' TERM; ` + own + `(while kill -0 $$ 2>/dev/null; do sleep 0.05; done; : > "$1/after"; ` + untilGo + `; : > "$1/ended") & echo $! > "$1/child"; exit 0`
			out = OSRun(dir)(Cmd{ToOutputEnd: true, Timeout: limit, Argv: []string{"/bin/bash", "-c", script, "bash", dir}})
			if !errors.Is(out.Err, ErrTimeout) || out.Exit != -1 {
				t.Fatalf("%q: %+v", own, out)
			}
			_, after := os.Stat(filepath.Join(dir, "after"))
			_, asked := os.Stat(filepath.Join(dir, "asked"))
			if ended = after == nil && asked != nil; !ended {
				outputEndGo(t, dir)
				if _, err := os.Stat(filepath.Join(dir, "child")); err == nil && own != "" {
					waitForFile(t, filepath.Join(dir, "ended")) // its last write, before the directory goes
				}
			}
		}
		if own != "" {
			outputEndGo(t, dir) // the child still runs, so it says that it ended
			waitForFile(t, filepath.Join(dir, "ended"))
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "child"))
		child, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || child <= 0 {
			t.Fatalf("the child's number: %q, %v", b, err)
		}
		// A killed child answers until the system has collected it; one left running ends only on the file go.
		for syscall.Kill(child, 0) == nil {
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// A child may wait for the command's own end: the command is collected then, not when its output ends. The child
// gives up once this process is gone, so that a Run that does not collect it leaves nothing behind.
func TestToOutputEndWatcher(t *testing.T) {
	t.Parallel()
	const watch = `(while kill -0 $$ 2>/dev/null && kill -0 $PPID 2>/dev/null; do sleep 0.1; done; echo watcher) & echo mine; exit 4`
	for _, limit := range []time.Duration{0, time.Hour} {
		out := OSRun(t.TempDir())(Cmd{ToOutputEnd: true, Timeout: limit, Argv: []string{"/bin/sh", "-c", watch}})
		if out.Err != nil || out.Exit != 4 || string(out.Stdout) != "mine\nwatcher\n" {
			t.Errorf("Timeout %v: %+v, %q", limit, out, out.Stdout)
		}
	}
}

// Once nothing is left of the command's group, its number may be another command's: Run takes the group out of the
// list while it still reads, and leaves alone what stands under that number after that. After a signal the verb does
// not get control back all the same.
func TestToOutputEndNumber(t *testing.T) {
	t.Parallel()
	for _, signalled := range []bool{false, true} {
		dir, e := t.TempDir(), NewExits()
		listed := func() int {
			e.mu.Lock()
			defer e.mu.Unlock()
			return len(e.running)
		}
		done := make(chan Out, 1)
		script := "set -m; (" + untilGo + `; echo late; : > "$1/ended") & echo $$ > "$1/pid"; exit 0`
		verb, returned := make(chan routine.ID, 1), make(chan struct{})
		go func() {
			defer close(returned)
			verb <- routine.Self()
			done <- OSRunExits(dir, os.Environ, e)(Cmd{ToOutputEnd: true, Argv: []string{"/bin/bash", "-c", script, "bash", dir}})
		}()
		waitForFile(t, filepath.Join(dir, "pid"))
		for listed() > 0 {
			select {
			case out := <-done:
				t.Fatalf("Run returned: %+v", out)
			case <-time.After(5 * time.Millisecond):
			}
		}
		if signalled {
			e.stop()
			outputEndGo(t, dir)
			waitForFile(t, filepath.Join(dir, "ended"))
			if !(<-verb).StopsBefore(returned) {
				t.Errorf("Run returned after a signal: %+v", <-done)
			}
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "pid"))
		pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 0 {
			t.Fatalf("the command's number: %q, %v", b, err)
		}
		e.mu.Lock()
		e.note(pid) // the other command
		e.mu.Unlock()
		outputEndGo(t, dir)
		if out := <-done; out.Err != nil || string(out.Stdout) != "late\n" || listed() != 1 {
			t.Errorf("%+v, %d listed", out, listed())
		}
	}
}

type outputEndShut struct{}

func (outputEndShut) Write([]byte) (int, error) { return 0, errors.New("shut") }

// outputEndFirst says when its first byte came. The buffer is a field, not embedded: a copy would go around Write.
type outputEndFirst struct {
	got  bytes.Buffer
	came func()
}

func (w *outputEndFirst) Write(p []byte) (int, error) {
	if w.got.Len() == 0 {
		w.came()
	}
	return w.got.Write(p)
}

func TestToOutputEndStreams(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(script string, c Cmd) Out {
		c.ToOutputEnd, c.Argv = true, []string{"/bin/sh", "-c", script, "sh", dir}
		return OSRun(dir)(c)
	}
	// One writer for both streams gets one pipe: what was written in turn arrives in turn.
	var kept bytes.Buffer
	both := io.MultiWriter(&kept)
	in := strings.Repeat("a line nobody reads\n", 20)
	turns := "for i in 1 2 3 4 5 6 7 8 9; do echo o$i; echo e$i >&2; done; exit 3"
	want := "o1\ne1\no2\ne2\no3\ne3\no4\ne4\no5\ne5\no6\ne6\no7\ne7\no8\ne8\no9\ne9\n"
	if out := run(turns, Cmd{Stdin: []byte(in), Stdout: both, Stderr: both}); out.Err != nil || out.Exit != 3 || kept.String() != want || len(out.Stdout)+len(out.Stderr) != 0 {
		t.Errorf("one writer: %+v, %q", out, kept.String())
	}
	// The output goes out as it comes: the command ends only once its first line has arrived.
	first := &outputEndFirst{came: func() { outputEndGo(t, dir) }}
	if out := run("echo first; "+untilGo+"; echo second", Cmd{Stdout: first}); out.Err != nil || first.got.String() != "first\nsecond\n" {
		t.Errorf("as it comes: %+v, %q", out, first.got.String())
	}
	if out := run("cat; exit 5", Cmd{Stdin: []byte(in)}); out.Exit != 5 || string(out.Stdout) != in {
		t.Errorf("the input: %+v", out)
	}
	if out := run("kill -KILL $$", Cmd{}); out.Err != nil || out.Exit != 137 {
		t.Errorf("ended by a signal: %+v", out)
	}
	// A writer that takes nothing is an error, as it is without the field.
	if out := run("echo a", Cmd{Stdout: outputEndShut{}}); out.Err == nil || out.Err.Error() != "shut" {
		t.Errorf("a writer that takes nothing: %+v", out)
	}
	// And a command that writes on is told that nobody reads, so it ends.
	if out := run("while kill -0 $PPID 2>/dev/null; do echo a; done", Cmd{Timeout: time.Hour, Stdout: outputEndShut{}}); out.Err != nil || out.Exit != 141 {
		t.Errorf("a writer that takes nothing, written to without end: %+v", out)
	}
	// A file that is no program is told as such, and at once: nothing is left to be waited for.
	if err := os.WriteFile(filepath.Join(dir, "none"), []byte("echo a\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := OSRun(dir)(Cmd{ToOutputEnd: true, Argv: []string{dir + "/none"}}); !errors.Is(out.Err, syscall.ENOEXEC) {
		t.Errorf("no program: %+v", out)
	}
}
