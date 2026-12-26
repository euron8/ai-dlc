package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// With a transcript directory every plan of the sprint is read first: one that is there and cannot be read, or whose
// worktree holds a zero byte, refuses with nothing written, committed or started. Must-not 37 to 40
func TestMergeGate3PlansFirst(t *testing.T) {
	p := newMergeReviewPersistFx(t)
	started := 0
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result { started++; return base.Result{} })
	dir := record.MergePlanDir(p.w, "1") + "/"
	own, err := os.ReadFile(dir + "1-1-g2-p1.plan")
	if err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, dir+"1-2-g2-p1.plan", string(own))
	mergeRecordPut(t, dir+"1-1-g3-p1.plan", "nonce: a\nsha: "+p.base+"\n")
	mergeRecordPut(t, dir+"1-1-g3-p2.plan", "nonce: b\nsha: "+p.base+"\n")
	open := p.w.FS
	verbs := append(mergeReviewPersistVerbs(), mergeReviewPersistVerb{name: "the next gate 3", ask: func(p *mergeReviewPersistFx, more ...string) (base.Result, string) {
		return p.run(MergeNextGate3, append([]string{"1"}, more...)...)
	}})
	for _, v := range verbs {
		for _, plan := range []string{"", "1-1-g1-p1", "1-1-g2-p1", "1-1-g3-p1", "1-2-g2-p1"} {
			for _, zero := range []bool{false, true} {
				if zero && !strings.Contains(plan, "-g2-") {
					continue
				}
				name, path := v.name+", plan "+plan, dir+plan+".plan"
				p.ready()
				started = 0
				says := ""
				switch {
				case zero:
					name += " with a zero byte"
					mergeRecordPut(t, path, strings.Replace(string(own), "worktree: ", "worktree: \x00", 1))
					says = "REFUSED: the plan " + path + " holds a zero byte [owner: lead]\n"
				case plan != "":
					p.w.FS = mergeFreezeClosedFS{open, path}
					says = "REFUSED: the plan " + path + " cannot be read: "
				}
				res, out := v.ask(p, "--transcript-dir", "t dir")
				p.w.FS = open
				if zero {
					mergeRecordPut(t, path, string(own))
				}
				_, there := os.Stat(p.code)
				moved := p.git("rev-parse", "HEAD") != p.sha
				if plan == "" {
					if res.Exit != 0 || res.Values["persist"] != "persisted" || started != 1 || !moved || there != nil {
						t.Errorf("%s: %+v %q", name, res, out)
					}
					continue
				}
				if res.Exit != 2 || res.Values["persist"] != "" || started != 0 || strings.Count(out, "REFUSED") != 1 || !strings.Contains(out, says) || !strings.HasSuffix(out, " [owner: lead]\n") {
					t.Errorf("%s: %+v %q", name, res, out)
				}
				if strings.Contains(out, "MERGED") || strings.Contains(out, "SERIAL-OK") || strings.Contains(out, "next: ") || strings.Contains(out, "\x00") {
					t.Errorf("%s said more than the refusal: %q", name, out)
				}
				if moved || p.git("diff", "--cached", "--name-only") != "" {
					t.Errorf("%s: something was committed or staged", name)
				}
				if written := there == nil; written != (v.name != "the merge") {
					t.Errorf("%s: the review file is there: %v", name, written)
				}
			}
		}
	}

	// Asked for the lines alone, the earlier story's line is not printed either.
	p.ready()
	p.w.FS = mergeFreezeClosedFS{open, dir + "1-2-g2-p1.plan"}
	if res, out := p.run(MergeNextGate3, "1"); res.Exit != 2 || !strings.HasPrefix(out, "REFUSED: the plan "+dir+"1-2-g2-p1.plan cannot be read: ") || strings.Count(out, "\n") != 1 {
		t.Errorf("the lines alone: %+v %q", res, out)
	}
	p.w.FS = open

	// A zero byte in a plan of any gate.
	for _, plan := range []string{"1-1-g1-p1", "1-1-g2-p1", "1-1-g3-p1"} {
		for _, key := range []string{record.MergePlanSha, record.MergePlanGate, record.MergePlanNonce} {
			was, err := os.ReadFile(dir + plan + ".plan")
			if err != nil {
				t.Fatal(err)
			}
			text := strings.Replace(string(was), key+": ", key+": \x00", 1)
			if text == string(was) {
				text = key + ": \x00\n" + text
			}
			for _, more := range [][]string{nil, {"--transcript-dir", "t dir"}} {
				p.ready()
				started = 0
				mergeRecordPut(t, dir+plan+".plan", text)
				res, out := p.run(MergeNextGate3, append([]string{"1"}, more...)...)
				mergeRecordPut(t, dir+plan+".plan", string(was))
				if res.Exit != 2 || started != 0 || out != "REFUSED: the plan "+dir+plan+".plan holds a zero byte [owner: lead]\n" || p.git("rev-parse", "HEAD") != p.sha {
					t.Errorf("a zero byte in %s of %s, %v: %+v %q", key, plan, more, res, out)
				}
			}
		}
	}

	// The lines after a merge that starts nothing leave out a story whose value holds a zero byte.
	mergeRecordPut(t, dir+"1-2-g1-p1.plan", "gate: skip\nsha: "+p.sha+"\n")
	mergeRecordPut(t, p.records+"/1-2-qa-validation.md", "## Verdict\nPASS\n")
	line := strings.Replace(p.next(), " 1-1 3 ", " 1-2 3 ", 1)
	for _, key := range []string{"", "worktree: ", "base: ", "story-file: "} {
		text, want := string(own), line
		if key != "" {
			text, want = strings.Replace(text, key, key+"\x00", 1), ""
		}
		mergeRecordPut(t, dir+"1-2-g2-p1.plan", text)
		_, out := p.run(func(w base.World, _ []string) base.Result { mergeGate3NextLines(w, p.code); return base.Result{} })
		if strings.Contains(out, "\x00") || strings.Contains(out, line) != (want != "") {
			t.Errorf("the lines after a merge, a zero byte in %q: %q", key, out)
		}
	}
	mergeRecordPut(t, dir+"1-2-g2-p1.plan", string(own))

	// A review file with no sprint or no story in its path has no plan to read, and neither has a sprint with no plan
	// directory.
	p.w.FS = mergeFreezeClosedFS{open, dir + "1-1-g2-p1.plan"}
	for file, ready := range map[string]bool{"x/s1/1-1-code-review.md": false, "x/s2/1-1-code-review.md": true, "x/1-1-code-review.md": true, "x/s1/other.md": true} {
		if r := mergeGate3Ready(p.w, file); (r == nil) != ready {
			t.Errorf("%s: %+v", file, r)
		}
	}
}

