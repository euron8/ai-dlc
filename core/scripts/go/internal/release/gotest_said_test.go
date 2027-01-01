package release

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// saidEvents is what go test -json prints for these events, each written as `action test text`, with - for no test. A text that opens as a
// line of go's own printer does is marked as one, as go does.
func saidEvents(lines ...string) []byte {
	var out []byte
	for _, l := range lines {
		f := strings.SplitN(l, " ", 3)
		if len(f) == 1 { // no event
			out = append(out, l+"\n"...)
			continue
		}
		e := map[string]string{"Action": f[0], "Package": "m/p"}
		if f[1] != "-" {
			e["Test"] = f[1]
		}
		if len(f) == 3 {
			e["Output"] = f[2] + "\n"
			if s := strings.TrimLeft(f[2], " "); strings.HasPrefix(s, "=== ") || strings.HasPrefix(s, "--- ") {
				e["OutputType"] = "frame"
			}
		}
		b, _ := json.Marshal(e)
		out = append(append(out, b...), '\n')
	}
	return out
}

// What go test said with -json comes out as go says it without.
func TestGoTestSaidPlain(t *testing.T) {
	t.Parallel()
	passed := []string{"start -", "run A", "output A === RUN   A", "output A     a_test.go:1: logged by A", "output A --- PASS: A (0.00s)", "pass A"}
	for _, c := range []struct {
		name  string
		lines []string
		red   bool
		want  string
	}{
		{"a package that passed", append(slices.Clone(passed), "output - printed by TestMain", "output - PASS", "output - ok  \tm/p\t0.1s", "pass -"), false, "ok  \tm/p\t0.1s\n"},
		{"one with no test file", []string{"start -", "output - ?   \tm/p\t[no test files]", "skip -"}, false, "?   \tm/p\t[no test files]\n"},
		{"a test that failed, by a subtest, beside one that passed", append(slices.Clone(passed),
			"run B", "output B === RUN   B", "output B B says", "run B/good", "output B/good     a_test.go:2: good says", "output B/good     --- PASS: B/good (0.00s)", "pass B/good",
			"run B/bad", "output B/bad bad says", "output B/bad     --- FAIL: B/bad (0.00s)", "fail B/bad", "output B --- FAIL: B (0.00s)", "fail B",
			"output - FAIL", "output - FAIL\tm/p\t0.1s", "fail -"), true,
			"--- FAIL: B (0.00s)\nB says\n    --- FAIL: B/bad (0.00s)\nbad says\nFAIL\nFAIL\tm/p\t0.1s\n"},
		{"two side by side: what each said stands together", []string{"start -", "output P P one", "output Q Q one", "output P P two", "output P --- FAIL: P (0.00s)", "fail P", "output Q --- FAIL: Q (0.00s)", "fail Q", "fail -"}, true,
			"--- FAIL: P (0.00s)\nP one\nP two\n--- FAIL: Q (0.00s)\nQ one\n"},
		{"a panic while another test ran", append(slices.Clone(passed), "run B", "output B === RUN   B", "output B panic: late", "output - FAIL\tm/p\t0.1s", "fail -"), true,
			"--- NOT ENDED: B\npanic: late\nFAIL\tm/p\t0.1s\n"},
		{"a panic after the last test had passed", append(slices.Clone(passed), "output A panic: later", "output - FAIL\tm/p\t0.1s", "fail -"), true, "panic: later\nFAIL\tm/p\t0.1s\n"},
		{"a test that ended the program and said nothing", append(slices.Clone(passed), "run P", "pause P", "run B", "output B === RUN   B", "run B/one", "output B/one === RUN   B/one", "output - FAIL\tm/p\t0.1s", "fail -"), true,
			"--- NOT ENDED: B/one\nFAIL\tm/p\t0.1s\n"},
		{"what a test that failed printed, put down to one that passed", append(slices.Clone(passed)[:3], "output A     a_test.go:1: logged by A", "output A printed by B", "output A       race.go:1", "output A         more of the log", "output A --- PASS: A (0.00s)", "pass A", "run B", "output B --- FAIL: B (0.00s)", "fail B", "fail -"), true,
			"printed by B\n      race.go:1\n--- FAIL: B (0.00s)\n"},
		{"red, and no test failed", append(slices.Clone(passed), "output - FAIL\tm/p\t0.1s", "fail -"), true, "--- PASS: A (0.00s)\n    a_test.go:1: logged by A\nFAIL\tm/p\t0.1s\n"},
		{"it does not compile", []string{"build-output - # m/p", "build-output - p.go:1:1: undefined: x", "build-fail -", "start -", "output - FAIL\tm/p [build failed]", "fail -"}, true,
			"# m/p\np.go:1:1: undefined: x\nFAIL\tm/p [build failed]\n"},
		{"words that are no event, though the package passed", []string{"warning:x", "start -", "output - ok  \tm/p\t0.1s", "pass -"}, false, "warning:x\nok  \tm/p\t0.1s\n"},
	} {
		if got := goTestRead(saidEvents(c.lines...), time.Time{}).plain(c.red, false); got != c.want {
			t.Errorf("%s:\n%s\nnot\n%s", c.name, got, c.want)
		}
	}
	if got := goTestRead(saidEvents(passed...), time.Time{}).plain(false, true); got != "=== RUN   A\n    a_test.go:1: logged by A\n--- PASS: A (0.00s)\n" {
		t.Errorf("with -v: %q", got)
	}
}

