package base

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// terminalChild is the test binary run by TestTerminal on a pseudo-terminal, in one of two parts. The shell starts
// the program in a group of its own, in front or not, and does what an interactive shell does when it stops: it
// takes the terminal back, and continues it when told to. The program is a program of ours whose verb runs one
// command.
func terminalChild(dir string) {
	note := func(name string, v any) {
		tmp := filepath.Join(dir, name+".tmp")
		os.WriteFile(tmp, []byte(fmt.Sprint(v)), 0o644)
		os.Rename(tmp, filepath.Join(dir, name))
	}
	front := func() string {
		tty, err := os.Open("/dev/tty")
		if err != nil {
			return "no terminal"
		}
		defer tty.Close()
		if g, ok := terminalGroup(tty.Fd()); ok && g == syscall.Getpgrp() {
			return "the program"
		}
		return "another"
	}
	if os.Getenv("AI_DLC_TERMINAL_PART") == "shell" {
		cmd := exec.Command(os.Args[0], "-test.run=^$")
		cmd.Env = append(os.Environ(), "AI_DLC_TERMINAL_PART=program")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: os.Getenv("AI_DLC_TERMINAL_ON") != "behind"}
		if os.Getenv("AI_DLC_TERMINAL_ON") == "piped" {
			cmd.Stdout = struct{ io.Writer }{os.Stdout} // no file: the program is given a pipe
		}
		if err := cmd.Start(); err != nil {
			note("exit", err)
			os.Exit(3)
		}
		pid := cmd.Process.Pid
		for {
			var st syscall.WaitStatus
			if _, err := syscall.Wait4(pid, &st, syscall.WUNTRACED, nil); err == syscall.EINTR {
				continue
			} else if err != nil || !st.Stopped() {
				note("exit", st.ExitStatus())
				os.Exit(0)
			}
			// Is the terminal free to take, or still the command's?
			g, _ := terminalGroup(0)
			setTerminalGroup(0, syscall.Getpgrp())
			note("stopped", map[bool]string{true: "the program in front", false: "another in front"}[g == pid])
			for _, err := os.Stat(filepath.Join(dir, "continue")); err != nil; _, err = os.Stat(filepath.Join(dir, "continue")) {
				time.Sleep(5 * time.Millisecond)
			}
			if b, _ := os.ReadFile(filepath.Join(dir, "continue")); string(b) == "in front" {
				setTerminalGroup(0, pid)
			}
			syscall.Kill(-pid, syscall.SIGCONT)
		}
	}
	note("program.pid", os.Getpid())
	Register(Verb{Name: "zzterminal run", Run: func(w World, args []string) Result {
		w.AtExit(func(World) { note("front at exit", front()) })
		c := Cmd{Argv: []string{"sh", "-c", os.Getenv("AI_DLC_TERMINAL_SCRIPT"), "sh", dir}}
		switch os.Getenv("AI_DLC_TERMINAL_STREAMS") {
		case "both":
			c.Stdout, c.Stderr = w.Stdout, w.Stderr
		case "stderr":
			c.Stderr = w.Stderr
		case "pipe":
			r, p, err := os.Pipe()
			if err != nil {
				return Result{Exit: 2}
			}
			defer r.Close()
			defer p.Close()
			c.Stdout = p
		case "missing":
			c = Cmd{Argv: []string{dir + "/no such program"}, Stdout: w.Stdout}
		case "timeout":
			c.Stdout, c.Timeout = w.Stdout, 300*time.Millisecond
		case "to-end":
			c.Stdout, c.ToOutputEnd = w.Stdout, true
		}
		out := w.Run(c)
		note("front", front())
		if out.Err != nil {
			note("answer", map[bool]string{true: "timed out", false: "not started"}[out.Err == ErrTimeout])
		} else {
			note("answer", fmt.Sprint(out.Exit, " ", strings.TrimSpace(string(out.Stdout))))
		}
		return Result{}
	}})
	os.Setenv("AI_DLC_PROJECT_ROOT", dir)
	os.Exit(runProcess("zzterminal", []string{"zzterminal", "run"}, RunProgram))
}

