package push

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
	"ai-dlc/internal/record"
)

// asked is one call a push made of a rule.
type asked struct{ verb, args, stdin string }

const blockedWords = "scripts/ai-dlc/go/ai-dlc session handoff-blocked"

// calls stands in for every rule. A verb with no answer passes.
type calls struct {
	mu     sync.Mutex
	got    []asked
	answer map[string]func(w base.World, args []string) base.Result
}

func standIn(t *testing.T) *calls {
	basetest.Alone(t)
	c := &calls{answer: map[string]func(w base.World, args []string) base.Result{}}
	rules := ruleCaller
	t.Cleanup(func() { ruleCaller = rules })
	ruleCaller = func(w base.World, verb string, args []string) base.Result {
		in, _ := io.ReadAll(w.Stdin)
		c.mu.Lock()
		c.got = append(c.got, asked{verb, strings.Join(args, " "), string(in)})
		c.mu.Unlock()
		if f := c.answer[verb]; f != nil {
			return f(w, args)
		}
		return base.Result{}
	}
	return c
}

func (c *calls) verbs() (out []string) {
	for _, a := range c.got {
		out = append(out, a.verb)
	}
	return out
}

func write(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	p := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// ownTest writes one of the project's tests, which runs under no home but the test World's.
func ownTest(t *testing.T, w base.World, name, body string) {
	t.Helper()
	home := strings.TrimSpace(string(w.Run(base.Cmd{Argv: []string{"sh", "-c", `echo "$HOME"`}}).Stdout))
	if home == "" || home == os.Getenv("HOME") {
		t.Fatalf("a command of this World has the home %q", home)
	}
	write(t, w, testsDir+"/"+name+"/"+driverName, "[ \"$HOME\" = '"+home+"' ] || exit 99\n"+body)
}

func git(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := base.Git(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// oneCommit is an installed project with one commit, and the agents' directory already there.
var oneCommit = basetest.Prepare(func(m *basetest.Making) error {
	if err := prepGit(m, m.World.Root, "commit", "-q", "--allow-empty", "-m", "one"); err != nil {
		return err
	}
	return os.MkdirAll(m.World.Root+"/.claude/agents", 0o755)
}, basetest.Installed())

// project is a copy of oneCommit.
func project(t *testing.T) (base.World, *basetest.Control) {
	t.Helper()
	w, c, _ := oneCommit.Copy(t)
	return w, c
}

// prepGit runs git in a preparation, as git does in a test.
func prepGit(m *basetest.Making, dir string, args ...string) error {
	out := base.Git(m.World, dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("git %v: exit %d %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return nil
}

func recorded(t *testing.T, w base.World) string {
	t.Helper()
	at, err := record.PrepushRecordPath(w, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(at)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

func wantRecord(t *testing.T, w base.World, kinds ...string) {
	t.Helper()
	want := ""
	for _, k := range kinds {
		want += fmt.Sprintf("%d %s %s\n", basetest.Start.Unix(), k, git(t, w, "rev-parse", "HEAD"))
	}
	if got := recorded(t, w); got != want {
		t.Errorf("the record is %q, want %q", got, want)
	}
}

func has(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Errorf("the output lacks %q:\n%s", p, out)
		}
	}
}

func hasNot(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(out, p) {
			t.Errorf("the output holds %q:\n%s", p, out)
		}
	}
}

// step is what a push printed under one title.
func step(t *testing.T, out, title string) string {
	t.Helper()
	_, rest, ok := strings.Cut(out, "\n── "+title)
	if !ok {
		t.Fatalf("no step %q:\n%s", title, out)
	}
	rest, _, _ = strings.Cut(rest, "\n── ")
	return rest
}

// Several commands at once through one World, the real one and the test kit's: each waits for a file the
// others make, so that they end only when all of them run together.
func TestRunTakesSeveralCommandsAtOnce(t *testing.T) {
	kit, _ := basetest.World(t)
	for label, w := range map[string]base.World{"real": base.RealWorld(), "kit": kit} {
		dir, n := t.TempDir(), 12
		outs := make([]base.Out, n)
		var all sync.WaitGroup
		for i := 0; i < n; i++ {
			all.Add(1)
			go func() {
				defer all.Done()
				outs[i] = w.Run(base.Cmd{Dir: dir, Timeout: time.Hour, Argv: []string{"bash", "-c",
					`: > "at$1"; while kill -0 $PPID 2>/dev/null; do set -- "$1" at*; [ $# -lt 13 ] || break; sleep 0.05; done; echo "$1"`, "x", strconv.Itoa(i)}})
			}()
		}
		all.Wait()
		for i, o := range outs {
			if o.Err != nil || o.Exit != 0 || string(o.Stdout) != strconv.Itoa(i)+"\n" {
				t.Errorf("%s, command %d: %+v", label, i, o)
			}
		}
	}
}

const shaA, shaB = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const refUpdate = "refs/heads/x " + shaA + " refs/heads/x " + shaB + "\n"
const refDelete = "(delete) 0000000000000000000000000000000000000000 refs/heads/x " + shaB + "\n"

func TestPushAllGreen(t *testing.T) {
	for _, installed := range []bool{true, false} {
		c := standIn(t)
		var w base.World
		var ctl *basetest.Control
		if installed {
			w, ctl = project(t)
			ownTest(t, w, "mine", "echo noise\n")
		} else {
			w, ctl = basetest.WorldToChange(t, basetest.OnlyThisTest)
			git(t, w, "commit", "-q", "--allow-empty", "-m", "one")
			ownTest(t, w, "mine", "exit 1\n") // no test runs in this layout
		}
		ctl.SetStdin([]byte(refUpdate))
		if exit := Main(w, []string{"origin", "url"}); exit != 0 {
			t.Fatalf("installed %v: exit %d\n%s", installed, exit, ctl.Stdout())
		}
		rows := Rows(w.Layout)
		var want []asked
		for _, r := range rows {
			a := asked{r.Verb, strings.Join(r.Args, " "), ""}
			if r.When == BeforeDeleteOnly {
				a.stdin = refUpdate
			}
			want = append(want, a)
			if got := step(t, ctl.Stdout(), r.Title+"\n"); got != "   PASS\n" && !strings.HasPrefix(got, "   PASS\n") {
				t.Errorf("%s: %q", r.Verb, got)
			}
		}
		if !slices.Equal(c.got, want) {
			t.Errorf("installed %v: asked %q", installed, c.got)
		}
		if !strings.HasSuffix(ctl.Stdout(), "\npre-push: every check of ai-dlc-push passed.\n\n") {
			t.Errorf("the last line: %s", ctl.Stdout())
		}
		if installed {
			has(t, ctl.Stdout(), "   done 1/1  PASS mine\n   ok    mine\n   PASS\n", "   1 of the project's tests to run, 0 left over")
			wantRecord(t, w, "GREEN")
		} else {
			hasNot(t, ctl.Stdout(), "mine", "fixture suite")
			wantRecord(t, w)
		}
		hasNot(t, ctl.Stdout(), "noise")
	}
}

// A rule that finds something, one that cannot run, one that panics, one that skips for a reason of its own
// and one that answers what no rule may: the rules after it, the tests and the record still come.
func TestPushWithOneRuleRed(t *testing.T) {
	for label, c := range map[string]struct {
		f    func(w base.World, args []string) base.Result
		want string
	}{
		"finds": {func(w base.World, args []string) base.Result {
			fmt.Fprint(w.Stdout, "a\nno line end")
			return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "R", Path: "p", Line: 3, Text: "bad"}}}
		}, "a\nno line end\nR: p:3: bad\n   FAIL  (exit 1)\n"},
		"cannot run": {func(w base.World, args []string) base.Result {
			fmt.Fprint(w.Stdout, "one\n")
			return base.Refuse(w, "it says why")
		}, "one\nit says why\n   FAIL  (exit 2)\n"},
		"panics": {func(w base.World, args []string) base.Result { panic("boom") }, "sync agents: panic: boom\n   FAIL  (exit 2)\n"},
		"skips": {func(w base.World, args []string) base.Result { return base.Result{Status: "SKIP", Reason: "why not"} },
			"   FAIL  (exit 0, SKIP why not: this step may not end so)\n"},
		"exit 7": {func(w base.World, args []string) base.Result { return base.Result{Exit: 7} }, "   FAIL  (exit 7)\n"},
	} {
		for _, installed := range []bool{true, false} {
			c2 := standIn(t)
			c2.answer["sync agents"] = c.f
			var w base.World
			var ctl *basetest.Control
			if installed {
				w, ctl = project(t)
				ownTest(t, w, "mine", ":\n")
			} else {
				w, ctl = basetest.World(t)
			}
			exit := Main(w, nil)
			out := ctl.Stdout()
			if got := step(t, out, "agent definitions"); exit != 1 || !strings.Contains(got, "or not at all)\n"+c.want) {
				t.Errorf("%s, installed %v: exit %d: %q", label, installed, exit, got)
			}
			if got, want := len(c2.got), len(Rows(w.Layout)); got != want {
				t.Errorf("%s: %d rules asked of %d", label, got, want)
			}
			has(t, out, "\npre-push: BLOCKED. Fix the above.")
			if installed {
				has(t, out, "   ok    mine\n", "runs "+blockedWords+", which reads the refusal record")
				wantRecord(t, w, "BLOCKED")
			} else {
				hasNot(t, out, blockedWords)
			}
		}
	}
}

func TestPushSkipsForADeclaredReason(t *testing.T) {
	c := standIn(t)
	skip := func(why string) func(w base.World, args []string) base.Result {
		return func(w base.World, args []string) base.Result { return base.Result{Status: "SKIP", Reason: why} }
	}
	c.answer["check audit-backfill"], c.answer["sync agents"], c.answer["check write-format"] = skip("empty"), skip("empty"), skip("pre-adoption")
	w, ctl := project(t)
	if exit := Main(w, nil); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	has(t, step(t, ctl.Stdout(), "trunk push"), "   SKIP empty\n")
	has(t, step(t, ctl.Stdout(), "write-format"), "   SKIP pre-adoption\n")
	wantRecord(t, w, "GREEN")
}

func TestPushThatOnlyDeletes(t *testing.T) {
	const said = "every ref in this push is a delete (all-zero local sha)"
	for _, red := range []bool{false, true} {
		c := standIn(t)
		if red {
			c.answer["check audit-backfill"] = func(w base.World, args []string) base.Result { return base.Result{Exit: 1} }
		}
		w, ctl := project(t)
		ownTest(t, w, "mine", "exit 1\n")
		ctl.SetStdin([]byte(refDelete))
		exit := Main(w, nil)
		if (exit != 0) != red || exit > 1 || !slices.Equal(c.got, []asked{{"check audit-backfill", "", refDelete}}) {
			t.Errorf("red %v: exit %d, asked %q", red, exit, c.got)
		}
		has(t, ctl.Stdout(), said)
		wantRecord(t, w)
	}
	c := standIn(t)
	w, ctl := basetest.World(t)
	ctl.SetStdin([]byte(refDelete))
	if exit := Main(w, nil); exit != 0 || len(c.got) != 0 {
		t.Errorf("the distribution: exit %d, asked %q", exit, c.got)
	}
	// One delete among updates delivers a tree.
	c = standIn(t)
	w, ctl = project(t)
	ctl.SetStdin([]byte(refDelete + refUpdate))
	if exit := Main(w, nil); exit != 0 || len(c.got) != len(Rows(w.Layout))-1 { // no test directory: no drivability
		t.Errorf("a mixed push: exit %d, asked %q", exit, c.verbs())
	}
	hasNot(t, ctl.Stdout(), said)
}

type brokenReader struct{}

func (brokenReader) Read(p []byte) (int, error) {
	return copy(p, refDelete), errors.New("the pipe\n── broke")
}

func TestPushWhoseRefLinesCannotBeRead(t *testing.T) {
	c := standIn(t)
	w, ctl := project(t)
	w.Stdin = brokenReader{}
	if exit := Main(w, nil); exit != 1 || len(c.got) < 5 {
		t.Errorf("exit %d, asked %q", exit, c.verbs())
	}
	has(t, ctl.Stderr(), `cannot be read: "the pipe\n── broke"`+"\n")
	wantRecord(t, w, "BLOCKED")
}

func TestMidPull(t *testing.T) {
	for _, withTests := range []bool{true, false} {
		c := standIn(t)
		w, ctl := project(t)
		if withTests {
			ownTest(t, w, "mine", "touch ran\n")
		}
		write(t, w, midPull, "")
		if exit := Main(w, nil); exit != 1 || slices.Contains(c.verbs(), "check drivability") || !slices.Contains(c.verbs(), "check hook-registration") {
			t.Errorf("exit %d, asked %q", exit, c.verbs())
		}
		if _, err := os.Stat(w.Root + "/ran"); err == nil {
			t.Error("a test ran")
		}
		got := step(t, ctl.Stdout(), "fixture suite")
		has(t, got, "scripts/ai-dlc/go/ai-dlc-update pull finish", "\n   FAIL\n")
		wantRecord(t, w, "BLOCKED")
	}
}

func TestTheProjectsTests(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "good", "echo fine\n")
	ownTest(t, w, "bad", "echo it is broken; echo on stderr >&2; exit 3\n")
	ownTest(t, w, "silent", "exit 1\n")
	ownTest(t, w, "lib", "touch leftover-ran\n")
	ownTest(t, w, ".hidden", "touch hidden-ran\n")
	ownTest(t, w, "a\n   FAIL  forged", ":\n")
	write(t, w, testsDir+"/good/inputs.decl", "")
	write(t, w, testsDir+"/plain-file", "")
	write(t, w, testsDir+"/none/README.md", "")
	if exit := Main(w, nil); exit != 1 {
		t.Fatalf("exit %d", exit)
	}
	out := step(t, ctl.Stdout(), "fixture suite")
	has(t, out, "   left over  tests/fixtures/lib: AI/DLC once installed a test directory of this name; it is not run. Give it another name if the test is yours. Look in it before you delete it: ", "   note  good holds an inputs.decl",
		"   4 of the project's tests to run, 1 left over from AI/DLC and not run, 0 declared",
		"   ok    good\n", "   FAIL  bad\n", "   FAIL  silent\n", "   ok    \"a\\n   FAIL  forged\"\n", "   done 4/4  ", "   FAIL  (2 of 4 tests)\n")
	hasNot(t, out, "\n   FAIL  forged", "none", "plain-file", "hidden", "it is broken")
	for _, f := range []string{"leftover-ran", "hidden-ran"} {
		if _, err := os.Stat(w.Root + "/" + f); err == nil {
			t.Error(f)
		}
	}
	const want = "===== bad =====\nit is broken\non stderr\n===== silent =====\n(it wrote nothing)\n"
	at := w.Root + "/.git/" + failuresName
	for _, p := range []string{at, at + ".20300102T030405Z." + strconv.Itoa(w.Pid)} {
		if b, err := os.ReadFile(p); string(b) != want {
			t.Errorf("%s: %v %q", p, err, b)
		}
	}
	has(t, out, "captured output for the failing test(s): "+at+"\n")
	wantRecord(t, w, "BLOCKED")
}

