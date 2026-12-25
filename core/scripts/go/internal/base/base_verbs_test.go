package base_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// ---- the runner ----------------------------------------------------------------------------------

func TestRunnerExits(t *testing.T) {
	basetest.Stub(t, "zz ok", func(w base.World, args []string) base.Result {
		fmt.Fprintf(w.Stdout, "args=%v\n", args)
		return base.Result{Findings: []base.Finding{{Rule: "R1", Path: "a/b.md", Line: 7, Text: "wrong"}}, Exit: 1}
	})
	basetest.Stub(t, "zz panic", func(w base.World, args []string) base.Result { panic("boom") })
	basetest.Stub(t, "zz skip", func(w base.World, args []string) base.Result {
		return base.Result{Status: "SKIP", Reason: "empty"}
	})
	basetest.Stub(t, "zz badskip", func(w base.World, args []string) base.Result {
		return base.Result{Status: "SKIP", Reason: "empty", Exit: 1}
	})
	basetest.Stub(t, "zz noreason", func(w base.World, args []string) base.Result {
		return base.Result{Status: "SKIP"}
	})
	basetest.Stub(t, "zz wild", func(w base.World, args []string) base.Result { return base.Result{Exit: 77} })

	cases := []struct {
		label   string
		args    []string
		exit    int
		out     string // must appear on Stdout
		errText string // must appear on Stderr
	}{
		{"a verb by its exact name; the rest are arguments", []string{"zz", "ok", "x", "y"}, 1, "args=[x y]\nR1: a/b.md:7: wrong\n", ""},
		{"the first word of a verb's name is not a verb", []string{"zz"}, 2, "", "no verb starts `zz`"},
		{"nor is it with another word after", []string{"zz", "other"}, 2, "", "no verb starts `zz other`"},
		{"no verb of that name", []string{"nonesuch"}, 2, "", "no verb starts `nonesuch`"},
		{"no words at all", nil, 2, "", "no verb given"},
		{"a panic is exit 2, printed", []string{"zz", "panic"}, 2, "", "panic: boom"},
		{"SKIP prints its reason, exit 0", []string{"zz", "skip"}, 0, "SKIP empty\n", ""},
		{"a SKIP with a non-zero exit cannot be read as a pass", []string{"zz", "badskip"}, 2, "", ""},
		{"a SKIP with no reason cannot be read as a pass", []string{"zz", "noreason"}, 2, "", ""},
		{"an exit outside 0-2 is could-not-run", []string{"zz", "wild"}, 2, "", ""},
	}
	for _, c := range cases {
		w, ctl := basetest.World(t)
		got := base.RunProgram(w, "ai-dlc", c.args)
		if got != c.exit {
			t.Errorf("%s: exit %d, want %d (stderr %q)", c.label, got, c.exit, ctl.Stderr())
		}
		if c.out != "" && !strings.Contains(ctl.Stdout(), c.out) {
			t.Errorf("%s: stdout %q lacks %q", c.label, ctl.Stdout(), c.out)
		}
		if c.errText != "" && !strings.Contains(ctl.Stderr(), c.errText) {
			t.Errorf("%s: stderr %q lacks %q", c.label, ctl.Stderr(), c.errText)
		}
		if c.exit == 2 && strings.Contains(ctl.Stdout(), "SKIP") {
			t.Errorf("%s: a refused result still printed SKIP", c.label)
		}
	}
}

func TestRunnerVerbsWordAndNoRoot(t *testing.T) {
	w, ctl := basetest.World(t)
	if got := base.RunProgram(w, "ai-dlc", []string{"verbs"}); got != 0 {
		t.Fatalf("verbs: exit %d", got)
	}
	out := "\n" + ctl.Stdout()
	for _, want := range []string{"\nversion\n", "\npaths root\n", "\npaths layout\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("verbs output lacks %q: %q", want, out)
		}
	}
	// No root: a verb is refused, never run against wherever the caller stands.
	w2, ctl2 := basetest.World(t)
	w2.Root = ""
	if got := base.RunProgram(w2, "ai-dlc", []string{"version"}); got != 2 || !strings.Contains(ctl2.Stderr(), "no project root") {
		t.Errorf("no root: exit %d stderr %q", got, ctl2.Stderr())
	}
	if got := base.RunProgram(w2, "ai-dlc", []string{"verbs"}); got != 0 {
		t.Errorf("the verbs word needs no root: exit %d", got)
	}
}

