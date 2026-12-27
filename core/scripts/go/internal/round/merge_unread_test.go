package round

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// mergeUnreadTest is one thing that fails: a file or directory whose path ends in Path, for one operation, or
// each git whose words hold one of the texts of Git, parted by "|". A Path that ends in / or . fails wherever a path holds it.
type mergeUnreadTest struct {
	Name, Op, Path, Git string
	Readable            int    // the exit when nothing fails
	After               int    // how many times it is answered before it fails
	In                  string // the function it fails in, "" for any: only what that one asks is counted
	Once                bool   // only that one time, and it is answered after it again
	Again               []int  // and more runs of the same: each fails once, after so many answers
	Build               func(t *testing.T) (*base.World, func() base.Result)
	Wrote               string // a path below the root that a refusal leaves unmade
}

type mergeUnreadTestFS struct {
	base.FS
	op, path string
	after    int
	hit      *int
	in       string
	once     bool
}

func (x mergeUnreadTestFS) fail(op, path string) error {
	in := strings.TrimRight(x.path, "/.") != x.path && strings.Contains(path, x.path)
	if op != x.op || !in && !strings.HasSuffix(path, x.path) || x.in != "" && !mergeUnreadTestCalledBy(x.in) {
		return nil
	}
	if *x.hit++; *x.hit <= x.after || x.once && *x.hit > x.after+1 {
		return nil
	}
	return &os.PathError{Op: op, Path: path, Err: os.ErrPermission}
}

func (x mergeUnreadTestFS) Stat(path string) (base.Info, error) {
	if err := x.fail("stat", path); err != nil {
		return base.Info{}, err
	}
	return x.FS.Stat(path)
}

func (x mergeUnreadTestFS) Lstat(path string) (base.Info, error) {
	if err := x.fail("lstat", path); err != nil {
		return base.Info{}, err
	}
	return x.FS.Lstat(path)
}

func (x mergeUnreadTestFS) ReadFile(path string) ([]byte, error) {
	if err := x.fail("read", path); err != nil {
		return nil, err
	}
	return x.FS.ReadFile(path)
}

func (x mergeUnreadTestFS) ReadDir(path string) ([]string, error) {
	if err := x.fail("list", path); err != nil {
		return nil, err
	}
	return x.FS.ReadDir(path)
}

func mergeUnreadTestAdv(change func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene) func(t *testing.T) (*base.World, func() base.Result) {
	return func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
		if change != nil {
			s = change(t, s)
		}
		s.save()
		return &s.w, func() base.Result { r, _ := s.merge(); return r }
	}
}

func mergeUnreadTestShard(mode string, count int) func(t *testing.T) (*base.World, func() base.Result) {
	return func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mode, "1", 3)
		if mode == mergeAdvDeriveSubject {
			s = mergeAdvMainTestNew(t, mode, "1", 0)
		}
		s.marks()
		s.save()
		one := s.Shards[0]
		return &s.w, func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), count)
		}
	}
}

func mergeUnreadTestReview(gate string, verb string, change func(f *mergeReviewMainFx)) func(t *testing.T) (*base.World, func() base.Result) {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeReviewMainFx(t, gate, 3, mergeReviewMainInstall(), nil)
		change(f)
		f.put()
		return &f.w, func() base.Result {
			if verb == "check" {
				r, _ := f.run(MergeCheckShard, f.dir, "--gate", gate, f.dir+"/"+f.parts[0]+".md")
				return r
			}
			r, _ := f.merge()
			return r
		}
	}
}

func mergeUnreadTestRecord(verb func(base.World, []string) base.Result, more ...string) func(t *testing.T) (*base.World, func() base.Result) {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, mergeReviewCanonSentinel+"\n"+strings.Join(mergeEraRunSentinels, "\n")+"\n")
		dir := f.shards(f.manifest())
		f.w.Cwd = f.w.Root
		f.script("pytest", "echo 1 passed\n")
		mergeRecordPut(t, f.tree+"/"+mergeReviewCanonConv, "words\n")
		return &f.w, func() base.Result { r, _ := f.run(verb, append([]string{dir}, more...)...); return r }
	}
}

