package round

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const mergeGate3TestCode = "1-1-code-review"
const mergeGate3TestQA = "1-1-qa-validation"

// passed writes both gates' review records in the frozen worktree.
func (f *mergeFreezeFx) passed() {
	f.review(mergeGate3TestCode, "## Verdict\nAPPROVED\n")
	f.review(mergeGate3TestQA, "reviewed-sha: "+f.pin+"\n## Verdict\nPASS\n")
}

func (f *mergeFreezeFx) next(pass string) string {
	return "next: " + mergeProgram + " gate transition 1-1 3 " + pass + "-C " + f.tree + " --base " + f.pin + " --sprint 3 --story-file " + mergeFreezeTestStory + " --transcript-dir <transcript dir>\n"
}

func (f *mergeFreezeFx) staged() string {
	return mergeRecordGit(f.t, f.w, f.tree, "diff", "--cached", "--name-only")
}

func (f *mergeFreezeFx) head() string { return mergeRecordGit(f.t, f.w, f.tree, "rev-parse", "HEAD") }

// Must-not 38, 39: who is owed a gate 3.
func TestMergeNextGate3(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev tree", basetest.BetweenRuns)
	want := func(name, out string) {
		t.Helper()
		res, got := f.run(MergeNextGate3, "3")
		if res.Exit != 0 || got != out || res.Values["gate3"] != "none" || res.Values["persist"] != "none" {
			t.Errorf("%s: %+v %q, want %q", name, res, got, out)
		}
	}
	want("no reviews", "")
	f.passed()
	want("both passed", f.next(""))
	f.review(mergeGate3TestQA, "## Verdict\nPASS\nVerdict: NEEDS_REWORK\n")
	want("two verdicts", "")
	f.review(mergeGate3TestQA, "## Verdict\nNEEDS_REWORK\n")
	want("QA failed", "")
	f.passed()
	f.plan("1-1-g2-p2", f.pin, "2")
	want("the newest QA pass has no record", "")
	os.Remove(f.planPath("1-1-g2-p2"))
	f.review(mergeGate3TestCode, "## Verdict\nBLOCKED\n")
	want("the code review blocks", "")
	f.plan("1-1-g1-p1", f.pin, "skip")
	want("gate 1 skipped", f.next(""))
	f.plan("1.1-g1-p1", f.pin, "skip")
	want("two forms of gate-1 plans", "")
	os.Remove(f.planPath("1.1-g1-p1"))
	f.plan("1-1-g3-p1", f.pin, "3")
	want("gate 3 ran there", "")
	head := f.commit()
	f.plan("1-1-g2-p1", head, "2")
	want("gate 3 ran before gate 2's commit", f.next("--pass 2 "))
	last := "1-1-g3-p9223372036854775807"
	f.plan(last, f.pin, "3")
	if res, out := f.run(MergeNextGate3, "3"); res.Exit != 2 || !strings.Contains(out, last) || strings.Contains(out, "next: ") {
		t.Errorf("no pass number after the newest: %+v %q", res, out)
	}
	os.Remove(f.planPath(last))
	f.plan("1-1-g3-p1", strings.Repeat("1", 40), "3")
	want("git cannot say", "")

	for _, args := range [][]string{nil, {"3", "4"}, {"3", "--transcript-dir"}, {"3", "--other"}, {"x"}, {"3x"}} {
		if res, _ := f.run(MergeNextGate3, args...); res.Exit != 2 {
			t.Errorf("%q: %+v", args, res)
		}
	}
	os.Remove(filepath.Join(f.w.Root, mergeReviewPlaces(mergeReviewGateFile)[0]))
	if res, out := f.run(MergeNextGate3, "3"); res.Exit != 2 || !strings.HasPrefix(out, "REFUSED: ") || !strings.HasSuffix(out, " [owner: lead]\n") {
		t.Errorf("no step file: %+v %q", res, out)
	}
}

