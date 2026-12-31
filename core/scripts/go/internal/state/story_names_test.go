package state

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// Every verb prints a file's name on one line: one that holds a control character is printed quoted, and a plain one
// as it is. The names a Value holds for a program stay as they were given.
func TestStoryNamesPrintedQuoted(t *testing.T) {
	const odd, shown = "a\x1bb", `"a\x1bb`
	storySideBySide(t)
	want := func(t *testing.T, got, want string) {
		t.Helper()
		if !strings.Contains(got, want) || strings.Contains(got, "\x1b") {
			t.Errorf("printed %q, want %q", got, want)
		}
	}
	t.Run("seats", func(t *testing.T) {
		w, c := basetest.World(t)
		reviewSeatsWrite(t, w, map[string]string{"seats/" + odd + ".md": "x\n", "seats/c.md": reviewSeatsMark + "\n"})
		res := ReviewSeats(w, []string{"seats", odd + ".md", "c.md"})
		want(t, c.Stdout(), "REDISPATCH "+shown+`.md"`+"\nJOINED c.md\n")
		if res.Exit != 1 || res.Values["redispatch"] != odd+".md" {
			t.Errorf("%+v", res)
		}
		ReviewSeats(w, []string{odd, "c.md"})
		want(t, c.Stderr(), "the seat directory "+shown+`" is missing`)
	})
	t.Run("verdicts", func(t *testing.T) {
		w, c := reviewVerdictsWorld(t)
		reviewSeatsWrite(t, w, map[string]string{"r" + odd + "/v.md": "Verdict: APPROVED\n", "r" + odd + "/w.md": "x\n", "r" + odd + "/w-p3.md": "Verdict: APPROVED\n"})
		dir := "r" + odd + "/"
		if res := ReviewVerdicts(w, []string{dir + "v.md", dir + "w.md"}); res.Exit != 0 {
			t.Errorf("%+v %q", res, c.Stderr())
		}
		want(t, c.Stdout(), `PASS "ra\x1bb/v.md" APPROVED`+"\n"+`PASS "ra\x1bb/w.md" -> "ra\x1bb/w-p3.md" APPROVED`+"\n")
		ReviewVerdicts(w, []string{dir + "none.md"})
		want(t, c.Stderr(), `cannot read "ra\x1bb/none.md": `)
	})
	t.Run("a finding in a SPEC and a history", func(t *testing.T) {
		x := newRequirementsPrecheckFx(t)
		x.put("specs/s9/"+odd+"/SPEC.md", requirementsPrecheckBlock("grep -c LR- "+requirementsPrecheckOutput+requirementsPrecheckTestPRD, "77"))
		r := base.Call(x.w, RequirementsPrecheckVerb, "9")
		want(t, string(r.Printed), "PRECHECK FENCE \""+requirementsPrecheckOutput+`specs/s9/a\x1bb/SPEC.md":2 `)
		x.put("specs/s9/c/SPEC.md", "x\n")
		r = base.Call(x.w, RequirementsPrecheckVerb, "9")
		want(t, string(r.PrintedErr), "is not known for \""+requirementsPrecheckOutput+`specs/s9/a\x1bb/SPEC.md"; keep one`)
		if _, err := record.RequirementsHistoryRead(x.w, filepath.Dir(x.put("specs/"+odd+"/h", ""))); err == nil {
			t.Error("a directory was read as a history")
		} else {
			want(t, err.Error(), `/specs/a\x1bb" is not a regular file`)
		}
	})
	t.Run("rederive and seal", func(t *testing.T) {
		w, c := basetest.World(t)
		requirementsRederivePut(t, w, "data.txt", requirementsRederiveData)
		requirementsRederivePut(t, w, odd+".md", requirementsRederiveDoc("grep -c alpha data.txt", "9"))
		requirementsRederivePut(t, w, odd+"2.md", requirementsRederiveDoc("cat gone.txt", "9"))
		if r := RequirementsRederive(w, []string{odd + ".md", odd + "2.md"}); r.Exit != 1 || r.Values[RequirementsRederiveStaleKey] != odd+"2.md" {
			t.Errorf("%+v", r)
		}
		want(t, c.Stdout(), "REDERIVED "+shown+`.md":4`+"\n")
		want(t, c.Stderr(), "SKIPPED "+shown+`2.md":4 `)
		want(t, c.Stderr(), "STILL-STALE "+shown+`2.md" (restored)`)
		RequirementsRederive(w, []string{odd})
		RequirementsSeal(w, []string{odd})
		want(t, c.Stderr(), RequirementsRederiveVerb+": no file "+shown+`"`)
		want(t, c.Stderr(), RequirementsSealVerb+": no file "+shown+`"`)
		requirementsSealPut(t, w, odd+".md", "one\n")
		if r := RequirementsSeal(w, []string{record.OutputName + "/" + requirementsSealDir + "/" + odd + ".md"}); r.Exit != 2 || len(requirementsSealRows(w)) != 0 {
			t.Errorf("a name no row can hold: %+v", r)
		}
		want(t, c.Stderr(), "NOT-SEALED \""+record.OutputName+"/"+requirementsSealDir+`/a\x1bb.md" `)
		// Outside the state directory the reason holds the name too: it opens no line of its own.
		requirementsRederivePut(t, w, "a\nSEALED forged.md", "one\n")
		if r := RequirementsSeal(w, []string{"a\nSEALED forged.md"}); r.Exit != 2 {
			t.Errorf("outside the state directory: %+v", r)
		}
		want(t, c.Stderr(), `NOT-SEALED "a\nSEALED forged.md" "a\nSEALED forged.md" is not under the state directory `)
		if strings.Contains(c.Stderr(), "\nSEALED") {
			t.Errorf("a line of its own: %q", c.Stderr())
		}
		// The derivation check's reason holds the name as well.
		seen, reads := w.FS, 0
		w.FS = storyNamesNoRead{seen, odd + ".md", &reads}
		RequirementsRederive(w, []string{odd + ".md"})
		want(t, c.Stderr(), "no verdict: ")
		w.FS = seen
	})
	t.Run("integrate", func(t *testing.T) {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.BetweenRuns)
		f.branch("s1", "main", odd+"_test.go", "x\n")
		f.branch("s2", "main", "shared.txt", "s2\n")
		f.put(odd+".md", "x\n")
		out, _ := f.run(1, "--onto", "sprint", "--base", "main", "--story-file", odd+".md", "--append-only", odd, "--registry", "ci-local",
			"--suite", "sh ci-local", "--suite-summary", ".git/"+odd, "s1", odd)
		want(t, out, "ABSENT-AT-BASE "+shown+`"`+"\nNO-RECORD "+shown+`.md"`+"\n")
		want(t, out, "NO-REF "+shown+`"`+"\n")
		want(t, out, "UNREGISTERED \"a")
		want(t, out, "SUITE-SUMMARY \".git/"+shown[1:]+`"`)
		// A caller's file that git does not track, in the way of a merge.
		f.branch("s3", "main", odd+".md2", "theirs\n")
		f.put(odd+".md2", "mine\n")
		out, errOut := f.run(1, "--onto", "sprint", "s3")
		want(t, out, "CONFLICT s3\n")
		want(t, errOut, shown+`.md2" is in the merge's way`)
	})
}

