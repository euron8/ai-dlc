package record

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// snapshotChildEnv, when set, makes this test binary one call of a snapshot verb in its own process: the
// value is "update" or "rotate" and the arguments, joined by the unit separator.
const snapshotChildEnv = "AI_DLC_TEST_SNAPSHOT_CHILD"

func TestMain(m *testing.M) {
	if spec := os.Getenv(snapshotChildEnv); spec != "" {
		os.Exit(snapshotChild(strings.Split(spec, "\x1f")))
	}
	os.Exit(basetest.RunShared(m))
}

// snapshotChild runs one verb on the real World, the rules of the higher package answered as passing.
func snapshotChild(args []string) int {
	w := base.RealWorld()
	pass := func(base.World, []string) base.Result { return base.Result{} }
	base.Swap(base.Verb{Name: snapshotConservationVerb, Run: pass})
	base.Swap(base.Verb{Name: snapshotHeldVerb, Run: pass})
	base.Swap(base.Verb{Name: snapshotBudgetVerb, Run: func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"tokens": "1", "budget": "100000", "ceiling": "200000", "bytes_per_token": "4"}}
	}})
	if args[0] == "rotate" {
		return SnapshotRotate(w, args[1:]).Exit
	}
	return SnapshotUpdate(w, args[1:]).Exit
}

// snapshotStubCall is one call a stub rule received, and what it saw.
type snapshotStubCall struct {
	verb   string
	args   []string
	locked bool              // the lock directory existed during the call
	files  map[string]string // the text of every file an argument named
}

type snapshotUpdateFx struct {
	t                *testing.T
	w                base.World
	c                *basetest.Control
	dir              string
	snap, hist, lock string
	calls            []snapshotStubCall
	// What each rule answers; nil answers exit 0.
	conservation, stamps, measure, held func(w base.World, args []string) base.Result
}

func snapshotUpdateWorld(t *testing.T, opts ...basetest.Option) *snapshotUpdateFx {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return snapshotUpdateOver(t, w, c)
}

// snapshotUpdateWorldToChange is snapshotUpdateWorld for a test that then changes the repository with git itself.
func snapshotUpdateWorldToChange(t *testing.T, why basetest.WhyChange) *snapshotUpdateFx {
	t.Helper()
	w, c := basetest.WorldToChange(t, why)
	return snapshotUpdateOver(t, w, c)
}

func snapshotUpdateOver(t *testing.T, w base.World, c *basetest.Control) *snapshotUpdateFx {
	t.Helper()
	c.SetEnv(SnapshotLockTenthsEnv, "2")
	if err := os.MkdirAll(OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &snapshotUpdateFx{t: t, w: w, c: c, dir: OutputDir(w), snap: SnapshotPath(w), hist: SnapshotHistoryPath(w), lock: SnapshotLock(w).Dir}
	f.measure = snapshotStubMeasure("10", "100", "200", "4")
	stub := func(verb string, pick func(args []string) func(base.World, []string) base.Result) {
		basetest.Stub(t, verb, func(w base.World, args []string) base.Result {
			call := snapshotStubCall{verb: verb, args: args, files: map[string]string{}}
			_, err := os.Lstat(f.lock)
			call.locked = err == nil
			for _, a := range args {
				if b, err := os.ReadFile(a); err == nil && filepath.IsAbs(a) {
					call.files[a] = string(b)
				}
			}
			f.calls = append(f.calls, call)
			if run := pick(args); run != nil {
				return run(w, args)
			}
			return base.Result{}
		})
	}
	stub(snapshotConservationVerb, func([]string) func(base.World, []string) base.Result { return f.conservation })
	stub(snapshotHeldVerb, func([]string) func(base.World, []string) base.Result { return f.held })
	stub(snapshotBudgetVerb, func(args []string) func(base.World, []string) base.Result {
		if len(args) > 0 && args[0] == "--measure" {
			return f.measure
		}
		return f.stamps
	})
	return f
}

func snapshotStubMeasure(tokens, budget, ceiling, bpt string) func(base.World, []string) base.Result {
	return func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"tokens": tokens, "budget": budget, "ceiling": ceiling, "bytes_per_token": bpt}}
	}
}

// snapshotStubSays answers an exit after printing a line on standard error.
func snapshotStubSays(exit int, line string) func(base.World, []string) base.Result {
	return func(w base.World, _ []string) base.Result {
		fmt.Fprintln(w.Stderr, line)
		return base.Result{Exit: exit}
	}
}

func (f *snapshotUpdateFx) put(path, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *snapshotUpdateFx) get(path string) string {
	f.t.Helper()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "<absent>"
	}
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