// Must-not 39: the lines after a merge, and the path that names no sprint.
func TestMergeGate3NextLines(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	f.passed()
	for file, out := range map[string]string{
		"x/s3/1-1-code-review.md": f.next(""), "x/s4/1-1-code-review.md": "", "x/s3x/a.md": "", "a.md": "",
	} {
		_, got := f.run(func(w base.World, _ []string) base.Result { mergeGate3NextLines(w, file); return base.Result{} })
		if got != out {
			t.Errorf("%s: %q", file, got)
		}
	}
	for name, story := range map[string]string{"1-1-code-review-p2.md": "1-1", "B1-qa-validation.md": "B1", "x.md": ""} {
		if got, ok := mergeGate3Story(name); got != story && ok || ok != (story != "") {
			t.Errorf("%s: %q %v", name, got, ok)
		}
	}
}

func (f *mergeFreezeFx) start(review string) (persist, gate3, out string) {
	_, out = f.run(func(w base.World, _ []string) base.Result {
		persist, gate3 = mergeGate3PersistStart(w, review, "t dir")
		return base.Result{}
	})
	return persist, gate3, out
}

// Must-not 37 to 40: the records are committed and gate 3 started; the called verb done, refusing and not built.
func TestMergeGate3Start(t *testing.T) {
	for _, c := range []struct {
		name  string
		stub  func(w base.World, args []string) base.Result
		gate3 string
		out   func(f *mergeFreezeFx) string
	}{
		{"done", func(w base.World, _ []string) base.Result {
			w.Stderr.Write([]byte("two\n"))
			w.Stdout.Write([]byte("one"))
			return base.Result{}
		}, "started", func(*mergeFreezeFx) string { return "GATE3-STARTED: 1-1\none\ntwo\n" }},
		{"refuses", func(w base.World, _ []string) base.Result {
			w.Stdout.Write([]byte("no\n"))
			return base.Result{Exit: 1}
		}, "refused", func(f *mergeFreezeFx) string { return "GATE3-REFUSED: 1-1 rc=1\nno\n" + f.next("") }},
		{"not built", nil, "refused", func(f *mergeFreezeFx) string {
			return "GATE3-REFUSED: 1-1 rc=2\n" + MergeGateTransitionVerb + ": not built\n" + f.next("")
		}},
	} {
		for _, by := range []string{"the merge", "next-gate3"} {
			t.Run(c.name+" by "+by, func(t *testing.T) {
				f := newMergeFreezeFx(t, "dev tree")
				f.passed()
				f.w.Cwd = f.tree
				var got []string
				if c.stub != nil {
					basetest.Stub(t, MergeGateTransitionVerb, func(w base.World, args []string) base.Result {
						got = args
						if w.Cwd != f.w.Root {
							t.Errorf("it stands in %s", w.Cwd)
						}
						if _, err := base.OwnGitDir(w, f.tree); err != nil {
							t.Errorf("a check of the frozen worktree there: %v", err)
						}
						return c.stub(w, args)
					})
				}
				var persist, gate3, out string
				if by == "the merge" {
					persist, gate3, out = f.start("x/s3/1-1-qa-validation.md")
				} else {
					var res base.Result
					res, out = f.run(MergeNextGate3, "3", "--transcript-dir", "t dir")
					persist, gate3 = res.Values["persist"], res.Values["gate3"]
					if res.Exit != 0 {
						t.Errorf("%s: %+v", c.name, res)
					}
				}
				head := f.head()
				want := "PERSISTED: 1-1 sha=" + head + " parent=" + f.pin + " paths=2\n" + c.out(f)
				if persist != "persisted" || gate3 != c.gate3 || out != want || head == f.pin {
					t.Errorf("%s by %s: %s %s %q, want %q", c.name, by, persist, gate3, out, want)
				}
				if args := []string{"1-1", "3", "-C", f.tree, "--base", f.pin, "--sprint", "3", "--story-file", mergeFreezeTestStory, "--transcript-dir", "t dir"}; c.stub != nil && !reflect.DeepEqual(got, args) {
					t.Errorf("%s: called with %q", c.name, got)
				}
				if _, err := os.Stat(record.MergeGate3Lock(record.CheckpointDir(f.w)).Dir); err == nil {
					t.Errorf("%s: the start lock is left", c.name)
				}
				if c.stub == nil {
					return
				}
				// The records are in: a second start commits nothing and starts again, also from a git hook of the project, which
				// exports the project's own GIT_DIR and not the frozen worktree's.
				plain := f.w
				f.w = basetest.Inherit(plain, "GIT_DIR", plain.Root+"/.git")
				persist, gate3, _ = f.start("x/s3/1-1-qa-validation.md")
				f.w = plain
				if persist != "none" || gate3 != c.gate3 || f.head() != head {
					t.Errorf("%s again: %s %s", c.name, persist, gate3)
				}
			})
		}
	}
}