// A worktree whose own path cannot be printed as it is: its path opens lines of the brief and the record, and stands in
// a command a failed sync prints. Both verbs refuse before anything is made or written.
func TestStoryNamesWorktreePath(t *testing.T) {
	f, places := storyDispatchOdd(t)
	for _, tail := range storyDispatchOddNames {
		wt := places[tail]
		here := f.w.Cwd
		f.w.Cwd = wt
		f.untouched("dispatch", 2, base.ShownName(wt)+" holds a character that cannot be printed as it is; nothing created", "s3-1-1", "HEAD")
		f.w.Cwd = here
		snap := f.snap()
		res, _, errOut := f.run(StoryTransition, "1.1", "a", "b", "dev", "--worktree", wt)
		if res.Exit != 2 || !strings.Contains(errOut, base.ShownName(wt)+" holds a character that cannot be printed as it is; nothing written") || f.snap() != snap {
			t.Errorf("transition: %+v %q", res, errOut)
		}
	}
}

// Must-not 1, 34: the probe the project declares is the one asked, and its answer decides: exit 0 admits, 3 refuses, and
// any other is no answer.
func TestStoryDispatchRealProbe(t *testing.T) {
	f := newStoryDispatchFx(t)
	f.c.SetEnv(storyDispatchProbeEnv, "echo spoken; exit 3")
	if res := f.untouched("refused", 1, "REFUSED: the declared admission probe refuses a suite run now", "s3-1-1", "HEAD"); res.Values["outcome"] != "capacity-refused" {
		t.Errorf("refused: %+v", res)
	}
	for _, exit := range []string{"1", "2", "7"} {
		f.c.SetEnv(storyDispatchProbeEnv, "exit "+exit)
		if res := f.untouched("no answer", 2, "PROBE-ERROR rc="+exit+" ", "s3-1-1", "HEAD"); res.Values["probe_exit"] != exit {
			t.Errorf("exit %s: %+v", exit, res)
		}
	}
	run := f.w.Run
	f.w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "bash" {
			return base.Out{Exit: -1, Err: errors.New("made to fail")}
		}
		return run(cmd)
	}
	if res := f.untouched("not started", 2, "PROBE-ERROR rc=-1 ", "s3-1-1", "HEAD"); res.Values["probe_exit"] != "-1" {
		t.Errorf("not started: %+v", res)
	}
	f.w.Run = run
	f.c.SetEnv(storyDispatchProbeEnv, "echo asked >> asked; exit 0")
	if res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 0 || !strings.Contains(out, StoryDispatchBrief) || f.get(f.w.Cwd+"/asked") != "asked\n" {
		t.Errorf("admitted: %+v %q %q", res, out, errOut)
	}
}