// names is every name in the snapshot's directory.
func (f *snapshotUpdateFx) names(dir string) string {
	f.t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		f.t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// calledVerbs is the rules called since the last look, each as its verb and first argument.
func (f *snapshotUpdateFx) calledVerbs() string {
	var out []string
	for _, c := range f.calls {
		first := ""
		if len(c.args) > 0 {
			first = " " + c.args[0]
		}
		out = append(out, c.verb+first)
	}
	f.calls = nil
	return strings.Join(out, "; ")
}

// run runs the verb and checks its exit, that no lock is left and that no file of the call is left.
func (f *snapshotUpdateFx) run(exit int, args ...string) (res base.Result, stdout, stderr string) {
	f.t.Helper()
	o, e := len(f.c.Stdout()), len(f.c.Stderr())
	res = SnapshotUpdate(f.w, args)
	stdout, stderr = f.c.Stdout()[o:], f.c.Stderr()[e:]
	if res.Exit != exit {
		f.t.Fatalf("%q: exit %d, want %d; stdout %q stderr %q", args, res.Exit, exit, stdout, stderr)
	}
	for _, n := range strings.Fields(f.names(f.dir)) {
		if n != SnapshotName && n != SnapshotHistoryName && n != StepChangesName && !strings.HasSuffix(n, ".break") {
			f.t.Errorf("%q: %s is left beside the snapshot", args, n)
		}
	}
	return res, stdout, stderr
}

// refused runs the verb expecting a refusal: the exit, the word, a piece of stderr, and no file changed.
func (f *snapshotUpdateFx) refused(exit int, word, want string, args ...string) string {
	f.t.Helper()
	before := f.get(f.snap) + "\x00" + f.get(f.hist)
	res, stdout, stderr := f.run(exit, args...)
	if got := res.Values[SnapshotRefusedKey]; got != word {
		f.t.Errorf("%q: refused word %q, want %q", args, got, word)
	}
	if !strings.Contains(stderr, want) || stdout != "" {
		f.t.Errorf("%q: stderr %q, want %q; stdout %q", args, stderr, want, stdout)
	}
	if f.get(f.snap)+"\x00"+f.get(f.hist) != before {
		f.t.Errorf("%q: a refusal changed the snapshot or the history", args)
	}
	return stderr
}

func TestSnapshotUpdateWritesAndAsks(t *testing.T) {
	f := snapshotUpdateWorld(t)
	_, out, _ := f.run(0, "--init", "plan.md", "4")
	skeleton := string(snapshotText(snapshotSkeleton("plan.md", "4")))
	if f.get(f.snap) != skeleton || !strings.Contains(out, "1 op(s) written to "+f.snap+" (stamp check passed on 33 added line(s))") {
		t.Fatalf("init: %q\n%s", out, f.get(f.snap))
	}
	if got := f.calledVerbs(); got != snapshotBudgetVerb+" --stamps; "+snapshotBudgetVerb+" --measure" {
		t.Errorf("init asked: %s", got)
	}
	f.held = func(w base.World, _ []string) base.Result {
		fmt.Fprintln(w.Stdout, "held: none")
		return base.Result{}
	}
	_, out, errOut := f.run(0, "--activity", "2026-01-02T03:04Z did it", "--open-item", "a thing")
	want := snapshotTestEdit(t, snapshotTestEdit(t, skeleton, "## Recent Activity\n", "## Recent Activity\n- 2026-01-02T03:04Z did it\n"), "## Open Items\n", "## Open Items\n- a thing\n")
	if f.get(f.snap) != want || errOut != "" {
		t.Errorf("snapshot %q stderr %q", f.get(f.snap), errOut)
	}
	if out != "snapshot update: 2 op(s) written to "+f.snap+" (stamp check passed on 2 added line(s))\nheld: none\n" {
		t.Errorf("stdout %q", out)
	}
	if len(f.calls) != 3 {
		t.Fatalf("calls %+v", f.calls)
	}
	stamps, measure, held := f.calls[0], f.calls[1], f.calls[2]
	cand, pay := filepath.Join(f.dir, snapshotCandidateStem+fmt.Sprint(f.w.Pid)), filepath.Join(f.dir, snapshotPayloadStem+fmt.Sprint(f.w.Pid))
	if strings.Join(stamps.args, " ") != "--stamps "+cand+" --payload "+pay || !stamps.locked {
		t.Errorf("the stamp call: %+v", stamps)
	}
	if stamps.files[cand] != want || stamps.files[pay] != "- 2026-01-02T03:04Z did it\n- a thing\n" {
		t.Errorf("candidate %q payload %q", stamps.files[cand], stamps.files[pay])
	}
	if strings.Join(measure.args, " ") != "--measure "+cand || !measure.locked {
		t.Errorf("the measure call: %+v", measure)
	}
	if held.verb != snapshotHeldVerb || strings.Join(held.args, " ") != "--snapshot "+f.snap || held.locked || held.files[f.snap] != want {
		t.Errorf("the held-stories call: %+v", held)
	}
	f.calls = nil
	// A write that does not grow the file is not measured; without --activity the held-stories rule is not run.
	f.run(0, "--close-item", "a thing")
	if got := f.calledVerbs(); got != snapshotBudgetVerb+" --stamps" {
		t.Errorf("a close asked: %s", got)
	}
	if f.get(f.hist) != "<absent>" {
		t.Error("a history file appeared though nothing moved")
	}
	st, err := os.Stat(f.snap)
	if err != nil || st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v %v", st.Mode(), err)
	}
	if err := os.Chmod(f.snap, 0o600); err != nil {
		t.Fatal(err)
	}
	f.run(0, "--open-item", "another")
	if st, _ := os.Stat(f.snap); st.Mode().Perm() != 0o600 {
		t.Errorf("the snapshot's mode is not kept: %v", st.Mode())
	}
}