// Must-not 37: what is a record to commit, by data alone.
func TestMergeGate3Set(t *testing.T) {
	in := mergePathReviews + "s3/"
	records, bad := mergeGate3Set("3", []mergeGate3Change{
		{Path: in + "a.md"}, {Path: in + "shards/x/01.md"}, {Path: in + "a.md.draft"}, {Path: in + "a.md.merge-tmp.1"},
		{Path: in + "sub/"}, {Path: in + "d", Dir: true}, {Path: in + "l.md", Link: true}, {Path: in + "t.py"},
		{Path: mergePathReviews + "s4/a.md"}, {Path: "a.go"}, {Path: in + "d.draft", Dir: true}, {Path: in + "l.draft", Link: true},
	})
	if !reflect.DeepEqual(records, []string{in + "a.md", in + "shards/x/01.md"}) ||
		!reflect.DeepEqual(bad, []string{in + "sub/", in + "d", in + "l.md", in + "t.py", mergePathReviews + "s4/a.md", "a.go", in + "d.draft"}) {
		t.Errorf("records %q bad %q", records, bad)
	}
	if got := mergeGate3Status([]byte("?? a b\x00 M c\nd\x00tail")); !reflect.DeepEqual(got, []string{"a b", "c\nd"}) {
		t.Errorf("status %q", got)
	}
}