// A live holder of the start lock queues the start, also when the lock lies behind a link: the checkpoint directory,
// the state tree or the project root. Must-not 38, 40
func TestMergeGate3StartLockLinked(t *testing.T) {
	basetest.Stub(t, MergeGateTransitionVerb, func(base.World, []string) base.Result { return base.Result{} })
	for _, what := range []string{"none", "the checkpoint directory", "the state tree", "the root"} {
		f := newMergeFreezeFx(t, "dev")
		w := f.w
		at := map[string]string{"the checkpoint directory": record.CheckpointDir(w), "the state tree": record.OutputPath(w, ""), "the root": w.Root}[what]
		at = strings.TrimSuffix(at, "/")
		switch {
		case what == "the root":
			w.Root = filepath.Dir(f.tree) + "/root"
			if err := os.Symlink(at, w.Root); err != nil {
				t.Fatal(err)
			}
		case at != "":
			if err := os.MkdirAll(at, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(at, at+".real"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(at+".real", at); err != nil {
				t.Fatal(err)
			}
		}
		lock := record.MergeGate3Lock(record.CheckpointDir(w)).Dir
		row := mergeGate3Row{Index: "1-1", Worktree: f.tree, Base: f.pin, Sprint: "3", StoryFile: mergeFreezeTestStory}
		ask := func() (gate3 string, exit int, out string) {
			before := len(f.c.Stdout())
			gate3, exit = mergeGate3Run(w, row, "t")
			return gate3, exit, f.c.Stdout()[before:]
		}
		if gate3, exit, out := ask(); gate3 != mergeGate3Started || exit != 0 {
			t.Errorf("%s, free: %s %d %q", what, gate3, exit, out)
		}
		unlock, err := w.Lock(record.MergeGate3Lock(record.CheckpointDir(w)))
		if err != nil {
			t.Fatal(err)
		}
		if gate3, exit, out := ask(); gate3 != mergeGate3Queued || exit != 0 || !strings.HasPrefix(out, "GATE3-QUEUED: 1-1 (start in progress, lock "+lock+" pid ") {
			t.Errorf("%s, held here: %s %d %q", what, gate3, exit, out)
		}
		unlock()
		mergeRecordPut(t, lock+"/pid", "1\n") // a process that is always there
		w.Lock = base.OSLock(os.Getpid(), base.OSAlive)
		if gate3, exit, out := ask(); gate3 != mergeGate3Queued || exit != 0 || out != "GATE3-QUEUED: 1-1 (start in progress, lock "+lock+" pid 1)\n" {
			t.Errorf("%s, held by another: %s %d %q", what, gate3, exit, out)
		}
	}
}

// A worktree spelled through a link and "..", a sprint directory that is a file, and a zero byte in a plan's sha.
// Must-not 35, 36
func TestMergeFreezeOddPlaces(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	f.review(mergeGate3TestQA, "reviewed-sha: "+f.pin+"\n")
	up := filepath.Dir(f.tree)
	mergeRecordGit(t, f.w, "", "worktree", "add", "-q", "--detach", up+"/else/dev", f.pin)
	if err := os.MkdirAll(up+"/else/in", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("else/in", up+"/lnk"); err != nil {
		t.Fatal(err)
	}
	if res, out := f.story(f.tree); res.Exit != 0 || res.Values["freeze"] != mergeFreezeHeld {
		t.Fatalf("the plain worktree: %+v %q", res, out)
	}
	if res, out := f.story(up + "/lnk/../dev"); res.Exit != 1 || res.Values["freeze"] != mergeFreezeVoid || !strings.HasPrefix(out, "FREEZE-VOID: "+up+"/lnk/../dev is not the worktree the gate-2 plan names, "+f.tree+" (") {
		t.Errorf("a link and ..: %+v %q", res, out)
	}
	f.plan("1-1-g2-p1", f.pin+"\x00", "2")
	if res, out := f.story(f.tree); res.Exit != 2 || res.Values != nil {
		t.Errorf("a zero byte in the plan's sha: %+v %q", res, out)
	}
	sprint := filepath.Dir(record.MergePlanDir(f.w, "3"))
	if err := os.RemoveAll(sprint); err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, sprint, "a file")
	if res, out := f.story(f.tree); res.Exit != 2 || res.Values != nil || !strings.HasPrefix(out, "REFUSED: --freeze-story: the plan directory ") {
		t.Errorf("a sprint directory that is a file: %+v %q", res, out)
	}
}

// A plan with a zero byte, or named for two gates, is refused wherever the freeze would have passed over it.
func TestMergeFreezePlanOdd(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	f.review(mergeGate3TestQA, "reviewed-sha: "+f.pin+"\n## Verdict\nPASS\n")
	f.commit() // records only: every plan that names the worktree is asked
	f.plan("1-1-g2-p1", f.pin, "2")
	for _, plan := range []string{"1-1-g1-p2", "1.1-g2-p1", "9-9-g2-p1", "1-1-g2-p1-g3-p2", "1-1-g1-p2-g1-p3"} {
		for name, sha := range map[string]string{"plain": f.pin, "a zero byte after": f.pin + "\x00", "a zero byte inside": f.pin[:7] + "\x00" + f.pin[7:]} {
			f.plan(plan, sha, "2")
			want := name != "plain" || strings.Count(plan, "-g") > 1
			for verb, run := range map[string]func() (base.Result, string){
				"story": func() (base.Result, string) { return f.story(f.tree) },
				"check": func() (base.Result, string) { return f.run(MergeFreezeCheck, f.tree, f.pin) },
			} {
				if verb == "story" && plan == "9-9-g2-p1" {
					continue // another story's plan
				}
				if res, out := run(); (res.Exit == 2) != want {
					t.Errorf("%s, %s, %s: %+v %q", verb, plan, name, res, out)
				}
			}
			if err := os.Remove(f.planPath(plan)); err != nil {
				t.Fatal(err)
			}
		}
	}
}