func TestFailureLogKeepsTheNewest(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "bad", "head -c 5000000 /dev/zero | tr '\\0' 'a' | fold -w 99; echo the end; exit 1\n")
	var old []string
	for i := 0; i < 21; i++ {
		old = append(old, fmt.Sprintf("%s/.git/%s.20200102T0304%02dZ.1", w.Root, failuresName, i))
		if err := os.WriteFile(old[i], nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	Main(w, nil)
	for i, p := range old {
		if _, err := os.Stat(p); (err == nil) != (i >= 2) {
			t.Errorf("%s: %v", p, err)
		}
	}
	b, _ := os.ReadFile(w.Root + "/.git/" + failuresName)
	if len(b) > keptOfALog+200 || !bytes.HasSuffix(b, []byte("the end\n")) || !bytes.HasPrefix(b, []byte("===== bad =====\n(the last ")) {
		t.Errorf("%d bytes, %q ... %s", len(b), b[:min(60, len(b))], ctl.Stderr())
	}
}

func TestNoTestOfItsOwn(t *testing.T) {
	c := standIn(t)
	c.answer["check drivability"] = func(w base.World, args []string) base.Result {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "test-not-drivable", Path: "tests/fixtures/lib"}}, Values: map[string]string{"declared": "3"}}
	}
	w, ctl := project(t)
	write(t, w, testsDir+"/lib/x", "")
	if exit := Main(w, nil); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	hasNot(t, ctl.Stdout(), "test-not-drivable")
	has(t, ctl.Stdout(), "   0 of the project's tests to run, 1 left over from AI/DLC and not run, 3 declared to have no driver\n   PASS\n", "   1 of these left out")
	// One of its own beside it is still found, and the tests still run.
	c.answer["check drivability"] = func(w base.World, args []string) base.Result {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "test-not-drivable", Path: "tests/fixtures/lib"}, {Rule: "test-not-drivable", Path: "tests/fixtures/x"}}}
	}
	ownTest(t, w, "mine", ":\n")
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stdout(), "test-not-drivable: tests/fixtures/x:0: ", "   ok    mine\n")
	wantRecord(t, w, "GREEN", "BLOCKED")
}

