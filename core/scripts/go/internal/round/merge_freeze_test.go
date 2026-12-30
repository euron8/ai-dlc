package round

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const mergeFreezeTestStory = "st/story-1-1.md"

// mergeFreezeFx is a lead checkout, one frozen dev worktree beside it, and the plans of story 1-1 in sprint 3.
type mergeFreezeFx struct {
	*mergeRecordFx
	pin string
}

// The states that the tests of a freeze begin from. In all of them the project's own copies of our files are not committed.
var (
	mergeFreezePinned = mergeFreezeMade(nil)                                 // nothing is past the pin
	mergeFreezeJudged = mergeFreezeMade(func(pin string) map[string]string { // the QA record is
		return map[string]string{mergePathReviews + "s3/" + mergeGate3TestQA + ".md": "reviewed-sha: " + pin + "\n## Verdict\nPASS\n"}
	})
	mergeFreezeMovedOn = mergeFreezeMade(func(pin string) map[string]string { // both records are, and the story's status
		return map[string]string{
			mergePathReviews + "s3/" + mergeGate3TestCode + ".md": "## Verdict\nAPPROVED\n",
			mergePathReviews + "s3/" + mergeGate3TestQA + ".md":   "reviewed-sha: " + pin + "\n## Verdict\nPASS\n",
			mergeFreezeTestStory: "status: done\n## Acceptance Criteria\n1. one\n",
		}
	})
	// nothing is past the pin, and a second worktree stands at else/dev
	mergeFreezeTwoTrees = mergeFreezeMade(nil, func(m *basetest.Making) error {
		_, err := mergeMadeGit(m.World, "", "worktree", "add", "-q", "--detach", m.Place("else"))
		return err
	})
)

func mergeFreezeMade(dev func(pin string) map[string]string, more ...func(m *basetest.Making) error) *mergeMadeTest {
	return mergeMade(map[string]string{
		mergeFreezeTestStory: "status: dev\n## Acceptance Criteria\n1. one\n",
		"src/a.go":           "a\n", "src/a.py": "a = 1 # x\n", "src/a.bash": "a=1 # x\n", "src/a." + "sh": "a=1 # x\n",
		"notes.md": "n\n",
	}, dev, func(m *basetest.Making) error {
		root := m.World.Root
		for _, add := range more {
			if err := add(m); err != nil {
				return err
			}
		}
		config, err := os.ReadFile(filepath.Join(root, ".git", "config"))
		return errors.Join(err,
			mergeMadePut(filepath.Join(root, ".git", "config"), string(config)+"[user]\n\tname = t\n\temail = t@t\n"),
			mergeMadePut(filepath.Join(root, mergeReviewPlaces(mergeReviewGateFile)[0]), mergeReviewTestDirective+"\n"),
			mergeMadePut(filepath.Join(root, mergeReviewPlaces(mergeReviewRoleDir + "code-reviewer.md")[0]), "## Verdict\nAPPROVED | NEEDS_REWORK | BLOCKED\n"))
	}, basetest.Installed())
}

// newMergeFreezeFx is the fixture with nothing past the pin. A test that changes a repository with git says why.
func newMergeFreezeFx(t *testing.T, tree string, why ...basetest.WhyChange) *mergeFreezeFx {
	t.Helper()
	return mergeFreezeFxOf(t, mergeFreezePinned, tree, why...)
}

func mergeFreezeFxOf(t *testing.T, made *mergeMadeTest, tree string, why ...basetest.WhyChange) *mergeFreezeFx {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &mergeFreezeFx{mergeRecordFx: &mergeRecordFx{t: t, tree: filepath.Join(tmp, tree)}}
	var beside []basetest.Option
	if made == mergeFreezeTwoTrees {
		beside = append(beside, basetest.At("else", tmp+"/else/dev"))
	}
	f.w, f.c = made.copy(t, f.tree, why, beside...)
	f.pin, f.sha = made.base, made.base
	f.plan("1-1-g1-p1", f.pin, "1")
	f.plan("1-1-g2-p1", f.pin, "2")
	return f
}

func (f *mergeFreezeFx) planPath(name string) string {
	return record.MergePlanDir(f.w, "3") + "/" + name + ".plan"
}

func (f *mergeFreezeFx) plan(name, sha, gate string) {
	mergeRecordPut(f.t, f.planPath(name), "gate: "+gate+"\nnonce: n-"+name+"\nsha: "+sha+"\nworktree: "+f.tree+"\nbase: "+f.pin+"\nstory-file: "+mergeFreezeTestStory+"\n")
}

