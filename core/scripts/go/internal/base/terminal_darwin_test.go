package base

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"ai-dlc/internal/basetest/routine"
)

// terminalChild is the test binary run by TestTerminal on a pseudo-terminal, in one of two parts. The shell starts
// the program in a group of its own, in front or not, and does what an interactive shell does when it stops: it
// takes the terminal back, and continues it when told to. The program is a program of ours whose verb runs one
// command.
func terminalChild(dir string) {
	switch os.Getenv("AI_DLC_TERMINAL_PART") { // of the tests about a lost continue
	case "apart":
		apartCommand()
	case "its command stopped":
		stoppedCommand(dir)
	}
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
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
		switch os.Getenv("AI_DLC_TERMINAL_ON") {
		case "piped":
			cmd.Stdout = struct{ io.Writer }{os.Stdout} // no file: the program is given a pipe
		case "behind":
			cmd.SysProcAttr.Foreground = false
		case "behind, brought back":
			cmd.SysProcAttr.Foreground = false
		case "behind nobody":
			before := exec.Command("true")
			before.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Foreground: true}
			before.Run()
			cmd.SysProcAttr.Foreground = false
		case "more files":
			f, err := os.OpenFile(filepath.Join(dir, "word"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
			if err != nil {
				note("exit", err)
				os.Exit(3)
			}
			for n := 3; n < 20; n++ {
				syscall.CloseOnExec(n) // whatever this process was started with
			}
			cmd.ExtraFiles = []*os.File{f, nil, f}
		case "its file removed", "its file replaced", "its watcher does not answer":
			cmd.Path = filepath.Join(dir, "program")
			os.Symlink(os.Args[0], cmd.Path)
		case "hangups ignored":
			signal.Ignore(syscall.SIGHUP)
		case "behind, never stopped":
			signal.Ignore(syscall.SIGTSTP)
			cmd.SysProcAttr.Foreground = false
		}
		if err := cmd.Start(); err != nil {
			note("exit", err)
			os.Exit(3)
		}
		pid := cmd.Process.Pid
		if os.Getenv("AI_DLC_TERMINAL_ON") == "behind, brought back" { // while its command runs and needs no terminal
			for _, err := os.Stat(filepath.Join(dir, "cmd.pid")); err != nil; _, err = os.Stat(filepath.Join(dir, "cmd.pid")) {
				time.Sleep(5 * time.Millisecond)
			}
			setTerminalGroup(0, pid) // and no signal: bash sends none to a job that runs
			// The program puts its command in front once it finds itself there. One that has ended does not, and its exit is told below.
			for g, _ := terminalGroup(0); g == pid && !gone(pid); g, _ = terminalGroup(0) {
				time.Sleep(5 * time.Millisecond)
			}
			note("brought back", "")
		}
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
			told, err := os.ReadFile(filepath.Join(dir, "continue"))
			for ; err != nil; told, err = os.ReadFile(filepath.Join(dir, "continue")) {
				time.Sleep(5 * time.Millisecond)
			}
			os.Remove(filepath.Join(dir, "continue"))
			if string(told) == "in front" {
				setTerminalGroup(0, pid)
			}
			syscall.Kill(-pid, syscall.SIGCONT)
			note("continued", "")
		}
	}
	watcherLimit = time.Hour // no verdict hangs on something being done in time
	note("program.pid", os.Getpid())
	Register(Verb{Name: "zzterminal run", Run: func(w World, args []string) Result {
		w.AtExit(func(World) { note("front at exit", front()) })
		c := Cmd{Argv: []string{"sh", "-c", os.Getenv("AI_DLC_TERMINAL_SCRIPT"), "sh", dir}}
		n, _ := strconv.Atoi(os.Getenv("AI_DLC_TERMINAL_GROUP"))
		c.Group = GroupSignals(n)
		var first chan Out
		if os.Getenv("AI_DLC_TERMINAL_ON") == "its file removed" {
			os.Remove(filepath.Join(dir, "program"))
		}
		if os.Getenv("AI_DLC_TERMINAL_ON") == "its file replaced" {
			os.Remove(filepath.Join(dir, "program"))
			os.Symlink("/usr/bin/true", filepath.Join(dir, "program"))
		}
		if os.Getenv("AI_DLC_TERMINAL_ON") == "its watcher does not answer" {
			self, _ := os.Readlink(filepath.Join(dir, "program"))
			os.Remove(filepath.Join(dir, "program"))
			os.WriteFile(filepath.Join(dir, "program"), []byte(fmt.Sprintf("#!/bin/bash\n[ $# -gt 1 ] && exec -a '%s' '%s' \"$@\"\n: > '%s/ready'\nexec wc\n", gateName, self, dir)), 0o755)
		}
		switch os.Getenv("AI_DLC_TERMINAL_STREAMS") {
		case "both":
			c.Stdout, c.Stderr = w.Stdout, w.Stderr
		case "stderr":
			c.Stderr = w.Stderr
		case "pipe", "pipe and terminal":
			r, p, err := os.Pipe()
			if err != nil {
				return Result{Exit: 2}
			}
			defer r.Close()
			defer p.Close()
			c.Stdout = p
			if os.Getenv("AI_DLC_TERMINAL_STREAMS") != "pipe" {
				c.Stderr = w.Stderr
			}
		case "missing":
			c = Cmd{Argv: []string{dir + "/no such program"}, Stdout: w.Stdout}
		case "no room":
			// As many arguments as the command can be started with, found with one that does nothing and is lent no terminal.
			nothing := strings.Repeat(" ", len(c.Argv[2])-1) + ":"
			most, over := 0, 4<<20
			for over-most > 1 {
				n := (most + over) / 2
				if o := w.Run(Cmd{Argv: []string{"sh", "-c", nothing, "sh", dir, strings.Repeat("a", n)}}); o.Err == nil && o.Exit == 0 {
					most = n
				} else {
					over = n
				}
			}
			c.Argv = append(c.Argv, strings.Repeat("a", most))
			c.Stdout = w.Stdout
		case "zero byte":
			c.Argv, c.Stdout = append(c.Argv, "a\x00b"), w.Stdout
		case "no directory":
			c.Dir, c.Stdout = dir+"/none", w.Stdout
		case "no directory, a file":
			c.Dir, c.Stdout = dir+"/program.pid", w.Stdout
		case "timeout":
			c.Stdout, c.Timeout = w.Stdout, 300*time.Millisecond
		case "to-end":
			c.Stdout, c.ToOutputEnd = w.Stdout, true
		case "two":
			c.Stdout = w.Stdout
			first = make(chan Out, 1)
			go func() {
				first <- w.Run(Cmd{Argv: []string{"sh", "-c", os.Getenv("AI_DLC_TERMINAL_FIRST"), "sh", dir}, Stdout: w.Stdout})
			}()
			for _, err := os.Stat(filepath.Join(dir, "first")); err != nil; _, err = os.Stat(filepath.Join(dir, "first")) {
				time.Sleep(5 * time.Millisecond)
			}
		}
		if os.Getenv("AI_DLC_TERMINAL_STREAMS") == "held" {
			note("answer", heldAtTheGate(c.Argv))
			return Result{}
		}
		out := w.Run(c)
		if first != nil {
			<-first
		}
		note("front", front())
		if out.Err != nil {
			named := strings.Contains(out.Err.Error(), "/"+filepath.Base(c.Argv[0])+":")
			said := fmt.Sprint("not started, the command named: ", named)
			if errors.Is(out.Err, syscall.ENOTDIR) {
				said += ", not a directory"
			}
			if out.Err == ErrTimeout {
				said = "timed out"
			} else if strings.Contains(out.Err.Error(), "this program could not start itself") {
				said = "refused"
				if strings.HasSuffix(out.Err.Error(), "; run it again with fewer arguments") {
					said = "refused, too many arguments"
				}
			}
			note("answer", said)
		} else {
			note("answer", fmt.Sprint(out.Exit, " ", strings.TrimSpace(string(out.Stdout))))
		}
		return Result{}
	}})
	os.Setenv("AI_DLC_PROJECT_ROOT", dir)
	os.Exit(runProcess("zzterminal", []string{"zzterminal", "run"}, RunProgram))
}