// What a test is given: the project's root, nothing to read, a directory of its own for temporary files, the
// depth, and none of the names that lead to the tree being pushed. The project's World hands its commands
// this process's environment without git's names, so they are put there by the World's Run here.
func TestWhatATestIsGiven(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	run := w.Run
	names := append(base.GitVars(), "AI_DLC_PROJECT_ROOT", "AI_DLC_ENTRY_DIR")
	var dropped []string
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" {
			dropped = c.Unset
		}
		return run(c)
	}
	ownTest(t, w, "mine", `{ pwd -P; wc -c | tr -d ' '; echo "$PREPUSH_POOL_DEPTH"; echo "$0"; [ -d "$TMPDIR" ] && [ -w "$TMPDIR" ] && echo writable
sh -c 'kill -PIPE $$'; echo "$?"; [ -c /dev/fd/0 ] && echo device; echo "$TMPDIR" >&3; } > "$PWD/given" 3> "$PWD/tmp"`+"\n")
	ctl.SetStdin([]byte(refUpdate))
	if exit := Main(w, nil); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	b, _ := os.ReadFile(w.Root + "/given")
	if want := w.Root + "\n0\n1\n" + testsDir + "/mine/" + driverName + "\nwritable\n0\ndevice\n"; string(b) != want {
		t.Errorf("given %q, want %q", b, want)
	}
	if !slices.Equal(dropped, names) {
		t.Errorf("unset: %q", dropped)
	}
	// The temporary directory goes with the push's exit functions, not before.
	tmp, _ := os.ReadFile(w.Root + "/tmp")
	if at := strings.TrimSpace(string(tmp)); !strings.HasPrefix(at, "/tmp/fx.") {
		t.Errorf("TMPDIR %q", at)
	}
}