// storyNamesOther is a path with the letters of its last name that has any in the other case, where the volume opens
// it so.
func storyNamesOther(t *testing.T, path string) string {
	t.Helper()
	dir, tail := path, ""
	for base.UpperASCII(filepath.Base(dir)) == filepath.Base(dir) {
		if dir == "/" {
			t.Fatalf("no name of %s holds a small letter", path)
		}
		dir, tail = filepath.Dir(dir), "/"+filepath.Base(dir)+tail
	}
	other := filepath.Dir(dir) + "/" + base.UpperASCII(filepath.Base(dir)) + tail
	if _, err := os.Stat(other); err != nil {
		t.Skip("this volume tells letters of another case apart")
	}
	return other
}

// A worktree and a file asked for by other letters than the directory holds are the same worktree and the same file: the
// commit lands in it and a change in it refuses. A seal row names the file as it was asked for, so it never stands in for
// the row of the stored name.
func TestStoryNamesOtherLetters(t *testing.T) {
	f := newStoryTransitionTree(t)
	asked := storyNamesOther(t, f.wt)
	story := f.get(f.story)
	f.put(f.story, story+"changed\n")
	snap := f.snap()
	if res, _, errOut := f.run(StoryTransition, "1.1", "in-progress", "review", "dev", "--worktree", asked); res.Exit != 2 || !strings.Contains(errOut, "uncommitted or untracked change") || f.snap() != snap {
		t.Errorf("a changed story file: %+v %q", res, errOut)
	}
	f.put(f.story, story)
	if res, _, errOut := f.run(StoryTransition, "1.1", "in-progress", "review", "dev", "--worktree", asked); res.Exit != 0 || f.git(f.wt, "rev-parse", "HEAD~1") != f.head {
		t.Errorf("%+v %q", res, errOut)
	}

	w, c := basetest.World(t)
	const dir = "s3/shards/story-1-1/"
	p := requirementsSealPut(t, w, dir+"a.md", "one\n")
	if r := RequirementsSeal(w, []string{storyNamesOther(t, p)}); r.Exit != 0 {
		t.Errorf("%+v %q", r, c.Stderr())
	}
	rows := requirementsSealRows(w)
	if len(rows) != 1 || rows[0].Path != record.OutputName+"/"+requirementsSealDir+"/"+dir+"A.MD" || rows[0].SHA256 != seal.Sha([]byte("one\n")) {
		t.Errorf("rows %+v", rows)
	}
	// A sealed file changed by something else stays refused when it is sealed under other letters, and passes when it is
	// sealed under its own.
	status := func() string {
		got, err := seal.Check(w, record.OutputDir(w), []string{p})
		if err != nil || len(got) != 1 {
			t.Fatalf("%+v %v", got, err)
		}
		return got[0].Status
	}
	other := storyNamesOther(t, p)
	for _, step := range []struct{ body, file, want string }{{"one\n", p, seal.StatusMatch}, {"two\n", other, seal.StatusMismatch}, {"two\n", p, seal.StatusMatch}} {
		requirementsSealPut(t, w, dir+"a.md", step.body)
		if r := RequirementsSeal(w, []string{step.file}); r.Exit != 0 || status() != step.want {
			t.Errorf("%q sealed as %s: %+v, the check answers %s, want %s", step.body, step.file, r, status(), step.want)
		}
	}
}