func mergeUnreadTestFreeze(change func(f *mergeFreezeFx), verb func(f *mergeFreezeFx) base.Result) func(t *testing.T) (*base.World, func() base.Result) {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeFreezeFx(t, "dev")
		change(f)
		return &f.w, func() base.Result { return verb(f) }
	}
}

func mergeUnreadTestStory(f *mergeFreezeFx) base.Result { r, _ := f.story(f.tree); return r }

func mergeUnreadTestNext(f *mergeFreezeFx) base.Result {
	r, _ := f.run(MergeNextGate3, "3")
	return r
}

func mergeUnreadTestLater(f *mergeFreezeFx) { // gate 1 judged a later code change
	f.put("code.txt", "changed\n")
	later := f.commit()
	f.back(f.pin)
	f.plan("1-1-g1-p1", later, "skip")
	f.plan("1-1-g2-p1", f.pin, "2")
	f.passed()
}

func mergeUnreadTestGit(git string, cmd base.Cmd) bool {
	for _, text := range strings.Split(git, "|") {
		if text != "" && strings.Contains(strings.Join(cmd.Argv, " ")+" ", text) {
			return true
		}
	}
	return false
}

// What a check reads and cannot read, for any reason but that nothing is there, is a refusal with exit 2: the
// failure is never read as an absent file, an older era, an empty set or a commit that is no ancestor.
func TestMergeUnread(t *testing.T) {
	keys := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		dir := "_bmad" + "-output/planning-artifacts/s9"
		mergeAdvKeysTestPut(t, f.w, dir+"/shards/stories-p1/.era", base.EraToken+"\n")
		mergeAdvKeysTestPut(t, f.w, dir+"/stories-adversarial-p1.md", "## Findings\n\n### CRITICAL\n\n#### nope\n")
		return &f.w, func() base.Result {
			return MergeCheckKeys(f.w, []string{f.w.Root + "/" + dir + "/stories-adversarial-p1.md"})
		}
	}
	dup := func(f *mergeReviewMainFx) { f.files["0"+f.parts[0]+".md"] = f.files[f.parts[0]+".md"] }
	same := func(*mergeReviewMainFx) {}
	critical := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s = s.merged().next("2", mergeAdvMainTestSame)
		s.critical("1")
		return s
	}
	second := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		return s.merged().next("2", mergeAdvMainTestSame)
	}
	three := func(f *mergeFreezeFx) {
		f.passed()
		f.plan("1-1-g3-p1", f.pin, "3")
		f.plan("1-1-g2-p1", f.commit(), "2")
	}
	status := func(f *mergeFreezeFx) { // the story file moved on where QA judged nothing
		f.passed()
		f.put(mergeFreezeTestStory, "status: done\n## Acceptance Criteria\n1. one\n")
		f.commit()
	}
	again := func(t *testing.T) (*base.World, func() base.Result) {
		w, run := mergeUnreadTestReview("code-review", "merge", same)(t)
		if r := run(); r.Exit != 0 {
			t.Fatalf("the first merge: %+v", r)
		}
		return w, run
	}
	sent := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		f.w.Cwd = f.w.Root
		if r, out := f.run(MergeRecordDispatch, "s1-1-1", "HEAD"); r.Exit != 0 {
			t.Fatal(out)
		}
		return &f.w, func() base.Result { return MergeSprintDispatched(f.w, "1") }
	}
	mergeUnreadTestAll(t, []mergeUnreadTest{
		{Name: "check-keys, the era file", Op: "read", Path: "/.era", Readable: 1, Build: keys},
		{Name: "check-keys, the era file's stat", Op: "stat", Path: "/.era", Readable: 1, Build: keys},
		{Name: "check-keys, the shard directories", Op: "list", Path: "/shards", Readable: 1, Build: keys},
		{Name: "shard check, a story", Op: "read", Path: "/S01.md", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, a story's stat", Op: "stat", Path: "/S02.md", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the stories", Op: "list", Path: "/s9/stories", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the sprint", Op: "list", Path: "/s9", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, a shard beside it", Op: "read", Path: "-p1/2.md", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the stat of one", Op: "stat", Path: "-p1/2.md", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the subject manifest", Op: "read", Path: "/requirements-subject.md", Build: mergeUnreadTestShard(mergeAdvDeriveSubject, 0)},
		{Name: "shard check, the manifest's stat", Op: "stat", Path: "/requirements-subject.md", Build: mergeUnreadTestShard(mergeAdvDeriveSubject, 0)},
		{Name: "merge, a story's stat", Op: "stat", Path: "/stories/S03.md", Build: mergeUnreadTestAdv(nil), Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, an entry of the shard directory", Op: "stat", Path: "-p1/09.md", Readable: 1, Wrote: "stories-adversarial-p1.md",
			Build: mergeUnreadTestAdv(func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
				s.write(s.dir()+"/09.md", "x\n")
				return s
			})},
		{Name: "merge, the era file", Op: "read", Path: "-p1/.era", Wrote: "stories-adversarial-p1.md",
			Build: mergeUnreadTestAdv(func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
				s.write(s.dir()+"/.era", base.EraToken+"\n")
				return s
			})},
		{Name: "merge, the pass before", Op: "stat", Path: "/stories-adversarial-p1.md", Build: mergeUnreadTestAdv(second), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, the pass before it diverges from", Op: "stat", Path: "/stories-adversarial-p1.md", Build: mergeUnreadTestAdv(critical), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a shard its content seal reads", Op: "read", Path: "-p1/2.md", After: 1, Build: mergeUnreadTestAdv(nil), Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, a reviewed file", Op: "read", Path: "/stories/S02.md", Build: mergeUnreadTestAdv(nil), Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the text of the pass before", Op: "read", Path: "/stories-adversarial-p1.md", Build: mergeUnreadTestAdv(second), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a snapshot", Op: "read", Path: "/" + record.MergeSnapshotDir + "/", Build: mergeUnreadTestAdv(second), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a snapshot's stat", Op: "stat", Path: "/" + record.MergeSnapshotDir + "/", Build: mergeUnreadTestAdv(second), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge --document, the subject manifest's stat", Op: "stat", Path: "/requirements-subject.md", Readable: 1, Build: func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeSpelledTestScene(t, mergeAdvDeriveDocument, func(s *mergeAdvMainTestScene) {
				s.Files[mergeAdvMainTestSubject] = string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "9", Trunk: "main", Base: strings.Repeat("1", 40),
					Files: []record.PartSubjectFile{{Stem: "SPEC", Path: mergeAdvMainTestDoc}, {Stem: "prd", Path: "docs/" + "p.md"}}}))
			})
			return &s.w, func() base.Result {
				return MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, s.dir()})
			}
		}},
		{Name: "review merge, a second shard of a part", Op: "stat", Path: "/01.md", Readable: 1, Build: mergeUnreadTestReview("code-review", "merge", dup)},
		{Name: "review merge, the frozen sha", Git: " rev-parse ", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the directory of --out", Op: "stat", Path: "/docs/reviews/s1", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, whether --out is in the shard directory", Op: "list", Path: "/docs/reviews", After: 1, Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, what stands at --out", Op: "lstat", Path: "/1-1-code-review.md", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the file at --out", Op: "read", Path: "/1-1-code-review.md", Build: again},
		{Name: "review merge, a shard its content seal reads", Op: "read", Path: "/1.md", After: 1, Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the frozen sha for the era", Git: " rev-parse -q ", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the entry the era is read from", Git: " ls-tree ", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the text the era is read from", Git: " show ", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "review merge, the gate step file", Op: "stat", Path: "/gate-validation.md", Build: mergeUnreadTestReview("code-review", "merge", same)},
		{Name: "QA merge, the sprint its directory names", Op: "stat", Path: "/docs/reviews/s1", Readable: 1, Build: mergeUnreadTestReview("qa", "merge", same)},
		{Name: "QA merge, the role file at the sha", Git: "/qa.md ", Readable: 1, Again: []int{4}, Build: mergeUnreadTestReview("qa", "merge", same)},
		{Name: "QA merge, the conventions", Op: "read", Path: "/" + mergeReviewCanonConv, Readable: 1, Build: mergeUnreadTestReview("qa", "merge", func(f *mergeReviewMainFx) {
			mergeRecordPut(f.t, f.tree+"/"+mergeReviewCanonConv, "words\n")
		})},
		{Name: "review shard check, the target", Op: "stat", Path: "/1.md", Build: mergeUnreadTestReview("code-review", "check", same)},
		{Name: "record-partition, the role file", Git: " show ", Build: mergeUnreadTestRecord(MergeRecordPartition)},
		{Name: "record-partition, its entry", Git: " ls-tree ", Build: mergeUnreadTestRecord(MergeRecordPartition)},
		{Name: "record-run, the conventions", Op: "read", Path: "/" + mergeReviewCanonConv, Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "record-run, the place of its capture", Op: "lstat", Path: "/record-run.", Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "record-run, HEAD", Git: " HEAD^{commit} ", Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "a sprint's dispatch", Op: "stat", Path: "/s1-1-1", Build: sent},
		{Name: "freeze of a story, a later gate 1", Git: " merge-base ", Readable: 1, Build: mergeUnreadTestFreeze(mergeUnreadTestLater, mergeUnreadTestStory)},
		{Name: "freeze of a story, two plans of one pass", Git: " merge-base ", Readable: 1, Build: mergeUnreadTestFreeze(func(f *mergeFreezeFx) {
			f.passed()
			f.put("code.txt", "changed\n")
			f.plan("1.1-g2-p1", f.commit(), "2")
			f.back(f.pin)
		}, mergeUnreadTestStory)},
		{Name: "freeze of a story, the QA record", Op: "stat", Path: "/1-1-qa-validation.md", Again: []int{0}, Build: mergeUnreadTestFreeze((*mergeFreezeFx).passed, mergeUnreadTestStory)},
		{Name: "next-gate3, the commits' order", Git: " merge-base ", Build: mergeUnreadTestFreeze(three, mergeUnreadTestNext)},
		{Name: "next-gate3, the QA record", Op: "stat", Path: "/1-1-qa-validation.md", Build: mergeUnreadTestFreeze((*mergeFreezeFx).passed, mergeUnreadTestNext)},
		{Name: "freeze of a story, both commits at once", Git: " rev-parse HEAD^{commit} ", Build: mergeUnreadTestFreeze((*mergeFreezeFx).passed, mergeUnreadTestStory)},
		{Name: "freeze of a story, the story file", Git: " show ", Build: mergeUnreadTestFreeze(status, mergeUnreadTestStory)},
		{Name: "freeze-check, the worktree a plan names", Op: "stat", Path: "/dev", After: 3, Again: []int{1}, Build: mergeUnreadTestFreeze(status, func(f *mergeFreezeFx) base.Result {
			r, _ := f.run(MergeFreezeCheck, f.tree, f.pin)
			return r
		})},
		{Name: "freeze-check, HEAD", Git: " HEAD^{commit} ", Build: mergeUnreadTestFreeze((*mergeFreezeFx).passed, func(f *mergeFreezeFx) base.Result {
			r, _ := f.run(MergeFreezeCheck, f.tree, f.pin)
			return r
		})},
	})
}