// The git a test starts reads the project's own refs, wherever the caller's environment leads.
func TestATestReadsTheProjectsRefs(t *testing.T) {
	standIn(t)
	w, ctl, _ := oneCommit.CopyToChange(t, basetest.OnlyThisTest)
	first := strings.TrimSpace(string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout))
	git(t, w, "commit", "-q", "--allow-empty", "-m", "two")
	head := string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout)
	ownTest(t, w, "mine", "git rev-parse HEAD > head\n")
	if exit := Main(basetest.Inherit(w, "GIT_REFERENCE_BACKEND", basetest.Refs(t, w, w.Root+"/.git", first)), nil); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	if got, err := os.ReadFile(w.Root + "/head"); err != nil || string(got) != head {
		t.Errorf("the test's git says HEAD is %q, want %q (%v)", got, head, err)
	}
}

func TestTemporaryDirectoryGoes(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	short := "/tmp"
	ctl.SetEnv("TMPDIR", short+"/")
	exits := base.NewExits()
	w.AtExit = exits.AtExit
	w = w.WithExits(exits)
	ownTest(t, w, "mine", `mkdir "$TMPDIR/d"; echo "$TMPDIR" > where`+"\n")
	Main(w, nil)
	b, _ := os.ReadFile(w.Root + "/where")
	root := filepath.Dir(strings.TrimSpace(string(b)))
	if !strings.HasPrefix(root, "/") {
		t.Fatalf("no directory: %q", b)
	}
	// The other push ends before its tests do.
	early, _, err := tempRoot(w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(early); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there after the push: %v", root, err)
	}
	if p := exits.Run(); len(p) != 0 {
		t.Error(p)
	}
	if _, err := os.Stat(early); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there at the exit: %v", early, err)
	}
}

func TestNestedPushes(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "mine", "touch ran\n")
	ctl.SetEnv("PREPUSH_POOL_DEPTH", "2")
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stdout(), "   FAIL  tests refused: nested at depth 2")
	if _, err := os.Stat(w.Root + "/ran"); err == nil {
		t.Error("the test ran")
	}
	wantRecord(t, w, "BLOCKED")
}