// put writes a file in the dev worktree; review writes a review file there.
func (f *mergeFreezeFx) put(path, text string) {
	mergeRecordPut(f.t, filepath.Join(f.tree, path), text)
}

func (f *mergeFreezeFx) review(name, text string) {
	f.put(mergePathReviews+"s3/"+name+".md", text)
}

func (f *mergeFreezeFx) commit() string {
	f.t.Helper()
	mergeRecordGit(f.t, f.w, f.tree, "add", "-A")
	mergeRecordGit(f.t, f.w, f.tree, "commit", "-q", "--allow-empty", "-m", "c")
	return mergeRecordGit(f.t, f.w, f.tree, "rev-parse", "HEAD")
}

func (f *mergeFreezeFx) back(sha string) {
	f.t.Helper()
	mergeRecordGit(f.t, f.w, f.tree, "reset", "-q", "--hard", sha)
	mergeRecordGit(f.t, f.w, f.tree, "clean", "-q", "-d", "-f")
}

func (f *mergeFreezeFx) story(worktree string) (base.Result, string) {
	return f.run(func(w base.World, _ []string) base.Result { return MergeFreezeStory(w, "3", "1-1", worktree) })
}

func mergeFreezeStubReads(t *testing.T, res base.Result, says string) *[]string {
	var got []string
	basetest.Stub(t, MergeGate3ReadsVerb, func(w base.World, args []string) base.Result {
		got = args
		w.Stderr.Write([]byte(says))
		return res
	})
	return &got
}

// Must-not 35, 36, 40: one frozen worktree, moved past its pin in every way, asked by both readers.
func TestMergeFreezeMoves(t *testing.T) {
	f := mergeFreezeFxOf(t, mergeFreezeJudged, "dev", basetest.BetweenRuns)
	args := mergeFreezeStubReads(t, base.Result{Values: map[string]string{"reads": "x.md\nnotes.md"}}, "")
	first := mergeFreezeJudged.sha
	for _, c := range []struct {
		name string
		make func()
		void string // "" when the freeze holds
	}{
		{"records alone", func() { f.put("test-"+"results/s3/x.txt", "x") }, ""},
		{"the story's status", func() { f.put(mergeFreezeTestStory, "status: done\n## Acceptance Criteria\n1. one\n") }, ""},
		{"a path Check 7 reads", func() { f.put("notes.md", "m\n") }, ""},
		{"the story's criteria", func() { f.put(mergeFreezeTestStory, "status: dev\n## Acceptance Criteria\n1. two\n") }, "and the story file " + mergeFreezeTestStory + " (mode 100755) changes its"},
		{"code", func() { f.put("src/a.go", "b\n") }, "and src/a.go (mode 100755) is no record of sprint 3"},
		{"a comment in a py file", func() { f.put("src/a.py", "a = 1 # y\n") }, "and src/a.py (mode"},
		{"a comment in a bash file", func() { f.put("src/a.bash", "a=1 # y\n") }, "and src/a.bash (mode"},
		{"a comment in a bash program", func() { f.put("src/a."+"sh", "a=1 # y\n") }, "and src/a." + "sh (mode"},
		{"a link among the records", func() {
			if err := os.Symlink("x", filepath.Join(f.tree, mergePathReviews, "s3", "l.md")); err != nil {
				t.Fatal(err)
			}
		}, "s3/l.md (mode 120000) is no record"},
	} {
		f.back(first)
		c.make()
		head := f.commit()
		check, line := f.run(MergeFreezeCheck, f.tree, f.pin)
		story, lines := f.story(f.tree)
		if c.void == "" {
			if check.Exit != 0 || check.Values["freeze"] != "held-records-only" || check.Values["head"] != head || line != "FREEZE-HELD records-only "+head+"\n" {
				t.Errorf("%s: %+v %q", c.name, check, line)
			}
			if story.Exit != 0 || story.Values["freeze"] != "held" || lines != "FREEZE-HELD: 1-1 (the gate-2 plan "+f.planPath("1-1-g2-p1")+" pins "+f.pin+")\n" {
				t.Errorf("%s, story: %+v %q", c.name, story, lines)
			}
			continue
		}
		if check.Exit != 1 || check.Values["freeze"] != "void" || !strings.HasPrefix(line, "FREEZE-VOID: HEAD "+head+" is past the pinned sha "+f.pin+" ") {
			t.Errorf("%s: %+v %q", c.name, check, line)
		}
		repin := "repin: " + mergeProgram + " gate transition 1-1 2 --pass 2 -C " + f.tree + " --base " + f.pin + " --sprint 3 --story-file " + mergeFreezeTestStory
		if story.Exit != 1 || story.Values["freeze"] != "void" || story.Values["remedy"] != repin || !strings.HasSuffix(lines, " pins "+f.pin+")\n"+repin+"\n") {
			t.Errorf("%s, story: %+v %q", c.name, story, lines)
		}
		if !strings.Contains(line, c.void) || !strings.Contains(lines, c.void) {
			t.Errorf("%s: want %q in %q and %q", c.name, c.void, line, lines)
		}
	}
	if want := "7-reads --root " + f.tree + " --story-file " + mergeFreezeTestStory + " --base " + f.pin + " --sha "; !strings.HasPrefix(strings.Join(*args, " "), want) {
		t.Errorf("asked %v", *args)
	}
	f.back(f.pin)
	if res, line := f.run(MergeFreezeCheck, f.tree, f.pin[:12]); res.Exit != 0 || line != "FREEZE-HELD\n" || res.Values["freeze"] != "held" || res.Values["head"] != f.pin {
		t.Errorf("at the pin: %+v %q", res, line)
	}
}

