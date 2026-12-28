// Package half runs the tests that package update leaves to it, in a test binary of their own.
package half

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// left is the pattern in package update's TestMain, and the names in its test files that the pattern matches.
func left(t *testing.T) (pattern string, names []string) {
	// go test keeps a result until a file that the test has looked at changes. The inner run reads all of the module, so all of it is
	// looked at here; without this a change in a package below update is answered with the old result.
	if err := filepath.WalkDir("../../..", func(_ string, _ fs.DirEntry, err error) error { return err }); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob("../*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var source []byte
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		source = append(append(source, text...), '\n')
	}
	line := regexp.MustCompile("(?m)^const updateHalf = `(.*)`$").FindAllSubmatch(source, -1)
	if len(line) != 1 {
		t.Fatalf("package update holds the pattern %d times", len(line))
	}
	pattern = string(line[0][1])
	for _, m := range regexp.MustCompile(`(?m)^func (Test\w*)\(\w+ \*testing\.T\)`).FindAllSubmatch(source, -1) {
		if regexp.MustCompile(pattern).Match(m[1]) {
			names = append(names, string(m[1]))
		}
	}
	if len(names) == 0 {
		t.Fatalf("no test of package update is matched by %s", pattern)
	}
	return pattern, names
}

// Every test that package update leaves out passes here. The run is the push hook's, with its environment; its limit is under Go's, so
// that it ends, and what it said is shown, before this binary's own. A flag of this run, -race say, does not reach it.
func TestTheOtherHalf(t *testing.T) {
	pattern, want := left(t)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if end, limited := t.Deadline(); limited {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, end.Add(-15*time.Second))
		defer cancel()
	}
	c := exec.CommandContext(ctx, "go", "test", "-count=1", "-timeout=9m", "-json", "-run", pattern, "ai-dlc/internal/update")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // its own group, which nothing outlives
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGTERM) }
	c.WaitDelay = 5 * time.Second
	out, failed := c.CombinedOutput()
	if c.Process != nil {
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	var said strings.Builder
	var passed, skipped []string
	for _, line := range bytes.SplitAfter(out, []byte("\n")) {
		var e struct{ Action, Test, Output string }
		if json.Unmarshal(line, &e) != nil {
			said.Write(line) // no event: go's own words
			continue
		}
		said.WriteString(e.Output)
		switch {
		case e.Action == "skip" && e.Test != "":
			skipped = append(skipped, e.Test)
		case e.Action == "pass" && e.Test != "" && !strings.Contains(e.Test, "/"):
			passed = append(passed, e.Test)
		}
	}
	slices.Sort(want)
	slices.Sort(passed)
	if failed != nil || !slices.Equal(want, passed) {
		t.Errorf("%v: %v; %d tests passed, and the source of package update has %d", c.Args, failed, len(passed), len(want))
		for _, name := range want {
			if !slices.Contains(passed, name) {
				t.Errorf("did not pass: %s", name)
			}
		}
	}
	if t.Failed() || testing.Verbose() {
		t.Logf("%s", said.String())
	}
	t.Logf("%d tests of package update passed here; skipped: %q", len(passed), skipped)
}