func TestRunFunc(t *testing.T) {
	w, ctl := basetest.World(t)
	if got := base.RunFunc(w, "zz-unset-program", nil); got != 2 || !strings.Contains(ctl.Stderr(), "not built") {
		t.Errorf("no function set: exit %d stderr %q", got, ctl.Stderr())
	}
	setName, panicName := "zz-set-program"+uniq(), "zz-panic-program"+uniq()
	base.SetMain(setName, func(w base.World, args []string) int { return 1 })
	if got := base.RunFunc(w, setName, nil); got != 1 {
		t.Errorf("a set function's exit is the program's: %d", got)
	}
	base.SetMain(panicName, func(w base.World, args []string) int { panic("frame") })
	if got := base.RunFunc(w, panicName, nil); got != 2 {
		t.Errorf("a panic is exit 2: %d", got)
	}
}

// ---- the registry ---------------------------------------------------------------------------------

func mustPanic(t *testing.T, label string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: no panic", label)
		}
	}()
	f()
}

func TestRegisterRefuses(t *testing.T) {
	run := func(w base.World, args []string) base.Result { return base.Result{} }
	twice, once := "zz-twice"+uniq(), "zz registered once"+uniq()
	mustPanic(t, "a second verb of one name", func() { base.Register(base.Verb{Name: "version", Run: run}) })
	mustPanic(t, "the runner's own word", func() { base.Register(base.Verb{Name: "verbs", Run: run}) })
	mustPanic(t, "a name under the runner's word", func() { base.Register(base.Verb{Name: "verbs all", Run: run}) })
	mustPanic(t, "an empty name", func() { base.Register(base.Verb{Name: "", Run: run}) })
	mustPanic(t, "a name with doubled spaces", func() { base.Register(base.Verb{Name: "a  b", Run: run}) })
	mustPanic(t, "no Run", func() { base.Register(base.Verb{Name: "zz norun"}) })
	mustPanic(t, "SetMain twice", func() {
		base.SetMain(twice, func(w base.World, args []string) int { return 0 })
		base.SetMain(twice, func(w base.World, args []string) int { return 0 })
	})
	// The nearest quiet case: a new name registers, and is then listed.
	base.Register(base.Verb{Name: once, Run: run})
	found := false
	for _, n := range base.Names() {
		found = found || n == once
	}
	if !found {
		t.Error("a registered verb is not in Names()")
	}
}

// ---- Call -----------------------------------------------------------------------------------------

func TestCall(t *testing.T) {
	w, ctl := basetest.World(t)
	res := base.Call(w, "zz never built", "a")
	if res.Exit != 2 || !strings.Contains(string(res.PrintedErr), "not built") {
		t.Errorf("an unregistered name: exit %d, %q", res.Exit, res.PrintedErr)
	}
	basetest.Stub(t, "zz callee", func(w base.World, args []string) base.Result {
		fmt.Fprint(w.Stdout, "to-out:", strings.Join(args, ","))
		fmt.Fprint(w.Stderr, "to-err")
		return base.Result{Exit: 1, Values: map[string]string{"tokens": "12"}, Findings: []base.Finding{{Rule: "X"}}}
	})
	res = base.Call(w, "zz callee", "a", "b")
	if res.Exit != 1 || string(res.Printed) != "to-out:a,b" || string(res.PrintedErr) != "to-err" || res.Values["tokens"] != "12" || len(res.Findings) != 1 {
		t.Errorf("Call result: %+v", res)
	}
	if ctl.Stdout() != "" || ctl.Stderr() != "" {
		t.Errorf("a called verb's output reached the program's: out %q err %q", ctl.Stdout(), ctl.Stderr())
	}
	basetest.Stub(t, "zz callee-panics", func(w base.World, args []string) base.Result {
		fmt.Fprint(w.Stdout, "before")
		panic("inside")
	})
	res = base.Call(w, "zz callee-panics")
	if res.Exit != 2 || !strings.Contains(string(res.PrintedErr), "inside") || string(res.Printed) != "before" {
		t.Errorf("a panic in a called verb: %+v", res)
	}
	basetest.Stub(t, "zz callee-badskip", func(w base.World, args []string) base.Result {
		return base.Result{Status: "SKIP", Reason: "empty", Exit: 1}
	})
	if res = base.Call(w, "zz callee-badskip"); res.Exit != 2 || res.Status != "" {
		t.Errorf("a SKIP with exit 1 came back as %+v", res)
	}
}