func TestSnapshotUpdateRules(t *testing.T) {
	longOpen := "- fix the alpha widget"
	t.Run("stamp refuses", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.stamps = snapshotStubSays(1, "ERROR stamp in the future")
		got := f.refused(1, SnapshotRefusedStamp, "REFUSED by the stamp check", "--activity", "x", "--move-to-history", "Open Items", "alpha")
		if !strings.Contains(got, "ERROR stamp in the future") {
			t.Errorf("the rule's own line is missing: %q", got)
		}
		if v := f.calledVerbs(); strings.Contains(v, snapshotHeldVerb) || strings.Contains(v, "--measure") {
			t.Errorf("asked after the refusal: %s", v)
		}
	})
	t.Run("stamp cannot run", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.stamps = snapshotStubSays(2, "no calibration")
		f.refused(2, "", "the stamp check could not run (exit 2)", "--activity", "x")
	})
	t.Run("stamp not built", func(t *testing.T) {
		w, c := basetest.World(t)
		f := &snapshotUpdateFx{t: t, w: w, c: c, dir: OutputDir(w), snap: SnapshotPath(w), hist: SnapshotHistoryPath(w)}
		f.put(f.snap, snapshotTestDoc)
		f.refused(2, "", "not built", "--activity", "x")
	})
	t.Run("conservation", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		// Nothing substantive lost: not asked.
		f.run(0, "--line-delete", "Open Questions", "why", "--open-item", "x")
		if v := f.calledVerbs(); strings.Contains(v, snapshotConservationVerb) {
			t.Errorf("asked with nothing lost: %s", v)
		}
		f.conservation = snapshotStubSays(1, "ERROR 1 line destroyed")
		got := f.refused(1, SnapshotRefusedConservation, "REFUSED by the conservation check", "--close-item", "alpha")
		if !strings.Contains(got, "ERROR 1 line destroyed") {
			t.Errorf("the rule's own line is missing: %q", got)
		}
		call := f.calls[0]
		cand, extra := filepath.Join(f.dir, snapshotCandidateStem+fmt.Sprint(f.w.Pid)), filepath.Join(f.dir, snapshotExemptStem+fmt.Sprint(f.w.Pid))
		if call.verb != snapshotConservationVerb || !call.locked || strings.Join(call.args, " ") != "--snapshot "+OutputName+"/"+SnapshotName+" --candidate "+cand+" --extra "+extra {
			t.Errorf("the conservation call: %+v", call)
		}
		if strings.Contains(call.files[cand], longOpen) || call.files[extra] != "" {
			t.Errorf("candidate %q extra %q", call.files[cand], call.files[extra])
		}
		// It cannot judge: the write lands, and one line says so.
		f.calls = nil
		f.conservation = snapshotStubSays(2, "git is not here")
		_, _, errOut := f.run(0, "--close-item", "alpha")
		if strings.Contains(f.get(f.snap), longOpen) || !strings.Contains(errOut, "git is not here") || strings.Count(errOut, "NOT JUDGED by the conservation check (exit 2)") != 1 {
			t.Errorf("stderr %q", errOut)
		}
		// A SKIP is a pass, with no line.
		f.conservation = func(base.World, []string) base.Result {
			return base.Result{Status: "SKIP", Reason: "no baseline"}
		}
		if _, _, errOut = f.run(0, "--line-delete", "Recent Activity", "older thing"); errOut != "" {
			t.Errorf("stderr after a SKIP: %q", errOut)
		}
	})
	t.Run("the step-entry write lists its replaced line", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.run(0, "--set", "current_step_file", "a-much-longer-step.md", "Pipeline Position", "--move-to-history", "Open Items", "alpha")
		call := f.calls[0]
		extra := call.files[call.args[len(call.args)-1]]
		if call.verb != snapshotConservationVerb || !strings.Contains(extra, "\n"+longOpen+"\n") || !strings.HasSuffix(extra, "\n- current_step_file: sprint.md\n") {
			t.Errorf("extra %q", extra)
		}
		if !strings.Contains(f.get(f.snap), "- current_step_file: a-much-longer-step.md\n- branch: main\n") {
			t.Errorf("snapshot %q", f.get(f.snap))
		}
	})
	t.Run("a snapshot outside the root is not asked about", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		out := filepath.Join(t.TempDir(), "s.md")
		f.put(out, snapshotTestDoc)
		res := SnapshotUpdate(f.w, []string{"--snapshot", out, "--close-item", "alpha"})
		if v := f.calledVerbs(); res.Exit != 0 || strings.Contains(v, snapshotConservationVerb) {
			t.Errorf("exit %d, asked %s", res.Exit, v)
		}
	})
	t.Run("a named snapshot is the file the system resolves", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		tmp := t.TempDir()
		real, beside := filepath.Join(tmp, "far", "s.md"), filepath.Join(tmp, "s.md")
		f.put(real, snapshotTestDoc)
		f.put(beside, snapshotTestDoc)
		if err := os.MkdirAll(filepath.Join(tmp, "far", "deep"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(tmp, "far", "deep"), filepath.Join(tmp, "lnk")); err != nil {
			t.Fatal(err)
		}
		res := SnapshotUpdate(f.w, []string{"--snapshot", tmp + "/lnk/../s.md", "--close-item", "alpha"})
		if res.Exit != 0 || f.get(real) == snapshotTestDoc || f.get(beside) != snapshotTestDoc {
			t.Errorf("through the link: exit %d; the file the link leads to changed: %v; the one beside it changed: %v",
				res.Exit, f.get(real) != snapshotTestDoc, f.get(beside) != snapshotTestDoc)
		}
		// A snapshot that is itself a link is replaced by the new file, as the shell's move over it
		// does; what the link led to is left as it was.
		target := filepath.Join(tmp, "far", "target.md")
		f.put(target, snapshotTestDoc)
		if err := os.Symlink(target, filepath.Join(tmp, "far", "sl.md")); err != nil {
			t.Fatal(err)
		}
		res = SnapshotUpdate(f.w, []string{"--snapshot", tmp + "/lnk/../sl.md", "--close-item", "alpha"})
		if st, err := os.Lstat(filepath.Join(tmp, "far", "sl.md")); res.Exit != 0 || err != nil || st.Mode()&os.ModeSymlink != 0 || f.get(target) != snapshotTestDoc {
			t.Errorf("a snapshot that is a link: exit %d, %v; what it led to changed: %v", res.Exit, err, f.get(target) != snapshotTestDoc)
		}
		res = SnapshotUpdate(f.w, []string{"--snapshot", tmp + "/nope/../s.md", "--close-item", "beta"})
		if res.Exit == 0 || f.get(beside) != snapshotTestDoc {
			t.Errorf("a path that does not resolve: exit %d; the file it is as text changed: %v", res.Exit, f.get(beside) != snapshotTestDoc)
		}
	})
	t.Run("measure", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.measure = snapshotStubSays(2, "no calibration row")
		f.refused(2, "", "the budget measure could not run: no calibration row", "--activity", "x")
		for _, v := range []map[string]string{nil, {"tokens": "1", "budget": "1", "ceiling": "1"}, {"tokens": "1.5", "budget": "1", "ceiling": "1", "bytes_per_token": "4"}, {"tokens": "1", "budget": "1", "ceiling": "1", "bytes_per_token": "0"}} {
			v := v
			f.measure = func(base.World, []string) base.Result { return base.Result{Values: v} }
			f.refused(2, "", "unreadable figure", "--activity", "x")
		}
	})
	t.Run("budget", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		bare := snapshotTestEdit(t, snapshotTestDoc, "- 2026-01-02T03:04Z did a thing\n  with a second line\n- 2026-01-01T00:00Z older thing\n", "")
		f.put(f.snap, bare)
		f.measure = snapshotStubMeasure("1000", "1", "2", "4")
		// Nothing may move: refused, and the history is not touched.
		f.refused(1, SnapshotRefusedBudget, "REFUSED by the budget: the candidate is 1000 tok, past the 2 tok ceiling", "--activity", "2026-02-03T04:05Z new")
		// The same over-budget file can still be trimmed: a write that does not grow is not measured.
		f.run(0, "--close-item", "alpha")
		// Old entries may move: they go to the history and the write lands.
		f.put(f.snap, snapshotTestDoc)
		_, out, _ := f.run(0, "--activity", "2026-02-03T04:05Z new")
		snap, hist := f.get(f.snap), f.get(f.hist)
		if strings.Contains(snap, "did a thing") || strings.Contains(snap, "older thing") || !strings.Contains(snap, "## Recent Activity\n- 2026-02-03T04:05Z new\n\n## Open Items") {
			t.Errorf("snapshot %q", snap)
		}
		now := basetest.Start.UTC().Format("2006-01-02T15:04:05Z")
		if hist != snapshotHistoryHead+"## [MOVED "+now+" from pipeline-snapshot.md -- Recent Activity via snapshot-update budget]\n\n- 2026-01-02T03:04Z did a thing\n  with a second line\n- 2026-01-01T00:00Z older thing\n\n" {
			t.Errorf("history %q", hist)
		}
		if strings.Count(out, "moved to history (budget): Recent Activity: - 2026-01-0") != 2 || !strings.Contains(out, "2 entr(ies) moved to history by the budget") {
			t.Errorf("stdout %q", out)
		}
		// Moved, yet still over the ceiling and larger than before: refused, the history as it was.
		f.put(f.snap, snapshotTestDoc)
		f.refused(1, SnapshotRefusedBudget, "REFUSED by the budget", "--activity", "2026-02-03T04:05Z "+strings.Repeat("long ", 40))
	})
	t.Run("held-stories", func(t *testing.T) {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.held = snapshotStubSays(1, "ERROR story 2 is held")
		_, out, _ := f.run(0, "--activity", "one")
		if !strings.Contains(out, "ERROR story 2 is held\n") || !strings.Contains(out, "the snapshot WAS written; do not re-run this call") || !strings.Contains(f.get(f.snap), "- one\n") {
			t.Errorf("stdout %q", out)
		}
		f.held = snapshotStubSays(2, "cannot read")
		_, out, _ = f.run(0, "--activity", "two")
		if !strings.Contains(out, "held-stories NOT EVALUATED (exit 2):\ncannot read\n") || strings.Contains(out, "WAS written") || !strings.Contains(f.get(f.snap), "- two\n- one\n") {
			t.Errorf("stdout %q", out)
		}
		f.calls = nil
		f.run(0, "--open-item", "three")
		if v := f.calledVerbs(); strings.Contains(v, snapshotHeldVerb) {
			t.Errorf("run without --activity: %s", v)
		}
	})
}