// Width: with two at once, two tests that wait for each other both end; with one, each has ended before the
// next starts: the first is held until a second one comes, which is the fault, or until the pool has come to rest without one.
func TestHowManyRunAtOnce(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ctl.SetEnv("AI_DLC_FIXTURE_JOBS", "2")
	meet := func(me, other string) string {
		return ": > " + me + ".here; while [ ! -e " + other + ".here ] && kill -0 " + strconv.Itoa(os.Getpid()) + " 2>/dev/null; do sleep 0.05; done\n"
	}
	ownTest(t, w, "a", meet("a", "b"))
	ownTest(t, w, "b", meet("b", "a"))
	if exit := Main(w, nil); exit != 0 {
		t.Errorf("two at once: exit %d\n%s", exit, ctl.Stdout())
	}
	w, ctl = project(t)
	ctl.SetEnv("AI_DLC_FIXTURE_JOBS", "1")
	for _, n := range []string{"a", "b", "c"} {
		ownTest(t, w, n, "echo in >> order; echo out >> order\n")
	}
	const pool = "ai-dlc/internal/push.testRun.all.func"
	run, came, unseen, second, free := w.Run, atomic.Int32{}, false, make(chan struct{}), make(chan struct{})
	w.Run = func(c base.Cmd) base.Out {
		if c.Idle > 0 { // a test
			switch came.Add(1) {
			case 1:
				go func() {
					defer close(free)
					routine.Until(func() bool { return came.Load() > 1 }, func() bool {
						// In this order: a test that is offered is taken at once by a worker that waits for one, so once one is on offer
						// and every worker rests, each of them holds a test, and has come here with it.
						offered, _ := routine.Resting(routine.Send, pool+"2")
						resting, others := routine.Resting(routine.Receive, pool+"1")
						unseen = resting+others == 0 // though one of them holds this test: the pool's functions have other names now
						return unseen || offered == 1 && others == 0
					})
					if came.Load() > 1 {
						close(second)
					}
				}()
				<-free
			default:
				<-free
			}
		}
		return run(c)
	}
	if exit := Main(w, nil); exit != 0 {
		t.Errorf("one at once: exit %d\n%s", exit, ctl.Stdout())
	}
	select {
	case <-second:
		t.Error("one at once: a second test came while the first was held")
	default:
	}
	if unseen {
		t.Errorf("one at once: no worker of the pool is inside %s1, so nothing was judged", pool)
	}
	if n := came.Load(); n != 3 {
		t.Errorf("one at once: %d tests came", n)
	}
	if b, _ := os.ReadFile(w.Root + "/order"); string(b) != "in\nout\nin\nout\nin\nout\n" {
		t.Errorf("one at once: %q", b)
	}
}

// A test that does nothing is stopped with the child it started, and only then is the push REFUSED. The
// World's Run here counts the test as idle only from the moment its child is there, however slow the box is.
func TestATestThatMakesNoProgress(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ctl.SetEnv("AI_DLC_POOL_STALL", "1")
	run, child := w.Run, w.Root+"/child"
	w.Run = func(c base.Cmd) base.Out {
		if alive := c.Alive; alive != nil {
			c.Alive = func() bool {
				moved := alive()
				_, err := os.Stat(child)
				return moved || err != nil
			}
		}
		return run(c)
	}
	ownTest(t, w, "hangs", "echo once > \"$TMPDIR/f\"; (while kill -0 "+strconv.Itoa(os.Getpid())+" 2>/dev/null; do sleep 0.1; done) & echo $! > child.new; mv child.new child; wait\n")
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stdout(), "   REFUSED  hangs  (", "\npre-push: REFUSED. ", "Re-run the push once")
	hasNot(t, ctl.Stdout(), "BLOCKED. ")
	wantRecord(t, w, "REFUSED")
	b, _ := os.ReadFile(child)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	basetest.Gone(t, pid)
	// Beside it a rule that fails: the push is BLOCKED, and pushing again would not help.
	c := standIn(t)
	c.answer["check layer-entries"] = func(w base.World, args []string) base.Result { return base.Result{Exit: 1} }
	Main(w, nil)
	wantRecord(t, w, "REFUSED", "BLOCKED")
}

// What counts as progress beside output, asked as base asks it: a new file under the test's temporary
// directory, one that grew, one that went; and nothing twice.
func TestWhatCountsAsProgress(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ctl.SetEnv("AI_DLC_POOL_STALL", "77")
	ownTest(t, w, "mine", ":\n")
	run, asked := w.Run, false
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] != "bash" {
			return run(c)
		}
		asked = true
		if c.Idle != 77*time.Second || c.Stdout == nil || c.Stdout != c.Stderr {
			t.Errorf("idle %v, output %v %v", c.Idle, c.Stdout, c.Stderr)
		}
		tmp := strings.TrimPrefix(c.Env[0], "TMPDIR=")
		for _, step := range []struct {
			label string
			do    func() error
			want  bool
		}{
			{"nothing yet", func() error { return nil }, false},
			{"a directory", func() error { return os.Mkdir(tmp+"/d", 0o755) }, true},
			{"nothing since", func() error { return nil }, false},
			{"an empty file below it", func() error { return os.WriteFile(tmp+"/d/f", nil, 0o644) }, true},
			{"the file grew", func() error { return os.WriteFile(tmp+"/d/f", []byte("x"), 0o644) }, true},
			{"nothing again", func() error { return nil }, false},
			{"the file went", func() error { return os.Remove(tmp + "/d/f") }, true},
		} {
			if err := step.do(); err != nil {
				t.Error(err)
			}
			if got := c.Alive(); got != step.want {
				t.Errorf("%s: %v", step.label, got)
			}
		}
		return base.Out{}
	}
	if exit := Main(w, nil); exit != 0 || !asked {
		t.Errorf("exit %d, asked %v", exit, asked)
	}
}