// heldAtTheGate lends argv the terminal, with a gate that gets no byte: the pipe lend writes it to is full. So lend is
// seen as it stands before that write. The group gets a quit as soon as it is in front, as from the key: a watcher that is
// not ready by then does not tell it. Then the command is waited for.
func heldAtTheGate(argv []string) string {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	l := lendTerminal(cmd)
	if err := l.start(cmd); err != nil {
		return err.Error()
	}
	r, full, err := os.Pipe()
	if err != nil {
		return err.Error()
	}
	if err := fill(full); err != nil {
		return err.Error()
	}
	byteOf := l.gate.open
	defer byteOf.Close()
	l.gate.open = full
	pgid := l.watcher.Process.Pid
	lender, lent := make(chan routine.ID, 1), make(chan struct{})
	go func() { lender <- routine.Self(); l.lend(pgid); close(lent) }()
	lends := <-lender
	for front := false; !front; time.Sleep(100 * time.Microsecond) {
		writes := lends.In("os.(*File).Write") // asked first: by then it has put the group in front
		select {
		case <-lent:
			writes = true
		default:
		}
		g, _ := terminalGroup(l.fd)
		if front = g == pgid; !front && writes {
			syscall.Kill(-pgid, syscall.SIGKILL)
			return "let go, and not in front"
		}
	}
	syscall.Kill(-pgid, syscall.SIGQUIT)
	cmd.Wait()
	l.collect()
	l.takeBack(pgid)
	go io.Copy(io.Discard, r)
	<-lent
	l.unwatch()
	return fmt.Sprint("the watcher told ", int(l.endedBy(nil, false)))
}

// fill writes to a pipe until it takes not one byte more.
func fill(pipe *os.File) error {
	raw, err := pipe.SyscallConn()
	if err != nil {
		return err
	}
	var full error
	err = raw.Write(func(fd uintptr) bool {
		for _, size := range []int{512, 1} {
			for full = nil; full == nil || full == syscall.EINTR; {
				_, full = syscall.Write(int(fd), make([]byte, size))
			}
		}
		return true
	})
	if err == nil && full != syscall.EAGAIN {
		err = full
	}
	return err
}