// mergeUnreadTestAll runs each case twice: readable, and with the one thing failing.
func mergeUnreadTestAll(t *testing.T, cases []mergeUnreadTest) {
	for _, c := range cases {
		for _, n := range c.Again {
			c.Name, c.After, c.Once, c.Again = c.Name+", once", n, true, nil
			cases = append(cases, c)
		}
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			basetest.Beside(t)
			if _, run := c.Build(t); true {
				if r := run(); r.Exit != c.Readable {
					t.Errorf("readable: %+v", r)
				}
			}
			w, run := c.Build(t)
			hit := 0
			w.FS = mergeUnreadTestFS{w.FS, c.Op, c.Path, c.After, &hit, c.In, c.Once}
			git := w.Run
			w.Run = func(cmd base.Cmd) base.Out {
				if mergeUnreadTestGit(c.Git, cmd) {
					if hit++; hit == c.After+1 || hit > c.After && !c.Once {
						return base.Out{Exit: 128}
					}
				}
				return git(cmd)
			}
			if r := run(); r.Exit != 2 || hit <= c.After {
				t.Errorf("not readable: %d failed, %+v", hit, r)
			}
			if c.Wrote != "" {
				if _, err := os.Stat(w.Root + "/" + mergeAdvMainTestSprint + "/" + c.Wrote); err == nil {
					t.Error("a pass was written")
				}
			}
		})
	}
}