func TestStubEndsWithItsTest(t *testing.T) {
	t.Run("inner", func(t *testing.T) {
		basetest.Stub(t, "zz short lived", func(w base.World, args []string) base.Result { return base.Result{} })
		basetest.Stub(t, "version", func(w base.World, args []string) base.Result { return base.Result{Exit: 1} })
		w, _ := basetest.World(t)
		if res := base.Call(w, "version"); res.Exit != 1 {
			t.Errorf("the stub did not stand in for the real verb: %+v", res)
		}
	})
	w, _ := basetest.World(t)
	if res := base.Call(w, "zz short lived"); res.Exit != 2 {
		t.Errorf("a stub outlived its test: %+v", res)
	}
	if err := w.FS.WriteFile(w.Root+"/VERSION", []byte("9.8.7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := base.Call(w, "version"); res.Exit != 0 || string(res.Printed) != "9.8.7\n" {
		t.Errorf("the real verb did not come back after the stub: %+v", res)
	}
}

// ---- version, root, layout -------------------------------------------------------------------------

func TestVersionVerb(t *testing.T) {
	stamp := "version: 0.1387.0\ncommit: abc\nskill_version: 0.1400.0\nskill_commit: def\n"
	cases := []struct {
		label   string
		opts    []basetest.Option
		file    string
		content *string
		exit    int
		out     string
	}{
		{"distribution", nil, "VERSION", ptr("0.1420.0\n"), 0, "0.1420.0\n"},
		{"distribution, missing", nil, "VERSION", nil, 2, ""},
		{"distribution, empty", nil, "VERSION", ptr("\n"), 2, ""},
		{"installed reads the stamp's version line, not skill_version", []basetest.Option{basetest.Installed()}, ".claude/.ai-dlc-version", &stamp, 0, "0.1387.0\n"},
		{"installed, missing stamp", []basetest.Option{basetest.Installed()}, ".claude/.ai-dlc-version", nil, 2, ""},
		{"installed, a stamp with no version line", []basetest.Option{basetest.Installed()}, ".claude/.ai-dlc-version", ptr("skill_version: 1.2.3\n"), 2, ""},
		{"installed ignores a VERSION file", []basetest.Option{basetest.Installed()}, "VERSION", ptr("7.7.7\n"), 2, ""},
	}
	for _, c := range cases {
		w, ctl := basetest.World(t, c.opts...)
		if c.content != nil {
			if err := w.FS.WriteFile(w.Root+"/"+c.file, []byte(*c.content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		res := base.Version(w, nil)
		if res.Exit != c.exit || ctl.Stdout() != c.out {
			t.Errorf("%s: exit %d out %q, want %d %q (stderr %q)", c.label, res.Exit, ctl.Stdout(), c.exit, c.out, ctl.Stderr())
		}
		if c.exit == 2 && ctl.Stderr() == "" {
			t.Errorf("%s: a refusal with no reason", c.label)
		}
	}
	w, _ := basetest.World(t)
	if res := base.Version(w, []string{"extra"}); res.Exit != 2 {
		t.Errorf("an argument: exit %d", res.Exit)
	}
	// Unreadable: the answer is a refusal, not an empty line.
	if os.Getuid() != 0 {
		w, ctl := basetest.World(t)
		p := filepath.Join(w.Root, "VERSION")
		os.WriteFile(p, []byte("1.0.0\n"), 0o000)
		if res := base.Version(w, nil); res.Exit != 2 || ctl.Stdout() != "" {
			t.Errorf("unreadable VERSION: exit %d out %q", res.Exit, ctl.Stdout())
		}
	}
}

func ptr(s string) *string { return &s }

func TestPathsRootAndLayout(t *testing.T) {
	for _, c := range []struct {
		opts []basetest.Option
		want string
	}{{nil, "distribution\n"}, {[]basetest.Option{basetest.Installed()}, "installed\n"}} {
		w, ctl := basetest.World(t, append(c.opts, basetest.In("deep/er"))...)
		if res := base.PathsLayout(w, nil); res.Exit != 0 || ctl.Stdout() != c.want {
			t.Errorf("layout: %d %q, want %q", res.Exit, ctl.Stdout(), c.want)
		}
		w2, ctl2 := basetest.World(t, c.opts...)
		if res := base.PathsRoot(w2, nil); res.Exit != 0 || ctl2.Stdout() != w2.Root+"\n" {
			t.Errorf("root: %d %q", res.Exit, ctl2.Stdout())
		}
		if res := base.PathsRoot(w2, []string{"x"}); res.Exit != 2 {
			t.Errorf("root with an argument: exit %d", res.Exit)
		}
		if res := base.PathsLayout(w2, []string{"x"}); res.Exit != 2 {
			t.Errorf("layout with an argument: exit %d", res.Exit)
		}
	}
}

// ---- the file system -------------------------------------------------------------------------------

func TestFSRelativeToWhereTheCallerStands(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub/dir"))
	if w.Cwd != filepath.Join(w.Root, "sub/dir") {
		t.Fatalf("Cwd %q", w.Cwd)
	}
	if err := w.FS.WriteFile("rel.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "sub/dir/rel.txt")); err != nil {
		t.Errorf("a relative path was not taken against Cwd: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "rel.txt")); err == nil {
		t.Error("a relative path landed in the root")
	}
	out := w.Run(base.Cmd{Argv: []string{"pwd", "-P"}})
	if strings.TrimSpace(string(out.Stdout)) != w.Cwd {
		t.Errorf("a command with no Dir ran in %q, want %q", out.Stdout, w.Cwd)
	}
	out = w.Run(base.Cmd{Dir: w.Root, Argv: []string{"pwd", "-P"}})
	if strings.TrimSpace(string(out.Stdout)) != w.Root {
		t.Errorf("a command with a Dir ran in %q", out.Stdout)
	}
	got, err := w.FS.Glob("*.txt")
	if err != nil || len(got) != 1 || got[0] != "rel.txt" {
		t.Errorf("Glob of a relative pattern: %v %v", got, err)
	}
}

func TestFSContract(t *testing.T) {
	w, _ := basetest.World(t)
	fsys := w.FS
	p := w.Root + "/d/e/f.txt"
	if _, err := fsys.ReadFile(p); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file: want an error wrapping fs.ErrNotExist, got %v", err)
	}
	if err := fsys.Remove(p); err != nil {
		t.Errorf("removing a missing file is not an error: %v", err)
	}
	if err := fsys.Mkdir(w.Root+"/d/e", 0o755); err != nil {
		t.Fatalf("Mkdir makes parents: %v", err)
	}
	if err := fsys.WriteFile(p, []byte("one"), 0o640); err != nil {
		t.Fatal(err)
	}
	st, err := fsys.Stat(p)
	if err != nil || st.Size != 3 || st.IsDir || st.Mode != 0o640 {
		t.Errorf("Stat: %+v %v", st, err)
	}
	if err := fsys.Append(p, []byte("+two"), 0o640); err != nil {
		t.Fatal(err)
	}
	if b, _ := fsys.ReadFile(p); string(b) != "one+two" {
		t.Errorf("after Append: %q", b)
	}
	if err := fsys.Append(w.Root+"/d/new.log", []byte("row\n"), 0o644); err != nil {
		t.Errorf("Append creates the file: %v", err)
	}
	link := w.Root + "/d/link"
	if err := os.Symlink("e/f.txt", link); err != nil {
		t.Fatal(err)
	}
	if st, err := fsys.Lstat(link); err != nil || !st.IsLink {
		t.Errorf("Lstat does not follow: %+v %v", st, err)
	}
	if st, err := fsys.Stat(link); err != nil || st.IsLink || st.Size != 7 {
		t.Errorf("Stat follows: %+v %v", st, err)
	}
	if to, err := fsys.Readlink(link); err != nil || to != "e/f.txt" {
		t.Errorf("Readlink: %q %v", to, err)
	}
	for _, n := range []string{"b", "a", "c"} {
		fsys.WriteFile(w.Root+"/d/e/"+n, nil, 0o644)
	}
	names, err := fsys.ReadDir(w.Root + "/d/e")
	if err != nil || strings.Join(names, ",") != "a,b,c,f.txt" {
		t.Errorf("ReadDir is sorted names: %v %v", names, err)
	}
	if _, err := fsys.ReadDir(w.Root + "/nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadDir of a missing directory: %v", err)
	}
	if err := fsys.Rename(w.Root+"/d/e/a", w.Root+"/d/e/z"); err != nil {
		t.Fatal(err)
	}
	if got, _ := fsys.Glob(w.Root + "/d/e/?"); strings.Join(got, ",") != w.Root+"/d/e/b,"+w.Root+"/d/e/c,"+w.Root+"/d/e/z" {
		t.Errorf("Glob is sorted: %v", got)
	}
}

// A reader never sees part of a WriteFile: the name holds the old bytes or the new ones. The writer leaves
// no temporary file behind, and a write into a directory that does not exist changes nothing.
func TestWriteFileIsWholeOrAbsent(t *testing.T) {
	w, _ := basetest.World(t)
	p := w.Root + "/state.md"
	old := strings.Repeat("old-", 5000)
	neu := strings.Repeat("new-", 9000)
	if err := w.FS.WriteFile(p, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			body := old
			if i%2 == 0 {
				body = neu
			}
			if err := w.FS.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Errorf("write %d: %v", i, err)
				return
			}
		}
	}()
	reads := 0
	for {
		b, err := w.FS.ReadFile(p)
		if err != nil {
			t.Fatalf("the file was absent during a rewrite: %v", err)
		}
		if s := string(b); s != old && s != neu {
			t.Fatalf("a reader saw %d bytes that are neither version", len(b))
		}
		reads++
		select {
		case <-done:
			if reads == 0 {
				t.Fatal("no read happened")
			}
			names, _ := w.FS.ReadDir(w.Root)
			for _, n := range names {
				if strings.Contains(n, ".tmp") {
					t.Errorf("a temporary file was left: %s", n)
				}
			}
			if err := w.FS.WriteFile(w.Root+"/no/such/dir/x", []byte("x"), 0o644); err == nil {
				t.Error("a write into a missing directory reported success")
			}
			return
		default:
		}
	}
}

// ---- commands --------------------------------------------------------------------------------------

func TestRunReportsExitOutputAndEnv(t *testing.T) {
	w, _ := basetest.World(t)
	out := w.Run(base.Cmd{Argv: []string{"sh", "-c", `cat; printf e >&2; printf "%s" "$AI_DLC_T"; exit 3`}, Stdin: []byte("in:"), Env: []string{"AI_DLC_T=v"}})
	if out.Err != nil || out.Exit != 3 || string(out.Stdout) != "in:v" || string(out.Stderr) != "e" {
		t.Errorf("Run: %+v", out)
	}
	if out := w.Run(base.Cmd{Argv: []string{"/no/such/program-zz"}}); out.Err == nil {
		t.Error("a command that cannot be started must carry Err")
	}
	if out := w.Run(base.Cmd{}); out.Err == nil {
		t.Error("no command must carry Err")
	}
	if out := base.Git(w, "", "rev-parse", "--show-toplevel"); out.Exit != 0 || strings.TrimSpace(string(out.Stdout)) != w.Root {
		t.Errorf("Git ran somewhere else: %+v", out)
	}
}

// A command past its Timeout is stopped with its whole process group: the child it left is gone too. The
// child's id is the proof that the command got as far as starting it; on a loaded machine the first Timeout
// can pass before that, so the Timeout is doubled until the id is there. The verdict is read only then.
func TestRunTimeoutStopsTheGroup(t *testing.T) {
	w, _ := basetest.World(t)
	pidFile := filepath.Join(w.Root, "child.pid")
	script := `sleep 300 & echo $! > "$1"; wait`
	var b []byte
	for timeout := 300 * time.Millisecond; ; timeout *= 2 {
		out := w.Run(base.Cmd{Argv: []string{"sh", "-c", script, "sh", pidFile}, Timeout: timeout})
		if !errors.Is(out.Err, base.ErrTimeout) {
			t.Fatalf("want ErrTimeout, got %+v", out)
		}
		var err error
		if b, err = os.ReadFile(pidFile); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			break
		}
		if timeout > time.Minute {
			t.Fatalf("the command never started its child within %s: %v", timeout, err)
		}
	}
	var child int
	fmt.Sscan(string(b), &child)
	if _, alive := base.OSAlive(child); alive {
		t.Errorf("the child %d outlived the timeout", child)
	}
	// The nearest quiet case: a command that ends inside its Timeout is not a timeout.
	if out := w.Run(base.Cmd{Argv: []string{"true"}, Timeout: time.Minute}); out.Err != nil || out.Exit != 0 {
		t.Errorf("a command inside its timeout: %+v", out)
	}
}