// The verb shows by itself what -v and -json ask for; go gets neither, whatever their value.
func TestGoTestHanded(t *testing.T) {
	t.Parallel()
	flags := []string{"-v", "-run=v", "--test.v=true", "-json=false", "-race", "-v=false", "-vet=off"}
	if got := strings.Join(goTestHanded(flags), " "); got != "-run=v -race -vet=off" {
		t.Error(got)
	}
}

func TestGoTestShows(t *testing.T) {
	t.Parallel()
	for flags, want := range map[string][2]bool{"": {}, "-run=v -race": {}, "-v": {false, true}, "--test.v=true": {false, true}, "-v=false": {}, "-v=F": {}, "-json": {true, false}, "-bench=.": {false, true}, "-v -json": {true, true}} {
		if events, every := goTestShows(strings.Fields(flags)); events != want[0] || every != want[1] {
			t.Errorf("%q: %v %v", flags, events, every)
		}
	}
}

// The line for a silent package names the tests that ran when it was stopped, and no other.
func TestGoTestSilentNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		lines []string
		want  string
	}{
		{"it was still being built", nil, "its test program had not started"},
		{"a subtest, and one that waits", []string{"start -", "run Done", "pass Done", "run Par", "pause Par", "run H", "run H/x", "pass H/x", "run H/y"}, "not ended: H/y; 1 more waited for their turn"},
		{"one that waited and then ran", []string{"start -", "run Par", "pause Par", "cont Par"}, "not ended: Par"},
		{"one that hangs before its parallel subtest has its turn", []string{"start -", "run H", "run H/x", "pause H/x"}, "not ended: H; 1 more waited for their turn"},
		{"the output is held", []string{"start -", "run A", "pass A", "output - PASS"}, "every test that it started had ended"},
	} {
		got := goTestRead(saidEvents(c.lines...), time.Time{}).silent("m/p", 600*time.Second)
		if !strings.HasPrefix(got, "SILENT: m/p wrote nothing for 600 seconds and was stopped; "+c.want) || strings.Count(got, "\n") != 1 {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}

// goTestSilent is the exit by which a test of the lab makes a package one that wrote nothing: it had begun its test X, which ends only by
// the QUIT of the stop.
const goTestSilent = -2

func (l *goTestLab) silent(c base.Cmd) base.Out {
	if c.Idle != 600*time.Second || c.IdleQuit <= 0 || c.Timeout != 0 || c.Alive == nil || c.Alive() {
		l.Errorf("idle %v, quit %v, timeout %v, or its Alive does not let it be stopped", c.Idle, c.IdleQuit, c.Timeout)
	}
	return base.Out{Exit: -1, Err: base.ErrIdle, Stdout: l.within()}
}

// within is what go says of a package that is stopped within its test X, whose end comes after the stop.
func (l *goTestLab) within() []byte {
	after := l.w.Now().Add(time.Second).Format(time.RFC3339Nano)
	return append(saidEvents("start -", "run X", "output X a stack"), `{"Time":"`+after+`","Action":"fail","Test":"X"}`+"\n"...)
}

// A package that is stopped for silence has failed, and the others run to their end.
func TestGoTestStopsASilentPackage(t *testing.T) {
	t.Parallel()
	l := newGoTestLab(t)
	l.step = func(int) { l.end("./a", 0); l.end("./b", goTestSilent); l.end("./c", 0) }
	got := l.run("./a", "./b", "./c")
	if got.Exit != 1 || got.Values["outcome"] != "T1" || got.Values["passed"] != "2" {
		t.Errorf("exit %d, values %v: %s", got.Exit, got.Values, l.c.Stderr())
	}
	if want := "--- NOT ENDED: X\na stack\nSILENT: ./b wrote nothing for 600 seconds and was stopped; not ended: X\n"; !strings.Contains(l.c.Stdout(), want) {
		t.Errorf("it says\n%s\nwithout\n%s", l.c.Stdout(), want)
	}
	for _, word := range []string{"-timeout=0", "-json"} { // go's own limit is off, and the output comes as it is written
		if !slices.Contains(l.argv, word) {
			t.Errorf("started without %s: %v", word, l.argv)
		}
	}
}

// It leaves no pass, though all that a pass is made of is there.
func TestGoTestSilentIsNoPass(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	for _, c := range []struct{ exit, kept int }{{goTestSilent, 0}, {0, 1}} {
		l.step = func(int) { l.end("ai-dlc/internal/a", c.exit) }
		l.run("ai-dlc/internal/a")
		if kept := len(l.records("a")); kept != c.kept {
			t.Errorf("exit %d of the lab: %d record(s), want %d: %s", c.exit, kept, c.kept, l.c.Stderr())
		}
	}
}

// The gate writes down what it took.
func TestGoGateRecordsASilentPackage(t *testing.T) {
	t.Parallel()
	l := newGoGateLab(t, "./b")
	l.step = func(int) { l.end("./b", goTestSilent) }
	got := LeadGoGate(l.w, nil)
	if all := l.kept(); got.Exit != 1 || got.Values["outcome"] != "T1" || len(all) != 1 || all[0].Exit != -1 || all[0].User != 2 {
		t.Errorf("exit %d, values %v, lines %+v: %s", got.Exit, got.Values, all, l.c.Stderr())
	}
}