// Must-not 35, 37, 38: what is not committed and not started.
func TestMergeGate3PersistRefuses(t *testing.T) {
	f := newMergeFreezeFx(t, "dev", basetest.BetweenRuns)
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result {
		t.Error("gate 3 was started")
		return base.Result{}
	})
	want := func(name, persist, gate3, out string) {
		t.Helper()
		head := f.head()
		p, g, got := f.start("x/s3/1-1-code-review.md")
		if p != persist || g != gate3 || !strings.HasPrefix(got, out) || f.head() != head || f.staged() != "" {
			t.Errorf("%s: %s %s %q, want %q; staged %q", name, p, g, got, out, f.staged())
		}
		if strings.Contains(got, "FREEZE-VOID") && strings.Contains(got, "next: ") {
			t.Errorf("%s: the next line: %q", name, got)
		}
	}
	want("no record", "deferred", "none", "PERSIST-DEFERRED: 1-1 waiting for qa and code-review\n")
	f.passed()
	os.Remove(filepath.Join(f.tree, mergePathReviews, "s3", mergeGate3TestQA+".md"))
	mergeRecordPut(t, filepath.Join(f.w.Root, mergePathReviews, "s3", mergeGate3TestQA+".md"), "## Verdict\nPASS\n")
	want("a record under the root alone", "refused", "none", "PERSIST-REFUSED: "+f.w.Root+"/"+mergePathReviews+"s3/"+mergeGate3TestQA+".md is not in the frozen worktree "+f.tree+"\n"+f.next(""))
	f.passed()
	f.put("src/new.go", "x")
	want("a change that is no record", "refused", "none", "PERSIST-REFUSED: the frozen worktree "+f.tree+" holds a change that is no review record: src/new.go\n"+f.next(""))
	os.Remove(filepath.Join(f.tree, "src", "new.go"))
	lock := mergeRecordGit(t, f.w, f.tree, "rev-parse", "--git-path", "index.lock")
	mergeRecordPut(t, lock, "")
	p, _, got := f.start("x/s3/1-1-code-review.md")
	if p != "refused" || !strings.HasPrefix(got, "PERSIST-REFUSED: "+lock+" exists in the frozen worktree "+f.tree+"\n") {
		t.Errorf("index lock: %s %q", p, got)
	}
	os.Remove(lock)

	open := record.CheckpointDir(f.w) + "/OPEN"
	mergeRecordPut(t, f.planPath("1-1-g3-p1"), "nonce: gn\n")
	mergeRecordPut(t, open, "gn\n")
	want("a live gate of the story", "none", "queued", "GATE3-QUEUED: 1-1 (gate gn in flight, OPEN)\n")
	mergeRecordPut(t, open, "\n")
	want("a marker with no gate", "none", "queued", "GATE3-QUEUED: 1-1 (the gate ledger is unreadable)\n")
	os.Remove(open)
	os.Remove(f.planPath("1-1-g3-p1"))

	hook := filepath.Join(f.w.Root, ".git", "hooks", "pre-commit")
	mergeRecordPut(t, hook, "#!/bin/bash\necho the hook says no >&2\necho more >&2\nexit 1\n")
	want("the project's hook refuses", "refused", "none", "PERSIST-REFUSED: commit failed: the hook says no\n"+f.next(""))
	// $PPID is the git that runs the hook: what the hook left prints once that has ended, and only a call that reads to the output's
	// end hears it.
	mergeRecordPut(t, hook, "#!/bin/bash\n(while kill -0 $PPID 2>/dev/null; do sleep 0.05; done; echo the hook says no, late >&2) &\nexit 1\n")
	run, commits := f.w.Run, 0
	f.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "commit") {
			if commits++; !c.ToOutputEnd {
				t.Errorf("%q is not read to its output's end", c.Argv)
			}
		}
		return run(c)
	}
	want("what the hook left prints late", "refused", "none", "PERSIST-REFUSED: commit failed: the hook says no, late\n"+f.next(""))
	if f.w.Run = run; commits != 1 {
		t.Errorf("the commit was seen %d times", commits)
	}
	os.Remove(hook)

	f.plan("1.1-g1-p1", f.pin, "1")
	want("gate-1 plans under two forms", "refused", "none", "PERSIST-REFUSED: gate-1 plans of 1-1 sit under more than one index form\n")
	os.Remove(f.planPath("1.1-g1-p1"))

	f.put("src/a.go", "b\n")
	mergeRecordGit(t, f.w, f.tree, "commit", "-q", "-m", "code", "--", "src/a.go")
	want("a void freeze", "refused", "none", "PERSIST-REFUSED: FREEZE-VOID: HEAD ")
	if res, got := f.run(MergeNextGate3, "3", "--transcript-dir", "t"); res.Exit != 0 || res.Values["persist"] != "refused" || res.Values["gate3"] != "none" || !strings.HasPrefix(got, "PERSIST-REFUSED: FREEZE-VOID: ") || strings.Contains(got, "next: ") {
		t.Errorf("a void freeze, next-gate3: %+v %q", res, got)
	}
	f.plan("1-1-g1-p2", f.head(), "1")
	f.review(mergeGate3TestCode+"-p2", "## Verdict\nAPPROVED\n")
	want("a later gate-1 pass over code", "deferred", "none", "PERSIST-DEFERRED: 1-1 waiting for qa (gate-1 pass 2 reviewed "+f.head()+", ")
	os.Remove(f.planPath("1-1-g2-p1"))
	want("no gate-2 plan", "deferred", "none", "PERSIST-DEFERRED: 1-1 waiting for qa\n")
}

// Must-not 37: a gate of another story in flight lets the records in, and queues the start.
func TestMergeGate3OtherGate(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	f.passed()
	mergeRecordPut(t, record.CheckpointDir(f.w)+"/OPEN", "other\n")
	persist, gate3, out := f.start("x/s3/1-1-code-review.md")
	if persist != "persisted" || gate3 != "queued" || !strings.HasSuffix(out, " paths=2\nGATE3-QUEUED: 1-1 (gate other in flight, OPEN)\n"+f.next("")) {
		t.Errorf("%s %s %q", persist, gate3, out)
	}
}