// Must-not 40: Check 7's read set asked of a verb that refuses, fails, says nothing, or is not built.
func TestMergeFreezeReadsUnknown(t *testing.T) {
	f := newMergeFreezeFx(t, "dev", basetest.OnlyThisTest)
	f.put("notes.md", "m\n")
	f.commit()
	for _, c := range []struct {
		name string
		stub func()
		want string
	}{
		{"not built", func() {}, "7-reads failed with no REFUSED line"},
		{"refused", func() {
			mergeFreezeStubReads(t, base.Result{Exit: 1, Values: map[string]string{"reads": "notes.md"}}, "REFUSED: an unclosed fence\nmore\n")
		}, "REFUSED: an unclosed fence"},
		{"no list", func() { mergeFreezeStubReads(t, base.Result{}, "") }, "7-reads failed with no REFUSED line"},
	} {
		c.stub()
		if res, line := f.run(MergeFreezeCheck, f.tree, f.pin); res.Exit != 1 || !strings.HasSuffix(line, "; gate 3's Check 7 read set is unknown: "+c.want+"\n") {
			t.Errorf("%s: %+v %q", c.name, res, line)
		}
	}
}

// Must-not 35, 36: what freeze-check refuses before it reads a diff.
func TestMergeFreezeCheckRefuses(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev", basetest.BetweenRuns)
	want := func(name string, exit int, text string, args ...string) {
		t.Helper()
		if res, line := f.run(MergeFreezeCheck, args...); res.Exit != exit || !strings.Contains(line, text) || exit == 1 && res.Values["freeze"] != "void" {
			t.Errorf("%s: %+v %q", name, res, line)
		}
	}
	want("no sha", 2, "", f.tree)
	want("no worktree", 1, "FREEZE-VOID: "+f.tree+"/no has no readable HEAD\n", f.tree+"/no", f.pin)
	want("no such commit", 1, "FREEZE-VOID: the pinned sha 1234567 does not resolve in "+f.tree+"\n", f.tree, "1234567")
	f.review("x", "x")
	head := f.commit()
	mergeRecordPut(t, record.MergePlanDir(f.w, "4")+"/9-g1-p1.plan", "worktree: "+f.tree+"\n")
	want("two sprints", 1, "FREEZE-VOID: gate-transition plans of more than one sprint (3 4) name the worktree "+f.tree+"\n", f.tree, f.pin)
	mergeRecordPut(t, record.MergePlanDir(f.w, "4")+"/9-g1-p1.plan", "worktree: "+f.w.Root+"\n")
	want("one", 0, "FREEZE-HELD records-only "+head, f.tree, f.pin)
	for _, n := range []string{"1-1-g1-p1", "1-1-g2-p1"} {
		mergeRecordPut(t, f.planPath(n), "worktree: "+f.w.Root+"\n")
	}
	want("no plan names it", 1, "names the worktree "+f.tree+", so its sprint is unknown\n", f.tree, f.pin)
	f.back(f.pin)
	want("behind the pin", 1, "FREEZE-VOID: HEAD "+f.pin+" does not descend from the pinned sha "+head+"\n", f.tree, head)
}