func TestSnapshotUpdateLock(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	const other = 4242
	f.c.SetAlive(other, basetest.Start)
	f.put(filepath.Join(f.lock, "pid"), fmt.Sprintf("%d\n%d\n", other, basetest.Start.Unix()))
	before := f.get(f.snap)
	res := SnapshotUpdate(f.w, []string{"--activity", "x"})
	if res.Exit != 2 || res.Values[SnapshotRefusedKey] != SnapshotRefusedLock || f.get(f.snap) != before || !strings.Contains(f.c.Stderr(), "LOCK TIMEOUT") {
		t.Errorf("a live holder: %+v stderr %q", res, f.c.Stderr())
	}
	if _, err := os.Stat(f.lock); err != nil || len(f.calls) != 0 {
		t.Errorf("the live holder's lock is gone (%v), or a rule was asked (%d)", err, len(f.calls))
	}
	if got := f.names(f.dir); strings.Contains(got, "candidate") || strings.Contains(got, "payload") {
		t.Errorf("a file of the call is left: %s", got)
	}
	// The holder died: its lock is broken and the write lands.
	f.c.SetDead(other)
	if res := SnapshotUpdate(f.w, []string{"--activity", "x"}); res.Exit != 0 || !strings.Contains(f.get(f.snap), "## Recent Activity\n- x\n") {
		t.Errorf("a dead holder: %+v stderr %q", res, f.c.Stderr())
	}
	if _, err := os.Lstat(f.lock); err == nil {
		t.Error("the lock is left after the write")
	}
	// A rule that asks for the snapshot lock while the writer holds it is told at once.
	var lockErr error
	f.stamps = func(w base.World, _ []string) base.Result {
		unlock, err := w.Lock(SnapshotLock(w))
		if err == nil {
			unlock()
		}
		lockErr = err
		return base.Result{}
	}
	f.run(0, "--open-item", "y")
	if lockErr == nil || !strings.Contains(lockErr.Error(), "already holds it") {
		t.Errorf("a second take of the lock: %v", lockErr)
	}
	// No state directory: nothing is locked or made.
	g := snapshotUpdateWorld(t)
	if err := os.Remove(g.dir); err != nil {
		t.Fatal(err)
	}
	if res := SnapshotUpdate(g.w, []string{"--init", "s.md", "1"}); res.Exit != 2 || !strings.Contains(g.c.Stderr(), "cannot enter") {
		t.Errorf("no directory: %+v %q", res, g.c.Stderr())
	}
	if _, err := os.Lstat(g.dir); err == nil {
		t.Error("the state directory was made")
	}
}