// The project a sprint's view is read in is not told from a place that could not be asked.
func TestMergeUnreadRoot(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	c.SetEnv("AI_DLC_ENTRY_DIR", w.Root+"/scripts/ai-dlc")
	hit, inner := 0, w.FS
	for _, path := range []string{"", w.Root + "/scripts/.claude", "/skills/ai-dlc/SKILL.md"} {
		w.FS = mergeUnreadTestFS{inner, "stat", path, 0, &hit, "", false}
		if path == "" {
			w.FS = inner
		}
		if view, err := mergeReviewBindWorld(w); (err != nil) != (path != "") || err == nil && view.Root != w.Root {
			t.Errorf("%q: %s %v", path, view.Root, err)
		}
	}
	if hit == 0 {
		t.Error("nothing failed")
	}
}

// The lead's recorded dispatch, and the finished cross shard beside the one checked.
func TestMergeUnreadBeside(t *testing.T) {
	basetest.Beside(t)
	f, rec, run := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	mergeRecordPut(t, rec, run+"dispatch: "+f.base+"\n")
	args := []string{f.out, "--gate", "qa", "--lead-range", "-", f.sha}
	if r, out := f.run(MergeCheckSerial, args...); r.Exit != 0 {
		t.Errorf("readable: %+v %q", r, out)
	}
	git := f.w.Run
	f.w.Run = func(cmd base.Cmd) base.Out {
		if strings.HasSuffix(strings.Join(cmd.Argv, " "), " "+f.base+"^{commit}") {
			return base.Out{Exit: 128}
		}
		return git(cmd)
	}
	if r, out := f.run(MergeCheckSerial, args...); r.Exit != 2 || strings.Contains(out, "UNRECORDED") {
		t.Errorf("git fails over the dispatch: %+v %q", r, out)
	}

	f = newMergeReviewMainFx(t, "code-review", 3, mergeReviewMainInstall(), nil)
	f.put()
	for _, op := range []string{"", "stat", "read", "list"} {
		s := &mergeReviewMainSet{w: f.w, say: &mergeReviewShardSay{w: f.w}}
		for _, bad := range []*mergeReviewRefusal{s.place(f.dir, f.gate), s.load(f.gate)} {
			mergeReviewTestRefused(t, "the set", bad, "")
		}
		hit, path := 0, "/"+f.cross[0]+".md"
		if op == "list" {
			path = f.dir
		}
		s.w.FS = mergeUnreadTestFS{f.w.FS, op, path, 0, &hit, "", false}
		if _, there := s.sibling(f.cross[0]); there != (op == "") || (s.unread != nil) != (op != "") {
			t.Errorf("the shard beside it, %q: %v %v", op, there, s.unread)
		}
	}
}