// Must-not 37: a signal between the add and the end of the commit leaves nothing in the index.
func TestMergeGate3PersistSignal(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	f.passed()
	w, run := f.w, f.w.Run
	atCommit := make(chan string)
	w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "commit" {
				atCommit <- f.staged()
				select {} // the signal comes here
			}
		}
		return run(c)
	}
	go mergeGate3PersistStart(w, "x/s3/1-1-code-review.md", "t")
	if staged := <-atCommit; strings.Count(staged, "\n") != 1 {
		t.Errorf("control, the add staged %q", staged)
	}
	if exit := base.EndOnSignal(w, "ai-dlc", 15); exit != 143 {
		t.Errorf("exit %d", exit)
	}
	git := func(args ...string) string { // the verb's World has stopped for good
		w2, _ := basetest.World(t)
		return mergeRecordGit(t, w2, f.tree, args...)
	}
	if staged := git("diff", "--cached", "--name-only"); staged != "" || git("rev-parse", "HEAD") != f.pin {
		t.Errorf("left in the index: %q", staged)
	}
}

// Must-not 38: of several starters one starts gate 3; a dead starter's lock stops nobody.
func TestMergeGate3StartLock(t *testing.T) {
	f := newMergeFreezeFx(t, "dev")
	row := mergeGate3Row{Index: "1-1", Worktree: f.tree, Base: f.pin, Sprint: "3", StoryFile: mergeFreezeTestStory}
	const n = 8
	var ran atomic.Int32
	ended := make(chan string, n)
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result {
		if ran.Add(1) == 1 {
			for len(ended) < n-1 {
				time.Sleep(time.Millisecond)
			}
		}
		return base.Result{}
	})
	alive := func(pid int) (time.Time, bool) { return time.Time{}, pid < 5000 }
	for i := 0; i < n; i++ {
		for i == n/2 && ran.Load() == 0 { // the second half comes while gate 3 is being started
			time.Sleep(time.Millisecond)
		}
		w := f.w
		w.Lock = base.OSLock(4000+i, alive)
		go func() { gate3, _ := mergeGate3Run(w, row, "t"); ended <- gate3 }()
	}
	for len(ended) < n {
		time.Sleep(time.Millisecond)
	}
	started := 0
	for i := 0; i < n; i++ {
		if <-ended == mergeGate3Started {
			started++
		}
	}
	if out := f.c.Stdout(); ran.Load() != 1 || started != 1 || strings.Count(out, "GATE3-QUEUED: 1-1 (start in progress, lock ") != n-1 || strings.Count(out, "GATE3-STARTED: 1-1\n") != 1 {
		t.Errorf("ran %d, started %d: %q", ran.Load(), started, out)
	}

	lock := record.MergeGate3Lock(record.CheckpointDir(f.w)).Dir
	mergeRecordPut(t, lock+"/pid", "4001\n")
	f.w.Lock = base.OSLock(4000, alive)
	_, out := f.run(func(w base.World, _ []string) base.Result { mergeGate3Run(w, row, "t"); return base.Result{} })
	if want := "GATE3-QUEUED: 1-1 (start in progress, lock " + lock + " pid 4001)\n"; out != want {
		t.Errorf("a live holder: %q, want %q", out, want)
	}
	mergeRecordPut(t, lock+"/pid", "6000\n")
	if got, exit := mergeGate3Run(f.w, row, "t"); got != mergeGate3Started || exit != 0 || ran.Load() != 2 {
		t.Errorf("a dead holder: %s, ran %d", got, ran.Load())
	}

	unlock, err := f.w.Lock(record.MergeGate3Lock(record.CheckpointDir(f.w)))
	if err != nil {
		t.Fatal(err)
	}
	if gate3, exit := mergeGate3Run(f.w, row, "t"); gate3 != mergeGate3Queued || exit != 0 {
		t.Errorf("a start under this process's own: %s, exit %d", gate3, exit)
	}
	unlock()

	odd := f.w
	odd.Root = t.TempDir() + "/a\nb" // the lock error quotes such a name
	held := record.MergeGate3Lock(record.CheckpointDir(odd))
	mergeRecordPut(t, filepath.Dir(held.Dir)+"/x", "")
	if unlock, err = odd.Lock(held); err != nil {
		t.Fatal(err)
	}
	if gate3, exit := mergeGate3Run(odd, row, "t"); gate3 != mergeGate3Queued || exit != 0 {
		t.Errorf("a held lock under a name with a line end: %s, exit %d", gate3, exit)
	}
	unlock()
	for text, held := range map[string]bool{
		"lock /l: held by pid 7 after waiting 0s": true, "lock /l: this process already holds it": true,
		"lock /l: held by pid 7 after waiting 0s: no room": false, "lock /l: no room": false, "mkdir /l: permission denied": false,
		"mkdir /held by pid 7 after waiting 0s: permission denied": false, "lock /l: held by pid 7 after waiting 1m0.5s": true,
	} {
		if got := mergeGate3Held(text); got != held {
			t.Errorf("%q: held %v", text, got)
		}
	}
}