// A signal that comes while a rule is being asked: the call's exit function removes the files the call
// keeps beside the snapshot, the lock goes after it, and the call, which is not stopped by the signal,
// writes nothing more.
func TestSnapshotUpdateEndedBySignal(t *testing.T) {
	args := []string{"--activity", "mine", "--move-to-history", "Open Items", "alpha"}
	// The third call moves nothing to the history, so the write it is kept from is the snapshot's own.
	for _, k := range []struct {
		at   string
		args []string
	}{{snapshotConservationVerb, args}, {snapshotBudgetVerb, args}, {snapshotBudgetVerb, args[:2]}} {
		at, args := k.at, k.args
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		asked := 0
		end := func(base.World, []string) base.Result {
			asked++
			held := f.names(f.dir)
			if !strings.Contains(held, ".candidate.") || !strings.Contains(held, ".lock") {
				t.Errorf("%s: before the signal the directory holds %s", at, held)
			}
			if at == snapshotConservationVerb && !strings.Contains(held, ".exempt.") || at == snapshotBudgetVerb && !strings.Contains(held, ".payload.") {
				t.Errorf("%s: before the signal the directory holds %s", at, held)
			}
			if exit := base.EndOnSignal(f.w, "test", 15); exit != 143 {
				t.Errorf("%s: the signal's exit is %d", at, exit)
			}
			if left := f.names(f.dir); left != SnapshotName {
				t.Errorf("%s: after the exit function the directory holds %s", at, left)
			}
			return base.Result{}
		}
		if at == snapshotConservationVerb {
			f.conservation = end
		} else {
			f.stamps = end
		}
		_, stdout, stderr := f.run(2, args...)
		// No file of the call is written again: after the conservation rule the next one is never asked.
		if got := f.calledVerbs(); at == snapshotConservationVerb && got != at+" --snapshot" {
			t.Errorf("%s: rules asked: %s", at, got)
		}
		if asked != 1 || stdout != "" || !strings.Contains(stderr, errSnapshotEnded.Error()) || !strings.Contains(stderr, "nothing written") {
			t.Errorf("%s: asked %d times, stdout %q stderr %q", at, asked, stdout, stderr)
		}
		if f.get(f.snap) != snapshotTestDoc || f.get(f.hist) != "<absent>" {
			t.Errorf("%s: written after the signal: snapshot %q history %q", at, f.get(f.snap), f.get(f.hist))
		}
	}
	// A signal that comes the moment the lock is held, before any file of the call exists: the lock goes, and
	// the call still writes nothing, because its exit function was given before the lock was asked for.
	g := snapshotUpdateWorld(t)
	g.put(g.snap, snapshotTestDoc)
	lock := g.w.Lock
	g.w.Lock = func(l base.LockSpec) (func(), error) {
		unlock, err := lock(l)
		if exit := base.EndOnSignal(g.w, "test", 15); err != nil || exit != 143 {
			t.Errorf("the lock: %v; the signal's exit: %d", err, exit)
		}
		if left := g.names(g.dir); left != SnapshotName {
			t.Errorf("after a signal at the lock the directory holds %s", left)
		}
		return unlock, err
	}
	if _, _, stderr := g.run(2, args...); !strings.Contains(stderr, errSnapshotEnded.Error()) || g.calledVerbs() != "" {
		t.Errorf("a signal at the lock: stderr %q", stderr)
	}
	if g.get(g.snap) != snapshotTestDoc || g.get(g.hist) != "<absent>" {
		t.Errorf("written after a signal at the lock: snapshot %q history %q", g.get(g.snap), g.get(g.hist))
	}
	// The same call with no signal writes both files and leaves nothing beside them.
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	f.run(0, args...)
	if !strings.Contains(f.get(f.snap), "## Recent Activity\n- mine\n") || !strings.Contains(f.get(f.hist), "- fix the alpha widget\n") {
		t.Errorf("with no signal: snapshot %q history %q", f.get(f.snap), f.get(f.hist))
	}
}

func TestSnapshotUpdateUnlockedWriter(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	edits := 0
	limit := 1
	f.stamps = func(w base.World, args []string) base.Result {
		fmt.Fprintf(w.Stderr, "WARN %s: Recent Activity is near its budget\n", filepath.Base(args[1]))
		if edits < limit {
			edits++
			f.put(f.snap, f.get(f.snap)+fmt.Sprintf("- foreign edit %d\n", edits))
		}
		return base.Result{}
	}
	_, _, errOut := f.run(0, "--activity", "mine", "--move-to-history", "Open Items", "alpha")
	snap := f.get(f.snap)
	if !strings.HasSuffix(snap, "- foreign edit 1\n") || !strings.Contains(snap, "## Recent Activity\n- mine\n") || strings.Count(snap, "- mine\n") != 1 {
		t.Errorf("snapshot %q", snap)
	}
	if got := f.get(f.hist); strings.Count(got, "- fix the alpha widget\n") != 1 || strings.Count(got, "[MOVED ") != 1 {
		t.Errorf("history %q", got)
	}
	if errOut != "WARN "+SnapshotName+": Recent Activity is near its budget\n" {
		t.Errorf("the WARN line once, naming the snapshot: %q", errOut)
	}
	if n := strings.Count(f.calledVerbs(), "--stamps"); n != 2 {
		t.Errorf("%d attempts", n)
	}
	// A writer that edits under every attempt: exit 2 after three, its edits kept, nothing of ours written.
	edits, limit = 0, 99
	f.put(f.snap, snapshotTestDoc)
	histBefore := f.get(f.hist)
	res, _, errOut := f.run(2, "--activity", "mine again", "--move-to-history", "Open Items", "beta")
	if res.Values[SnapshotRefusedKey] != "" || !strings.Contains(errOut, "changed under every one of 3 attempts") {
		t.Errorf("%+v %q", res, errOut)
	}
	if got := f.get(f.snap); got != snapshotTestDoc+"- foreign edit 1\n- foreign edit 2\n- foreign edit 3\n" || f.get(f.hist) != histBefore || edits != 3 {
		t.Errorf("after three attempts (%d edits): %q", edits, got)
	}
}