// A test World's commands obey Idle as a real one's do: one that never writes is stopped.
func TestRunIdleInATestWorld(t *testing.T) {
	w, _ := basetest.World(t)
	if out := w.Run(base.Cmd{Argv: []string{"sleep", "300"}, Idle: 30 * time.Millisecond}); !errors.Is(out.Err, base.ErrIdle) {
		t.Errorf("want ErrIdle, got %+v", out)
	}
	// The nearest quiet case: a command that ends inside its Idle is not stopped.
	if out := w.Run(base.Cmd{Argv: []string{"true"}, Idle: time.Hour}); out.Err != nil || out.Exit != 0 {
		t.Errorf("a command inside its idle time: %+v", out)
	}
}

// ---- the test kit ----------------------------------------------------------------------------------

func TestWorldOfATestIsItsOwn(t *testing.T) {
	t.Setenv("AI_DLC_PROJECT_ROOT", "/the/real/project")
	w, ctl := basetest.World(t)
	if w.Env("AI_DLC_PROJECT_ROOT") != "" || w.Env("HOME") != "" {
		t.Error("a test World read the process's environment")
	}
	ctl.SetEnv("X", "1")
	if w.Env("X") != "1" {
		t.Error("SetEnv")
	}
	if !w.Now().Equal(basetest.Start) {
		t.Errorf("the clock starts at %v", w.Now())
	}
	w.Sleep(90 * time.Second)
	if got := w.Now().Sub(basetest.Start); got != 90*time.Second {
		t.Errorf("Sleep advances the clock and returns at once: moved %v", got)
	}
	ctl.Advance(time.Hour)
	ctl.SetNow(basetest.Start.Add(24 * time.Hour))
	if got := w.Now().Sub(basetest.Start); got != 24*time.Hour {
		t.Errorf("SetNow: %v", got)
	}
	if _, ok := w.Alive(w.Pid); !ok {
		t.Error("this process is in the table")
	}
	if _, ok := w.Alive(1); ok {
		t.Error("a real process the test did not add is in the table")
	}
	started := basetest.Start.Add(-time.Minute)
	ctl.SetAlive(4242, started)
	if s, ok := w.Alive(4242); !ok || !s.Equal(started) {
		t.Error("SetAlive")
	}
	ctl.SetDead(4242)
	if _, ok := w.Alive(4242); ok {
		t.Error("SetDead")
	}
	ctl.SetStdin([]byte("payload"))
	b := make([]byte, 16)
	n, _ := w.Stdin.Read(b)
	if string(b[:n]) != "payload" {
		t.Errorf("SetStdin: %q", b[:n])
	}
	w2, _ := basetest.World(t)
	if w2.Root == w.Root || !strings.HasPrefix(w.Root, "/") {
		t.Error("two test Worlds share a root")
	}
	if out := base.Git(w, "", "rev-parse", "--git-dir"); out.Exit != 0 {
		t.Errorf("the root is not a git repo: %s", out.Stderr)
	}
	wi, _ := basetest.World(t, basetest.Installed())
	if wi.Layout != base.Installed || w.Layout != base.Distribution {
		t.Error("layouts")
	}
}

