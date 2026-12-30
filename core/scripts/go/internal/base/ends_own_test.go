package base

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/basetest/routine"
)

// graces sets the time from a signal to the KILL of a command, and of one with EndsOwn, until the test ends.
func graces(t *testing.T, grace, late time.Duration) {
	for clock, to := range map[*atomic.Int64]time.Duration{&termGraceNanos: grace, &lateKillNanos: late} {
		old := clock.Swap(int64(to))
		t.Cleanup(func() { clock.Store(old) })
	}
}

// numberIn waits for a file that holds a process's number.
func numberIn(t *testing.T, path string) int {
	t.Helper()
	for ; ; time.Sleep(5 * time.Millisecond) {
		b, _ := os.ReadFile(path)
		if text, whole := strings.CutSuffix(string(b), "\n"); whole {
			n, err := strconv.Atoi(text)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
}

// gone is whether a process has ended. One that nobody has collected yet still answers to a signal.
func gone(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return true
	}
	state, _ := exec.Command("ps", "-o", "state=", "-p", strconv.Itoa(pid)).Output()
	return len(state) == 0 || state[0] == 'Z'
}

func awaitGone(pid int) {
	for !gone(pid) {
		time.Sleep(5 * time.Millisecond)
	}
}

// Each script is a loop that ends when the test's process is gone. $1 is a directory, $2 the test's process.
const (
	loops = `while kill -0 "$2" 2>/dev/null; do sleep 0.02; done`
	// On TERM the child waits for the file "go", then writes "done". The command itself dies of TERM.
	childEnds = `(trap 'while [ ! -e "$1/go" ] && kill -0 "$2" 2>/dev/null; do sleep 0.02; done; : > "$1/done"; exit' TERM; ` +
		`sh -c 'echo $PPID' > "$1/child.tmp"; mv "$1/child.tmp" "$1/child"; ` + loops + `) > /dev/null 2>&1 & ` +
		`until [ -e "$1/child" ]; do sleep 0.02; done; echo $$ > "$1/command"; ` + loops
	childDeaf = `(trap '' TERM; sh -c 'echo $PPID' > "$1/child.tmp"; mv "$1/child.tmp" "$1/child"; ` + loops + `) > /dev/null 2>&1 & ` +
		`until [ -e "$1/child" ]; do sleep 0.02; done; echo $$ > "$1/command"; ` + loops
	deaf = `trap '' TERM; echo $$ > "$1/command"; ` + loops
	// On TERM the command itself waits for "go".
	slow = `trap 'while [ ! -e "$1/go" ] && kill -0 "$2" 2>/dev/null; do sleep 0.02; done; : > "$1/done"; exit' TERM; echo $$ > "$1/command"; ` + loops
)

func loopIn(dir, script string) Cmd {
	return Cmd{Argv: []string{"sh", "-c", script, "sh", dir, strconv.Itoa(os.Getpid())}, OwnGroup: true}
}

// What a command left in its group when a signal ended it: with EndsOwn it has time to end what it has to, without it is killed at once.
func TestSignalLeavesTimeToEndItsOwn(t *testing.T) {
	graces(t, time.Hour, time.Hour) // no verdict hangs on something being done in time
	for _, endsOwn := range []bool{true, false} {
		dir := t.TempDir()
		w, _, _ := realSides(dir)
		c := loopIn(dir, childEnds)
		c.EndsOwn = endsOwn
		go w.Run(c)
		command, child := numberIn(t, dir+"/command"), numberIn(t, dir+"/child")
		ended := make(chan int, 1)
		go func() { ended <- EndOnSignal(w, "t", 15) }()
		awaitGone(command)
		if !endsOwn {
			<-ended
		}
		os.WriteFile(dir+"/go", nil, 0o644)
		if endsOwn {
			<-ended
		}
		if !gone(child) {
			t.Errorf("EndsOwn %v: the child is left", endsOwn)
		}
		if _, err := os.Stat(filepath.Join(dir, "done")); (err == nil) != endsOwn {
			t.Errorf("EndsOwn %v: the child came to its end by itself: %v", endsOwn, err == nil)
		}
	}
}

// The time that a command with EndsOwn gets does not hold up the KILL of one beside it, and it ends: then the command is killed, and so is
// a child of it.
func TestEndsOwnIsKilledLate(t *testing.T) {
	t.Run("not with the others", func(t *testing.T) {
		graces(t, 10*time.Millisecond, time.Hour)
		own, other := t.TempDir(), t.TempDir()
		w, _, _ := realSides(own)
		c := loopIn(own, slow)
		c.EndsOwn = true
		go w.Run(c)
		go w.Run(loopIn(other, deaf))
		command, killed := numberIn(t, own+"/command"), numberIn(t, other+"/command")
		ended := make(chan int, 1)
		go func() { ended <- EndOnSignal(w, "t", 15) }()
		awaitGone(killed)
		if gone(command) {
			t.Error("killed after the grace")
		}
		os.WriteFile(own+"/go", nil, 0o644)
		<-ended
		if _, err := os.Stat(own + "/done"); err != nil {
			t.Error("it did not end by itself:", err)
		}
	})
	for name, script := range map[string]string{"the command": deaf, "a child of it": childDeaf} {
		t.Run(name, func(t *testing.T) {
			graces(t, 10*time.Millisecond, 100*time.Millisecond)
			dir := t.TempDir()
			w, _, _ := realSides(dir)
			c := loopIn(dir, script)
			c.EndsOwn = true
			go w.Run(c)
			left := []int{numberIn(t, dir+"/command")}
			if script == childDeaf {
				left = append(left, numberIn(t, dir+"/child"))
			}
			if exit := EndOnSignal(w, "t", 15); exit != 143 {
				t.Errorf("exit %d", exit)
			}
			for _, pid := range left {
				if !gone(pid) {
					t.Errorf("process %d is left", pid)
				}
			}
		})
	}
}

// StopCommands ends the commands of every World it is given, also of one that a signal stopped before and whose end hangs, and of one that
// waits for its command. None of them starts another, and no exit function runs.
func TestStopCommands(t *testing.T) {
	graces(t, 10*time.Millisecond, time.Hour)
	var worlds []World
	var pids []int
	ran := false
	for i, script := range []string{loops, deaf, loops, deaf} {
		dir := t.TempDir()
		w, e, _ := realSides(dir)
		w.AtExit(func(World) { ran = true })
		go w.Run(loopIn(dir, `echo $$ > "$1/command"; `+script))
		pids = append(pids, numberIn(t, dir+"/command"))
		switch i {
		case 2:
			e.stop() // and whoever was told so first does nothing
		case 3:
			e.mu.Lock()
			e.outlast = append(e.outlast, e.running...)
			e.mu.Unlock()
		}
		worlds = append(worlds, w)
	}
	StopCommands(append(worlds, World{}))
	for i, pid := range pids {
		if !gone(pid) {
			t.Errorf("the command of World %d is left", i)
		}
	}
	for i, w := range worlds {
		mark := filepath.Join(t.TempDir(), "ran")
		if !routine.Stops(func() { w.Run(Cmd{Argv: []string{"sh", "-c", `: > "$1"`, "sh", mark}}) }) {
			t.Errorf("World %d still runs commands", i)
		}
		if _, err := os.Stat(mark); err == nil {
			t.Errorf("World %d started a command", i)
		}
	}
	if ran {
		t.Error("an exit function ran")
	}
}