// Must-not 35, 36, 38: a story's own answers.
func TestMergeFreezeStory(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev", basetest.BetweenRuns)
	want := func(name, freeze string, exit int, texts ...string) base.Result {
		t.Helper()
		res, out := f.story(f.tree)
		if res.Exit != exit || res.Values["freeze"] != freeze {
			t.Errorf("%s: %+v %q", name, res, out)
		}
		for _, text := range texts {
			if !strings.Contains(out, text) {
				t.Errorf("%s: no %q in %q", name, text, out)
			}
		}
		return res
	}
	rel := mergePathReviews + "s3/1-1-qa-validation.md"
	want("no QA record", "deferred", 1, "FREEZE-DEFERRED: 1-1 waiting for qa: no "+rel+" in "+f.tree+" or "+f.w.Root+"\nremedy: dispatch QA from "+f.planPath("1-1-g2-p1")+" ", "copy THAT record to "+f.tree+"/"+rel+"; then re-run gate 3\n")

	other := mergePathReviews + "s3/1.1-qa-validation.md"
	mergeRecordPut(t, filepath.Join(f.w.Root, other), "reviewed-sha: "+f.pin+"\n")
	want("under another form", "held", 0)
	mergeRecordPut(t, filepath.Join(f.w.Root, other), "reviewed-sha: "+f.pin[:12]+" x\n")
	want("a short sha", "void", 1, "FREEZE-VOID: the QA record "+other+" reviewed "+f.pin[:12]+", not the pinned sha "+f.pin+" (the gate-2 plan ",
		"\nrepin: first copy "+f.w.Root+"/"+other+" to "+f.tree+"/"+rel+", then "+mergeProgram+" ")

	f.review("1-1-qa-validation", "no sha\n")
	past := f.commit()
	want("a record with no sha", "held", 0)
	f.review("1-1-qa-validation", "reviewed-sha: "+past+"\n")
	f.commit()
	want("a sha past the pin through records", "held", 0)
	f.put("src/a.go", "b\n")
	code := f.commit()
	f.review("1-1-qa-validation", "reviewed-sha: "+code+"\n")
	f.back(past)
	f.review("1-1-qa-validation", "reviewed-sha: "+code+"\n")
	want("a sha HEAD does not hold", "void", 1, "the QA record "+rel+" reviewed "+code+", not the pinned sha "+f.pin)
	f.plan("1-1-g2-p1", past, "2")
	mergeRecordGit(t, f.w, f.tree, "reset", "-q", "--soft", code)
	want("code past the pin", "void", 1, "HEAD "+code+" is past the pinned sha "+past)

	f.back(past)
	f.plan("1-1-g2-p1", f.pin, "2")
	f.review("1-1-qa-validation", "reviewed-sha: "+f.pin+"\n")
	f.plan("1-1-g1-p2", code, "1")
	want("a later gate-1 pass over code", "deferred", 1, "FREEZE-DEFERRED: gate-1 pass 2 reviewed "+code+", past the gate-2 pin "+f.pin+" with a change outside the sprint records: re-pin gate 2 at "+code+"\nrepin: ")
	f.plan("1-1-g1-p2", past, "1")
	want("a later gate-1 pass over records", "held", 0)
	f.plan("1.1-g1-p1", code, "1")
	if res := want("gate-1 plans under two forms", "held", 0, "\nnote: gate-1 plans of 1-1 sit under more than one index form"); !strings.HasPrefix(res.Values["note"], "note: ") {
		t.Errorf("note: %+v", res)
	}
	os.Remove(filepath.Join(f.w.Root, other))
	f.review("1-1-qa-validation", "no sha\n")
	f.plan("1.1-g2-p1", past, "2") // the later commit wins a tie
	want("a tie", "held", 0, "FREEZE-HELD: 1.1 (the gate-2 plan "+f.planPath("1.1-g2-p1")+" pins "+past)

	res, out := f.story(f.w.Root)
	if res.Exit != 1 || res.Values["freeze"] != "void" || !strings.HasPrefix(out, "FREEZE-VOID: "+f.w.Root+" is not the worktree the gate-2 plan names, "+f.tree+" (") || !strings.Contains(res.Values["remedy"], " -C "+f.w.Root+" ") {
		t.Errorf("another worktree: %+v %q", res, out)
	}
	if res, out = f.story(f.tree + "/no"); res.Exit != 2 || !strings.HasPrefix(out, "REFUSED: ") {
		t.Errorf("no worktree: %+v %q", res, out)
	}
	res, out = f.run(func(w base.World, _ []string) base.Result { return MergeFreezeStory(w, "3", "1-9", f.tree) })
	if res.Exit != 0 || res.Values["freeze"] != "unpinned" || out != "FREEZE-UNPINNED: no gate-2 plan for 1-9 in sprint 3\n" {
		t.Errorf("no plan: %+v %q", res, out)
	}
	f.plan("1-1-g2-p2", f.pin, "skip")
	want("a skipped gate 2 has no QA record", "held", 0, "1-1-g2-p2.plan")
}