// snapshotFailFS is the World's file system with chosen writes failing.
type snapshotFailFS struct {
	base.FS
	fail func(path string) bool
}

func (s snapshotFailFS) WriteFile(p string, b []byte, mode uint32) error {
	if s.fail(p) {
		return errors.New("injected write failure")
	}
	return s.FS.WriteFile(p, b, mode)
}

func (s snapshotFailFS) Append(p string, b []byte, mode uint32) error {
	if s.fail(p) {
		return errors.New("injected append failure")
	}
	return s.FS.Append(p, b, mode)
}

func TestSnapshotUpdateHistory(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	now := basetest.Start.UTC().Format("2006-01-02T15:04:05Z")
	block := func(section, op, body string) string {
		return "## [MOVED " + now + " from pipeline-snapshot.md -- " + section + " via snapshot-update --" + op + "]\n\n" + body + "\n\n"
	}
	alpha := block("Open Items", "move-to-history", "- fix the alpha widget")
	// The snapshot's write fails after the history's: a duplicate later, never a loss.
	real := f.w.FS
	f.w.FS = snapshotFailFS{real, func(p string) bool { return p == f.snap }}
	f.refusedButHistory(t, alpha)
	f.w.FS = real
	f.run(0, "--move-to-history", "Open Items", "alpha")
	if got := f.get(f.hist); got != snapshotHistoryHead+alpha+alpha {
		t.Errorf("history after the re-run %q", got)
	}
	if strings.Contains(f.get(f.snap), "alpha") {
		t.Error("the moved line is still in the snapshot")
	}
	// A history whose last line has no newline: the block starts on its own line.
	f.put(f.hist, "# H\nlast line")
	f.run(0, "--section-move-to-history", "Open Questions")
	if got := f.get(f.hist); got != "# H\nlast line\n"+block("Open Questions", "section-move-to-history", "## Open Questions\n- why\n") {
		t.Errorf("history %q", got)
	}
	// The history's append fails: nothing is written at all.
	f.w.FS = snapshotFailFS{real, func(p string) bool { return p == f.hist }}
	f.refused(2, "", "cannot append to", "--move-to-history", "Open Items", "beta")
}

// refusedButHistory runs a move whose snapshot write fails: exit 2, the history holds the block, the
// snapshot is as it was.
func (f *snapshotUpdateFx) refusedButHistory(t *testing.T, block string) {
	t.Helper()
	before := f.get(f.snap)
	_, _, errOut := f.run(2, "--move-to-history", "Open Items", "alpha")
	if f.get(f.snap) != before || f.get(f.hist) != snapshotHistoryHead+block || !strings.Contains(errOut, "cannot write "+f.snap) || !strings.Contains(errOut, "already holds the lines this call moved") || strings.Contains(errOut, "nothing written") {
		t.Errorf("history %q stderr %q", f.get(f.hist), errOut)
	}
}

func TestSnapshotUpdateInitAndAbsent(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.refused(2, "", "no snapshot at "+f.snap, "--activity", "x")
	if f.get(f.snap) != "<absent>" || len(f.calls) != 0 {
		t.Error("an absent snapshot was made, or a rule asked")
	}
	f.put(f.snap, "")
	f.refused(2, "", "no section for it", "--activity", "x")
	f.run(0, "--init", "s.md", "1", "--activity", "started")
	if !strings.Contains(f.get(f.snap), "## Recent Activity\n- started\n") {
		t.Errorf("init on an empty file: %q", f.get(f.snap))
	}
	f.refused(2, "", "--init: the snapshot is not empty", "--init", "s.md", "1")
	f.refused(2, "", "--init must be the first op", "--activity", "x", "--init", "s.md", "1")
	if os.Getuid() != 0 {
		if err := os.Chmod(f.snap, 0); err != nil {
			t.Fatal(err)
		}
		res := SnapshotUpdate(f.w, []string{"--activity", "x"})
		if res.Exit != 2 || !strings.Contains(f.c.Stderr(), "cannot read "+f.snap) {
			t.Errorf("an unreadable snapshot: %+v", res)
		}
		if _, err := os.Lstat(f.lock); err == nil {
			t.Error("the lock is left")
		}
		os.Chmod(f.snap, 0o644)
	}
	if err := os.Remove(f.snap); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(f.snap, 0o755); err != nil {
		t.Fatal(err)
	}
	if res := SnapshotUpdate(f.w, []string{"--activity", "x"}); res.Exit != 2 || !strings.Contains(f.c.Stderr(), "no snapshot at") {
		t.Errorf("a directory where the snapshot belongs: %+v", res)
	}
}

func TestSnapshotUpdateWhichTree(t *testing.T) {
	// From a subdirectory, a relative --snapshot: the file, its lock and its history are beside it.
	f := snapshotUpdateWorld(t, basetest.In("work/deep"))
	f.put(f.snap, snapshotTestDoc)
	other := filepath.Join(f.w.Root, "work", "other")
	f.put(filepath.Join(other, "s.md"), snapshotTestDoc)
	var lockAt string
	f.stamps = func(base.World, []string) base.Result {
		if _, err := os.Lstat(filepath.Join(other, snapshotLockName)); err == nil {
			lockAt = other
		}
		return base.Result{}
	}
	res := SnapshotUpdate(f.w, []string{"--snapshot", "../other/s.md", "--move-to-history", "Open Items", "alpha"})
	if res.Exit != 0 || lockAt != other {
		t.Fatalf("exit %d, lock beside the named snapshot: %q; stderr %q", res.Exit, lockAt, f.c.Stderr())
	}
	if got := f.names(other); got != SnapshotHistoryName+" s.md" {
		t.Errorf("beside the named snapshot: %s", got)
	}
	if strings.Contains(f.get(filepath.Join(other, "s.md")), "alpha") || f.get(f.snap) != snapshotTestDoc || f.get(f.hist) != "<absent>" {
		t.Error("the root's own snapshot or history was touched, or the named one was not")
	}
	if c := f.calls[0]; c.verb != snapshotConservationVerb || c.args[1] != "work/other/s.md" || filepath.Dir(c.args[3]) != other {
		t.Errorf("the conservation call: %+v", c.args)
	}
	// With no --snapshot the root's own is written, from any directory, in both layouts.
	f.run(0, "--close-item", "beta widget")
	if strings.Contains(f.get(f.snap), "beta") {
		t.Error("the root's snapshot was not written from a subdirectory")
	}
	g := snapshotUpdateWorld(t, basetest.Installed())
	g.run(0, "--init", "s.md", "2")
	if g.get(SnapshotPath(g.w)) == "<absent>" || g.w.Root == f.w.Root || f.get(f.snap) == g.get(g.snap) {
		t.Error("the installed layout's snapshot")
	}
}