// Whether a pull is half done must be told: a marker that cannot be looked for stops the push.
func TestMidPullThatCannotBeTold(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "mine", "touch ran\n")
	os.Chmod(w.Root+"/.claude", 0)
	defer os.Chmod(w.Root+"/.claude", 0o755)
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, step(t, ctl.Stdout(), "fixture suite"), "cannot be told", "\n   FAIL\n")
	if _, err := os.Stat(w.Root + "/ran"); err == nil {
		t.Error("the test ran")
	}
}

type noMkdir struct{ base.FS }

func (noMkdir) Mkdir(p string, mode uint32) error { return errors.New("no room") }

func TestATestWithNoDirectory(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "mine", "touch ran\n")
	w.FS = noMkdir{w.FS}
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stdout(), "   FAIL  mine  (no verdict recorded)\n")
	b, _ := os.ReadFile(w.Root + "/.git/" + failuresName)
	has(t, string(b), "the test was not started: no room")
}

// A test that cannot be started, and one whose runner panics, have no verdict, and the push stops.
func TestATestWithNoVerdict(t *testing.T) {
	for label, broken := range map[string]func(c base.Cmd) base.Out{
		"not started": func(c base.Cmd) base.Out { return base.Out{Exit: -1, Err: errors.New("no such program")} },
		"panics":      func(c base.Cmd) base.Out { panic("boom") },
	} {
		standIn(t)
		w, ctl := project(t)
		ownTest(t, w, "lost", ":\n")
		ownTest(t, w, "mine", ":\n")
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			if c.Argv[0] == "bash" && strings.Contains(c.Argv[4], "lost") {
				return broken(c)
			}
			return run(c)
		}
		if exit := Main(w, nil); exit != 1 {
			t.Errorf("%s: exit %d", label, exit)
		}
		has(t, ctl.Stdout(), "   FAIL  lost  (no verdict recorded)\n", "   ok    mine\n", "NO-VERDICT lost")
		wantRecord(t, w, "BLOCKED")
	}
}

// The agent definitions are written first only where the project has no directory of them.
func TestAgentsAreWrittenFirstOnlyWhenAbsent(t *testing.T) {
	for _, there := range []bool{true, false} {
		c := standIn(t)
		c.answer["sync agents"] = func(w base.World, args []string) base.Result {
			if len(args) == 0 {
				fmt.Fprintln(w.Stdout, "wrote them")
				return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "W", Path: "p", Text: "t"}}}
			}
			return base.Result{}
		}
		w, ctl := project(t)
		if !there {
			os.Remove(w.Root + "/.claude/agents")
		}
		if exit := Main(w, nil); exit != 0 {
			t.Errorf("exit %d: how the writing ended is not asked", exit)
		}
		var got []string
		for _, a := range c.got {
			if a.verb == "sync agents" {
				got = append(got, a.args)
			}
		}
		want := []string{"--check"}
		if !there {
			want = []string{"", "--check"}
			has(t, step(t, ctl.Stdout(), "agent definitions"), "wrote them\nW: p:0: t\n   PASS\n")
		}
		if !slices.Equal(got, want) {
			t.Errorf("there %v: %q", there, got)
		}
	}
	// In the distribution they are never written.
	c := standIn(t)
	w, _ := basetest.World(t)
	Main(w, nil)
	if n := strings.Count(strings.Join(c.verbs(), "\n"), "sync agents"); n != 1 {
		t.Errorf("the distribution asked %d times", n)
	}
}

// linkedProject is what project gives, with a detached linked worktree beside it that has one commit more.
var linkedProject = basetest.Prepare(func(m *basetest.Making) error {
	linked := m.Place("linked")
	for _, c := range []struct {
		dir  string
		args []string
	}{
		{m.World.Root, []string{"commit", "-q", "--allow-empty", "-m", "one"}},
		{m.World.Root, []string{"worktree", "add", "-q", "--detach", linked}},
		{linked, []string{"commit", "-q", "--allow-empty", "-m", "two"}},
	} {
		if err := prepGit(m, c.dir, c.args...); err != nil {
			return err
		}
	}
	return os.MkdirAll(m.World.Root+"/.claude/agents", 0o755)
}, basetest.Installed())

// From a linked worktree the record is the shared one, and the commit is the one checked out there.
func TestPushFromALinkedWorktree(t *testing.T) {
	standIn(t)
	w, ctl, places := linkedProject.Copy(t)
	first := git(t, w, "rev-parse", "HEAD")
	linked := places["linked"]
	env := strings.Split(strings.TrimSuffix(string(w.Run(base.Cmd{Argv: []string{"env"}}).Stdout), "\n"), "\n")
	l := w
	l.Root, l.Cwd, l.FS, l.Run = linked, linked, base.OSFS(linked), base.OSRunEnv(linked, func() []string { return env })
	second := git(t, l, "rev-parse", "HEAD")
	ownTest(t, l, "mine", "pwd -P > where\n")
	if exit := Main(l, nil); exit != 0 || first == second {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	if got, want := recorded(t, w), fmt.Sprintf("%d GREEN %s\n", basetest.Start.Unix(), second); got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if _, err := os.Stat(linked + "/where"); err != nil {
		t.Error(err)
	}
}

func TestPushWhoseRecordCannotBeWritten(t *testing.T) {
	standIn(t)
	w, ctl := basetest.World(t, basetest.Installed()) // no commit is checked out
	if exit := Main(w, nil); exit != 0 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stderr(), "pre-push: refusal record not written (")
}

// lateBoom panics once, at the words for a refused push.
type lateBoom struct {
	io.Writer
	done bool
}

func (l *lateBoom) Write(p []byte) (int, error) {
	if !l.done && bytes.Contains(p, []byte(blockedWords)) {
		l.done = true
		panic("late")
	}
	return l.Writer.Write(p)
}