// Gate 3 is not started on a commit git cannot name, and a step list that cannot be made says so.
func TestMergeUnreadGate3(t *testing.T) {
	t.Parallel()
	for after, says := range []string{"PERSIST-REFUSED: git did not answer", "PERSIST-REFUSED: the records are committed after "} {
		p := newMergeReviewPersistFx(t)
		p.ready()
		git, added := p.w.Run, false
		p.w.Run = func(cmd base.Cmd) base.Out {
			argv := strings.Join(cmd.Argv, " ")
			if strings.HasSuffix(argv, " -q --verify HEAD^{commit}") && added == (after == 1) {
				return base.Out{Exit: 128}
			}
			added = added || strings.Contains(argv, " commit -q --only ")
			return git(cmd)
		}
		r, out := p.run(MergeNextGate3, "1", "--transcript-dir", "t")
		if r.Exit != 0 || !strings.Contains(out, says) || strings.Contains(out, "PERSISTED") || strings.Contains(out, "GATE3-STARTED") {
			t.Errorf("%d: %+v %q", after, r, out)
		}
	}

	paths := []struct{ op, path, git string }{
		{"stat", "/dev/" + mergePathReviews + "s1/1-1-qa-validation.md", ""}, {"stat", "/index.lock", ""},
		{"stat", "/dev/" + mergePathReviews + "s1/1-1-code-review.md", ""}, {"", "", " rev-parse HEAD^{commit} "}, {"", "", " status "},
	}
	for _, c := range paths {
		t.Run(strings.TrimSpace(c.op+c.path+c.git), func(t *testing.T) {
			basetest.Beside(t)
			p := newMergeReviewPersistFx(t)
			w := p.w
			for run := 0; run < 12; run++ {
				after, once := run%6, run > 5 // it fails from there on, or that one time
				p.w = w
				p.ready() // one project for the rows: this puts back all that a row changes
				hit, git := 0, p.w.Run
				p.w.FS = mergeUnreadTestFS{p.w.FS, c.op, c.path, after, &hit, "", once}
				p.w.Run = func(cmd base.Cmd) base.Out {
					if mergeUnreadTestGit(c.git, cmd) {
						if hit++; hit == after+1 || hit > after && !once {
							return base.Out{Exit: 128}
						}
					}
					return git(cmd)
				}
				r, out := p.run(MergeNextGate3, "1", "--transcript-dir", "t")
				if hit > after && (strings.Contains(out, "PERSISTED") || strings.Contains(out, "GATE3-STARTED")) || hit == 0 {
					t.Errorf("%+v, after %d, once %v: %d asked, %+v %q", c, after, once, hit, r, out)
				}
			}
		})
	}

	f, rec, run := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	mergeRecordPut(t, rec, run+"dispatch: "+f.base+"\n")
	args := []string{f.out, "--gate", "qa", "--lead-range", "-", f.sha}
	git := f.w.Run
	f.w.Run = func(cmd base.Cmd) base.Out {
		if strings.Join(cmd.Argv, " ") == "git rev-parse --git-common-dir" && mergeUnreadTestCalledBy("mergePathLeadCheckout") {
			return base.Out{Exit: 128}
		}
		return git(cmd)
	}
	if r, out := f.run(MergeCheckSerial, args...); r.Exit != 2 || strings.Contains(out, "names no story index") {
		t.Errorf("the lead record's place: %+v %q", r, out)
	}
	f.w.Run = git
	placed, hit := f.w.FS, 0
	f.w.FS = mergeUnreadTestFS{placed, "lstat", "/.git", 0, &hit, "MergeLeadPathFrom", false}
	if r, out := f.run(MergeCheckSerial, args...); r.Exit != 2 || hit == 0 || !strings.Contains(out, " cannot be found: ") {
		t.Errorf("the lead record's own path, %d asked: %+v %q", hit, r, out)
	}
	f.w.FS = placed
	inner := f.w.FS
	f.w.FS = mergeUnreadTestGate{inner}
	if r, _ := f.run(MergeCheckSerial, args...); r.Exit != 0 || !strings.Contains(f.c.Stderr(), "WARN: the gate-3 steps sprint 1 is owed were not listed: ") {
		t.Errorf("the gate step file: %+v %q", r, f.c.Stderr())
	}
}