// pseudoTerminal opens a new terminal: ours is the side that types and reads the screen.
//
// One test at a time, on the whole computer, opens /dev/ptmx. The kernel picks
// a free terminal number and only then takes it, so opens at the same moment pick the same one. All but one of them
// look again, ten times at most; then the open fails with errno -6, a code that the kernel keeps for itself
// (EREDRIVEOPEN). The number is taken when the open returns, so the lock is held no longer than that. It is on the
// directory /dev, which every process has and nobody has to make. The kernel drops it when its holder dies.
func pseudoTerminal(t *testing.T) (ours, theirs *os.File) {
	t.Helper()
	turn, err := syscall.Open("/dev", syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("open /dev: %v", err)
	}
	for err = syscall.EINTR; err == syscall.EINTR; { // a signal ends the wait, which goes on; the open is made once
		err = syscall.Flock(turn, syscall.LOCK_EX)
	}
	if err != nil {
		syscall.Close(turn)
		t.Fatalf("lock /dev: %v", err)
	}
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	syscall.Flock(turn, syscall.LOCK_UN) // the close alone leaves it to a child that is being started and has not run its program yet
	syscall.Close(turn)
	if err != nil {
		t.Fatalf("open /dev/ptmx: %v", err)
	}
	ours = os.NewFile(uintptr(fd), "ptmx")
	t.Cleanup(func() { ours.Close() })
	var name [128]byte
	for _, ask := range []struct {
		what     string
		req, arg uintptr
	}{{"TIOCPTYGRANT", syscall.TIOCPTYGRANT, 0}, {"TIOCPTYUNLK", syscall.TIOCPTYUNLK, 0},
		{"TIOCPTYGNAME", syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))}} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ask.req, ask.arg); e != 0 {
			t.Fatalf("%s of /dev/ptmx: %v", ask.what, e)
		}
	}
	theirs, err = os.OpenFile(string(name[:bytes.IndexByte(name[:], 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err) // it names the terminal
	}
	return ours, theirs
}

// A command whose output is the terminal can use it, and the program has it again afterwards. Each wait is for a
// file or an end, and no clock ends it: `release go-test` stops a package that is silent, and names the row that hangs. Without the terminal a command
// is stopped by it, which is looked for, so that such a row fails at once. That stop ends this process without this test's own clean-up: the shell
// and the program then end by themselves (TestMain), and a loop of a script looks for this process, @test. What only has to last,
// here and below, sleeps for ten minutes, as long as a package may be silent.
func TestTerminal(t *testing.T) {
	const (
		pid   = `g=$(ps -o pgid= -p $$); g=$((g)); echo $g > "$1/cmd.group"; echo $$ > "$1/pid.tmp"; mv "$1/pid.tmp" "$1/cmd.pid"; `
		ready = `: > "$1/ready"; `
		where = `case $(ps -o tpgid= -p $$) in *[!0-9]$g|$g) echo front;; *) echo behind;; esac > "$1/where"; `
		set   = `stty -echo </dev/tty && stty echo </dev/tty; `
		own   = `exec perl -e 'setpgrp(0, 0); `
		back  = `until [ -e "$1/brought back" ] || ! kill -0 @test 2>/dev/null; do sleep 0.05; done; `
		word  = `read x </dev/tty; echo "$x" > "$1/word"; `
		// A shell that waits for a child may miss the interrupt key: no row that types it has one.
		forever = `while kill -0 @test 2>/dev/null; do sleep 0.1; done`
		// The command ends and leaves a child in a group of its own, which holds the output until the test's directory
		// is removed or this test's process, @test, is gone. It says ready when the command was collected, or when the terminal is no longer the command's.
		leaves    = `set -m; (while `
		collected = `kill -0 $$ 2>/dev/null`
		// timeout has made itself a group.
		left    = `until [ $(ps -o pgid= -p $$) -eq $$ ] || ! kill -0 @test 2>/dev/null`
		inFront = `[ $(ps -o tpgid= -p $PPID) -eq $g ]`
		// The first of two commands has the terminal. It ends the second when the terminal has stopped that one.
		first = `: > "$1/first"; until [ -e "$1/cmd.pid" ] || ! kill -0 @test 2>/dev/null; do sleep 0.05; done; p=$(cat "$1/cmd.pid"); ` +
			`until case $(ps -o state= -p $p) in T*) ;; *) ! kill -0 @test 2>/dev/null;; esac; do sleep 0.05; done; kill -KILL $p`
		holds = `; do sleep 0.05; done; ` + ready + `while [ -e "$1/ready" ] && kill -0 @test 2>/dev/null; do sleep 0.1; done) & exit 0`
	)
	for _, c := range []struct {
		name       string
		on         string // "": the shell starts the program in front; "behind": not in front; "behind nobody": nor is any group that is left; "behind, brought back": then in front, with no signal, before its command needs the terminal; "more files": in front, with a file as its 3 and 5 and no 4; "its file removed", "its file replaced": in front, and its own file is then removed, or another program; "its watcher does not answer": in front, and its own file is then a script that is the gate, and as the watcher only reads; "behind, never stopped": it ignores the stop; "hangups ignored": in front, started to ignore them; "piped": in front, its standard output a pipe; "alone": there is no shell; "pipe": no terminal
		streams    string // what the command's streams are: "both" or "stderr" the program's own, "pipe" a pipe, "pipe and terminal" a pipe and the program's own standard error; "held": both, and the command is never let go from its gate; "no room": its standard output, and as many arguments as it can have; "zero byte": its standard output, and an argument with one; "no directory": its standard output, and a directory that is not there, or is a file; "two": the program's own, with another command in front; "": kept
		script     string // after pid, or alone where it starts with "@"
		types      string // typed once the command is ready
		sig        syscall.Signal
		group      GroupSignals
		exit       int
		answer     string // what the verb heard; "": it did not go on
		front      string // who has the terminal when the verb goes on, or at the exit where it does not
		where      string // where the command found itself
		word       string // what the command read from the terminal
		stays      bool   // the terminal stops the command, and nothing continues it
		stopsFirst bool   // it stops by itself, in front, and no key is typed
		stops      string // each time the shell sees the program stop it continues it, "in front" or "behind"; "": it does not stop
	}{
		{name: "it changes the terminal's settings", streams: "both", script: where + set + "exit 4", answer: "4", front: "the program", where: "front"},
		{name: "it reads the terminal, with standard error alone", streams: "stderr", script: ready + word + "echo kept", types: "hello\n", answer: "0 kept", front: "the program", word: "hello"},
		{name: "it changes the settings as its first act", streams: "both", script: "@" + set + "exit 4", answer: "4", front: "the program"},
		{name: "it reads as its first act, not in front", on: "behind", streams: "both", script: "@" + word, stops: "in front", answer: "0", front: "the program", word: "again"},
		{name: "it is killed", streams: "both", script: "kill -KILL $$", answer: "137", front: "the program"},
		{name: "it leaves a child behind", streams: "both", script: "sleep 300 </dev/null >/dev/null 2>&1 & exit 6", answer: "6", front: "the program"},
		{name: "its time passes", streams: "timeout", script: forever, answer: "timed out", front: "the program"},
		{name: "it cannot be started", streams: "missing", answer: "not started, the command named: true", front: "the program"},
		{name: "its directory is a file", streams: "no directory, a file", answer: "not started, the command named: true, not a directory", front: "the program"},
		{name: "one of its arguments holds a zero byte", streams: "zero byte", answer: "not started, the command named: true", front: "the program"},
		{name: "its directory is not there", streams: "no directory", answer: "not started, the command named: true", front: "the program"},
		{name: "the program's own file is gone", on: "its file removed", streams: "both", script: "exit 4", answer: "refused", front: "the program"},
		{name: "another program is in the place of the program's own file", on: "its file replaced", streams: "both", script: "exit 4", answer: "refused", front: "the program"},
		{name: "TERM to the program, whose watcher does not answer", on: "its watcher does not answer", streams: "both", script: "exit 4", sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "its arguments leave no room for the program's", streams: "no room", script: "exit 4", answer: "refused, too many arguments", front: "the program"},
		{name: "it has the files the program was started with, by their numbers, and no other", on: "more files", streams: "both", script: "echo three >&3; echo five >&5; for n in 4 6 7 8 9; do (: >&$n) 2>/dev/null && echo $n >&3; done; exit 4", answer: "4", front: "the program", word: "three\nfive"},
		{name: "TERM to the program", streams: "both", script: ready + forever, sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "INT to the program", streams: "both", script: ready + forever, sig: syscall.SIGINT, exit: 130, front: "the program"},
		{name: "HUP to the program", streams: "both", script: ready + forever, sig: syscall.SIGHUP, exit: 129, front: "the program"},
		{name: "the interrupt key ends it", streams: "both", script: ready + "exec sleep 600", types: "\x03", exit: 130, front: "the program"},
		{name: "the quit key ends it", streams: "both", script: "ulimit -c 0; " + ready + forever, types: "\x1c", exit: 131, front: "the program"},
		{name: "the interrupt key, and it goes on", streams: "both", script: `trap 'exit 5' INT; ` + ready + "while kill -0 @test 2>/dev/null; do :; done", types: "\x03", answer: "5", front: "the program"},
		{name: "the quit key, and it ends as it likes", streams: "both", script: `trap 'exit 5' QUIT; ` + ready + "while kill -0 @test 2>/dev/null; do :; done", types: "\x1c", exit: 131, front: "the program"},
		{name: "the quit key, and it goes on", streams: "both", script: `trap ': > "$1/went on"' QUIT; ` + ready + `until [ -e "$1/went on" ] || ! kill -0 @test 2>/dev/null; do :; done; echo done > "$1/word"`, types: "\x1c", exit: 131, front: "the program", word: "done"},
		{name: "the quit key, and it ignores it", streams: "both", script: "trap '' QUIT; " + ready + word, types: "\x1cignored\n", exit: 131, front: "the program", word: "ignored"},
		{name: "the interrupt key, and it ignores it", streams: "both", script: "trap '' INT; " + ready + word, types: "\x03ignored\n", answer: "0", front: "the program", word: "ignored"},
		{name: "its group gets a TERM, and it ignores it", streams: "both", script: "trap '' TERM; kill 0; exit 5", answer: "5", front: "the program"},
		{name: "its group gets a TERM, which it shares, and it ignores it", group: GroupShared, streams: "both", script: "trap '' TERM; kill 0; exit 5", exit: 143, front: "the program"},
		{name: "the interrupt key, which it shares, and it ignores it", group: GroupShared, streams: "both", script: "trap '' INT; " + ready + word, types: "\x03ignored\n", answer: "0", front: "the program", word: "ignored"},
		{name: "the interrupt key, which ends the program too, and it ignores it", group: GroupSharedINT, streams: "both", script: "trap '' INT; " + ready + word, types: "\x03ignored\n", exit: 130, front: "the program", word: "ignored"},
		{name: "an interrupt of its group, which it shares, and the program is not in front", group: GroupShared, on: "behind", streams: "both", script: "kill -INT 0", exit: 130, front: "another"},
		{name: "timeout sends a quit past its limit", streams: "both", script: "ulimit -c 0; exec timeout -s QUIT 1 sleep 600", answer: "124", front: "the program"},
		{name: "timeout sends a hangup past its limit", streams: "both", script: "exec timeout -s HUP 1 sleep 600", answer: "124", front: "the program"},
		{name: "the interrupt key, then the quit key, and it ignores both", streams: "both", script: "trap '' INT QUIT; " + ready + word, types: "\x03\x1cignored\n", exit: 131, front: "the program", word: "ignored"},
		{name: "a quit of its group, before it was let go", streams: "held", script: "exit 4", answer: "the watcher told 3", front: ""},
		{name: "it makes itself a group, and its time passes", streams: "timeout", script: own + `sleep 600'`, answer: "timed out", front: "the program"},
		{name: "it makes itself a group, and TERM to the program", streams: "both", script: own + `open F, ">", "$ARGV[0]/ready"; close F; sleep 600' "$1"`, sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "it makes itself a group and stops, then continued", streams: "both", script: own + `kill STOP, $$; exit 4'`, stops: "in front", stopsFirst: true, answer: "4", front: "the program"},
		{name: "it puts a group of its own in front and stops, then continued", streams: "both", script: `exec perl -MPOSIX -e 'setpgrp(0, 0); $SIG{TTOU} = "IGNORE"; open T, "+<", "/dev/tty"; tcsetpgrp(fileno(T), $$); kill STOP, $$; open F, ">", "$ARGV[0]/word"; print F tcgetpgrp(fileno(T)) == $$ ? "in front" : "behind"; close F; _exit(4)' "$1"`, stops: "in front", stopsFirst: true, answer: "4", front: "the program", word: "in front"},
		{name: "a quit sent to it alone, and it goes on", streams: "both", script: "trap : QUIT; kill -QUIT $$; exit 6", answer: "6", front: "the program"},
		{name: "a hangup of its group, and it goes on", streams: "both", script: "trap : HUP; kill -HUP 0; exit 6", exit: 129, front: "the program"},
		{name: "a hangup of its group, which the program was started to ignore", on: "hangups ignored", streams: "both", script: "trap : HUP; kill -HUP 0; exit 6", answer: "6", front: "the program"},
		{name: "a TERM of its group, then the quit key, and it ignores both", streams: "both", script: "trap '' TERM QUIT; kill -TERM 0; " + ready + word, types: "\x1cignored\n", exit: 131, front: "the program", word: "ignored"},
		{name: "the quit key, when it has left the group", streams: "both", script: `(` + left + `; do sleep 0.05; done; ` + ready + `) & exec timeout 600 sleep 600`, types: "\x1c", exit: 131, front: "the program"},
		{name: "the quit key, when it has left the group and the program was brought in front", on: "behind, brought back", streams: "both", script: `(` + left + `; do sleep 0.05; done; ` + back + ready + `) & exec timeout 600 sh -c 'trap "exit 4" QUIT; while kill -0 @test 2>/dev/null; do sleep 0.1; done'`, types: "\x1c", exit: 131, front: "the program"},
		{name: "the stop key, when it has left the group, then continued", streams: "both", script: `(` + left + `; do sleep 0.05; done; ` + ready + `) & exec timeout 600 sh -c 'until [ -e "$1/continued" ] || ! kill -0 @test 2>/dev/null; do sleep 0.1; done; exit 4' sh "$1"`, types: "\x1a", stops: "in front", answer: "4", front: "the program"},
		{name: "a hangup ends it", streams: "both", script: "kill -HUP $$", exit: 129, front: "the program"},
		{name: "TERM to the program, which reads on after the command's end", streams: "to-end", script: leaves + collected + holds, sig: syscall.SIGTERM, exit: 143, front: "the program"},
		{name: "a child it left in its group reads the terminal, when the program reads on after the command's end", streams: "to-end", script: "(while " + collected + "; do sleep 0.05; done; " + ready + word + ") & exit 0", types: "late\n", answer: "0", front: "the program", word: "late"},
		{name: "the interrupt key, when the program reads on after the command's end", streams: "to-end", script: leaves + inFront + holds, types: "\x03", exit: 130, front: "the program"},
		{name: "the stop key, then continued", streams: "both", script: ready + word + set, types: "\x1a", stops: "in front", answer: "0", front: "the program", word: "again"},
		{name: "the stop key, then continued in the background", streams: "both", script: ready + `while [ ! -e "$1/continued" ] && kill -0 @test 2>/dev/null; do sleep 0.1; done; exit 4`, types: "\x1a", stops: "behind", answer: "4", front: "another"},
		{name: "the stop key, then continued in the background, and it dies of the interrupt", streams: "both", script: ready + `while [ ! -e "$1/continued" ] && kill -0 @test 2>/dev/null; do sleep 0.1; done; kill -INT $$`, types: "\x1a", stops: "behind", answer: "130", front: "another"},
		{name: "the stop key, and nobody could continue the program", on: "alone", streams: "both", script: ready + word, types: "\x1ahello\n", answer: "0", front: "the program", word: "hello"},
		{name: "the program is not in front", on: "behind", streams: "both", script: where, answer: "0", front: "another", where: "behind"},
		{name: "the program is not in front, and the command dies of the interrupt", on: "behind", streams: "both", script: "kill -INT $$", answer: "130", front: "another"},
		{name: "the program is not in front, and nobody is", on: "behind nobody", streams: "both", script: where, answer: "0", front: "another", where: "behind"},
		{name: "it needs the terminal, then the program is continued in front", on: "behind", streams: "both", script: word + set + "exit 4", stops: "in front", answer: "4", front: "the program", word: "again"},
		{name: "it needs the terminal, with standard error alone", on: "behind", streams: "stderr", script: word + "echo kept", stops: "in front", answer: "0 kept", front: "the program", word: "again"},
		{name: "it needs the terminal, then the program is continued in the background and in front", on: "behind", streams: "both", script: set + word, stops: "behind, in front", answer: "0", front: "the program", word: "again"},
		{name: "the program is brought in front before the command needs the terminal, and the quit key", on: "behind, brought back", streams: "both", script: "trap '' QUIT; " + back + where + ready + word, types: "\x1cignored\n", exit: 131, front: "the program", where: "front", word: "ignored"},
		{name: "it had the terminal from a continue, and the interrupt key ends it", on: "behind", streams: "both", script: set + ready + "exec sleep 600", stops: "in front", types: "\x03", exit: 130, front: "the program"},
		{name: "it needs the terminal, and the program cannot be stopped", on: "behind, never stopped", streams: "both", script: `trap 'echo x >> "$1/word"' CONT; ` + word, stays: true, sig: syscall.SIGTERM, exit: 143, front: "another"},
		{name: "it needs the terminal, and another command has it", streams: "two", script: word, answer: "137", front: "the program"},
		{name: "the program writes to a pager that has the terminal", on: "piped", streams: "both", script: where, answer: "0", front: "the program", where: "front"},
		{name: "the program writes to a pager, and it needs the terminal", on: "piped", streams: "both", script: ready + word, types: "hello\n", answer: "0", front: "the program", word: "hello"},
		{name: "its output is kept", script: where + "echo kept", answer: "0 kept", front: "the program", where: "front"},
		{name: "its output is a pipe the verb made", streams: "pipe", script: where + "kill -INT $$", answer: "130", front: "the program", where: "front"},
		{name: "one stream is a pipe, the other the terminal", streams: "pipe and terminal", script: where + set, answer: "0", front: "the program", where: "front"},
		{name: "there is no terminal", on: "pipe", streams: "both", script: where + "exit 4", answer: "4", front: "no terminal", where: "behind"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			read := func(name string) string {
				b, _ := os.ReadFile(filepath.Join(dir, name))
				return strings.TrimSpace(string(b))
			}
			there := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
			commandStopped := func() bool {
				p := read("cmd.pid")
				if p == "" {
					return false
				}
				st, _ := exec.Command("ps", "-o", "state=", "-p", p).Output()
				return bytes.HasPrefix(st, []byte("T"))
			}
			ours, theirs := pseudoTerminal(t)
			part := "shell"
			if c.on == "alone" || c.on == "pipe" {
				part = "program"
			}
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "AI_DLC_TERMINAL_CHILD="+dir, "AI_DLC_TERMINAL_PART="+part, "AI_DLC_TERMINAL_STREAMS="+c.streams,
				"AI_DLC_TERMINAL_SCRIPT="+strings.ReplaceAll(strings.Replace(pid+c.script, pid+"@", "", 1), "@test", strconv.Itoa(os.Getpid())), "AI_DLC_TERMINAL_ON="+c.on, "AI_DLC_TERMINAL_FIRST="+strings.ReplaceAll(first, "@test", strconv.Itoa(os.Getpid())),
				"AI_DLC_TERMINAL_GROUP="+strconv.Itoa(int(c.group)))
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
				for _, name := range []string{"program.pid", "cmd.group"} {
					if p, _ := strconv.Atoi(read(name)); p > 0 {
						syscall.Kill(-p, syscall.SIGKILL)
					}
				}
				cmd.Process.Kill()
				<-ended
			})
			stops := []string{}
			if c.stops != "" {
				stops = strings.Split(c.stops, ", ")
			}
			await := func(what string, seen func() bool) {
				t.Helper()
				for ; !seen(); time.Sleep(20 * time.Millisecond) {
					if len(stops) == 0 && there("stopped") {
						t.Fatalf("%s: the program stopped", what)
					}
					if c.stops == "" && !c.stays && c.streams != "two" && !strings.Contains(c.types, "\x1a") && !c.stopsFirst && commandStopped() {
						t.Fatalf("%s: the terminal stopped the command", what)
					}
				}
			}
			// The program stops, once for each word of stops, and the shell is told how to continue it.
			stopped := func(front string) {
				for len(stops) > 0 {
					await("the program's stop", func() bool {
						return there("stopped")
					})
					if got := read("stopped"); got != front {
						t.Errorf("when the program stopped: %s, want %s", got, front)
					}
					os.Remove(filepath.Join(dir, "stopped"))
					next := stops[0]
					stops = stops[1:]
					tmp := filepath.Join(dir, "continue.tmp")
					os.WriteFile(tmp, []byte(next), 0o644)
					os.Rename(tmp, filepath.Join(dir, "continue"))
				}
			}
			if c.stopsFirst {
				stopped("the program in front")
			}
			if c.on == "behind" && c.stops != "" {
				stopped("another in front")
				if c.word != "" {
					io.WriteString(ours, "again\n")
				}
			}
			if c.stays {
				await("the command's stop", commandStopped)
				time.Sleep(time.Second) // a correct program does nothing here that could be waited for: a slow look can only miss a fault
				if !commandStopped() {
					t.Error("the command was continued")
				}
			}
			if c.types != "" || c.sig != 0 && !c.stays {
				await("the command", func() bool { return there("ready") })
				if at := os.Getenv("AI_DLC_TERMINAL_HOLD"); at != "" { // TestTerminalLeavesNoLoop ends this process here
					os.WriteFile(at, []byte(dir+"\n"), 0o644)
					tester, _ := strconv.Atoi(os.Getenv("AI_DLC_TERMINAL_TESTER"))
					endWithParent(tester)
				}
			}
			if c.sig != 0 {
				p, _ := strconv.Atoi(read("program.pid"))
				syscall.Kill(p, c.sig)
			}
			io.WriteString(ours, c.types)
			if len(stops) > 0 {
				stopped("the program in front")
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
			if there("stopped") {
				t.Error("the program stopped again")
			}
			if (c.streams == "held" || c.on == "its watcher does not answer" || strings.HasPrefix(c.answer, "refused")) && there("cmd.pid") {
				t.Error("the command ran")
			}
			if p, _ := strconv.Atoi(read("cmd.group")); p > 0 && (c.exit != 0 || c.streams == "timeout") && syscall.Kill(-p, 0) == nil {
				t.Errorf("the command's group %d is still there", p)
			}
		})
	}
}

