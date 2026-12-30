package basetest

import (
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// Every command of the copy below ends when the directory's file "stay" or the test's process is gone. $1 is the directory, $2 that process,
// $3 a file it makes when it runs.
const endingLoop = `: > "$1/$3"; while [ -e "$1/stay" ] && kill -0 "$2" 2>/dev/null; do sleep 0.05; done`

// TestEndingChild is the copy's one test: Worlds with commands that run when the signal comes.
func TestEndingChild(t *testing.T) {
	dir := os.Getenv("AI_DLC_ENDING_DIR")
	if dir == "" {
		return
	}
	go func() { // the test may end without its clean-up
		tester, _ := strconv.Atoi(os.Getenv("AI_DLC_ENDING_TEST"))
		for isFile(dir+"/stay") && syscall.Kill(tester, 0) == nil {
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(2)
	}()
	start := func(w base.World, name, script string) {
		go w.Run(base.Cmd{Argv: []string{"sh", "-c", script, "sh", dir, os.Getenv("AI_DLC_ENDING_TEST"), name}})
		for !isFile(dir + "/" + name) {
			time.Sleep(5 * time.Millisecond)
		}
	}
	over, _ := World(t)
	start(over, "stopped before", `trap '' TERM; `+endingLoop)
	over.AtExit(func(base.World) { select {} })
	go base.EndOnSignal(over, "t", 15) // hangs in the exit function
	plain, _ := World(t)
	start(plain, "plain", `trap ': > "$1/ending"; exit' TERM; `+endingLoop)
	start(plain, "deaf", `trap '' TERM; `+endingLoop)
	more, _ := World(t)
	go func() {
		for i := 0; i < 100; i++ {
			w := more
			if i%2 == 1 {
				w, _ = World(t)
			}
			go w.Run(base.Cmd{Argv: []string{"sh", "-c", endingLoop, "sh", dir, os.Getenv("AI_DLC_ENDING_TEST"), "more" + strconv.Itoa(i)}})
			time.Sleep(20 * time.Millisecond)
		}
	}()
	go func() { // a test that prints while the commands are ended; nobody reads it
		for !isFile(dir + "/ending") {
			time.Sleep(time.Millisecond)
		}
		for {
			os.Stdout.WriteString("said\n")
			time.Sleep(time.Millisecond)
		}
	}()
	select {}
}

func isFile(path string) bool { _, err := os.Stat(path); return err == nil }

// commandsIn counts the processes that have the directory in their arguments.
func commandsIn(t *testing.T, dir string) (n int) {
	t.Helper()
	out, err := exec.Command("ps", "-axww", "-o", "command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, dir) {
			n++
		}
	}
	return n
}

// A test program that go test started and that gets a signal leaves no command of its Worlds: none that ignores TERM, none of a World that
// was stopped before, none that is started meanwhile. A copy that a test starts ends as it did, and leaves them.
func TestSignalledTestProgramEndsItsCommands(t *testing.T) {
	t.Parallel()
	// A copy would start with INT or HUP ignored where this process did, under nohup for one: with a handler here, none does.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGINT, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(caught) })
	for _, row := range []struct {
		name  string
		flags []string
		first syscall.Signal // ignored when the copy started
		sig   syscall.Signal
		exit  int // -1: it died of the signal
	}{
		{"TERM", []string{"-test.paniconexit0"}, 0, syscall.SIGTERM, 143},
		{"INT", []string{"-test.paniconexit0"}, 0, syscall.SIGINT, 130},
		{"HUP", []string{"-test.paniconexit0"}, 0, syscall.SIGHUP, 129},
		{"QUIT", []string{"-test.paniconexit0"}, 0, syscall.SIGQUIT, 131},
		{"HUP, which it was started to ignore, then TERM", []string{"-test.paniconexit0"}, syscall.SIGHUP, syscall.SIGTERM, 143},
		{"TERM to a copy that a test starts", nil, 0, syscall.SIGTERM, -1},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			os.WriteFile(dir+"/stay", nil, 0o644)
			os.Mkdir(dir+"/tmp", 0o755) // the copy does not remove its own directories
			t.Cleanup(func() {          // what is left ends, before its directory is removed
				os.Remove(dir + "/stay")
				for commandsIn(t, dir) > 0 {
					time.Sleep(20 * time.Millisecond)
				}
			})
			argv := append([]string{os.Args[0], "-test.run=^TestEndingChild$"}, row.flags...)
			if row.first != 0 {
				argv = append([]string{"sh", "-c", `trap '' HUP; exec "$@"`, "sh"}, argv...)
			}
			c := exec.Command(argv[0], argv[1:]...)
			c.Dir, c.Env = dir, append(os.Environ(), "AI_DLC_ENDING_DIR="+dir, "AI_DLC_ENDING_TEST="+strconv.Itoa(os.Getpid()), "AI_DLC_GO_CACHE=x", "TMPDIR="+dir+"/tmp")
			read, write, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			c.Stdout, c.Stderr = write, write
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			read.Close()
			write.Close()
			ended := make(chan struct{})
			go func() { c.Wait(); close(ended) }()
			t.Cleanup(func() { c.Process.Kill(); <-ended })
			for !isFile(dir+"/deaf") || commandsIn(t, dir) < 8 { // the three that are started one by one, and five of those that go on
				select {
				case <-ended:
					t.Fatalf("the copy ended by itself: %v", c.ProcessState)
				case <-time.After(5 * time.Millisecond):
				}
			}
			if row.first != 0 {
				c.Process.Signal(row.first)
			}
			c.Process.Signal(row.sig)
			<-ended
			if got := c.ProcessState.ExitCode(); got != row.exit {
				t.Errorf("exit %d, want %d", got, row.exit)
			}
			if n := commandsIn(t, dir); (n > 0) != (row.exit < 0) {
				t.Errorf("%d commands are left", n)
			}
		})
	}
}

// A World leaves the list when its test is over, else every World of a package would stay in memory; a prepared one too.
func TestWorldsLeaveTheList(t *testing.T) {
	listed := func(w base.World) bool {
		running.mu.Lock()
		defer running.mu.Unlock()
		for _, l := range running.worlds {
			if l.Root == w.Root {
				return true
			}
		}
		return false
	}
	var w, made base.World
	t.Run("a test", func(t *testing.T) {
		w, _ = World(t)
		if !listed(w) {
			t.Error("not listed while its test runs")
		}
	})
	if _, err := prepare(func(m *Making) error {
		if made = m.World; !listed(made) {
			t.Error("a prepared one is not listed while it is made")
		}
		return nil
	}, config{}); err != nil {
		t.Fatal(err)
	}
	for _, w := range []base.World{w, made} {
		if listed(w) {
			t.Errorf("still listed: %s", w.Root)
		}
	}
}

// neverRead is an output that nobody reads.
type neverRead struct{}

func (neverRead) Write([]byte) (int, error) { select {} }

// A QUIT writes where every goroutine stands, and does not wait for ever for a reader.
func TestSayStacks(t *testing.T) {
	stands, over := make(chan struct{}), make(chan struct{})
	go func() { close(stands); standsHere(over) }()
	<-stands
	defer close(over)
	for said := ""; !strings.Contains(said, "standsHere"); { // until that goroutine has come so far
		var b strings.Builder
		sayStacks(&b, time.Hour)
		if said = b.String(); !strings.HasPrefix(said, "SIGQUIT: quit\n\ngoroutine ") || !strings.Contains(said, "TestSayStacks") {
			t.Fatalf("%s", said)
		}
	}
	sayStacks(neverRead{}, time.Millisecond)
}

func standsHere(over chan struct{}) { <-over }