// A panic outside every rule is a push that is stopped and recorded, once.
func TestPushThatPanics(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	env := w.Env
	w.Env = func(name string) string {
		if name == "PREPUSH_POOL_DEPTH" {
			panic("boom")
		}
		return env(name)
	}
	ownTest(t, w, "mine", ":\n")
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	has(t, ctl.Stderr(), "panic: boom")
	has(t, ctl.Stdout(), "\npre-push: BLOCKED. ")
	wantRecord(t, w, "BLOCKED")
	standIn(t)
	w, _ = project(t)
	w.Stdout = &lateBoom{Writer: w.Stdout}
	ownTest(t, w, "bad", "exit 1\n")
	if exit := Main(w, nil); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	wantRecord(t, w, "BLOCKED")
}

// Every row reaches the function that owns its verb: each is asked with an argument that no rule takes, and
// answers in the name of that verb.
func TestEveryRowHasItsRule(t *testing.T) {
	for _, l := range []base.Layout{base.Installed, base.Distribution} {
		for _, r := range Rows(l) {
			w, ctl := basetest.World(t)
			if res := callRule(w, r.Verb, []string{"--no-such-argument"}); res.Exit != 2 {
				t.Errorf("%s: exit %d", r.Verb, res.Exit)
			}
			if said := ctl.Stderr(); !strings.HasPrefix(said, "usage: "+r.Verb) && !strings.HasPrefix(said, r.Verb+": takes no arguments") {
				t.Errorf("%s: %q", r.Verb, said)
			}
			if !slices.Contains(base.Names(), r.Verb) {
				t.Errorf("%s is no verb of the program", r.Verb)
			}
		}
	}
	w, ctl := basetest.World(t)
	if res := callRule(w, "check nothing", nil); res.Exit != 2 {
		t.Errorf("%+v", res)
	}
	has(t, ctl.Stderr(), "check nothing: a push knows no such rule")
}

func TestMainIsTheProgram(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	if exit := base.RunFunc(w, "ai-dlc-push", nil); exit != 0 {
		t.Errorf("exit %d: %s", exit, ctl.Stderr())
	}
}

// A test tree that cannot be read is never an empty one: the push stops and says what it could not read. The
// name of a directory writes no line of its own.
func TestTestsThatCannotBeRead(t *testing.T) {
	const forger = "z\n\n── forged step\n   FAIL  forged"
	at := func(w base.World, name string) string { return w.Root + "/" + testsDir + "/" + name }
	for _, c := range []struct {
		label string
		do    func(w base.World) (undo string)
		exit  int
	}{
		{"the whole directory", func(w base.World) string { os.Chmod(w.Root+"/"+testsDir, 0); return w.Root + "/" + testsDir }, 1},
		{"the directory above it", func(w base.World) string { os.Chmod(w.Root+"/tests", 0); return w.Root + "/tests" }, 1},
		{"one test", func(w base.World) string { os.Mkdir(at(w, "shut"), 0); return at(w, "shut") }, 1},
		{"one test with a name of many lines", func(w base.World) string { os.Mkdir(at(w, forger), 0); return at(w, forger) }, 1},
		{"a link that leads to itself", func(w base.World) string { os.Symlink("round", at(w, "round")); return "" }, 1},
		{"a driver that leads to itself", func(w base.World) string {
			os.Mkdir(at(w, "d"), 0o755)
			os.Symlink(driverName, at(w, "d/"+driverName))
			return ""
		}, 1},
		{"a list that leads to itself", func(w base.World) string { os.Symlink("inputs.decl", at(w, "mine/inputs.decl")); return "" }, 1},
		{"a link to nothing", func(w base.World) string { os.Symlink("nowhere", at(w, "gone")); return "" }, 0},
	} {
		standIn(t)
		w, ctl := project(t)
		ownTest(t, w, "mine", "touch ran\n")
		undo := c.do(w)
		exit := Main(w, nil)
		if undo != "" {
			os.Chmod(undo, 0o755)
		}
		_, err := os.Stat(w.Root + "/ran")
		if exit != c.exit || (err == nil) != (c.exit == 0) {
			t.Errorf("%s: exit %d, the other test ran: %v\n%s", c.label, exit, err == nil, ctl.Stdout())
		}
		if c.exit == 1 {
			has(t, step(t, ctl.Stdout(), "fixture suite"), "the tests cannot be listed: ", "\n   FAIL\n")
			hasNot(t, ctl.Stdout(), "\n── forged", "\n   FAIL  forged")
			wantRecord(t, w, "BLOCKED")
		}
	}
}

// A finding's path writes no line of its own either.
func TestAFindingWithAPathOfManyLines(t *testing.T) {
	c := standIn(t)
	c.answer["check layer-entries"] = func(w base.World, args []string) base.Result {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "R", Path: "a\n── forged", Line: 1, Text: "x"}}}
	}
	w, ctl := project(t)
	Main(w, nil)
	has(t, ctl.Stdout(), `R: "a\n── forged":1: x`+"\n")
	hasNot(t, ctl.Stdout(), "\n── forged")
}

