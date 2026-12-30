// Package share divides the tests of package internal/update among several test binaries, which run side by side.
// Package update leaves out what Table names, and each package that Table names runs its part.
package share

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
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

// Table is each package below internal/update that runs a part of its tests, with the pattern of their names. It is written here alone.
// A test whose name fits no pattern runs in package update itself, so a test with a new name always runs somewhere.
var Table = map[string]string{
	"apply":  `^Test(A|C)`,
	"finish": `^Test(F|R)`,
	"half":   `^Test(Deliver|Pull[A-C])`,
	"pull":   `^TestPull[D-Z]`,
}

// Log is what the name of the inner run's log has after that of the calling run's.
const Log = ".share"

// Skip is the pattern of every test that package update leaves out.
func Skip() string {
	var all []string
	for _, name := range slices.Sorted(maps.Keys(Table)) {
		all = append(all, Table[name])
	}
	return strings.Join(all, "|")
}

// Tests is the names of the tests in the test files of dir.
func Tests(dir string) (names []string, err error) {
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for _, m := range regexp.MustCompile(`(?m)^func (Test\w*)\(\w+ \*testing\.T\)`).FindAllSubmatch(text, -1) {
			names = append(names, string(m[1]))
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no test was found in %s", dir)
	}
	return names, nil
}

