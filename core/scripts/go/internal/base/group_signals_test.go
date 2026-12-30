package base

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// readAloud keeps what it is given and then makes a file, so that a command can wait until its output was read.
type readAloud struct {
	got  bytes.Buffer
	file string
}

func (r *readAloud) Write(p []byte) (int, error) {
	n, err := r.got.Write(p)
	os.WriteFile(r.file, nil, 0o644)
	return n, err
}

// groupChild is a program whose verb runs one command and writes what it heard of it. TestGroupSignals is its parent.
func groupChild(dir string) {
	at := func(name string) string { return filepath.Join(dir, name) }
	n, _ := strconv.Atoi(os.Getenv("AI_DLC_GROUP_SIGNALS"))
	c := Cmd{Argv: []string{"sh", "-c", os.Getenv("AI_DLC_GROUP_SCRIPT"), "sh", dir}, Group: GroupSignals(n)}
	switch os.Getenv("AI_DLC_GROUP_HOW") {
	case "output file":
		c.OutputFile = at("output")
	case "to its output's end":
		c.ToOutputEnd = true
	case "idle":
		c.Idle = time.Hour
	case "idle, output file":
		c.Idle, c.OutputFile = time.Hour, at("output")
	case "idle passed":
		c.Idle, c.OutputFile = 100*time.Millisecond, at("output")
	case "idle after a signal":
		c.Idle, c.OutputFile = 100*time.Millisecond, at("output")
	case "a zero byte":
		c.Env = []string{"A=b\x00c"}
	case "timeout":
		c.Timeout = 100 * time.Millisecond
	case "timeout after a signal":
		c.Timeout = time.Hour
	case "outlast":
		c.Outlast = true
	case "own group":
		c.OwnGroup = true
	}
	if os.Getenv("AI_DLC_GROUP_HOW") == "timeout after a signal" { // the limit passes once the script has sent its signal
		sent := at("sent")
		timeoutAfter = func(time.Duration) <-chan time.Time {
			ch := make(chan time.Time, 1)
			go func() {
				for {
					if _, err := os.Stat(sent); err == nil {
						ch <- time.Now()
						return
					}
					time.Sleep(time.Millisecond)
				}
			}()
			return ch
		}
	}
	if os.Getenv("AI_DLC_GROUP_HOW") == "idle after a signal" { // the idle time passes only once the script has sent its signal
		sent := at("sent")
		idleAfter = func(d time.Duration) <-chan time.Time {
			ch := make(chan time.Time, 1)
			go func() {
				for {
					if _, err := os.Stat(sent); err == nil {
						break
					}
					time.Sleep(time.Millisecond)
				}
				time.Sleep(d)
				ch <- time.Now()
			}()
			return ch
		}
	}
	limited := os.Getenv("AI_DLC_GROUP_HOW") == "a limit far off"
	termGraceNanos.Store(int64(time.Hour)) // no verdict hangs on something being done in time
	watcherLimit = time.Hour
	if c.Timeout > 0 || os.Getenv("AI_DLC_GROUP_HOW") == "short grace" {
		termGraceNanos.Store(int64(100 * time.Millisecond)) // both what ends within it and what does not is a timeout
	}
	if limited {
		c.Timeout = time.Hour
	}
	read := &readAloud{file: at("read")}
	if os.Getenv("AI_DLC_GROUP_HOW") == "short grace" {
		c.Stdout = read
	}
	Register(Verb{Name: "zzgroup run", Run: func(w World, args []string) Result {
		w.AtExit(func(World) { os.WriteFile(at("undone"), nil, 0o644) })
		if os.Getenv("AI_DLC_GROUP_HOW") == "no answer" { // from here this program's file is one that does as the gate, and as the watcher only reads
			watcherLimit = 200 * time.Millisecond
			self, _ := os.Readlink(at("program"))
			os.Remove(at("program"))
			os.WriteFile(at("program"), []byte(fmt.Sprintf("#!/bin/bash\n[ $# -gt 1 ] && exec -a '%s' '%s' \"$@\"\nexec wc\n", gateName, self)), 0o755)
		}
		if os.Getenv("AI_DLC_GROUP_HOW") == "exit function" {
			w.AtExit(func(w World) {
				out := w.Run(c)
				os.WriteFile(at("heard"), []byte(fmt.Sprintf("%d %q", out.Exit, out.Stdout)), 0o644)
			})
			return Result{}
		}
		if os.Getenv("AI_DLC_GROUP_HOW") == "held up" {
			go func() { // what takes the signals waits for this lock with the first INT; the others have to be kept meanwhile
				for _, err := os.Stat(at("ready")); err != nil; _, err = os.Stat(at("ready")) {
					time.Sleep(time.Millisecond)
				}
				w.exits.mu.Lock()
				defer w.exits.mu.Unlock()
				for range 40 {
					syscall.Kill(os.Getpid(), syscall.SIGINT)
					time.Sleep(10 * time.Millisecond) // two that wait at once count as one
				}
				syscall.Kill(os.Getpid(), syscall.SIGTERM)
				time.Sleep(10 * time.Millisecond)
			}()
		}
		if c.Outlast {
			go func() { // tells the command that this program has taken a signal and is ending
				for !w.exits.stopped() {
					time.Sleep(time.Millisecond)
				}
				os.WriteFile(at("stopping"), nil, 0o644)
			}()
		}
		out := w.Run(c)
		said := string(out.Stdout) + read.got.String()
		if c.OutputFile != "" {
			b, _ := os.ReadFile(c.OutputFile)
			said = string(b)
		}
		heard := fmt.Sprintf("%d %q", out.Exit, said)
		if out.Err != nil {
			heard = out.Err.Error()
		}
		os.WriteFile(at("heard"), []byte(heard), 0o644)
		return Result{}
	}})
	os.Exit(runProcess("zzgroup", []string{"zzgroup", "run"}, RunProgram))
}