// No room for temporary files is no verdict on any test; a directory that will not go is said, and changes
// nothing.
func TestTemporaryDirectoryThatFails(t *testing.T) {
	for _, program := range []string{"mktemp", "rm"} {
		standIn(t)
		w, ctl := project(t)
		ownTest(t, w, "mine", ":\n")
		exits := base.NewExits()
		at, err := record.PrepushRecordPath(w, w.Root)
		if err != nil {
			t.Fatal(err)
		}
		run, made, asked := w.Run, "", 0
		w.Run = func(c base.Cmd) base.Out {
			if c.Argv[0] == program {
				made = c.Argv[len(c.Argv)-1]
				asked++
				if _, err := os.Stat(at); err == nil {
					t.Errorf("%s was asked for after the record was written", program)
				}
				return base.Out{Exit: 1, Stderr: []byte("it would not\n")}
			}
			return run(c)
		}
		w = w.WithExits(exits)
		exit := Main(w, nil)
		exits.Run()
		if program == "mktemp" {
			if exit != 1 {
				t.Errorf("exit %d", exit)
			}
			has(t, ctl.Stdout(), "   FAIL  no temporary directory could be made: it would not\n")
			wantRecord(t, w, "BLOCKED")
			continue
		}
		if exit != 0 || !strings.HasPrefix(made, "/tmp/fx.") || asked != 1 {
			t.Fatalf("exit %d, %q asked for %d times", exit, made, asked)
		}
		has(t, ctl.Stderr(), "pre-push: "+made+" was not removed: it would not\n")
		os.RemoveAll(made)
	}
}

// lastWords is a push's output that asks, at each line that says how the push ended, whether the record is
// already written.
type lastWords struct {
	io.Writer
	record string
	early  *[]string
}

func (l lastWords) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("\npre-push: ")) || bytes.Contains(p, []byte(blockedWords)) {
		_, err := os.Stat(l.record)
		*l.early = append(*l.early, strconv.FormatBool(err == nil))
	}
	return l.Writer.Write(p)
}

// Whatever ends a push while it prints finds no record written, so the hook file's line is the only one.
func TestTheRecordComesAfterTheLastWord(t *testing.T) {
	for _, c := range []struct {
		kind, body string
		boom       bool
		lines      int
	}{{"GREEN", ":\n", false, 1}, {"BLOCKED", "exit 1\n", false, 2}, {"BLOCKED", "exit 1\n", true, 3}} {
		standIn(t)
		w, _ := project(t)
		if c.boom {
			w.Stdout = &lateBoom{Writer: w.Stdout}
		}
		ownTest(t, w, "mine", c.body)
		at, err := record.PrepushRecordPath(w, w.Root)
		if err != nil {
			t.Fatal(err)
		}
		var early []string
		w.Stdout = lastWords{w.Stdout, at, &early}
		Main(w, nil)
		if want := slices.Repeat([]string{"false"}, c.lines); !slices.Equal(early, want) {
			t.Errorf("%s, panic %v: the record was there at the last lines: %v, want %v", c.kind, c.boom, early, want)
		}
		wantRecord(t, w, c.kind)
	}
}

// A path of the machine's writes no line of its own either.
func TestPathsOfManyLines(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	ownTest(t, w, "mine", "exit 1\n")
	tmp, common := w.Root+"/a\nb", w.Root+"/c\nd"
	for _, d := range []string{tmp, common} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		switch {
		case c.Argv[0] == "mktemp":
			return base.Out{Stdout: []byte(tmp + "\n")}
		case c.Argv[0] == "rm":
			return base.Out{Exit: 1, Stderr: []byte("no\n── forged\n")}
		case slices.Contains(c.Argv, "--git-common-dir"):
			return base.Out{Stdout: []byte(common + "\n")}
		}
		return run(c)
	}
	Main(w, nil)
	has(t, ctl.Stderr(), "pre-push: "+strconv.Quote(tmp)+" was not removed: "+`"no\n── forged"`+"\n")
	has(t, ctl.Stdout(), "failing test(s): "+strconv.Quote(common+"/"+failuresName)+"\n")
}

// A signal while the directory is being removed ends the program, and the directory goes at the exit. The
// first removal says that it has started and then waits for something that never comes.
func TestASignalWhileTheDirectoryGoes(t *testing.T) {
	w, _ := basetest.World(t)
	started, never := w.Root+"/started", w.Root+"/never"
	for _, p := range []string{started, never} {
		if err := syscall.Mkfifo(p, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	at, remove, err := tempRoot(w)
	if err != nil {
		t.Fatal(err)
	}
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		return run(base.Cmd{Argv: []string{"sh", "-c", `echo > "$1"; read x < "$2"`, "x", started, never}})
	}
	go remove(w)
	if _, err := os.ReadFile(started); err != nil {
		t.Fatal(err)
	}
	if exit := base.EndOnSignal(w, "ai-dlc-push", 15); exit != 143 {
		t.Errorf("exit %d", exit)
	}
	if _, err := os.Stat(at); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is still there: %v", at, err)
	}
}

// A push started from another directory is judged in its root: no rule is told of the other directory.
func TestAPushStartedElsewhere(t *testing.T) {
	c := standIn(t)
	w, ctl := project(t)
	w.Cwd = t.TempDir()
	var at []string
	for _, r := range Rows(w.Layout) {
		c.answer[r.Verb] = func(w base.World, args []string) base.Result { at = append(at, w.Cwd); return base.Result{} }
	}
	ownTest(t, w, "mine", ":\n")
	ctl.SetStdin([]byte(refUpdate))
	if exit := Main(w, nil); exit != 0 || len(at) != len(Rows(w.Layout)) {
		t.Fatalf("exit %d, %d rules asked", exit, len(at))
	}
	for _, d := range at {
		if d != w.Root {
			t.Errorf("a rule stands in %s, not in %s", d, w.Root)
		}
	}
}