// matched is the tests that the pattern takes.
func matched(pattern string, tests []string) (names []string) {
	re := regexp.MustCompile(pattern)
	for _, name := range tests {
		if re.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

// faults is what is wrong between a table, the tests of package update, and the packages below it that hold a test file, each with
// whether it runs its share.
func faults(table map[string]string, tests []string, packages map[string]bool) (out []string) {
	by := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(table)) {
		if !packages[name] {
			out = append(out, fmt.Sprintf("the table names package %s, whose %s_test.go does not run its share", name, name))
		}
		mine := matched(table[name], tests)
		if len(mine) == 0 {
			out = append(out, fmt.Sprintf("no test is matched by %s, the pattern of package %s", table[name], name))
		}
		for _, test := range mine {
			by[test] = append(by[test], name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(packages)) {
		if _, named := table[name]; !named {
			out = append(out, fmt.Sprintf("package %s has a test file, and the table does not name it", name))
		}
	}
	for _, test := range slices.Sorted(maps.Keys(by)) {
		if len(by[test]) > 1 {
			out = append(out, fmt.Sprintf("%s is in more than one share: %s", test, strings.Join(by[test], ", ")))
		}
	}
	return out
}

// runs is the one line of a share's test file that makes the package run its share.
const runs = "\nfunc TestShare(t *testing.T) { share.Run(t) }\n"

// Check holds Table against dir, the directory of package update, and gives the tests there.
func Check(dir string) (tests []string, err error) {
	if tests, err = Tests(dir); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*", "*_test.go"))
	if err != nil {
		return nil, err
	}
	packages := map[string]bool{}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(filepath.Dir(f))
		packages[name] = packages[name] || runsShare(name, filepath.Base(f), string(text))
	}
	if wrong := faults(Table, tests, packages); len(wrong) > 0 {
		return nil, fmt.Errorf("the shares of package update do not fit (internal/basetest/share):\n%s", strings.Join(wrong, "\n"))
	}
	return tests, nil
}

// runsShare is whether a test file makes package name run its share on every system: the file has the package's own name, which holds
// no system's, and no build constraint.
func runsShare(name, file, text string) bool {
	return file == name+"_test.go" && strings.Contains(text, runs) && !strings.Contains("\n"+text, "\n//go:build")
}

// Out is how many tests package update, in dir, leaves to the other packages.
func Out(dir string) (int, error) {
	tests, err := Check(dir)
	return len(matched(Skip(), tests)), err
}

// quitWait is how long the inner run may take to end by a QUIT. `release go-test` gives the whole package 30 seconds.
const quitWait = 15 * time.Second

// Run runs the share of the package whose test calls it, found by the name of its directory: every test of the share passes, or skips
// itself. The run is the push hook's, with its environment. It has no limit of its own, and what it prints is said here as it comes: so
// `release go-test`, which stops a package that is silent, sees how the inner run goes on. It stops with a QUIT, which is handed on, for
// the stacks. Where the calling run has a limit the inner one ends before it. A flag of the calling run, -race say, does not reach it, and
// go's own cache does not know what it read: a caller sets -count=1.
func Run(t *testing.T) {
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tests, err := Check("..")
	if err != nil {
		t.Fatal(err)
	}
	pattern, named := Table[filepath.Base(here)]
	if !named {
		t.Fatalf("the table names no share for %s", here)
	}
	want := matched(pattern, tests)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if end, limited := t.Deadline(); limited {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, end.Add(-15*time.Second))
		defer cancel()
	}
	c := exec.CommandContext(ctx, "go", inner(pattern, flag.Lookup("test.testlogfile").Value.String())...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // its own group, which nothing outlives
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGTERM) }
	c.WaitDelay = 5 * time.Second
	said := &reader{to: t.Output()}
	c.Stdout, c.Stderr = said, said
	quit := make(chan os.Signal, 1) // taken before the start: this process does not die of it and leave the inner run
	signal.Notify(quit, syscall.SIGQUIT)
	defer signal.Stop(quit)
	failed := c.Start()
	if failed == nil {
		over := make(chan struct{})
		go func() {
			select {
			case <-quit:
				syscall.Kill(-c.Process.Pid, syscall.SIGQUIT) // not ctx: its TERM would end go, and what the test program says with it
				select {
				case <-over:
				case <-time.After(quitWait): // go waits for whoever holds its test program's output, and it is about to lose this process
					syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
				}
			case <-over:
			}
		}()
		failed = c.Wait()
		close(over)
	}
	if c.Process != nil {
		// go ends at once by the TERM. Its test program ends the commands of its tests first, which takes the grace of package base, 2 seconds.
		for end := time.Now().Add(8 * time.Second); syscall.Kill(-c.Process.Pid, 0) == nil && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	said.end()
	ended, skipped := said.ended, said.skipped
	slices.Sort(want)
	slices.Sort(ended)
	if failed != nil || !slices.Equal(want, ended) {
		t.Errorf("%v: %v; %d tests passed or were skipped, and the source of package update has %d", c.Args, failed, len(ended), len(want))
		if ran := said.running(); len(ran) > 0 {
			t.Errorf("began and did not end: %s", strings.Join(ran, ", "))
		}
		for _, name := range want {
			if !slices.Contains(ended, name) {
				t.Errorf("neither passed nor was skipped: %s", name)
			}
		}
	}
	t.Logf("%d tests of package update passed or were skipped here; skipped, subtests too: %q", len(ended), skipped)
}

// inner is the words of the go test that runs a share. Where the calling run logs what its tests read, in the file log, the inner one does
// too, beside it: `release go-test` rests a pass on both.
func inner(pattern, log string) []string {
	args := []string{"test", "-count=1", "-timeout=0", "-json", "-run", pattern, "ai-dlc/internal/update"}
	if log != "" {
		args = append(args, "-args", "-test.testlogfile="+log+Log)
	}
	return args
}

// reader reads what go test -json prints, as it comes: the text goes to to, and it keeps the tests that passed or skipped themselves, each skip,
// a subtest's too, and which tests run.
type reader struct {
	to             io.Writer
	part           []byte // the beginning of a line
	ended, skipped []string
	runs           []string // began, do not wait for their turn, and have not ended
}

func (r *reader) Write(p []byte) (int, error) {
	r.part = append(r.part, p...)
	for {
		line, rest, whole := bytes.Cut(r.part, []byte("\n"))
		if !whole {
			return len(p), nil
		}
		r.line(r.part[:len(line)+1])
		r.part = rest
	}
}

// end reads a last line that has no end.
func (r *reader) end() { r.line(r.part) }

// running is the tests that began and did not end, without those that wait for a subtest of theirs.
func (r *reader) running() (names []string) {
	for _, name := range r.runs {
		if !slices.ContainsFunc(r.runs, func(other string) bool { return strings.HasPrefix(other, name+"/") }) {
			names = append(names, name)
		}
	}
	return names
}

func (r *reader) line(line []byte) {
	var e struct{ Action, Test, Output string }
	if json.Unmarshal(line, &e) != nil {
		r.to.Write(line) // no event: go's own words
		return
	}
	io.WriteString(r.to, e.Output)
	switch e.Action {
	case "run", "cont":
		r.runs = append(r.runs, e.Test)
	case "pause", "pass", "skip", "fail":
		r.runs = slices.DeleteFunc(r.runs, func(name string) bool { return name == e.Test })
	}
	if e.Test == "" || e.Action != "pass" && e.Action != "skip" {
		return
	}
	if e.Action == "skip" {
		r.skipped = append(r.skipped, e.Test)
	}
	if !strings.Contains(e.Test, "/") {
		r.ended = append(r.ended, e.Test)
	}
}