func TestSnapshotUpdateGatePassed(t *testing.T) {
	f := snapshotUpdateWorldToChange(t, basetest.BetweenRuns)
	f.run(0, "--init", "sprint.md", "3")
	args := []string{"--gate-passed", "gate-2", "n-1", "2026-01-02T03:04:05Z", "build.md"}
	f.run(0, args...)
	snap := f.get(f.snap)
	for _, want := range []string{"- current_step_file: build.md\n", "- last_gate_passed: gate-2 (2026-01-02T03:04:05Z)\n", "- branch: main\n", "## Recent Activity\n- 2026-01-02T03:04Z gate gate-2 passed (nonce n-1)\n"} {
		if !strings.Contains(snap, want) {
			t.Errorf("missing %q in\n%s", want, snap)
		}
	}
	if !SnapshotGateRecorded(SnapshotParse([]byte(snap)), "gate-2", "2026-01-02T03:04:05Z", "n-1") {
		t.Error("the gate is not read as recorded")
	}
	if v := f.calledVerbs(); strings.Contains(v, snapshotHeldVerb) {
		t.Errorf("the gate op ran the held-stories rule: %s", v)
	}
	// Detached: no branch is written, the one recorded stays.
	for _, argv := range [][]string{
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "x"},
		{"checkout", "-q", "--detach"},
	} {
		if out := base.Git(f.w, f.w.Root, argv...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", argv, out.Err, out.Stderr)
		}
	}
	f.run(0, "--set", "branch", "topic", "--gate-passed", "gate-3", "n-2", "2026-01-02T04:04:05Z", "retro.md")
	if snap = f.get(f.snap); !strings.Contains(snap, "- branch: topic\n") || !strings.Contains(snap, "- current_step_file: retro.md\n") {
		t.Errorf("detached:\n%s", snap)
	}
}

func TestSnapshotUpdateUsage(t *testing.T) {
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	_, out, _ := f.run(0, "--help")
	if !strings.HasPrefix(out, "usage: snapshot update [--snapshot <path>] <op> [<op> ...]") || strings.Count(out, "\n  --") != 21 {
		t.Errorf("--help: %q", out)
	}
	_, out, _ = f.run(0, "--help", "row-add")
	if !strings.HasPrefix(out, "  --row-add <c1 | c2 | ...>") || strings.Count(out, "\n") != 6 {
		t.Errorf("--help row-add: %q", out)
	}
	got := f.refused(2, "", "REFUSED: unknown argument '--frobnicate'; the ops are: --activity", "--frobnicate")
	if !strings.HasSuffix(got, "snapshot update: nothing written.\n") || strings.Contains(got, "usage of") {
		t.Errorf("an unknown op: %q", got)
	}
	got = f.refused(2, "", "REFUSED: --row-status: 'done' is not in-flight, delivered-reachable or stopped", "--row-status", "ada", "done")
	if !strings.Contains(got, "usage of --row-status:\n  --row-status <agent> <status>") {
		t.Errorf("a refused op prints its usage: %q", got)
	}
	f.refused(2, "", "--help: no op 'nope'", "--help", "nope")
	f.refused(2, "", "no op given", "--snapshot", f.snap)
	f.refused(2, "", "is not a readable, non-empty file", "--open-item-file", filepath.Join(f.dir, "no-such"))
	// The engine's refusals, each with its line and nothing written.
	f.refused(2, "", "--close-item 'delta': no line matches", "--close-item", "delta")
	f.refused(2, "", "--close-item 'fix the': more than one line matches", "--close-item", "fix the")
	f.refused(2, "", "cell count differs", "--row-add", "bob | dev")
	f.refused(2, "", "the snapshot has no section for it", "--line-add", "Risks", "x")
	hashed := filepath.Join(t.TempDir(), "hashed")
	f.put(hashed, "fine\n # not fine\n")
	f.refused(2, "", "content line begins with #", "--set-block", "Sprint Context", "scope", hashed)
	// A half-applied call: the first op is fine, the second is refused, nothing is written.
	f.refused(2, "", "no line matches", "--activity", "fine", "--close-item", "delta")
	// The same agent id with other cells: the word a caller decides on.
	f.refused(2, SnapshotRefusedRowExists, "rewrite it with --row-replace", "--row-add", "ada toolu_01AAAA | qa | story-2 | t | stopped")
	_, _, errOut := f.run(0, "--row-add", "ada toolu_01AAAA | dev | story-1 | 2026-01-02T03:04Z | in-flight")
	if !strings.Contains(errOut, "nothing added") || f.get(f.snap) != snapshotTestDoc {
		t.Errorf("an identical repeat: %q", errOut)
	}
	file := filepath.Join(t.TempDir(), "items")
	f.put(file, "one\ntwo")
	f.run(0, "--open-item-file", file, "--set-block", "Sprint Context", "scope", file)
	if snap := f.get(f.snap); !strings.Contains(snap, "## Open Items\n- one\n- two\n") || !strings.Contains(snap, "- scope: |\n    one\n    two\n") {
		t.Errorf("file ops:\n%s", snap)
	}
}