// A watcher whose whole group was stopped still ends, and tells no signal.
func TestWatcherStopped(t *testing.T) {
	defer func(d time.Duration) { watcherLimit = d }(watcherLimit)
	watcherLimit = time.Hour
	l := &lentTerminal{}
	if err := l.watch(); err != nil {
		t.Fatal(err)
	}
	pgid := l.watcher.Process.Pid
	if err := l.ready(); err != nil {
		t.Fatal(err)
	}
	l.collect()
	syscall.Kill(-pgid, syscall.SIGSTOP)
	for !isStopped(l.watcher.Process.Pid) {
		select {
		case <-l.dead:
			t.Fatal("the watcher ended and was not stopped")
		case <-time.After(time.Millisecond):
		}
	}
	l.unwatch() // it returns once the watcher has ended
	if l.got != 0 {
		t.Errorf("it told %v", l.got)
	}
}

// Without a watcher the command does not run: none can be started, or another program is in its place.
func TestNoWatcherNoCommand(t *testing.T) {
	// The third writes at once, the fourth not before the end of its input. The last is killed at the limit, and its
	// child then gives the answer: as when this program was stopped while the watcher answered, until past the limit.
	late := filepath.Join(t.TempDir(), "late")
	if err := os.WriteFile(late, []byte(`#!/usr/bin/perl
$p = $$;
if (fork) { sleep 600; exit }
select undef, undef, undef, .01 while getppid() == $p;
syswrite STDOUT, "\1";
`), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(d time.Duration) { watcherLimit = d }(watcherLimit)
	for _, self := range []string{"/no such program", "/usr/bin/true", "/bin/date", "/usr/bin/wc", late} {
		if self == "/usr/bin/wc" {
			watcherLimit = 200 * time.Millisecond
		}
		ran := filepath.Join(t.TempDir(), "ran")
		cmd := exec.Command("/bin/sh", "-c", `: > "$1"`, "sh", ran)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		l := &lentTerminal{fd: ^uintptr(0)}
		watcherFile = func() (string, error) { return self, nil }
		err := l.start(cmd)
		watcherFile = os.Executable
		if err == nil {
			l.lend(l.watcher.Process.Pid)
			err = cmd.Wait()
			l.collect()
			l.unwatch()
			err = l.gate.ended(err)
		}
		if err == nil || !strings.Contains(err.Error(), "/bin/sh was not started: this program could not start itself") {
			t.Errorf("%s: %v", self, err)
		}
		if _, err := os.Stat(ran); err == nil {
			t.Errorf("%s: the command ran", self)
		}
	}
}

// An INT that comes while the watcher of the program's own group is still being started ends the program at once, as an INT.
func TestINTWhileTheWatcherStarts(t *testing.T) {
	slow := filepath.Join(t.TempDir(), "slow")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\n: > \"$0.started\"\nuntil [ -e \"$0.end\" ] || ! kill -0 $PPID 2>/dev/null; do sleep .01; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func(d time.Duration) { watcherLimit, watcherFile = d, os.Executable }(watcherLimit)
	watcherLimit, watcherFile = time.Hour, func() (string, error) { return slow, nil }
	e := NewExits()
	over, why := make(chan struct{}), error(nil)
	go func() {
		defer close(over)
		why = e.watcher.start()
	}()
	early := false
	defer func() { // before the limit and the file are put back
		select {
		case <-over:
			if !early {
				t.Error("the start was over")
			}
		default:
		}
		if err := os.WriteFile(slow+".end", nil, 0o644); err != nil {
			t.Error(err)
		}
		if <-over; why != errEnded {
			t.Errorf("the start: %v", why)
		}
	}()
	routine.Until(func() bool { _, err := os.Stat(slow + ".started"); return err == nil }, func() bool {
		select {
		case <-over:
			early = true
		default:
		}
		return early
	})
	if early {
		t.Fatalf("the start ended before the watcher ran: %v", why)
	}
	ending, ended, exit := make(chan routine.ID, 1), make(chan struct{}), 0
	go func() {
		defer close(ended)
		ending <- routine.Self()
		exit = EndOnSignal(World{}.WithExits(e), "p", signumINT)
	}()
	if (<-ending).WaitsBefore(routine.Mutex, ended) {
		t.Error("the end waits for the watcher")
	} else if exit != 130 {
		t.Errorf("exit %d", exit)
	}
}

// What the watcher of the program's own group died of is still told after another ask found it dead. One never started tells nothing.
func TestGroupWatcherDiedOf(t *testing.T) {
	defer func(d time.Duration) { watcherLimit = d }(watcherLimit)
	watcherLimit = time.Hour
	g := &groupWatcher{}
	if got := g.diedOf(); got != 0 {
		t.Errorf("never started: %v", got)
	}
	if err := g.start(); err != nil {
		t.Fatal(err)
	}
	g.cmd.Process.Signal(syscall.SIGTERM) // it alone: its group is this test's
	if died, _ := g.ask(); died != syscall.SIGTERM {
		t.Errorf("asked: %v", died)
	}
	if died, _ := g.ask(); died != syscall.SIGTERM {
		t.Errorf("asked again: %v", died)
	}
	if got := g.diedOf(); got != syscall.SIGTERM {
		t.Errorf("told at the end: %v", got)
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
	cmd := exec.Command("sleep", "600")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	defer cmd.Process.Kill()
	until := func(want bool) {
		t.Helper()
		for isStopped(pid) != want {
			time.Sleep(time.Millisecond)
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

// What the watcher died of goes to a group that is the command's own still, and to no other that has its number by now; and for a
// command that shares nothing only a quit or a hangup.
func TestPassOn(t *testing.T) {
	for _, c := range []struct {
		name   string
		listed bool
		group  GroupSignals
		died   syscall.Signal
		want   syscall.Signal // what the other process dies of; 0: it lives on
	}{
		{"its own", true, GroupShared, syscall.SIGTERM, syscall.SIGTERM},
		{"its own, stopped", true, GroupShared, syscall.SIGTERM, syscall.SIGTERM},
		{"another's by now", false, GroupShared, syscall.SIGTERM, 0},
		{"no signal", true, GroupShared, 0, 0},
		{"apart, a hangup", true, GroupApart, syscall.SIGHUP, syscall.SIGHUP},
		{"apart, a TERM", true, GroupApart, syscall.SIGTERM, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			stopped := c.name == "its own, stopped"
			script := `printf x; while kill -0 $0 2>/dev/null; do sleep 0.1; done`
			if stopped { // one that handles the signal does so only when it is continued
				script = `trap "trap - TERM; kill -TERM $$" TERM; ` + script
			}
			cmd := exec.Command("sh", "-c", script, strconv.Itoa(os.Getpid()))
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			ready, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			end := func() {
				cmd.Process.Kill()
				cmd.Wait()
			}
			if _, err := io.ReadFull(ready, make([]byte, 1)); err != nil {
				end()
				t.Fatal(err)
			}
			l := &lentTerminal{pid: cmd.Process.Pid, group: c.group, died: c.died, groups: &commandGroups{}}
			if c.listed {
				l.groups.live = []int{l.pid}
			}
			if stopped {
				// The test sends the stop, not the child, so that the stop is over before passOn continues it. A child that stops
				// itself may still be on its way there when it already reads as stopped, and a continue sent then can be lost.
				syscall.Kill(l.pid, syscall.SIGSTOP)
				if !isStopped(l.pid) {
					end()
					t.Fatal("the child is not stopped")
				}
			}
			l.passOn()
			if c.want == 0 {
				// Not KILL: of two pending signals the lower number is taken first, so a TERM that passOn sent wrongly would not show.
				syscall.Kill(l.pid, syscall.SIGUSR1) // which is what it then dies of
				c.want = syscall.SIGUSR1
			}
			cmd.Wait()
			if got := diedOf(cmd.ProcessState); got != c.want {
				t.Errorf("it died of %v, want %v", got, c.want)
			}
		})
	}
}

// wentOn says that a child of this process was continued since it last stopped; without keep it takes that away, so that the child reads as
// one whose continue was lost.
func wentOn(pid int, keep bool) bool {
	options := uintptr(1 | 0x10) // WNOHANG, WCONTINUED
	if keep {
		options |= 0x20 // WNOWAIT
	}
	var info struct { // siginfo_t
		signo, errno, code, pid int32
		_                       [88]byte
	}
	_, _, e := syscall.Syscall6(syscall.SYS_WAITID, 1, uintptr(pid), uintptr(unsafe.Pointer(&info)), options, 0, 0)
	return e == 0 && info.code == 6 // CLD_CONTINUED
}

// teller is a child of this process that writes a "c" for a SIGCONT and a "u" for a SIGUSR1.
type teller struct {
	cmd  *exec.Cmd
	says *bufio.Reader
	pid  int
	born int // with a child of its own, in its group: that one
}

func startTeller(t *testing.T, ownGroup, child bool) *teller {
	t.Helper()
	cmd := exec.Command("/usr/bin/perl", "-e", `$c = 0;
if ($ARGV[1]) { $p = $$; $c = fork; if (!$c) { select undef, undef, undef, .1 while getppid() == $p; exit } }
$SIG{CONT} = sub { syswrite STDOUT, "c" }; $SIG{USR1} = sub { syswrite STDOUT, "u" };
syswrite STDOUT, "$c\n";
select undef, undef, undef, .1 while getppid() == $ARGV[0];
`, strconv.Itoa(os.Getpid()), map[bool]string{true: "1", false: "0"}[child])
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: ownGroup}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &teller{cmd: cmd, says: bufio.NewReader(out), pid: cmd.Process.Pid}
	t.Cleanup(func() {
		if p.born != 0 {
			syscall.Kill(-p.pid, syscall.SIGKILL)
		}
		cmd.Process.Kill()
		cmd.Wait()
	})
	line, err := p.says.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	p.born, _ = strconv.Atoi(strings.TrimSpace(line))
	return p
}

// told is every "c" for a SIGCONT that the child was sent before this. It asks twice: perl calls the handlers of the signals it noted in the
// order of their numbers, and one that comes in the middle of that is taken in the next round.
func (p *teller) told(t *testing.T) (c string) {
	t.Helper()
	for range 2 {
		syscall.Kill(p.pid, syscall.SIGUSR1)
		said, err := p.says.ReadString('u')
		if err != nil {
			t.Fatal(err)
		}
		c += strings.TrimSuffix(said, "u")
	}
	return c
}

// stop returns once the child is suspended: the system does that before the call returns, when another process sends the stop.
func (p *teller) stop(t *testing.T) {
	t.Helper()
	syscall.Kill(p.pid, syscall.SIGSTOP)
	if !isStopped(p.pid) {
		t.Fatal("the child is not stopped")
	}
}

// lose makes the child, which was continued, read as one whose continue was lost.
func (p *teller) lose(t *testing.T) {
	t.Helper()
	if p.told(t) == "" {
		t.Fatal("the child was not continued")
	}
	if !wentOn(p.pid, false) || !isLost(p.pid) {
		t.Fatal("the child does not read as lost")
	}
}

// A continue that was lost is sent again, and only then. The moment in which one is lost cannot be forced, so these rows make the state that is
// read afterwards. No row lets follow find a stopped command: it would stop the group of this test.
func TestLostContinue(t *testing.T) {
	const watcher = 1 // the lost one is the watcher
	for _, c := range []struct {
		name    string
		resume  bool // what is called, in the background; else follow
		lost    int
		flagged bool   // the command still reads as continued
		asked   bool   // this process asked for its own stop
		by      string // who continued the command: "": goOn; "passOn": nobody, for passOn found no group; "another": not this program
		again   bool
	}{
		{name: "follow, the command", again: true},
		{name: "follow, the watcher", lost: watcher, again: true},
		{name: "resume, the command", resume: true, again: true},
		{name: "follow, not lost", flagged: true},
		{name: "resume, not lost", resume: true, flagged: true},
		{name: "follow, and the program's own continue is still to come", asked: true},
		{name: "follow, and this program sent none", by: "another"},
		{name: "follow, and passOn reached no group", by: "passOn"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := startTeller(t, c.by != "passOn", false)
			l := &lentTerminal{fd: noTerminal, pid: p.pid, command: p.cmd.Process, group: GroupShared, groups: &commandGroups{}, asked: c.asked}
			lost, pgid := p, p.pid
			if c.lost == watcher {
				lost = startTeller(t, true, false)
				l.watcher, pgid = lost.cmd, lost.pid
				lost.stop(t)
			}
			p.stop(t)
			if c.by == "" {
				l.goOn(pgid)
			} else {
				syscall.Kill(p.pid, syscall.SIGCONT)
			}
			if c.by == "passOn" {
				l.died, l.groups.live = syscall.SIGTERM, []int{p.pid}
				l.passOn()
			}
			if c.flagged {
				if p.told(t) == "" || !wentOn(p.pid, true) {
					t.Fatal("the command was not continued")
				}
			} else {
				lost.lose(t)
			}
			if lost != p && p.told(t) == "" {
				t.Fatal("the command was not continued")
			}
			if c.resume {
				l.resume(pgid)
			} else {
				l.follow(pgid)
			}
			if c.again && !wentOn(lost.pid, true) {
				t.Error("it still reads as lost")
			}
			if got := lost.told(t) != ""; got != c.again {
				t.Errorf("it was sent a continue: %v, want %v", got, c.again)
			}
			if lost != p && p.told(t) != "" {
				t.Error("the command, which was not lost, was sent a continue")
			}
		})
	}
}

// The continue that is sent again reaches the command alone: a child of its own that was stopped on purpose stays stopped.
func TestLostContinueOfTheCommandAlone(t *testing.T) {
	p := startTeller(t, true, true)
	l := &lentTerminal{fd: noTerminal, pid: p.pid, command: p.cmd.Process, groups: &commandGroups{}}
	state := func() string {
		out, _ := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(p.born)).Output()
		return string(out)
	}
	p.stop(t)
	l.goOn(p.pid)
	p.lose(t)
	syscall.Kill(p.born, syscall.SIGSTOP)
	if s := state(); !strings.HasPrefix(s, "T") {
		t.Fatalf("the command's child is not stopped: %q", s)
	}
	l.follow(p.pid)
	if !wentOn(p.pid, true) {
		t.Error("the command still reads as lost")
	}
	if s := state(); !strings.HasPrefix(s, "T") {
		t.Errorf("the command's child is not stopped any more: %q", s)
	}
}

// With the watcher stopped both are continued, as ever, also when the command's last continue was lost.
func TestLostContinueWatcherStopped(t *testing.T) {
	p, w := startTeller(t, true, false), startTeller(t, true, false)
	l := &lentTerminal{fd: noTerminal, pid: p.pid, command: p.cmd.Process, watcher: w.cmd, groups: &commandGroups{live: []int{w.pid, p.pid}}}
	p.stop(t)
	l.goOn(w.pid)
	p.lose(t)
	w.stop(t)
	l.resume(w.pid)
	if !wentOn(p.pid, true) || !wentOn(w.pid, true) {
		t.Errorf("continued: the command %v, the watcher %v", wentOn(p.pid, true), wentOn(w.pid, true))
	}
}

// A child that has ended is not lost, nor is one that was waited for: its number may be another's.
func TestIsLost(t *testing.T) {
	p := startTeller(t, true, false)
	p.stop(t)
	if isLost(p.pid) {
		t.Error("a stopped child is lost")
	}
	syscall.Kill(p.pid, syscall.SIGCONT)
	if isLost(p.pid) {
		t.Error("a continued child is lost")
	}
	p.lose(t)
	if !isLost(p.pid) {
		t.Error("asking took the answer away")
	}
	p.cmd.Process.Kill()
	killedBy(p.pid) // it has ended, and is still to be waited for
	if isLost(p.pid) {
		t.Error("a child that has ended is lost")
	}
	p.cmd.Wait()
	if isLost(p.pid) {
		t.Error("a child that is gone is lost")
	}
}

// childEnded lets a child of this process end. When it returns, every channel that this process has for SIGCHLD was given one after the call.
func childEnded() error {
	heard := make(chan os.Signal, 1)
	signal.Notify(heard, syscall.SIGCHLD)
	if err := exec.Command("true").Run(); err != nil {
		signal.Stop(heard)
		return err
	}
	<-heard
	signal.Stop(heard) // which waits until the others have it too
	return nil
}

// apartCommand is the command of runApart: it tells the watcher's number, which is its group's, and its own, makes itself a group, says so, and
// lives on after a TERM.
func apartCommand() {
	signal.Ignore(syscall.SIGTERM)
	fmt.Println(syscall.Getpgrp(), os.Getpid())
	fmt.Println(syscall.Setpgid(0, 0))
	select {} // until TestMain's endWithParent
}

// apart is a command that runs through a World's Run, without a terminal, in a group it made itself.
type apart struct {
	pid, watcher int
	runs         routine.ID // where Run is
	ended        chan struct{}
}

func runApart(dir string) (*apart, error) {
	from, to, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer from.Close()
	a, runs := &apart{ended: make(chan struct{})}, make(chan routine.ID, 1)
	var out Out
	go func() {
		defer close(a.ended)
		defer to.Close() // so that the read below ends
		runs <- routine.Self()
		out = OSRunEnv(dir, os.Environ)(Cmd{Argv: []string{os.Args[0]}, Env: []string{"AI_DLC_TERMINAL_CHILD=" + dir, "AI_DLC_TERMINAL_PART=apart"},
			Group: GroupShared, Stdout: to})
	}()
	a.runs = <-runs
	var made string
	if _, err := fmt.Fscan(from, &a.watcher, &a.pid, &made); err != nil || made != "<nil>" {
		if a.pid != 0 {
			a.end()
		}
		<-a.ended
		return nil, fmt.Errorf("the command: %v, its group: %s, Run: %v", err, made, out.Err)
	}
	return a, nil
}

func (a *apart) end() {
	syscall.Kill(a.pid, syscall.SIGKILL)
	<-a.ended
}

// A command with no terminal that has left the watcher's group is continued by passOn when the watcher dies. That continue too is sent again.
func TestLostContinueNoTerminal(t *testing.T) {
	defer func(d time.Duration) { watcherLimit = d }(watcherLimit)
	watcherLimit = time.Hour
	a, err := runApart(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.end()
	over := func() bool {
		select {
		case <-a.ended:
			return true
		default:
			return false
		}
	}
	syscall.Kill(a.watcher, syscall.SIGTERM)
	routine.Until(over, func() bool { return wentOn(a.pid, true) })
	if !wentOn(a.pid, false) {
		t.Fatal("the command ended")
	}
	if err := childEnded(); err != nil {
		t.Fatal(err)
	}
	if !a.runs.WaitsBefore(routine.Select, a.ended) {
		t.Fatal("the command ended")
	}
	if !wentOn(a.pid, true) {
		t.Error("the command still reads as lost")
	}
}

// stoppedCommand is the program of TestStoppedNoTerminal.
func stoppedCommand(dir string) {
	watcherLimit = time.Hour
	a, err := runApart(dir)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	syscall.Kill(a.pid, syscall.SIGSTOP)
	before := isStopped(a.pid)
	err = childEnded()
	a.runs.WaitsBefore(routine.Select, a.ended)
	fmt.Println(before, err, isStopped(a.pid))
	a.end()
	os.Exit(0)
}

// A command with no terminal that is stopped stays so, and the program that runs it is not stopped with it.
func TestStoppedNoTerminal(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command(os.Args[0])
	cmd.Dir, cmd.Env = dir, append(os.Environ(), "AI_DLC_TERMINAL_CHILD="+dir, "AI_DLC_TERMINAL_PART=its command stopped")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // a stop of its group is not this test's
	var said strings.Builder
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	stopped := false
	routine.Until(func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}, func() bool { stopped = isStopped(cmd.Process.Pid); return stopped })
	if stopped {
		t.Error("the program was stopped")
		cmd.Process.Kill()
	}
	<-ended
	if got := said.String(); !stopped && got != "true <nil> true\n" {
		t.Errorf("the command stopped, another child's end, still stopped: %q", got)
	}
}

type heldOpen struct{}

func (heldOpen) Close() error { return nil }

// While unwatch waits for the watcher's end, a stop does not keep the watcher, nor does a continue that was lost.
func TestUnwatchSendsAgain(t *testing.T) {
	defer func(d time.Duration) { watcherLimit = d }(watcherLimit)
	watcherLimit = time.Hour
	l := &lentTerminal{}
	if err := l.watch(); err != nil {
		t.Fatal(err)
	}
	if err := l.ready(); err != nil {
		t.Fatal(err)
	}
	pid, input := l.watcher.Process.Pid, l.hold
	l.hold = heldOpen{} // it would end at once, and nothing could be seen
	l.collect()
	at, returned := make(chan routine.ID, 1), make(chan struct{})
	go func() {
		defer close(returned)
		at <- routine.Self()
		l.unwatch()
	}()
	waits := <-at
	continued := func(what string) {
		t.Helper()
		if !waits.WaitsBefore(routine.Select, returned) {
			t.Errorf("%s: unwatch returned", what)
		} else if !wentOn(pid, true) {
			t.Errorf("%s: the watcher was not continued", what)
		}
	}
	continued("at first")
	for _, c := range []struct {
		what string
		do   func()
	}{
		{"stopped", func() { syscall.Kill(pid, syscall.SIGSTOP) }},
		{"its continue lost", func() { wentOn(pid, false) }},
	} {
		c.do()
		if err := childEnded(); err != nil {
			t.Error(err)
		}
		continued(c.what)
	}
	if t.Failed() {
		l.watcher.Process.Kill() // a stopped one would not see its input end
	}
	input.Close()
	<-returned
	if l.got != 0 && !t.Failed() {
		t.Errorf("it told %v", l.got)
	}
}

// A command that is lent no terminal, since the program's output goes elsewhere, is in the program's own group, as under a shell script:
// it can ask on the terminal, and what is sent to the group ends the program as it ends the script. Each script was run under the
// shell scripts the callers replace, and answered as here. One with a limit cannot ask, and is told so at once.
func TestTerminalNotLent(t *testing.T) {
	const (
		ask    = `: > "$1/ready"; read -r a < /dev/tty; echo "got $a"; exit 5`
		wait   = `: > "$1/ready"; exec sleep 600`
		noted  = `trap ': > "$1/told"' TERM; : > "$1/ready"; until [ -e "$1/told" ]; do :; done; sleep 1; : > "$1/finished"; exit 3`     // the second is for a program that does not wait for its command
		spared = `trap ': > "$1/told"' TERM; : > "$1/ready"; until [ -e "$1/stopping" ]; do :; done; sleep 1; : > "$1/finished"; exit 3` // the second is for a TERM that should not come
		left   = `(trap '' INT; while kill -0 $$; do sleep .01; done; : > "$1/ready"; while kill -0 $PPID; do sleep .05; done) 2> /dev/null & exit 0`
		keeps  = `(trap '' INT; : > "$1/ready"; while kill -0 $PPID; do sleep .05; done) 2> /dev/null & exec sleep 600`
		passes = `trap "trap '' TERM; kill 0; exit 3" TERM; : > "$1/ready"; while :; do :; done`
		none   = `(: < /dev/tty) 2> /dev/null || echo none; exit 5`
	)
	for _, row := range []struct {
		name   string
		group  GroupSignals
		how    string // as in TestGroupSignals
		script string
		typed  string         // once the command is ready
		again  bool           // typed until the program ends, for a key before it has seen the command's end is the command's
		sig    syscall.Signal // to the program alone, once the command is ready
		exit   int
		heard  string // "": the verb heard nothing
		left   string // the files there at the end, of told and finished
	}{
		{name: "asks", script: ask, typed: "answer\n", heard: `5 "got answer\n"`},
		{name: "asks, shared", group: GroupShared, script: ask, typed: "answer\n", heard: `5 "got answer\n"`},
		{name: "asks, output file", how: "output file", script: ask, typed: "answer\n", heard: `5 "got answer\n"`},
		{name: "asks, to its output's end", how: "to its output's end", script: ask, typed: "answer\n", heard: `5 "got answer\n"`},
		{name: "asks unseen", script: "stty -echo < /dev/tty && " + ask, typed: "answer\n", heard: `5 "got answer\n"`},
		{name: "no question", group: GroupShared, script: "echo said; exit 3", heard: `3 "said\n"`},
		{name: "no question, and told too", group: GroupSharedINT, script: "echo said; exit 3", heard: `3 "said\n"`},

		{name: "interrupt key", group: GroupShared, script: ask, typed: "\x03", exit: 130},
		// It does not ask: bash 3.2 that gets the key just before its read begins only notes it, and then sleeps in the read.
		{name: "interrupt key, caught", group: GroupShared, script: `trap 'exit 7' INT; : > "$1/ready"; while :; do :; done`, typed: "\x03", heard: `7 ""`},
		{name: "interrupt key, caught, and told too", group: GroupSharedINT, script: "trap 'exit 7' INT; " + ask, typed: "\x03", exit: 130},
		{name: "interrupt key, caught, apart", script: "trap 'exit 7' INT; " + ask, typed: "\x03", exit: 130},
		{name: "interrupt key, a child keeps the output", group: GroupShared, how: "to its output's end", script: keeps, typed: "\x03", exit: 130},
		{name: "interrupt key, a child has the output", group: GroupShared, how: "to its output's end", script: left, typed: "\x03", again: true, exit: 130},
		{name: "interrupt key, a child has the output, for the grace", group: GroupShared, script: left, typed: "\x03", again: true, exit: 130},
		{name: "quit key", group: GroupShared, script: "ulimit -c 0; " + ask, typed: "\x1c", exit: 131},

		{name: "TERM", group: GroupShared, script: "trap '' TERM; kill 0; exit 3", exit: 143},
		{name: "TERM, apart", script: "trap '' TERM; kill 0; exit 3", exit: 143},
		{name: "HUP", group: GroupShared, script: "trap '' HUP; kill -HUP 0; exit 3", exit: 129},
		{name: "USR1", group: GroupShared, script: "trap '' USR1; kill -USR1 0; exit 3", exit: 128 + int(syscall.SIGUSR1)},
		{name: "ABRT", group: GroupShared, script: "trap '' ABRT; kill -ABRT 0; exit 3", exit: 134},
		{name: "ABRT, apart", script: "trap '' ABRT; kill -ABRT 0; exit 3", exit: 134}, // of which the watcher alone tells
		{name: "INT", group: GroupShared, script: "kill -INT 0; exit 3", exit: 130},
		{name: "INT, ignored", group: GroupShared, script: "trap '' INT; kill -INT 0; exit 3", heard: `3 ""`},
		{name: "INT, as an exit of its own", group: GroupShared, script: "trap '' INT; kill -INT 0; exit 130", exit: 130},
		{name: "INT, ignored, then TERM", group: GroupShared, script: "trap '' INT TERM; kill -INT 0; kill 0; exit 3", exit: 143},
		// The program is ending by the INT when the TERM comes, or when the command ends with none sent.
		{name: "INT taken, then TERM, and told too", group: GroupSharedINT, how: "outlast", script: `trap '' INT TERM; kill -INT 0; until [ -e "$1/stopping" ]; do :; done; kill 0; exit 3`, exit: 143},
		{name: "INT taken, then TERM, apart", how: "outlast", script: `trap '' INT TERM; kill -INT 0; until [ -e "$1/stopping" ]; do :; done; kill 0; exit 3`, exit: 143},
		{name: "INT taken, no TERM, and told too", group: GroupSharedINT, how: "outlast", script: `trap '' INT TERM; kill -INT 0; until [ -e "$1/stopping" ]; do :; done; exit 3`, exit: 130},
		// The INT comes once the command has ended and while its output is waited for. Of ABRT the watcher alone tells.
		{name: "ABRT, then INT from a child it left", group: GroupShared, how: "to its output's end",
			script: `trap '' INT ABRT; (while kill -0 $$; do sleep .01; done; sleep .2; kill -INT 0; sleep .2) 2> /dev/null & kill -ABRT 0; exit 3`, exit: 134},
		{name: "itself alone, TERM", group: GroupShared, script: "kill $$; exit 3", heard: `143 ""`},
		{name: "a child, to its output's end", group: GroupShared, how: "to its output's end",
			script: `(while kill -0 $$ 2>/dev/null; do sleep .01; done; kill -ABRT 0) & exit 3`, exit: 134},

		{name: "TERM to the program", group: GroupShared, script: wait, sig: syscall.SIGTERM, exit: 143},
		{name: "HUP to the program", script: wait, sig: syscall.SIGHUP, exit: 129},
		{name: "many INTs and a TERM to the program, while it is held up", group: GroupShared, how: "held up", script: wait, exit: 143},
		{name: "TERM to the program, told", group: GroupShared, script: noted, sig: syscall.SIGTERM, exit: 143, left: "told finished"},
		{name: "TERM to the program, outlasted", group: GroupSharedINT, how: "outlast", script: spared, sig: syscall.SIGTERM, exit: 143, left: "finished"},
		{name: "INT to the program, outlasted", group: GroupSharedINT, how: "outlast", script: spared, sig: syscall.SIGINT, exit: 130, left: "finished"},
		// The TERM that the ending program sends the command makes it signal the group: after an INT that counts, after a HUP it does not.
		{name: "INT to the program, whose TERM the command passes to the group", group: GroupSharedINT, script: passes, sig: syscall.SIGINT, exit: 143},
		{name: "HUP to the program, whose TERM the command passes to the group", group: GroupSharedINT, script: passes, sig: syscall.SIGHUP, exit: 129},
		{name: "HUP to the program, not outlasted", group: GroupSharedINT, how: "outlast", script: noted, sig: syscall.SIGHUP, exit: 129, left: "told finished"},

		{name: "a limit", how: "a limit far off", script: none, heard: `5 "none\n"`},
		{name: "a limit, shared", group: GroupShared, how: "a limit far off", script: none, heard: `5 "none\n"`},
		{name: "own group", group: GroupShared, how: "own group", script: none, heard: `5 "none\n"`},
		{name: "own group, TERM", group: GroupShared, how: "own group", script: "trap '' TERM; kill 0; exit 3", exit: 143},
		{name: "own group, TERM to the program", group: GroupShared, how: "own group", sig: syscall.SIGTERM, exit: 143, left: "told", // by its child
			script: `(trap ': > "$1/told"; exit' TERM; : > "$1/ready"; while kill -0 $PPID; do sleep .01; done) 2> /dev/null & wait`},
		{name: "exit function", how: "exit function", script: none, heard: `5 "none\n"`},
		{name: "a stopped watcher", group: GroupShared, heard: `3 ""`,
			script: `for p in $(ps -axo pid=,ppid= | awk -v of=$PPID -v me=$$ '$2 == of && $1 != me { print $1 }'); do kill -STOP $p; done; exit 3`},
		{name: "a watcher that does not answer", group: GroupShared, how: "no answer", script: "exit 3", heard: "refused"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			program := filepath.Join(dir, "program")
			if err := os.Symlink(os.Args[0], program); err != nil {
				t.Fatal(err)
			}
			ours, theirs := pseudoTerminal(t)
			cmd := exec.Command(program)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "AI_DLC_PROJECT_ROOT="+dir, "AI_DLC_GROUP_CHILD="+dir, "AI_DLC_GROUP_SCRIPT="+row.script, "AI_DLC_GROUP_HOW="+row.how,
				"AI_DLC_GROUP_SIGNALS="+strconv.Itoa(int(row.group)))
			var said strings.Builder
			cmd.Stdin, cmd.Stdout, cmd.Stderr = theirs, &said, &said
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			theirs.Close()
			go io.Copy(io.Discard, ours)
			ended := make(chan error, 1)
			go func() { ended <- cmd.Wait() }()
			there := func(name string) bool { _, err := os.Stat(filepath.Join(dir, name)); return err == nil }
			for sent := row.sig == 0 && row.typed == ""; !sent && len(ended) == 0; time.Sleep(5 * time.Millisecond) {
				if sent = there("ready"); sent && row.sig != 0 {
					cmd.Process.Signal(row.sig)
				} else if sent {
					io.WriteString(ours, row.typed)
					sent = !row.again
				}
			}
			<-ended
			b, _ := os.ReadFile(filepath.Join(dir, "heard"))
			heard := string(b)
			if row.heard == "refused" && strings.Contains(heard, "sh was not started: this program could not start itself to watch over it") {
				heard = "refused"
			}
			if got := cmd.ProcessState.ExitCode(); got != row.exit || heard != row.heard {
				t.Errorf("exit %d, heard %q; want %d, %q (%s)", got, heard, row.exit, row.heard, said.String())
			}
			if !there("undone") {
				t.Error("the exit functions did not run")
			}
			var left []string
			for _, name := range []string{"told", "finished"} {
				if there(name) {
					left = append(left, name)
				}
			}
			if got := strings.Join(left, " "); got != row.left {
				t.Errorf("left %q, want %q", got, row.left)
			}
		})
	}
}

