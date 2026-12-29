package base

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// readerChild is the test binary run as a program of ours whose verb writes to a standard stream that nobody
// reads any more. AI_DLC_READER_MODE says when it writes. It is started by TestReaderGone.
func readerChild(dir string) {
	note := func(name, text string) {
		f, _ := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		f.WriteString(text)
		f.Close()
	}
	await := func(name string) {
		for {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	mode := os.Getenv("AI_DLC_READER_MODE")
	termGraceNanos.Store(int64(time.Hour)) // no verdict hangs on a trap running in time
	Register(Verb{Name: "zzreader run", Run: func(w World, args []string) Result {
		if _, err := w.Lock(LockSpec{Dir: filepath.Join(dir, "the.lock")}); err != nil {
			note("error", err.Error())
			return Result{Exit: 2}
		}
		w.AtExit(func(x World) {
			group := "none"
			if b, err := os.ReadFile(filepath.Join(dir, "cmd.pid")); err == nil {
				group = "gone"
				if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid <= 0 || syscall.Kill(-pid, 0) == nil {
					group = "there"
				}
			}
			_, err := os.Stat(filepath.Join(dir, "the.lock"))
			out := x.Run(Cmd{Argv: []string{"sh", "-c", "echo said"}})
			fmt.Fprintln(x.Stdout, "from the exit function") // a second lost write changes nothing
			note("undone", fmt.Sprintf("the command's group: %s; the lock is there: %v; its own command %s", group, err == nil, out.Stdout))
		})
		switch mode {
		case "finding": // nothing is written but what the runner prints when the verb has returned
			note("ready", "")
			await("closed")
			return Result{Findings: []Finding{{Rule: "r", Path: "p", Line: 1, Text: "t"}}}
		case "at exit": // the exit function's own write is the first that is lost
			note("ready", "")
			await("closed")
			return Result{}
		case "big input": // a command that leaves without reading its input is no reason to end
			note("ready", "")
			await("closed")
			out := w.Run(Cmd{Argv: []string{"true"}, Stdin: bytes.Repeat([]byte("x"), 4<<20)})
			note("answer", fmt.Sprintf("%d %v", out.Exit, out.Err))
			return Result{}
		case "given": // a command writes to the stream it was given itself, ends by its own SIGPIPE, and the verb goes on
			note("ready", "")
			await("closed")
			out := w.Run(Cmd{Argv: []string{"sh", "-c", "while echo x; do :; done; exit 7"}, Stdout: w.Stdout})
			note("answer", strconv.Itoa(out.Exit))
			return Result{}
		case "pipe": // a command starts with SIGPIPE at its default: the writer of its pipe ends by it
			note("ready", "")
			await("closed")
			out := w.Run(Cmd{Argv: []string{"bash", "-c", `yes | head -n 1 >/dev/null; echo "${PIPESTATUS[0]}"`}})
			note("answer", strings.TrimSpace(string(out.Stdout)))
			return Result{}
		}
		go func() {
			await("ready")
			await("closed")
			if mode != "err" {
				fmt.Fprintln(w.Stdout, "a line")
			}
			if mode != "out" {
				fmt.Fprintln(w.Stderr, "a line")
			}
			note("wrote", "")
		}()
		// The command leaves a child in its group and ends by itself only when both lines were written. It collects the child first: one that
		// was killed is there until then.
		out := w.Run(Cmd{Argv: []string{"sh", "-c", `echo $$ > "$1/cmd.pid"; sleep 600 </dev/null >/dev/null 2>&1 & c=$!; : > "$1/ready"; while [ ! -e "$1/wrote" ] && kill -0 $PPID 2>/dev/null; do sleep 0.05; done; [ "$2" = none ] || sleep 600; kill $c; wait $c; exit 0`, "sh", dir, mode}})
		note("answer", strconv.Itoa(out.Exit))
		return Result{}
	}})
	os.Setenv("AI_DLC_PROJECT_ROOT", dir)
	os.Exit(runProcess("zzreader", []string{"zzreader", "run"}, RunProgram))
}

// Every wait is for a file or for the program's end. The rows with the reader still there are the control: the
// same verb runs to its end and exits 0.
func TestReaderGone(t *testing.T) {
	ended := "the command's group: gone; the lock is there: true; its own command said\n"
	alone := "the command's group: none; the lock is there: true; its own command said\n"
	for _, c := range []struct {
		name, mode string
		out, err   bool // the stream's reader leaves
		exit       int
		undone     string
		answer     string // what the verb heard of its command, "" when it did not go on
	}{
		{"both readers stay", "none", false, false, 0, ended, "0"},
		{"standard output's leaves", "out", true, false, 141, ended, ""},
		{"standard error's leaves", "err", false, true, 141, ended, ""},
		{"both leave", "both", true, true, 141, ended, ""},
		{"it leaves before the runner prints a finding", "finding", true, false, 141, alone, ""},
		{"it stays and the runner prints a finding", "finding", false, false, 0, alone, ""},
		{"it leaves before an exit function writes", "at exit", true, false, 141, alone, ""},
		{"a command leaves its input unread", "big input", false, false, 0, alone, "0 <nil>"},
		{"it leaves and only a command given the stream writes", "given", true, false, 141, alone, "141"},
		{"a command's own pipe", "pipe", false, false, 0, alone, "141"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, d := range []string{"home", "tmp"} {
				if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			read := func(name string) string {
				b, _ := os.ReadFile(filepath.Join(dir, name))
				return string(b)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^$")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "HOME="+dir+"/home", "TMPDIR="+dir+"/tmp", "AI_DLC_READER_CHILD="+dir, "AI_DLC_READER_MODE="+c.mode)
			var ours [2]*os.File
			var theirs [2]*os.File
			for i := range ours {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer r.Close()
				ours[i], theirs[i] = r, w
			}
			cmd.Stdout, cmd.Stderr = theirs[0], theirs[1]
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			theirs[0].Close()
			theirs[1].Close()
			t.Cleanup(func() {
				cmd.Process.Kill()
				if pid, _ := strconv.Atoi(strings.TrimSpace(read("cmd.pid"))); pid > 0 {
					syscall.Kill(-pid, syscall.SIGKILL)
				}
			})
			waitForFile(t, filepath.Join(dir, "ready"))
			for i, gone := range []bool{c.out, c.err} {
				if gone {
					ours[i].Close()
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "closed"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			cmd.Wait()
			// An exit of the program's own, not a death by the signal: the shell reads both as 141.
			if st := cmd.ProcessState; !st.Exited() || st.ExitCode() != c.exit {
				t.Errorf("ended with %v, want exit %d", st, c.exit)
			}
			if got := read("undone"); got != c.undone {
				t.Errorf("the exit function: %q, want %q", got, c.undone)
			}
			if got := read("answer"); got != c.answer {
				t.Errorf("the verb heard %q of its command, want %q", got, c.answer)
			}
			if _, err := os.Stat(filepath.Join(dir, "the.lock")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the lock was left: %v", err)
			}
			if pid, _ := strconv.Atoi(strings.TrimSpace(read("cmd.pid"))); pid > 0 && syscall.Kill(-pid, 0) == nil {
				t.Errorf("the command's group %d outlived the program", pid)
			}
			if got := read("error"); got != "" {
				t.Errorf("the verb: %s", got)
			}
		})
	}
}

// The World is stopped before the write returns: what the verb does next finds it stopped.
func TestReaderGoneStopsBeforeTheWriteReturns(t *testing.T) {
	printTimer(t) // the write that fails sets one, for the World is stopped then: it never fires
	r, f, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	defer f.Close()
	e := NewExits()
	ended := make(chan bool, 2)
	e.onEnd(func(int, []int) { ended <- true })
	for i := 0; i < 2; i++ {
		if _, err := (outStream{f, e}).Write([]byte("x")); !errors.Is(err, syscall.EPIPE) {
			t.Fatalf("write %d: %v", i, err)
		}
		e.mu.Lock()
		stopped := e.signalled
		e.mu.Unlock()
		if !stopped {
			t.Fatalf("write %d returned with the World still running", i)
		}
	}
	<-ended
	if len(ended) != 0 {
		t.Error("the end was asked for twice")
	}
}

// A command given the World's own stream writes to the stream itself; any other writer is left as it is.
func TestCommandStream(t *testing.T) {
	w := RealWorld()
	if commandStream(w.Stdout) != os.Stdout || commandStream(w.Stderr) != os.Stderr {
		t.Error("a command given a standard stream would write through this process")
	}
	var b bytes.Buffer
	if commandStream(&b) != &b {
		t.Error("another writer was replaced")
	}
}