// storyNamesNoRead fails every read of one file but the first two, with an error that names it.
type storyNamesNoRead struct {
	base.FS
	name  string
	reads *int
}

func (n storyNamesNoRead) ReadFile(p string) ([]byte, error) {
	if strings.HasSuffix(p, "/"+n.name) {
		if *n.reads++; *n.reads > 2 {
			return nil, errors.New("read " + p + ": made to fail")
		}
	}
	return n.FS.ReadFile(p)
}

// Every value a refusal prints is on its line: an error of another package too. Numbers and plain text are as they are.
func TestStoryShown(t *testing.T) {
	got := storyShown([]any{"plain ü", "a\nb", errors.New("open a\x1bb: no"), errors.New("fine"), 3, "\xff"})
	want := []any{"plain ü", `"a\nb"`, `"open a\x1bb: no"`, "fine", 3, `"\xff"`}
	if !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// A lead checkout asked for by other letters than the disk holds is the same checkout: the dispatch works at the path
// the record names, and every first value stays, once.
func TestStoryDispatchOtherLetters(t *testing.T) {
	f := storyDispatchToChange(t, storyDispatchTwo, basetest.BetweenRuns)
	asked := storyNamesOther(t, f.w.Root)
	if res, _, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 0 {
		t.Fatalf("%+v %q", res, errOut)
	}
	want := f.text()
	f.git(f.w.Root, "worktree", "remove", "--force", f.wt)
	f.git(f.w.Root, "branch", "-q", "-D", storyDispatchTestBranch)
	f.w.Cwd = asked
	res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD")
	if res.Exit != 0 || f.text() != want || !strings.Contains(out, "\nDeliverable: "+f.deliverable+"\n") {
		t.Errorf("%+v %q %q\n%s", res, out, errOut, f.text())
	}
	// The nearest miss: a record that names another path is refused.
	f.git(f.w.Root, "worktree", "remove", "--force", f.wt)
	f.git(f.w.Root, "branch", "-q", "-D", storyDispatchTestBranch)
	f.put(f.rec, strings.ReplaceAll(want, f.wt, f.wt+"x"))
	f.untouched("another path", 2, "and this dispatch would work at "+f.wt, "s3-1-1", "HEAD")
}
