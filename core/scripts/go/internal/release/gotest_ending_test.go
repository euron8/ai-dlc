package release

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	if own := t.TempDir(); !strings.HasPrefix(own, os.TempDir()+"/") {
		os.WriteFile(dir+"/apart", []byte(own+" is not below "+os.TempDir()), 0o644)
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

// The program `release go-test` gets a signal while a package runs: when it has ended, no command of that package's tests is left, and no
// temporary directory of go. Go is the real one, which dies of TERM at once and has its test program in its group; that program turns into a
// copy of this one. A run with a flag of go test keeps no pass, and is cleaned up all the same.
func TestGoTestStoppedLeavesNoCommand(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{"no flag": {"./tested"}, "a flag": {"-run=.", "./tested"}} {
		t.Run(name, func(t *testing.T) { goTestStoppedLeavesNothing(t, args) })
	}
}

func goTestStoppedLeavesNothing(t *testing.T, args []string) {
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
	builds := func() (all []string) { // go's temporary directories, wherever below dir they are
		filepath.WalkDir(dir, func(at string, _ fs.DirEntry, err error) error {
			if err == nil && strings.HasPrefix(filepath.Base(at), "go-build") {
				all = append(all, at)
			}
			return nil
		})
		return all
	}
	t.Cleanup(func() {
		os.Remove(dir + "/stay")
		for left() > 0 {
			time.Sleep(20 * time.Millisecond)
		}
	})
	c := exec.Command(os.Args[0], append([]string{"-test.run=^TestLeadProgram$", "--"}, append(strings.Split(GoTestVerb, " "), args...)...)...)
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
	if text, err := os.ReadFile(dir + "/apart"); err == nil {
		t.Errorf("a test's directory does not lie where its process has them: %s", text)
	}
	if len(builds()) == 0 {
		t.Errorf("go has no temporary directory while the package runs: nothing is shown")
	}
	c.Process.Signal(syscall.SIGTERM)
	<-ended
	if got := c.ProcessState.ExitCode(); got != 143 {
		t.Errorf("exit %d, want 143: %s", got, said.String())
	}
	if n := left(); n > 0 {
		t.Errorf("%d commands are left", n)
	}
	if all := builds(); len(all) > 0 {
		t.Errorf("go's temporary directories are left: %v", all)
	}
	if all, err := os.ReadDir(dir + "/cache"); err != nil || len(all) > 0 {
		t.Errorf("files of the verb are left: %v %v", all, err)
	}
}

// A link at the name of go's temporary directory, and one in it, is removed as a link: nothing is written or removed where it leads.
func TestGoTestTemporaryDirectoryFollowsNoLink(t *testing.T) {
	t.Parallel()
	l, outside := newPassLab(t), t.TempDir()
	l.do(os.WriteFile(outside+"/kept", []byte("kept"), 0o644))
	work := fmt.Sprintf("%s/run-%d-ai-dlc-internal-a.work", l.w.Env(goTestCacheEnv), l.w.Pid)
	l.do(os.Symlink(outside, work))
	looked, leave := false, l.leave
	l.leave = func(pkg string, c base.Cmd) {
		leave(pkg, c)
		at, err := os.Lstat(work)
		looked = err == nil && at.IsDir() && slices.Contains(c.Env, "TMPDIR="+work)
		l.do(os.MkdirAll(work+"/go-build1/b001", 0o755)) // as a go that was killed leaves it
		l.do(os.WriteFile(work+"/go-build1/b001/a.test", nil, 0o755))
		l.do(os.Symlink(outside, work+"/go-build1/out"))
	}
	l.tests() // it fails when anything is left beside the build cache
	if !looked {
		t.Errorf("go did not get a directory of its own at %s", work)
	}
	if all, err := os.ReadDir(outside); err != nil || len(all) != 1 || all[0].Name() != "kept" {
		t.Errorf("where the links lead: %v %v", all, err)
	}
}

// A run removes a temporary directory of its own and no other path.
func TestGoTestRemovesItsOwnDirectoryAlone(t *testing.T) {
	t.Parallel()
	at := t.TempDir()
	run := func(aside string) *goTester {
		return &goTester{goTestRun: &goTestRun{leadDesk: &leadDesk{W: base.World{FS: base.OSFS(at)}}}, aside: aside}
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for path, own := range map[string]bool{
		"/run-7-a.work": true, "/run-7-a.b.work": true, "/run-7-a.starts": false, "/run-8-a.work": false, "/run-7-a/b.work": false,
		"/run-7-/../x.work": false, "/x.work": false, "": false,
	} {
		do(os.MkdirAll(at+"/run-7-", 0o755))
		do(os.MkdirAll(at+path+"/in", 0o755))
		err := run(at + "/run-7-").dropWork(at + path)
		_, gone := os.Stat(at + path + "/in")
		if (err == nil) != own || os.IsNotExist(gone) != own {
			t.Errorf("%q: %v, and what was in it: %v", path, err, gone)
		}
	}
	for _, aside := range []string{"", at + "/run-7-"} {
		if err := run(aside).dropWork("a.work"); err == nil {
			t.Errorf("a run whose place is %q removes a relative path", aside)
		}
	}

	// A test that was stopped can leave a directory that lets nothing be removed from it. Its name sorts before go's.
	closed := at + "/run-7-c.work/TestX"
	do(os.MkdirAll(closed+"/in", 0o755))
	do(os.MkdirAll(at+"/run-7-c.work/go-build1/b001", 0o755))
	do(os.Chmod(closed, 0o555))
	err := run(at + "/run-7-").dropWork(at + "/run-7-c.work")
	left, _ := os.ReadDir(at + "/run-7-c.work")
	do(os.Chmod(closed, 0o755)) // for the clean-up of this test
	if err == nil || len(left) != 1 || left[0].Name() != "TestX" {
		t.Errorf("beside a closed directory: %v, and there is left %v", err, left)
	}
}

// With go's flag -work the caller wants to look at go's directory: it lies where go makes it, and stays.
func TestGoTestLeavesTheDirectoryAskedFor(t *testing.T) {
	t.Parallel()
	for flag, keeps := range map[string]bool{"-work": true, "--work": true, "-work=true": true, "-work=false": false, "-v": false, "-run=work": false} {
		if got := goTestKeepsWork([]string{"-count=1", flag}); got != keeps {
			t.Errorf("%s: %v", flag, got)
		}
	}
	for flag, keeps := range map[string]bool{"-work": true, "-v": false} {
		l, given := newPassLab(t), ""
		l.c.SetEnv("TMPDIR", "/the/tmp")
		leave := l.leave
		l.leave = func(pkg string, c base.Cmd) {
			leave(pkg, c)
			for _, kv := range c.Env {
				if at, is := strings.CutPrefix(kv, "TMPDIR="); is {
					given += at
				}
			}
		}
		l.tests(flag, "ai-dlc/internal/a")
		if (given == "/the/tmp") != keeps || !keeps && !strings.HasSuffix(given, "-ai-dlc-internal-a.work") {
			t.Errorf("%s: go gets the temporary directory %q", flag, given)
		}
	}
}