// A signal that ends the process goes before an INT that waits beside it, and an INT that a command holds ends nothing. Which of two
// that wait is taken must not be chance, so each is asked often.
func TestEndingSignal(t *testing.T) {
	for _, row := range []struct {
		name string
		end  os.Signal // nil: none waits
		held bool      // the first INT; none after it is
		then os.Signal // comes once that one was held
		want os.Signal
	}{
		{"TERM, and an INT", syscall.SIGTERM, false, nil, syscall.SIGTERM},
		{"HUP, and an INT", syscall.SIGHUP, false, nil, syscall.SIGHUP},
		{"QUIT, and an INT", syscall.SIGQUIT, false, nil, syscall.SIGQUIT},
		{"an INT", nil, false, nil, syscall.SIGINT},
		{"an INT that is held, then TERM", nil, true, syscall.SIGTERM, syscall.SIGTERM},
		{"an INT that is held, then another", nil, true, syscall.SIGINT, syscall.SIGINT},
	} {
		for range 100 {
			ends, ints, held := make(chan os.Signal, 1), make(chan os.Signal, 1), row.held
			ints <- syscall.SIGINT
			if row.end != nil {
				ends <- row.end
			}
			got := endingSignal(ends, ints, func() bool {
				if !held {
					return false
				}
				held = false
				if row.then == syscall.SIGINT {
					ints <- row.then
				} else {
					ends <- row.then
				}
				return true
			})
			if got != row.want {
				t.Fatalf("%s: %v, want %v", row.name, got, row.want)
			}
		}
	}
}

