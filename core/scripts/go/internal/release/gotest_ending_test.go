package release

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// TestGoTestedPackage is what the package below runs in the place of its own test program: commands of a World, one of them deaf to TERM,
// and more that are started until the end.
func TestGoTestedPackage(t *testing.T) {
	dir := os.Getenv("AI_DLC_TESTED_DIR")
	if dir == "" {
		return
	}
	w, _ := basetest.World(t)
	const loop = `: > "$1/$3"; while [ -e "$1/stay" ] && kill -0 "$2" 2>/dev/null; do sleep 0.05; done`
	tester, _ := strconv.Atoi(os.Getenv("AI_DLC_TESTED_BY"))
	stays := func() bool { // the test may end without its clean-up
		_, err := os.Stat(dir + "/stay")
		return err == nil && syscall.Kill(tester, 0) == nil
	}
	for i := 0; stays(); i++ {
		name, script := "command"+strconv.Itoa(i), loop
		if i == 0 {
			script = `trap '' TERM; ` + loop
		}
		if i < 100 {
			go w.Run(base.Cmd{Argv: []string{"sh", "-c", script, "sh", dir, os.Getenv("AI_DLC_TESTED_BY"), name}})
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The program `release go-test` gets a signal while a package runs: when it has ended, no command of that package's tests is left. Go is
// the real one, which dies of TERM at once and has its test program in its group; that program turns into a copy of this one.
func TestGoTestStoppedLeavesNoCommand(t *testing.T) {
	t.Parallel()
	w, _ := basetest.World(t)
	dir := t.TempDir()
	for _, sub := range []string{w.Root + "/core/scripts/go/tested", dir + "/tmp", dir + "/cache"} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for at, text := range map[string]string{
		dir + "/stay":                      "",
		w.Root + "/core/scripts/go/go.mod": "module x\n\ngo 1.27\n",
		w.Root + "/core/scripts/go/tested/a_test.go": fmt.Sprintf(`package tested

import (
	"os"
	"strconv"
	"syscall"
	"testing"
)

func TestMain(*testing.M) {
	os.WriteFile(%[2]q, []byte(strconv.Itoa(os.Getpid())), 0o644)
	panic(syscall.Exec(%[1]q, []string{%[1]q, "-test.run=^TestGoTestedPackage$", "-test.paniconexit0"},
		append(os.Environ(), %[3]q, %[4]q)))
}
`, os.Args[0], dir+"/tested", "AI_DLC_TESTED_DIR="+dir, "AI_DLC_TESTED_BY="+strconv.Itoa(os.Getpid())),
	} {
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	left := func() (n int) {
		out, err := exec.Command("ps", "-axww", "-o", "command=").Output()
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, " sh "+dir+" ") {
				n++
			}
		}
		return n
	}
	t.Cleanup(func() {
		os.Remove(dir + "/stay")
		for left() > 0 {
			time.Sleep(20 * time.Millisecond)
		}
	})
	c := exec.Command(os.Args[0], append([]string{"-test.run=^TestLeadProgram$", "--"}, append(strings.Split(GoTestVerb, " "), "./tested")...)...)
	c.Dir = w.Root
	c.Env = append(basetest.CleanEnv(), "AI_DLC_LEAD_PROGRAM=yes", leadHomeEnv+"="+dir+"/tmp", "AI_DLC_PROJECT_ROOT="+w.Root,
		goTestCacheEnv+"="+dir+"/cache", "GOCACHE="+untrimmedGoCache(t), "TMPDIR="+dir+"/tmp")
	var said bytes.Buffer
	c.Stdout, c.Stderr = &said, &said
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	t.Cleanup(func() {
		os.Remove(dir + "/stay")
		c.Process.Kill()
		<-ended
		b, _ := os.ReadFile(dir + "/tested")
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid > 0 {
			for syscall.Kill(pid, 0) == nil {
				time.Sleep(20 * time.Millisecond)
			}
		}
	})
	for deaf := false; !deaf || left() < 6; {
		_, err := os.Stat(dir + "/command0")
		deaf = err == nil
		select {
		case <-ended:
			t.Fatalf("the verb ended by itself: %s", said.String())
		case <-time.After(5 * time.Millisecond):
		}
	}
	c.Process.Signal(syscall.SIGTERM)
	<-ended
	if got := c.ProcessState.ExitCode(); got != 143 {
		t.Errorf("exit %d, want 143: %s", got, said.String())
	}
	if n := left(); n > 0 {
		t.Errorf("%d commands are left", n)
	}
}