// Must-not 38, 40: a start lock that cannot be made starts nothing, and is no gate in flight.
func TestMergeGate3NoLock(t *testing.T) {
	f := mergeFreezeFxOf(t, mergeFreezeMovedOn, "dev")
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result {
		t.Error("gate 3 was started")
		return base.Result{}
	})
	dir := record.CheckpointDir(f.w)
	mergeRecordPut(t, dir, "a file")
	res, out := f.run(MergeNextGate3, "3", "--transcript-dir", "t")
	want := "GATE3-REFUSED: 1-1 (the start lock " + record.MergeGate3Lock(dir).Dir + " cannot be taken: "
	if res.Exit != 2 || res.Values["gate3"] != "refused" || res.Values["persist"] != "none" || !strings.HasPrefix(out, want) || !strings.HasSuffix(out, ")\n"+f.next("")) || strings.Contains(out, "QUEUED") {
		t.Errorf("%+v %q", res, out)
	}
	if persist, gate3, out := f.start("x/s3/1-1-code-review.md"); persist != "none" || gate3 != "refused" || !strings.HasPrefix(out, want) {
		t.Errorf("after a merge: %s %s %q", persist, gate3, out)
	}
	os.Remove(dir)
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result { return base.Result{} })
	if res, out = f.run(MergeNextGate3, "3", "--transcript-dir", "t"); res.Exit != 0 || out != "GATE3-STARTED: 1-1\n" {
		t.Errorf("with the directory free: %+v %q", res, out)
	}
}

// mergeFreezeClosedFS cannot read what lies at one path.
type mergeFreezeClosedFS struct {
	base.FS
	at string
}

func (c mergeFreezeClosedFS) ReadFile(path string) ([]byte, error) {
	if path == c.at {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	}
	return c.FS.ReadFile(path)
}

func (c mergeFreezeClosedFS) ReadDir(path string) ([]string, error) {
	if path == c.at {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrPermission}
	}
	return c.FS.ReadDir(path)
}

// Must-not 38, 39: a review file that cannot be read refuses the whole run; one with no single verdict leaves its
// story out.
func TestMergeNextGate3Refuses(t *testing.T) {
	f := newMergeFreezeFx(t, "dev")
	f.passed()
	for _, n := range []string{"1-2-g1-p1", "1-3-g1-p1"} {
		f.plan(n, f.pin, "skip")
	}
	f.plan("1-2-g2-p1", f.pin, "2")
	f.plan("1-3-g2-p1", f.pin, "2")
	f.review("1-3-qa-validation", "## Verdict\nPASS\n")
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result { return base.Result{} })
	second := strings.ReplaceAll(f.next(""), " 1-1 3 ", " 1-2 3 ")
	third := strings.ReplaceAll(f.next(""), " 1-1 3 ", " 1-3 3 ")
	file := f.tree + "/" + mergePathReviews + "s3/1-2-qa-validation.md"
	head, open := f.head(), f.w.FS
	for _, c := range []struct {
		name, text string
		closed     bool
		exit       int
		lines      string
	}{
		{"a line that is no UTF-8 text", "caf\xe9\nVerdict: PASS\n", false, 0, second + third},
		{"two verdicts", "Verdict: PASS\nVerdict: NEEDS_REWORK\n", false, 0, third},
		{"closed", "Verdict: PASS\n", true, 2, "REFUSED: " + file + " cannot be read, so it carries no verdict to read [owner: lead]\n"},
		{"no verdict line", "PASS\n", false, 0, third},
	} {
		f.review("1-2-qa-validation", c.text)
		f.w.FS = open
		if c.closed {
			f.w.FS = mergeFreezeClosedFS{open, file}
		}
		if res, out := f.run(MergeNextGate3, "3"); res.Exit != c.exit || out != f.next("")+c.lines || (res.Values != nil) != (c.exit == 0) {
			t.Errorf("%s: %+v %q", c.name, res, out)
		}
		if c.exit == 0 {
			continue
		}
		if res, out := f.run(MergeNextGate3, "3", "--transcript-dir", "t"); res.Exit != c.exit || out != c.lines || f.head() != head || res.Values != nil {
			t.Errorf("%s, to start: %+v %q", c.name, res, out)
		}
		if _, out := f.run(func(w base.World, _ []string) base.Result {
			mergeGate3NextLines(w, "x/s3/1-1-code-review.md")
			return base.Result{}
		}); out != "" {
			t.Errorf("%s, after a merge: %q", c.name, out)
		}
	}
	f.w.FS = mergeFreezeClosedFS{open, record.MergePlanDir(f.w, "3")}
	if res, out := f.run(MergeNextGate3, "3"); res.Exit != 2 || !strings.HasPrefix(out, "REFUSED: the gate-transition plans of sprint 3 cannot be read: ") {
		t.Errorf("a closed plan directory: %+v %q", res, out)
	}
	if persist, gate3, out := f.start("x/s3/1-1-code-review.md"); persist != "refused" || gate3 != "none" || !strings.HasPrefix(out, "PERSIST-REFUSED: the plan directory ") {
		t.Errorf("a closed plan directory, persist: %s %s %q", persist, gate3, out)
	}
}