// pseudoTerminal opens a new terminal: ours is the side that types and reads the screen.
func pseudoTerminal(t *testing.T) (ours, theirs *os.File) {
	t.Helper()
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours = os.NewFile(uintptr(fd), "ptmx")
	t.Cleanup(func() { ours.Close() })
	var name [128]byte
	for _, ask := range []struct{ req, arg uintptr }{{syscall.TIOCPTYGRANT, 0}, {syscall.TIOCPTYUNLK, 0},
		{syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))}} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ask.req, ask.arg); e != 0 {
			t.Fatal(e)
		}
	}
	theirs, err = os.OpenFile(string(name[:bytes.IndexByte(name[:], 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	return ours, theirs
}

// A command whose output is the terminal can use it, and the program has it again afterwards. Each wait is for a
// file or an end. Without the terminal a command is stopped by it, which is looked for, so that such a row fails
// at once; the time limit is for what nobody foresaw.
func TestTerminal(t *testing.T) {
	const (
		pid   = `echo $$ > "$1/pid.tmp"; mv "$1/pid.tmp" "$1/cmd.pid"; `
		ready = `: > "$1/ready"; `
		where = `case $(ps -o tpgid= -p $$) in *[!0-9]$$|$$) echo front;; *) echo behind;; esac > "$1/where"; `
		set   = `stty -echo </dev/tty && stty echo </dev/tty; `
		word  = `read x </dev/tty; echo "$x" > "$1/word"; `
		// A shell that waits for a child may miss the interrupt key: no row that types it has one.
		forever = `while :; do sleep 0.1; done`
		// The command ends and leaves a child in a group of its own, which holds the output until the test's directory
		// is removed. It says ready when the command was collected, or when the terminal is no longer the command's.
		leaves    = `set -m; (while `
		collected = `kill -0 $$ 2>/dev/null`
		inFront   = `[ $(ps -o tpgid= -p $PPID) -eq $$ ]`
		holds     = `; do sleep 0.05; done; ` + ready + `while [ -e "$1/ready" ]; do sleep 0.1; done) & exit 0`
	)
	for _, c := range []struct {
		name    string
		on      string // "": the shell starts the program in front; "behind": not in front; "piped": in front, its standard output a pipe; "alone": there is no shell; "pipe": no terminal
		streams string // what the command's streams are: "both" or "stderr" the program's own, "pipe" a pipe; "": kept
		script  string
		types   string // typed once the command is ready
		sig     syscall.Signal
		exit    int
		answer  string // what the verb heard; "": it did not go on
		front   string // who has the terminal when the verb goes on, or at the exit where it does not
		where   string // where the command found itself
		word    string // what the command read from the terminal
		stops   string // the shell sees the program stop, and continues it "in front" or "behind"; "": it does not stop
	}{
		{name: "it changes the terminal's settings", streams: "both", script: where + set + "exit 4", answer: "4", front: "the program", where: "front"},
		{name: "it reads the terminal, with standard error alone", streams: "stderr", script: ready + word + "echo kept", types: "hello\n", answer: "0 kept", front: "the program", word: "hello"},
		{name: "it is killed", streams: "both", script: "kill -KILL $$", answer: "137", front: "the program"},
		{name: "it leaves a child behind", streams: "both", script: "sleep 300 </dev/null >/dev/null 2>&1 & exit 6", answer: "6", front: "the program"},
		{name: "its time passes", streams: "timeout", script: forever, answer: "timed out", front: "the program"},
		{name: "it cannot be started", streams: "missing", answer: "not started", front: "the program"},
		{name: "TERM to the program", streams: "both", script: ready + forever, sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "INT to the program", streams: "both", script: ready + forever, sig: syscall.SIGINT, exit: 130, front: "the program"},
		{name: "HUP to the program", streams: "both", script: ready + forever, sig: syscall.SIGHUP, exit: 129, front: "the program"},
		{name: "the interrupt key ends it", streams: "both", script: ready + "exec sleep 300", types: "\x03", exit: 130, front: "the program"},
		{name: "the quit key ends it", streams: "both", script: "ulimit -c 0; " + ready + forever, types: "\x1c", exit: 131, front: "the program"},
		{name: "the interrupt key, and it goes on", streams: "both", script: `trap 'exit 5' INT; ` + ready + "while :; do :; done", types: "\x03", answer: "5", front: "the program"},
		{name: "a hangup ends it", streams: "both", script: "kill -HUP $$", exit: 129, front: "the program"},
		{name: "TERM to the program, which reads on after the command's end", streams: "to-end", script: leaves + collected + holds, sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "the interrupt key, when the program reads on after the command's end", streams: "to-end", script: leaves + inFront + holds, types: "\x03", exit: 130, front: "the program"},
		{name: "the stop key, then continued", streams: "both", script: ready + word + set, types: "\x1a", stops: "in front", answer: "0", front: "the program", word: "again"},
		{name: "the stop key, then continued in the background", streams: "both", script: ready + `while [ ! -e "$1/continue" ]; do sleep 0.1; done; exit 4`, types: "\x1a", stops: "behind", answer: "4", front: "another"},
		{name: "the stop key, and nobody could continue the program", on: "alone", streams: "both", script: ready + word, types: "\x1ahello\n", answer: "0", front: "the program", word: "hello"},
		{name: "the program is not in front", on: "behind", streams: "both", script: where, answer: "0", front: "another", where: "behind"},
		{name: "the program writes to a pager that has the terminal", on: "piped", streams: "both", script: where, answer: "0", front: "the program", where: "behind"},
		{name: "its output is kept", script: where + "echo kept", answer: "0 kept", front: "the program", where: "behind"},
		{name: "its output is a pipe the verb made", streams: "pipe", script: where + "kill -INT $$", answer: "130", front: "the program", where: "behind"},
		{name: "there is no terminal", on: "pipe", streams: "both", script: where + "exit 4", answer: "4", front: "no terminal", where: "behind"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			read := func(name string) string {
				b, _ := os.ReadFile(filepath.Join(dir, name))
				return strings.TrimSpace(string(b))
			}
			there := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
			ours, theirs := pseudoTerminal(t)
			part := "shell"
			if c.on == "alone" || c.on == "pipe" {
				part = "program"
			}
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Env = append(os.Environ(), "AI_DLC_TERMINAL_CHILD="+dir, "AI_DLC_TERMINAL_PART="+part, "AI_DLC_TERMINAL_STREAMS="+c.streams,
				"AI_DLC_TERMINAL_SCRIPT="+pid+c.script, "AI_DLC_TERMINAL_ON="+c.on)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs, theirs, theirs
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			if c.on == "pipe" {
				cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, io.Discard, io.Discard
				cmd.SysProcAttr.Setctty = false
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			theirs.Close()
			go io.Copy(io.Discard, ours) // the screen is read all the time: a full one holds up who writes to it
			ended := make(chan struct{})
			go func() { cmd.Wait(); close(ended) }()
			t.Cleanup(func() {
				for _, name := range []string{"program.pid", "cmd.pid"} {
					if p, _ := strconv.Atoi(read(name)); p > 0 {
						syscall.Kill(-p, syscall.SIGKILL)
					}
				}
				cmd.Process.Kill()
				<-ended
			})
			await := func(what string, seen func() bool) {
				t.Helper()
				for limit := time.Now().Add(time.Minute); !seen(); time.Sleep(20 * time.Millisecond) {
					if time.Now().After(limit) {
						t.Fatalf("%s: never came", what)
					}
					if p := read("cmd.pid"); p != "" && !strings.Contains(c.types, "\x1a") {
						if st, _ := exec.Command("ps", "-o", "state=", "-p", p).Output(); bytes.HasPrefix(st, []byte("T")) {
							t.Fatalf("%s: the terminal stopped the command", what)
						}
					}
				}
			}
			if c.types != "" || c.sig != 0 {
				await("the command", func() bool { return there("ready") })
			}
			if c.sig != 0 {
				p, _ := strconv.Atoi(read("program.pid"))
				syscall.Kill(p, c.sig)
			}
			io.WriteString(ours, c.types)
			if c.stops != "" {
				await("the program's stop", func() bool { return there("stopped") })
				if got := read("stopped"); got != "the program in front" {
					t.Errorf("when the program stopped: %s", got)
				}
				tmp := filepath.Join(dir, "continue.tmp")
				os.WriteFile(tmp, []byte(c.stops), 0o644)
				os.Rename(tmp, filepath.Join(dir, "continue"))
				io.WriteString(ours, "again\n")
			}
			await("the end", func() bool {
				select {
				case <-ended:
					return true
				default:
					return false
				}
			})
			exit := strconv.Itoa(cmd.ProcessState.ExitCode())
			if part == "shell" {
				exit = read("exit")
			}
			if exit != strconv.Itoa(c.exit) {
				t.Errorf("the program's exit: %s, want %d", exit, c.exit)
			}
			if got := read("answer"); got != c.answer {
				t.Errorf("the verb heard %q, want %q", got, c.answer)
			}
			front := "front"
			if c.answer == "" {
				front = "front at exit"
			}
			if got := read(front); got != c.front {
				t.Errorf("the terminal afterwards: %q, want %q", got, c.front)
			}
			if got := read("where"); got != c.where {
				t.Errorf("the command was %q, want %q", got, c.where)
			}
			if got := read("word"); got != c.word {
				t.Errorf("the command read %q, want %q", got, c.word)
			}
			if there("stopped") != (c.stops != "") {
				t.Errorf("the program stopped: %v", there("stopped"))
			}
			if p, _ := strconv.Atoi(read("cmd.pid")); p > 0 && (c.exit != 0 || c.streams == "timeout") && syscall.Kill(-p, 0) == nil {
				t.Errorf("the command's group %d is still there", p)
			}
		})
	}
}

// The thread that asked for the terminal stops for SIGTTOU as before: a command started from it inherits that.
func TestSetTerminalGroupKeepsTheThreadsSignals(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mask := func() (m uint32) {
		if _, _, e := syscall.Syscall(syscall.SYS___PTHREAD_SIGMASK, 1, 0, uintptr(unsafe.Pointer(&m))); e != 0 {
			t.Fatal(e)
		}
		return m
	}
	before := mask()
	setTerminalGroup(^uintptr(0), 1) // no such file: nothing but the signals can change
	if after := mask(); after != before || before&(1<<(syscall.SIGTTOU-1)) != 0 {
		t.Errorf("the thread's blocked signals: %#x, before %#x", after, before)
	}
}

// Only a child that is stopped now is, asked twice as well, and its end is still there to be waited for.
func TestIsStopped(t *testing.T) {
	cmd := exec.Command("sleep", "300")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	defer cmd.Process.Kill()
	until := func(want bool) {
		t.Helper()
		for limit := time.Now().Add(time.Minute); isStopped(pid) != want; time.Sleep(time.Millisecond) {
			if time.Now().After(limit) {
				t.Fatalf("stopped: never %v", want)
			}
		}
	}
	if isStopped(pid) {
		t.Error("a running child is stopped")
	}
	syscall.Kill(pid, syscall.SIGSTOP)
	until(true)
	if !isStopped(pid) {
		t.Error("asking took the stop away")
	}
	syscall.Kill(pid, syscall.SIGCONT)
	until(false)
	cmd.Process.Kill()
	cmd.Wait()
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || st.Signal() != syscall.SIGKILL {
		t.Errorf("the child's end: %v", cmd.ProcessState)
	}
	if isStopped(pid) {
		t.Error("a child that is gone is stopped")
	}
}