// A command that answers TERM by exiting 0 still ends as a timeout, and Run returns.
func TestRunTimeoutWhenTheCommandExitsZeroOnTerm(t *testing.T) {
	w, _ := basetest.World(t)
	res := make(chan base.Out, 1)
	go func() {
		res <- w.Run(base.Cmd{Argv: []string{"sh", "-c", `trap 'exit 0' TERM; sleep 300 & wait`}, Timeout: 300 * time.Millisecond})
	}()
	select {
	case out := <-res:
		if !errors.Is(out.Err, base.ErrTimeout) {
			t.Errorf("want ErrTimeout, got %+v", out)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("Run never returned after the timeout")
	}
}

// A command that ends and leaves a child holding its output does not hold Run: the command's own exit and
// what it printed are the answer. The child's id is written down so the test can end it.
func TestRunDoesNotWaitForAChildThatKeepsThePipes(t *testing.T) {
	w, _ := basetest.World(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Cleanup(func() {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 1 {
				syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
	res := make(chan base.Out, 1)
	go func() {
		res <- w.Run(base.Cmd{Argv: []string{"sh", "-c", `sleep 300 & echo $! > "$1"; echo said; exit 4`, "sh", pidFile}})
	}()
	select {
	case out := <-res:
		if out.Err != nil || out.Exit != 4 || string(out.Stdout) != "said\n" {
			t.Errorf("got %+v", out)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("Run waited for the child that kept the pipes")
	}
}

var uniqN atomic.Int64

// uniq makes a name no earlier run of a test in this process registered: the registry has no way to take
// a name back, so a test that registers for good uses a new name each time it runs.
func uniq() string { return fmt.Sprintf("-%d", uniqN.Add(1)) }

// Cmd.Unset: the command does not inherit the named variables; Env is added after, so it can set one again.
func TestRunUnset(t *testing.T) {
	t.Setenv("ZZ_B1_INHERITED", "from-the-process")
	w, _ := basetest.World(t)
	say := []string{"sh", "-c", `echo "${ZZ_B1_INHERITED-gone}"`}
	for _, c := range []struct {
		label string
		cmd   base.Cmd
		want  string
	}{
		{"inherited when not unset", base.Cmd{Argv: say}, "from-the-process\n"},
		{"unset: the command does not see it", base.Cmd{Argv: say, Unset: []string{"ZZ_B1_INHERITED"}}, "gone\n"},
		{"another name unset: still inherited", base.Cmd{Argv: say, Unset: []string{"ZZ_B1"}}, "from-the-process\n"},
		{"unset, then set by Env", base.Cmd{Argv: say, Unset: []string{"ZZ_B1_INHERITED"}, Env: []string{"ZZ_B1_INHERITED=mine"}}, "mine\n"},
	} {
		if out := w.Run(c.cmd); out.Err != nil || string(out.Stdout) != c.want {
			t.Errorf("%s: got %+v", c.label, out)
		}
	}
}

// The parent's pid is fixed when the World is made: 0 unless the test gives one.
func TestWorldOfATestPpid(t *testing.T) {
	if w, _ := basetest.World(t); w.Ppid != 0 {
		t.Errorf("no parent given: Ppid %d", w.Ppid)
	}
	w, ctl := basetest.World(t, basetest.Ppid(4711))
	if w.Ppid != 4711 || w.Pid == 4711 {
		t.Errorf("Ppid %d, Pid %d", w.Ppid, w.Pid)
	}
	if _, ok := w.Alive(w.Ppid); ok {
		t.Error("the parent is in the process table before the test put it there")
	}
	started := basetest.Start.Add(-time.Minute)
	ctl.SetAlive(w.Ppid, started)
	if s, ok := w.Alive(w.Ppid); !ok || !s.Equal(started) {
		t.Errorf("the parent's start: %v %v", s, ok)
	}
}

// What a verb gives AtExit in a test World runs when the runner is used, and a lock it left held is released.
func TestWorldOfATestRunsExitFunctions(t *testing.T) {
	w, _ := basetest.World(t)
	ran := false
	name := "zz at-exit" + uniq()
	lockDir := filepath.Join(w.Root, "held.lock")
	basetest.Stub(t, name, func(w base.World, args []string) base.Result {
		if _, err := w.Lock(base.LockSpec{Dir: lockDir}); err != nil {
			t.Error(err)
		}
		w.AtExit(func(base.World) { ran = true })
		return base.Result{}
	})
	if got := base.RunProgram(w, "ai-dlc", strings.Fields(name)); got != 0 || !ran {
		t.Errorf("exit %d, the exit function ran: %v", got, ran)
	}
	if _, err := os.Stat(lockDir); err == nil {
		t.Error("the lock the verb left held was not released")
	}
}

// The test kit fails a test whose verb left an exit function that panics, also when no runner ran it. The
// test binary runs itself on the one test below, which is such a test and does nothing otherwise.
func TestKitReportsAPanicAtExit(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestKitChildWithAPanicAtExit$", "-test.count=1")
	cmd.Env = append(os.Environ(), "AI_DLC_KIT_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "panic at exit: the kit must tell") {
		t.Errorf("a test whose exit function panics: err %v, output %q", err, out)
	}
}

func TestKitChildWithAPanicAtExit(t *testing.T) {
	if os.Getenv("AI_DLC_KIT_CHILD") == "" {
		return
	}
	w, _ := basetest.World(t)
	w.AtExit(func(base.World) { panic("the kit must tell") })
}