// Must-not 35: plans and records that cannot be read hold no freeze.
func TestMergeFreezeClosed(t *testing.T) {
	basetest.Beside(t)
	f := mergeFreezeFxOf(t, mergeFreezeJudged, "dev")
	open := f.w.FS
	for _, at := range []string{mergeFreezePlansRoot(f.w), record.MergePlanDir(f.w, "3")} {
		f.w.FS = mergeFreezeClosedFS{open, at}
		if res, out := f.run(MergeFreezeCheck, f.tree, f.pin); res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: the gate-transition plans ") || !strings.Contains(out, " cannot be read: ") || !strings.HasSuffix(out, " [owner: lead]\n") || strings.Contains(out, "FREEZE") {
			t.Errorf("%s: %+v %q", at, res, out)
		}
	}
	if res, out := f.story(f.tree); res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: --freeze-story: the plan directory ") {
		t.Errorf("story, a closed plan directory: %+v %q", res, out)
	}
	rel := mergePathReviews + "s3/1-1-qa-validation.md"
	f.w.FS = mergeFreezeClosedFS{open, f.tree + "/" + rel}
	if res, out := f.story(f.tree); res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: --freeze-story: the QA record "+rel+" cannot be read: ") {
		t.Errorf("story, a closed QA record: %+v %q", res, out)
	}
	f.w.FS = open
	if res, _ := f.run(MergeFreezeCheck, f.tree, f.pin); res.Exit != 0 {
		t.Errorf("all open: %+v", res)
	}
	if res, _ := f.story(f.tree); res.Exit != 0 {
		t.Errorf("story, all open: %+v", res)
	}
}

// eachPlan asks once with a plan readable, once with nobody allowed to read it, and once with it gone.
func (f *mergeFreezeFx) eachPlan(path string, ask func(state string)) {
	f.t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	ask("readable")
	if os.Geteuid() != 0 { // root reads every file
		if err := os.Chmod(path, 0); err != nil {
			f.t.Fatal(err)
		}
		ask("closed")
	}
	os.Remove(path)
	ask("absent")
	mergeRecordPut(f.t, path, string(text))
}

// Must-not 35, 36: a plan that is there and cannot be read is no plan without values.
func TestMergeFreezePlanClosed(t *testing.T) {
	basetest.Beside(t)
	f := mergeFreezeFxOf(t, mergeFreezeJudged, "dev")
	ask := func(name, path string, run func() (base.Result, string), want map[string]string) {
		f.eachPlan(path, func(state string) {
			res, out := run()
			if state == "closed" {
				if res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: ") || !strings.Contains(out, "the plan "+path+" cannot be read: ") || !strings.HasSuffix(out, " [owner: lead]\n") || strings.Contains(out, "FREEZE-") {
					t.Errorf("%s, %s: %+v %q", name, state, res, out)
				}
			} else if got := res.Values["freeze"]; got != want[state] {
				t.Errorf("%s, %s: %q, want %q: %q", name, state, got, want[state], out)
			}
		})
	}
	check := func() (base.Result, string) { return f.run(MergeFreezeCheck, f.tree, f.pin) }
	story := func() (base.Result, string) { return f.story(f.tree) }
	ask("story, gate 1", f.planPath("1-1-g1-p1"), story, map[string]string{"readable": "held", "absent": "held"})
	ask("story, gate 2", f.planPath("1-1-g2-p1"), story, map[string]string{"readable": "held", "absent": "unpinned"})
	other := record.MergePlanDir(f.w, "4") + "/9-g1-p1.plan"
	mergeRecordPut(t, other, "worktree: "+f.tree+"\n")
	ask("check, another sprint", other, check, map[string]string{"readable": "void", "absent": "held-records-only"})
	if text, err := mergeFreezePlanText(f.w, record.MergePlan{Path: f.planPath("1-1-g9-p1")}); text != nil || err != nil {
		t.Errorf("a plan gone after it was listed: %q %v", text, err)
	}
}