func TestInputHeldOnATerminal(t *testing.T) {
	_, theirs := pseudoTerminal(t)
	if !InputHeld(World{Stdin: theirs}) {
		t.Error("a terminal is taken for an input that ends")
	}
}

// A test program that is killed in the middle of a row whose command left a child in a group of its own leaves no loop behind.
func TestTerminalLeavesNoLoop(t *testing.T) {
	const row = "TERM to the program, which reads on after the command's end"
	tmp := t.TempDir()
	at := filepath.Join(tmp, "held")
	cmd := exec.Command(os.Args[0], "-test.run=^TestTerminal$/^"+strings.ReplaceAll(row, " ", "_")+"$")
	cmd.Dir, cmd.Env = tmp, append(os.Environ(), "AI_DLC_TERMINAL_HOLD="+at, "AI_DLC_TERMINAL_TESTER="+strconv.Itoa(os.Getpid()), "TMPDIR="+tmp)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-ended })
	loops := func(dir string) (n int) {
		out, err := exec.Command("ps", "-axww", "-o", "command=").Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasSuffix(line, " "+dir) {
				n++
			}
		}
		return n
	}
	var dir string
	for dir == "" {
		b, _ := os.ReadFile(at)
		dir, _ = strings.CutSuffix(string(b), "\n")
		select {
		case <-ended:
			t.Fatalf("the copy ended: %v", cmd.ProcessState)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if loops(dir) == 0 {
		t.Error("the row has no loop")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "program.pid"))
	program, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ = exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(program)).Output()
	shell, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	cmd.Process.Kill()
	<-ended
	for loops(dir) > 0 { // no limit of its own: how long the loop takes to see it depends on the load
		time.Sleep(20 * time.Millisecond)
	}
	awaitGone(program) // both still write to the directory, which this test removes
	awaitGone(shell)
}