func TestSnapshotVerbsRegistered(t *testing.T) {
	f := snapshotUpdateWorld(t)
	if res := base.Call(f.w, SnapshotUpdateVerb, "--help"); res.Exit != 0 || !strings.Contains(string(res.Printed), "usage: "+SnapshotUpdateVerb) {
		t.Errorf("%+v", res)
	}
	if SnapshotUpdateVerb != "snapshot update" || SnapshotRotateVerb != "snapshot rotate" {
		t.Errorf("verb names: %q %q", SnapshotUpdateVerb, SnapshotRotateVerb)
	}
	// Every row of this unit names a verb that is registered.
	rows := 0
	for _, old := range []string{"snapshot-update", "rotate-snapshot-archive"} {
		for _, r := range base.Replaced("core/scripts/" + old + ".sh") {
			rows++
			words := strings.Fields(r.Verb)
			if r.Form != "" || len(words) != 3 || words[0] != "ai-dlc" || !base.StartsWithVerb(base.Names(), words[1:]) {
				t.Errorf("row %+v names no registered verb", r)
			}
		}
	}
	if rows != 2 {
		t.Errorf("%d rows, want 2", rows)
	}
}

// snapshotSpawn starts this test binary as one call of a verb in root, and answers its exit when it ends. The call waits an hour for the
// lock, longer than a package may be silent, so that a busy machine does not decide the test.
func snapshotSpawn(t *testing.T, root string, wg *sync.WaitGroup, exits chan<- string, verb string, args ...string) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Dir = root
	cmd.Env = append(basetest.CleanEnv(), snapshotChildEnv+"="+strings.Join(append([]string{verb}, args...), "\x1f"),
		"AI_DLC_PROJECT_ROOT="+root, SnapshotLockTenthsEnv+"=36000", "AI_DLC_ENTRY_DIR=", "CLAUDE_PROJECT_DIR=")
	wg.Add(1)
	go func() {
		defer wg.Done()
		out, err := cmd.CombinedOutput()
		if err != nil {
			exits <- fmt.Sprintf("%s %v: %v: %s", verb, args, err, out)
		}
	}()
}

func snapshotWait(t *testing.T, wg *sync.WaitGroup, exits chan string) {
	t.Helper()
	wg.Wait()
	close(exits)
	for e := range exits {
		t.Error(e)
	}
}

func TestSnapshotUpdateManyWriters(t *testing.T) {
	const n = 20
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	var wg sync.WaitGroup
	exits := make(chan string, 2*n)
	for i := 0; i < n; i++ {
		snapshotSpawn(t, f.w.Root, &wg, exits, "update", "--row-add", fmt.Sprintf("hand%02d agent-%04d | dev | story-%d | 2026-01-02T03:04Z | in-flight", i, 1000+i, i))
	}
	snapshotWait(t, &wg, exits)
	got := f.get(f.snap)
	tab := InflightParse([]byte(got))
	if tab.DataRows() != n+1 || len(got) != len(snapshotTestDoc)+n*len("hand00 agent-1000 | dev | story-0 | 2026-01-02T03:04Z | in-flight\n")+10 {
		t.Errorf("%d rows, %d bytes:\n%s", tab.DataRows(), len(got), got)
	}
	for i := 0; i < n; i++ {
		if strings.Count(got, fmt.Sprintf("\nhand%02d agent-%04d | dev | story-%d | ", i, 1000+i, i)) != 1 {
			t.Errorf("row %d is not there once", i)
		}
	}
	if !strings.HasSuffix(got, "\n## Context Reminders\n- context_reminders_sent: none\n") {
		t.Error("the file's end is not whole")
	}
	// Twenty writers of one row leave one.
	f.put(f.snap, snapshotTestDoc)
	exits = make(chan string, 2*n)
	for i := 0; i < n; i++ {
		snapshotSpawn(t, f.w.Root, &wg, exits, "update", "--row-add", "same agent-7777 | dev | story-1 | 2026-01-02T03:04Z | in-flight")
	}
	snapshotWait(t, &wg, exits)
	if got := f.get(f.snap); strings.Count(got, "same agent-7777") != 1 || InflightParse([]byte(got)).DataRows() != 2 {
		t.Errorf("identical writers:\n%s", got)
	}
	if left := f.names(f.dir); strings.Contains(left, ".lock") && !strings.Contains(left, ".lock.break") || strings.Contains(left, "candidate") {
		t.Errorf("left beside the snapshot: %s", left)
	}
}

func TestSnapshotRotateWhileWritersMove(t *testing.T) {
	const n = 10
	f := snapshotUpdateWorld(t)
	items := ""
	for i := 0; i < n; i++ {
		items += fmt.Sprintf("- open item number %02d to move out\n", i)
	}
	f.put(f.snap, snapshotTestEdit(t, snapshotTestDoc, "## Open Items\n", "## Open Items\n"+items))
	f.put(f.hist, snapshotRotateEntries(1, 14))
	var wg sync.WaitGroup
	exits := make(chan string, 2*n)
	for i := 0; i < n; i++ {
		snapshotSpawn(t, f.w.Root, &wg, exits, "update", "--move-to-history", "Open Items", fmt.Sprintf("number %02d to", i))
		if i == n/2 {
			snapshotSpawn(t, f.w.Root, &wg, exits, "rotate", "--apply")
		}
	}
	snapshotWait(t, &wg, exits)
	both := f.get(f.hist) + f.get(SnapshotArchivePath(f.w))
	for i := 0; i < n; i++ {
		line := fmt.Sprintf("- open item number %02d to move out\n", i)
		if !strings.Contains(both, line) || strings.Contains(f.get(f.snap), line) {
			t.Errorf("item %d: in history or archive %v", i, strings.Contains(both, line))
		}
	}
	for i := 1; i <= 14; i++ {
		if !strings.Contains(both, snapshotRotateEntry(i)) {
			t.Errorf("history entry %d is in neither file", i)
		}
	}
	if f.get(SnapshotArchivePath(f.w)) == "<absent>" {
		t.Error("the rotation moved nothing: the test did not run both")
	}
}