// Must-not 37 to 39: a plan of the story that is there and cannot be read refuses before anything is written.
func TestMergeGate3PlanClosed(t *testing.T) {
	f := newMergeFreezeFx(t, "dev", basetest.BetweenRuns)
	f.passed()
	f.plan("1-1-g3-p1", f.pin, "3")
	started := 0
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result { started++; return base.Result{} })
	open := record.CheckpointDir(f.w) + "/OPEN"
	for _, c := range []struct {
		plan, next, persist string // with the plan absent: the lines of the verb, and what becomes of the records
	}{
		{"1-1-g1-p1", "", "deferred"},
		{"1-1-g2-p1", "", "deferred"},
		{"1-1-g3-p1", f.next(""), "persisted"},
	} {
		path := f.planPath(c.plan)
		f.eachPlan(path, func(state string) {
			says := "the plan " + path + " cannot be read: "
			res, out := f.run(MergeNextGate3, "3")
			if state == "closed" {
				if res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: "+says) {
					t.Errorf("%s, %s: %+v %q", c.plan, state, res, out)
				}
				if res, out = f.run(MergeNextGate3, "3", "--transcript-dir", "t"); res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: "+says) {
					t.Errorf("%s, %s, to start: %+v %q", c.plan, state, res, out)
				}
			} else if want := map[string]string{"readable": "", "absent": c.next}[state]; res.Exit != 0 || out != want {
				t.Errorf("%s, %s: %+v %q, want %q", c.plan, state, res, out, want)
			}
			for _, live := range []bool{true, false} {
				os.Remove(open)
				if live {
					mergeRecordPut(t, open, "n-1-1-g3-p1\n")
				}
				persist, gate3, out := f.start("x/s3/1-1-code-review.md")
				moved := f.head() != f.pin
				switch {
				case state == "closed":
					if persist != "refused" || gate3 != "none" || moved || !strings.HasPrefix(out, "PERSIST-REFUSED: "+says) {
						t.Errorf("%s, %s, live %v: %s %s moved %v %q", c.plan, state, live, persist, gate3, moved, out)
					}
				case state == "readable" && live:
					if persist != "none" || gate3 != "queued" || moved {
						t.Errorf("%s, %s: %s %s moved %v %q", c.plan, state, persist, gate3, moved, out)
					}
				case state == "readable":
					if persist != "persisted" || !moved {
						t.Errorf("%s, %s: %s moved %v %q", c.plan, state, persist, moved, out)
					}
				default:
					if persist != c.persist || moved != (c.persist == "persisted") {
						t.Errorf("%s, %s, live %v: %s moved %v %q", c.plan, state, live, persist, moved, out)
					}
				}
				if state != "absent" && started != 0 {
					t.Errorf("%s, %s: gate 3 was started", c.plan, state)
				}
				f.back(f.pin)
				f.passed()
			}
			os.Remove(open)
			started = 0
		})
	}
}
