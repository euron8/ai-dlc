package round

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// mergeReviewPersistFx is a story at the end of gates 1 and 2: its shard directory, its two review files and its
// plans, all of one frozen worktree.
type mergeReviewPersistFx struct {
	*mergeReviewMainFx
	records, code, qa, story string
	given                    string // the review directory by another name
	manifest                 []byte
}

func newMergeReviewPersistFx(t *testing.T, why ...basetest.WhyChange) *mergeReviewPersistFx {
	t.Helper()
	install := mergeReviewMainInstall()
	p := &mergeReviewPersistFx{story: "st/story-1-1-one.md"}
	install[p.story] = "status: dev\n## Acceptance Criteria\n1. one\n"
	p.mergeReviewMainFx = newMergeReviewMainFx(t, "code-review", 2, install, nil, why...)
	p.records = p.tree + "/" + mergePathReviews + "s1"
	p.code, p.qa = p.records+"/1-1-code-review.md", p.records+"/1-1-qa-validation.md"

	// The shard directory moves into the frozen worktree.
	dir := p.records + "/shards/" + filepath.Base(p.dir)
	err := os.MkdirAll(filepath.Dir(dir), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(p.dir, dir); err != nil {
		t.Fatal(err)
	}
	if p.manifest, err = os.ReadFile(record.PartDiffManifestPath(dir)); err != nil {
		t.Fatal(err)
	}
	p.dir, p.out, p.given = dir, p.code, p.w.Root+"/by-another-name"
	if err := os.Symlink(p.records, p.given); err != nil {
		t.Fatal(err)
	}

	config := filepath.Join(p.w.Root, ".git", "config")
	text, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, config, string(text)+"[user]\n\tname = t\n\temail = t@t\n")
	for _, gate := range []string{"1", "2"} {
		name := "1-1-g" + gate + "-p1"
		mergeRecordPut(t, record.MergePlanDir(p.w, "1")+"/"+name+".plan",
			"gate: "+gate+"\nnonce: n-"+name+"\nsha: "+p.sha+"\nworktree: "+p.tree+"\nbase: "+p.base+"\nstory-file: "+p.story+"\n")
	}
	k := "run." + filepath.Base(p.qa) + "."
	mergeRecordPut(t, filepath.Join(p.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"),
		k+"sha: "+p.sha+"\n"+k+"invocation: python3 -m pytest\n"+k+"result: 812 passed, 3 skipped\n")
	return p
}

// ready puts the worktree back on the frozen sha with the shards written, the other gate's review file there and the
// asked one's still to come: the merge writes it, the serial check reads it.
func (p *mergeReviewPersistFx) ready() {
	p.t.Helper()
	mergeRecordGit(p.t, p.w, p.tree, "reset", "-q", "--hard", p.sha)
	p.gate = "qa"
	mergeRecordPut(p.t, p.qa, mergeReviewSerialText(p.mergeReviewMainFx))
	p.gate = "code-review"
	mergeRecordPut(p.t, record.PartDiffManifestPath(p.dir), string(p.manifest))
	p.put()
	mergeRecordPut(p.t, p.code, "## Verdict\nAPPROVED\n")
}

func (p *mergeReviewPersistFx) git(args ...string) string {
	return mergeRecordGit(p.t, p.w, p.tree, args...)
}

func (p *mergeReviewPersistFx) next() string {
	return "next: " + mergeProgram + " gate transition 1-1 3 -C " + p.tree + " --base " + p.base + " --sprint 1 --story-file " + p.story + " --transcript-dir <transcript dir>\n"
}

// mergeReviewPersistVerb asks one of the two verbs about the story: what it says for itself, and its values less
// the two the start sets.
type mergeReviewPersistVerb struct {
	name   string
	ask    func(p *mergeReviewPersistFx, more ...string) (base.Result, string)
	says   func(p *mergeReviewPersistFx) string
	record string // the file name the answer's record ends in
}

// The merge is given its review file by a name that holds no sprint; the serial check is given the sprint's own.
func mergeReviewPersistVerbs() []mergeReviewPersistVerb {
	return []mergeReviewPersistVerb{
		{"the merge", func(p *mergeReviewPersistFx, more ...string) (base.Result, string) {
			_ = os.Remove(p.code)
			p.gate = "code-review"
			return p.run(MergeReview, append([]string{p.dir, "--gate", "code-review", "--out", p.given + "/" + filepath.Base(p.code)}, more...)...)
		}, func(p *mergeReviewPersistFx) string {
			return "MERGED: " + p.code + " verdict=APPROVED parts=2 findings=0 sha=" + p.sha + "\n"
		}, "1-1-code-review.md"},
		{"the serial check", func(p *mergeReviewPersistFx, more ...string) (base.Result, string) {
			return p.run(MergeCheckSerial, append([]string{p.qa, "--gate", "qa"}, more...)...)
		}, func(p *mergeReviewPersistFx) string { return "SERIAL-OK: " + p.qa + " verdict=PASS\n" }, "1-1-qa-validation.md"},
	}
}

// Must-not 35, 37 to 40: after either verb the records are committed and gate 3 is started, and whatever becomes of
// that, the verb's own answer stands.
func TestMergeReviewPersist(t *testing.T) {
	p := newMergeReviewPersistFx(t, basetest.BetweenRuns)
	startLock := record.MergeGate3Lock(record.CheckpointDir(p.w)).Dir
	var args []string
	answer := base.Result{}
	basetest.Stub(t, MergeGateTransitionVerb, func(w base.World, a []string) base.Result {
		args = a
		w.Stdout.Write([]byte("said\n"))
		return answer
	})
	want := []string{"1-1", "3", "-C", p.tree, "--base", p.base, "--sprint", "1", "--story-file", p.story, "--transcript-dir", "t dir"}
	for _, v := range mergeReviewPersistVerbs() {
		for _, c := range []struct {
			name           string
			exit           int
			locked         bool
			more           []string
			persist, gate3 string
			out            func() string
		}{
			{"started", 0, false, []string{"--transcript-dir", "t dir"}, "persisted", "started", func() string { return "GATE3-STARTED: 1-1\nsaid\n" }},
			{"refused", 1, false, []string{"--transcript-dir", "t dir"}, "persisted", "refused", func() string { return "GATE3-REFUSED: 1-1 rc=1\nsaid\n" + p.next() }},
			{"no start lock to be had", 0, true, []string{"--transcript-dir", "t dir"}, "persisted", "refused", nil},
			{"nobody to start it for", 0, false, nil, "none", "none", p.next},
		} {
			name := v.name + ", " + c.name
			p.ready()
			args, answer = nil, base.Result{Exit: c.exit}
			lock := p.w.Lock
			if c.locked {
				p.w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("no room") }
			}
			res, out := v.ask(p, c.more...)
			p.w.Lock = lock
			if res.Exit != 0 || res.Values["persist"] != c.persist || res.Values["gate3"] != c.gate3 || !strings.HasSuffix(res.Values["record"], "/s1/"+v.record) || res.Values["result"] == "" {
				t.Errorf("%s: %+v", name, res)
			}
			own, after, _ := strings.Cut(out, v.says(p))
			if own+v.says(p)+after != out {
				t.Errorf("%s: %q does not hold %q", name, out, v.says(p))
			}
			head, line := p.git("rev-parse", "HEAD"), ""
			if c.persist == "persisted" {
				line = "PERSISTED: 1-1 sha=" + head + " parent=" + p.sha + " paths=6\n"
				held := strings.Split(p.git("show", "--name-only", "--format=", "HEAD"), "\n")
				in := mergePathReviews + "s1/"
				key := in + "shards/" + filepath.Base(p.dir) + "/"
				if files := []string{in + "1-1-code-review.md", in + "1-1-qa-validation.md", record.PartDiffManifestPath(key[:len(key)-1]), key + "1.md", key + "2.md", key + "cross.md"}; !reflect.DeepEqual(held, files) {
					t.Errorf("%s: committed %q", name, held)
				}
			} else if head != p.sha {
				t.Errorf("%s: something was committed", name)
			}
			if staged := p.git("diff", "--cached", "--name-only"); staged != "" {
				t.Errorf("%s: left in the index: %q", name, staged)
			}
			if c.out != nil && after != line+c.out() {
				t.Errorf("%s: %q, want %q", name, after, line+c.out())
			}
			if c.locked && (!strings.HasPrefix(after, line+"GATE3-REFUSED: 1-1 (the start lock "+startLock+" cannot be taken: no room)\n"+p.next()) || args != nil) {
				t.Errorf("%s: %q, started with %q", name, after, args)
			}
			if starts := c.more != nil && !c.locked; starts != reflect.DeepEqual(args, want) || !starts && args != nil {
				t.Errorf("%s: started with %q", name, args)
			}
		}
	}

	// The merge that finds its own file there starts gate 3 as well.
	p.ready()
	if res, _ := mergeReviewPersistVerbs()[0].ask(p); res.Exit != 0 {
		t.Fatalf("%+v", res)
	}
	answer = base.Result{}
	res, out := p.run(MergeReview, p.dir, "--gate", "code-review", "--out", p.code, "--transcript-dir", "t dir")
	if res.Values["result"] != "unchanged" || res.Values["persist"] != "persisted" || res.Values["gate3"] != "started" || !strings.HasSuffix(out, "GATE3-STARTED: 1-1\nsaid\n") {
		t.Errorf("unchanged: %+v %q", res, out)
	}

	// The serial check hands on the path it was given: a name with no sprint in it starts nothing.
	p.ready()
	args = nil
	p.w.Cwd, p.w.FS = p.records, base.OSFS(p.records)
	run := p.w.Run
	p.w.Run = func(c base.Cmd) base.Out {
		if !strings.HasPrefix(c.Dir, "/") {
			c.Dir = filepath.Join(p.records, c.Dir)
		}
		return run(c)
	}
	res, out = p.run(MergeCheckSerial, "./"+filepath.Base(p.qa), "--gate", "qa", "--transcript-dir", "t dir")
	if res.Exit != 0 || res.Values["persist"] != "none" || res.Values["gate3"] != "none" || !strings.HasSuffix(out, "SERIAL-OK: ./"+filepath.Base(p.qa)+" verdict=PASS\n") || args != nil || p.git("rev-parse", "HEAD") != p.sha {
		t.Errorf("a path with no sprint: %+v %q", res, out)
	}
}