// A command that signals its own group ends the program where Cmd.Group says so, as it ends a shell script, and is heard
// of everywhere else. Each script was run under the shell scripts the callers replace, and answered as here.
func TestGroupSignals(t *testing.T) {
	usr1 := 128 + int(syscall.SIGUSR1)
	const (
		apart, shared, withINT = GroupApart, GroupShared, GroupSharedINT
		term                   = "trap 'kill 0' EXIT; echo said; exit 3"
		// A child of the command that signals the group once nobody watches it any more: its leader, the watcher, is gone.
		late = `g=$(ps -o pgid= -p $$); g=$((g)); (while kill -0 $g 2>/dev/null && [ -d "$1" ]; do sleep .01; done; kill 0) & echo said; exit 3`
		// One that signals it once the command has ended.
		lateEnd = `(while kill -0 $$ 2>/dev/null; do sleep .01; done; kill 0) & echo said; exit 3`
	)
	for _, row := range []struct {
		name   string
		group  GroupSignals
		how    string // "": its output is kept
		script string
		sig    syscall.Signal // sent to the program once the command is ready
		exit   int
		heard  string // "": the verb heard nothing, and the exit functions ran
	}{
		{name: "TERM, apart", group: apart, script: term, heard: `3 "said\n"`},
		{name: "TERM", group: shared, script: term, exit: 143},
		{name: "TERM, output file", group: shared, how: "output file", script: term, exit: 143},
		{name: "TERM, to its output's end", group: withINT, how: "to its output's end", script: term, exit: 143},
		{name: "TERM, ignored", group: shared, script: "trap '' TERM; kill 0; exit 3", exit: 143},
		{name: "HUP, ignored", group: shared, script: "trap '' HUP; kill -HUP 0; exit 3", exit: 129},
		{name: "QUIT, ignored", group: shared, script: "trap '' QUIT; kill -QUIT 0; exit 3", exit: 131},
		{name: "USR1, ignored", group: shared, script: "trap '' USR1; kill -USR1 0; exit 3", exit: usr1},
		{name: "KILL", group: shared, script: "kill -KILL 0; exit 3", exit: 137},
		{name: "INT", group: shared, script: "kill -INT 0; exit 3", exit: 130},
		{name: "INT, ignored", group: shared, script: "trap '' INT; kill -INT 0; echo said; exit 3", heard: `3 "said\n"`},
		{name: "INT, ignored, and told too", group: withINT, script: "trap '' INT; kill -INT 0; exit 3", exit: 130},
		{name: "INT, survived, then TERM", group: shared, script: "trap '' INT TERM; kill -INT 0; kill 0; exit 3", exit: 143},
		{name: "INT, whose trap sends TERM", group: shared, script: "trap 'kill 0' INT; kill -INT 0; exit 3", exit: 143},
		{name: "INT, survived, then TERM, and told too", group: withINT, script: "trap '' INT TERM; kill -INT 0; kill 0; exit 3", exit: 143},
		{name: "timeout, past its limit", group: shared, script: "exec timeout 1 sleep 600", heard: `124 ""`},
		{name: "timeout, past its limit, with QUIT", group: withINT, script: "ulimit -c 0; exec timeout -s QUIT 1 sleep 600", heard: `124 ""`},
		{name: "timeout, past its limit, with INT", group: withINT, script: "exec timeout -s INT 1 sleep 600", heard: `124 ""`},
		{name: "timeout, whose command signals its group", group: shared, script: "exec timeout 600 sh -c 'kill 0; sleep 1; exit 3'", heard: `143 ""`},
		{name: "timeout, and TERM to the program", group: shared, script: ": > $1/ready; exec timeout 600 sleep 600", sig: syscall.SIGTERM, exit: 143},
		{name: "itself alone, TERM", group: withINT, script: "kill $$; exit 3", heard: `143 ""`},
		{name: "itself alone, INT", group: withINT, script: "kill -INT $$; exit 3", heard: `130 ""`},
		{name: "itself alone, KILL", group: withINT, script: "kill -KILL $$; exit 3", heard: `137 ""`},
		{name: "no signal", group: withINT, script: "echo said; exit 3", heard: `3 "said\n"`},
		{name: "no signal, output file", group: withINT, how: "output file", script: "echo said; exit 3", heard: `3 "said\n"`},
		{name: "a child, late", group: shared, script: late, heard: `3 "said\n"`},
		{name: "a child, late, to its output's end", group: shared, how: "to its output's end", script: lateEnd, exit: 143},
		{name: "a child that keeps the output", group: shared, how: "short grace", script: `(while [ ! -e "$1/heard" ] && [ -d "$1" ] && kill -0 $PPID 2>/dev/null; do sleep .01; done; echo late) & echo said; while [ ! -e "$1/read" ] && kill -0 $PPID 2>/dev/null; do sleep .01; done; exit 0`, heard: `0 "said\n"`},
		{name: "a timeout", group: shared, how: "timeout", script: "exec sleep 600", heard: ErrTimeout.Error()},
		{name: "a timeout, TERM ignored", group: shared, how: "timeout", script: "trap '' TERM; while kill -0 $PPID; do sleep .01; done", heard: ErrTimeout.Error()},
		{name: "a timeout after the watcher died of TERM", group: shared, how: "timeout after a signal", script: `g=$(ps -o pgid= -p $$); g=$((g)); kill -TERM $g; : > "$1/sent"; sleep 600`, exit: 143},
		{name: "a timeout with INT ignored and noted", group: withINT, how: "timeout after a signal", script: `trap '' INT; kill -INT 0; : > "$1/sent"; sleep 600`, exit: 130},
		{name: "TERM to the program", group: shared, script: ": > $1/ready; exec sleep 600", sig: syscall.SIGTERM, exit: 143},
		{name: "INT to the program", group: shared, script: ": > $1/ready; exec sleep 600", sig: syscall.SIGINT, exit: 130},
		{name: "HUP to the program", group: shared, script: ": > $1/ready; exec sleep 600", sig: syscall.SIGHUP, exit: 129},
		{name: "not with an idle time", group: shared, how: "idle", script: "exit 3", heard: errGroupIdle.Error()},
		{name: "an idle time, output file", group: shared, how: "idle, output file", script: "echo said; exit 3", heard: `3 "said\n"`},
		{name: "an idle time, output file, TERM", group: shared, how: "idle, output file", script: term, exit: 143},
		{name: "an idle time, output file, passed", group: shared, how: "idle passed", script: "exec sleep 600", heard: ErrIdle.Error()},
		{name: "an idle time after a group signal", group: shared, how: "idle after a signal", script: `g=$(ps -o pgid= -p $$); g=$((g)); kill -TERM $g; : > "$1/sent"; exec sleep 600`, heard: ErrIdle.Error()},
		{name: "a zero byte in its environment", group: shared, how: "a zero byte", script: "exit 3", heard: "exec: environment variable contains NUL"},
		{name: "a watcher that does not answer", group: shared, how: "no answer", script: "exit 3", heard: "refused"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			if row.how == "no answer" && runtime.GOOS != "darwin" {
				t.Skip("this system names a program by its file and not by the name it was started with")
			}
			dir := t.TempDir()
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			program := filepath.Join(dir, "program")
			if err := os.Symlink(self, program); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(program)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "AI_DLC_PROJECT_ROOT="+dir, "AI_DLC_GROUP_CHILD="+dir, "AI_DLC_GROUP_SCRIPT="+row.script, "AI_DLC_GROUP_HOW="+row.how,
				"AI_DLC_GROUP_SIGNALS="+strconv.Itoa(int(row.group)))
			var said strings.Builder
			cmd.Stdout, cmd.Stderr = &said, &said
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			for sent := row.sig == 0; !sent && len(ended) == 0; time.Sleep(5 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
					cmd.Process.Signal(row.sig)
					sent = true
				}
			}
			err = <-ended
			if ee := (*exec.ExitError)(nil); err != nil && !errors.As(err, &ee) {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(filepath.Join(dir, "heard"))
			heard := string(b)
			if row.heard == "refused" && strings.Contains(heard, "sh was not started: this program could not start itself to watch over it") {
				heard = "refused"
			}
			if got := cmd.ProcessState.ExitCode(); got != row.exit || heard != row.heard {
				t.Errorf("exit %d, heard %q; want %d, %q (%s)", got, heard, row.exit, row.heard, said.String())
			}
			if _, err := os.Stat(filepath.Join(dir, "undone")); err != nil {
				t.Error("the exit functions did not run")
			}
		})
	}
}

// A signal goes to the group a command was started in before the one it may make for itself: the other way round a command that
// leaves the first between the two would get neither.
func TestWatchedGroupsInOrder(t *testing.T) {
	e := NewExits()
	ready := filepath.Join(t.TempDir(), "ready")
	ended := make(chan Out, 1)
	go func() {
		ended <- OSRunExits("/", os.Environ, e)(Cmd{Argv: []string{"sh", "-c", `: > "$1"; exec sleep 600`, "sh", ready}, Group: GroupShared})
	}()
	waitForFile(t, ready)
	groups, _ := e.waiting()
	if len(groups) != 2 {
		t.Fatalf("groups %v", groups)
	}
	if g, err := syscall.Getpgid(groups[1]); err != nil || g != groups[0] {
		t.Errorf("%v, and the second is in group %d (%v)", groups, g, err)
	}
	syscall.Kill(-groups[0], syscall.SIGKILL)
	<-ended
}