// mergeUnreadTestGate cannot read the gate step file once the check itself has answered.
type mergeUnreadTestGate struct{ base.FS }

func (x mergeUnreadTestGate) ReadFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, "/gate-validation.md") && mergeUnreadTestCalledBy("mergeGate3Lift") {
		return nil, &os.PathError{Op: "read", Path: path, Err: os.ErrPermission}
	}
	return x.FS.ReadFile(path)
}

// mergeUnreadTestCalledBy says whether a function of that name is on the stack.
func mergeUnreadTestCalledBy(name string) bool {
	pc := make([]uintptr, 60)
	frames := runtime.CallersFrames(pc[:runtime.Callers(2, pc)])
	for {
		f, more := frames.Next()
		if strings.HasSuffix(f.Function, "."+name) {
			return true
		}
		if !more {
			return false
		}
	}
}

// What the frozen sha, or the worktree's own copy, holds of a role file and cannot be read is a refusal of its reader.
func TestMergeUnreadEra(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	r := mergeReviewTestTree{t, w}
	role := mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[0]
	wait := mergeReviewPlaces(mergeReviewWaitFile)[0]
	advisor := func(w base.World, at mergeReviewFrozen) *mergeReviewRefusal {
		return mergeReviewAdvisorAt(w, at, "qa.md").Refusal("01")
	}
	severity := func(w base.World, at mergeReviewFrozen) *mergeReviewRefusal {
		return mergeReviewSeverityAt(w, at).Refusal("01")
	}
	engine := func(w base.World, at mergeReviewFrozen) *mergeReviewRefusal {
		return mergeReviewEngineAt(w, at).Refusal("01")
	}
	tracked := r.commit(map[string]string{role: "text\n", wait: "text\n"})
	disk := r.commit(map[string]string{"a": "b"})
	r.write(role, "text\n")
	for _, c := range []struct {
		name, op, path, git string
		at                  mergeReviewFrozen
		ask                 func(base.World, mergeReviewFrozen) *mergeReviewRefusal
	}{
		{"advisor, the commit", "", "", " rev-parse ", tracked, advisor},
		{"advisor, the entry", "", "", " ls-tree ", tracked, advisor},
		{"advisor, the text", "", "", " show ", tracked, advisor},
		{"advisor, the copy on disk", "stat", "/" + role, "", disk, advisor},
		{"advisor, its text", "read", "/" + role, "", disk, advisor},
		{"severity, the commit", "", "", " rev-parse ", tracked, severity},
		{"severity, the entry", "", "", " ls-tree ", tracked, severity},
		{"severity, the text", "", "", " show ", tracked, severity},
		{"engine, the commit", "", "", " rev-parse ", tracked, engine},
		{"engine, the Go tree's entry", "", "", mergeReviewGoTree + " ", tracked, engine},
		{"engine, the writer's entry", "", "", wait + " ", tracked, engine},
		{"engine, the text", "", "", " show ", tracked, engine},
	} {
		if bad := c.ask(w, c.at); bad != nil {
			t.Errorf("%s, readable: %+v", c.name, bad)
		}
		hit, x := 0, w
		x.FS = mergeUnreadTestFS{w.FS, c.op, c.path, 0, &hit, "", false}
		x.Run = func(cmd base.Cmd) base.Out {
			if c.git != "" && strings.Contains(strings.Join(cmd.Argv, " ")+" ", c.git) {
				hit++
				return base.Out{Exit: 128}
			}
			return w.Run(cmd)
		}
		if bad := c.ask(x, c.at); hit == 0 || bad == nil || bad.Exit != 2 {
			t.Errorf("%s: %d failed, %+v", c.name, hit, bad)
		}
	}
}
