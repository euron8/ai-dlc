package round

import (
	"maps"
	"math/rand"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// mergeUnreadTest is one thing that fails in a scene: a file or directory whose path ends in Path, for one operation, or
// each git whose words hold one of the texts of Git, parted by "|". A Path that ends in / or . fails wherever a path holds it.
type mergeUnreadTest struct {
	Name, Scene   string
	Op, Path, Git string
	After         int    // how many times it is answered before it fails
	In            string // the function it fails in, "" for any: only what that one asks is counted
	Once          bool   // only that one time, and it is answered after it again
	Again         []int  // and more runs of the same: each fails once, after so many answers
	Wrote         string // a path below the root that a refusal leaves unmade
}

// mergeUnreadTestBuild makes a project and says what is run in it.
type mergeUnreadTestBuild = func(t *testing.T) (*base.World, func() base.Result)

// mergeUnreadTestKept keeps git's reads (basetest.Answers) of one scene's project from here on. A build calls it last, after all that it writes
// and commits, and what a row makes fail stands outside it: that sees every git command. Nothing is carried to another scene or to a
// scene built anew. The claim for the list: every diff of these builds is of two commits, and none passes --output to diff, log, show or
// rev-list. A verb that writes files of the project, or a record below .git/ai-dlc, changes nothing that a listed question reads.
func mergeUnreadTestKept(w *base.World) *base.World {
	w.Run = basetest.Answers(w.Run, []string{"rev-parse", "show", "ls-tree", "merge-base", "cat-file", "log", "rev-list", "diff"}, nil)
	return w
}

// mergeUnreadTestScene is where rows take turns: the exit when nothing fails, and the build.
type mergeUnreadTestScene struct {
	Readable int
	Build    mergeUnreadTestBuild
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

func mergeUnreadTestAdv(change func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
		if change != nil {
			s = change(t, s)
		}
		s.save()
		return mergeUnreadTestKept(&s.w), func() base.Result { r, _ := s.merge(); return r }
	}
}

// mergeUnreadTestRuled is mergeUnreadTestAdv over a scene whose rulebook is committed.
func mergeUnreadTestRuled(change func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		s := change(t, mergeAdvMainTestRuled(t, mergeAdvDeriveFiles, "1", 3))
		s.save()
		return mergeUnreadTestKept(&s.w), func() base.Result { r, _ := s.merge(); return r }
	}
}

func mergeUnreadTestShard(mode string, count int) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mode, "1", 3)
		if mode == mergeAdvDeriveSubject {
			s = mergeAdvMainTestNew(t, mode, "1", 0)
		}
		s.marks()
		s.save()
		one := s.Shards[0]
		return mergeUnreadTestKept(&s.w), func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), count)
		}
	}
}

func mergeUnreadTestReview(gate string, verb string, change func(f *mergeReviewMainFx)) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeReviewMainFx(t, gate, 3, mergeReviewMainInstall(), nil)
		change(f)
		f.put()
		return &f.w, func() base.Result {
			f.forget()
			if verb == "check" {
				r, _ := f.run(MergeCheckShard, f.dir, "--gate", gate, f.dir+"/"+f.parts[0]+".md")
				return r
			}
			r, _ := f.merge()
			return r
		}
	}
}

func mergeUnreadTestRecord(verb func(base.World, []string) base.Result, more ...string) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, mergeReviewCanonSentinel+"\n"+strings.Join(mergeEraRunSentinels, "\n")+"\n")
		dir := f.shards(f.manifest())
		f.w.Cwd = f.w.Root
		f.script("pytest", "echo 1 passed\n")
		mergeRecordPut(t, f.tree+"/"+mergeReviewCanonConv, "words\n")
		return mergeUnreadTestKept(&f.w), func() base.Result { r, _ := f.run(verb, append([]string{dir}, more...)...); return r }
	}
}

func mergeUnreadTestFreeze(made *mergeMadeTest, change func(f *mergeFreezeFx), verb func(f *mergeFreezeFx) base.Result, why ...basetest.WhyChange) mergeUnreadTestBuild {
	return func(t *testing.T) (*base.World, func() base.Result) {
		f := mergeFreezeFxOf(t, made, "dev", why...)
		if change != nil {
			change(f)
		}
		return mergeUnreadTestKept(&f.w), func() base.Result { return verb(f) }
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
		return mergeUnreadTestKept(&f.w), func() base.Result {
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
		return mergeUnreadTestKept(&f.w), func() base.Result { return MergeSprintDispatched(f.w, "1") }
	}
	check := func(f *mergeFreezeFx) base.Result {
		r, _ := f.run(MergeFreezeCheck, f.tree, f.pin)
		return r
	}
	scenes := map[string]mergeUnreadTestScene{
		"check-keys":               {1, keys},
		"shard check":              {0, mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		"shard check of a subject": {0, mergeUnreadTestShard(mergeAdvDeriveSubject, 0)},
		"merge":                    {0, mergeUnreadTestAdv(nil)},
		"merge beside a file that is no shard": {1, mergeUnreadTestAdv(func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
			s.write(s.dir()+"/09.md", "x\n")
			return s
		})},
		"merge with an era file": {0, mergeUnreadTestAdv(func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
			s.write(s.dir()+"/.era", base.EraToken+"\n")
			return s
		})},
		"merge of a second pass":        {0, mergeUnreadTestAdv(second)},
		"merge of a pass that diverges": {0, mergeUnreadTestAdv(critical)},
		"merge --document of a sprint with a subject": {1, func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeSpelledTestScene(t, mergeAdvDeriveDocument, func(s *mergeAdvMainTestScene) {
				s.Files[mergeAdvMainTestSubject] = string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "9", Trunk: "main", Base: strings.Repeat("1", 40),
					Files: []record.PartSubjectFile{{Stem: "SPEC", Path: mergeAdvMainTestDoc}, {Stem: "prd", Path: "docs/" + "p.md"}}}))
			})
			return mergeUnreadTestKept(&s.w), func() base.Result {
				return MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, s.dir()})
			}
		}},
		"review merge":                   {0, mergeUnreadTestReview("code-review", "merge", same)},
		"review merge of a part twice":   {1, mergeUnreadTestReview("code-review", "merge", dup)},
		"review merge over its own file": {0, again},
		"review shard check":             {0, mergeUnreadTestReview("code-review", "check", same)},
		"QA merge":                       {1, mergeUnreadTestReview("qa", "merge", same)},
		"QA merge with conventions": {1, mergeUnreadTestReview("qa", "merge", func(f *mergeReviewMainFx) {
			mergeRecordPut(f.t, f.tree+"/"+mergeReviewCanonConv, "words\n")
		})},
		"record-partition":                      {0, mergeUnreadTestRecord(MergeRecordPartition)},
		"record-run":                            {0, mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		"a sprint's dispatch":                   {0, sent},
		"freeze of a story":                     {0, mergeUnreadTestFreeze(mergeFreezePinned, (*mergeFreezeFx).passed, mergeUnreadTestStory)},
		"freeze of a story whose code moved on": {1, mergeUnreadTestFreeze(mergeFreezePinned, mergeUnreadTestLater, mergeUnreadTestStory, basetest.OnlyThisTest)},
		"freeze of a story with two plans of one pass": {1, mergeUnreadTestFreeze(mergeFreezePinned, func(f *mergeFreezeFx) {
			f.passed()
			f.put("code.txt", "changed\n")
			f.plan("1.1-g2-p1", f.commit(), "2")
			f.back(f.pin)
		}, mergeUnreadTestStory, basetest.OnlyThisTest)},
		"freeze of a story that moved on":       {0, mergeUnreadTestFreeze(mergeFreezeMovedOn, nil, mergeUnreadTestStory)},
		"freeze-check":                          {0, mergeUnreadTestFreeze(mergeFreezePinned, (*mergeFreezeFx).passed, check)},
		"freeze-check of a story that moved on": {0, mergeUnreadTestFreeze(mergeFreezeMovedOn, nil, check)},
		"next-gate3":                            {0, mergeUnreadTestFreeze(mergeFreezePinned, (*mergeFreezeFx).passed, mergeUnreadTestNext)},
		"next-gate3 of three plans":             {0, mergeUnreadTestFreeze(mergeFreezePinned, three, mergeUnreadTestNext, basetest.OnlyThisTest)},
		"next-gate3 of a story that moved on":   {0, mergeUnreadTestFreeze(mergeFreezeMovedOn, nil, mergeUnreadTestNext)},
	}
	more, rows := mergeUnreadTestMore()
	maps.Copy(scenes, more)
	mergeUnreadTestAll(t, scenes, append(rows, []mergeUnreadTest{
		{Name: "check-keys, the era file", Scene: "check-keys", Op: "read", Path: "/.era"},
		{Name: "check-keys, the era file's stat", Scene: "check-keys", Op: "stat", Path: "/.era"},
		{Name: "check-keys, the shard directories", Scene: "check-keys", Op: "list", Path: "/shards"},
		{Name: "shard check, a story", Scene: "shard check", Op: "read", Path: "/S01.md"},
		{Name: "shard check, a story's stat", Scene: "shard check", Op: "stat", Path: "/S02.md"},
		{Name: "shard check, the stories", Scene: "shard check", Op: "list", Path: "/s9/stories"},
		{Name: "shard check, the sprint", Scene: "shard check", Op: "list", Path: "/s9"},
		{Name: "shard check, a shard beside it", Scene: "shard check", Op: "read", Path: "-p1/2.md"},
		{Name: "shard check, the stat of one", Scene: "shard check", Op: "stat", Path: "-p1/2.md"},
		{Name: "shard check, the subject manifest", Scene: "shard check of a subject", Op: "read", Path: "/requirements-subject.md"},
		{Name: "shard check, the manifest's stat", Scene: "shard check of a subject", Op: "stat", Path: "/requirements-subject.md"},
		{Name: "merge, a story's stat", Scene: "merge", Op: "stat", Path: "/stories/S03.md", Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, an entry of the shard directory", Scene: "merge beside a file that is no shard", Op: "stat", Path: "-p1/09.md", Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the era file", Scene: "merge with an era file", Op: "read", Path: "-p1/.era", Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the pass before", Scene: "merge of a second pass", Op: "stat", Path: "/stories-adversarial-p1.md", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, the pass before it diverges from", Scene: "merge of a pass that diverges", Op: "stat", Path: "/stories-adversarial-p1.md", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a shard its content seal reads", Scene: "merge", Op: "read", Path: "-p1/2.md", After: 1, Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, a reviewed file", Scene: "merge", Op: "read", Path: "/stories/S02.md", Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the text of the pass before", Scene: "merge of a second pass", Op: "read", Path: "/stories-adversarial-p1.md", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a snapshot", Scene: "merge of a second pass", Op: "read", Path: "/" + record.MergeSnapshotDir + "/", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, a snapshot's stat", Scene: "merge of a second pass", Op: "stat", Path: "/" + record.MergeSnapshotDir + "/", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge --document, the subject manifest's stat", Scene: "merge --document of a sprint with a subject", Op: "stat", Path: "/requirements-subject.md"},
		{Name: "review merge, a second shard of a part", Scene: "review merge of a part twice", Op: "stat", Path: "/01.md"},
		{Name: "review merge, the frozen sha", Scene: "review merge", Git: " rev-parse "},
		{Name: "review merge, the directory of --out", Scene: "review merge", Op: "stat", Path: "/docs/reviews/s1"},
		{Name: "review merge, whether --out is in the shard directory", Scene: "review merge", Op: "list", Path: "/docs/reviews", After: 1},
		{Name: "review merge, what stands at --out", Scene: "review merge", Op: "lstat", Path: "/1-1-code-review.md"},
		{Name: "review merge, the file at --out", Scene: "review merge over its own file", Op: "read", Path: "/1-1-code-review.md"},
		{Name: "review merge, a shard its content seal reads", Scene: "review merge", Op: "read", Path: "/1.md", After: 1},
		{Name: "review merge, the frozen sha for the era", Scene: "review merge", Git: " rev-parse -q "},
		{Name: "review merge, the entry the era is read from", Scene: "review merge", Git: " ls-tree "},
		{Name: "review merge, the text the era is read from", Scene: "review merge", Git: " show "},
		{Name: "review merge, the gate step file", Scene: "review merge", Op: "stat", Path: "/gate-validation.md"},
		{Name: "QA merge, the sprint its directory names", Scene: "QA merge", Op: "stat", Path: "/docs/reviews/s1"},
		{Name: "QA merge, the role file at the sha", Scene: "QA merge", Git: "/qa.md ", Again: []int{4}},
		{Name: "QA merge, the conventions", Scene: "QA merge with conventions", Op: "read", Path: "/" + mergeReviewCanonConv},
		{Name: "review shard check, the target", Scene: "review shard check", Op: "stat", Path: "/1.md"},
		{Name: "record-partition, the role file", Scene: "record-partition", Git: " show "},
		{Name: "record-partition, its entry", Scene: "record-partition", Git: " ls-tree "},
		{Name: "record-run, the conventions", Scene: "record-run", Op: "read", Path: "/" + mergeReviewCanonConv},
		{Name: "record-run, the place of its capture", Scene: "record-run", Op: "lstat", Path: "/record-run."},
		{Name: "record-run, HEAD", Scene: "record-run", Git: " HEAD^{commit} "},
		{Name: "a sprint's dispatch", Scene: "a sprint's dispatch", Op: "stat", Path: "/s1-1-1"},
		{Name: "freeze of a story, a later gate 1", Scene: "freeze of a story whose code moved on", Git: " merge-base "},
		{Name: "freeze of a story, two plans of one pass", Scene: "freeze of a story with two plans of one pass", Git: " merge-base "},
		{Name: "freeze of a story, the QA record", Scene: "freeze of a story", Op: "stat", Path: "/1-1-qa-validation.md", Again: []int{0}},
		{Name: "next-gate3, the commits' order", Scene: "next-gate3 of three plans", Git: " merge-base "},
		{Name: "next-gate3, the QA record", Scene: "next-gate3", Op: "stat", Path: "/1-1-qa-validation.md"},
		{Name: "freeze of a story, both commits at once", Scene: "freeze of a story", Git: " rev-parse HEAD^{commit} "},
		{Name: "freeze of a story, the story file", Scene: "freeze of a story that moved on", Git: " show "},
		{Name: "freeze-check, the worktree a plan names", Scene: "freeze-check of a story that moved on", Op: "stat", Path: "/dev", After: 3, Again: []int{1}},
		{Name: "freeze-check, HEAD", Scene: "freeze-check", Git: " HEAD^{commit} "},
	}...))
}

// mergeUnreadTestAll runs each scene readable, and then once for each of its rows, with the row's one thing failing. The rows take
// turns in one project, in any order, and get a new one as soon as a run wrote anything: none begins from what another left.
func mergeUnreadTestAll(t *testing.T, scenes map[string]mergeUnreadTestScene, cases []mergeUnreadTest) {
	rows := map[string][]mergeUnreadTest{}
	for _, c := range cases {
		if _, there := scenes[c.Scene]; !there {
			t.Errorf("%s: there is no scene %q", c.Name, c.Scene)
		}
		rows[c.Scene] = append(rows[c.Scene], c)
		for _, n := range c.Again {
			c.Name, c.After, c.Once = c.Name+", once", n, true
			rows[c.Scene] = append(rows[c.Scene], c)
		}
	}
	for name, scene := range scenes {
		if len(rows[name]) == 0 {
			t.Errorf("no row fails in the scene %q", name)
		}
		t.Run(name, func(t *testing.T) {
			basetest.Beside(t)
			w, run := scene.Build(t)
			wrote := mergeUnreadTestWatch(w)
			if r := run(); r.Exit != scene.Readable {
				t.Errorf("readable: %+v", r)
			}
			for _, i := range rand.Perm(len(rows[name])) {
				if wrote.Load() {
					w, run = scene.Build(t)
					wrote = mergeUnreadTestWatch(w)
				}
				rows[name][i].fails(t, w, run)
			}
		})
	}
}

// fails runs a scene with the row's one thing failing, and leaves its World as it was.
func (c mergeUnreadTest) fails(t *testing.T, w *base.World, run func() base.Result) {
	t.Helper()
	hit, files, git := 0, w.FS, w.Run
	defer func() { w.FS, w.Run = files, git }()
	w.FS = mergeUnreadTestFS{files, c.Op, c.Path, c.After, &hit, c.In, c.Once}
	w.Run = func(cmd base.Cmd) base.Out {
		if mergeUnreadTestGit(c.Git, cmd) {
			if hit++; hit == c.After+1 || hit > c.After && !c.Once {
				return base.Out{Exit: 128}
			}
		}
		return git(cmd)
	}
	if r := run(); r.Exit != 2 || hit <= c.After {
		t.Errorf("%s, not readable: %d failed, %+v", c.Name, hit, r)
	}
	if c.Wrote != "" {
		if _, err := os.Stat(w.Root + "/" + mergeAdvMainTestSprint + "/" + c.Wrote); err == nil {
			t.Errorf("%s: a pass was written", c.Name)
		}
	}
}

// mergeUnreadTestWatch says, from here on, whether anything was written through the World: a call that writes is one, whatever it
// changes, and so are a lock and every command but a git that only reads.
func mergeUnreadTestWatch(w *base.World) *atomic.Bool {
	wrote := &atomic.Bool{}
	run, lock := w.Run, w.Lock
	w.FS = mergeUnreadTestWrites{w.FS, wrote}
	w.Run = func(cmd base.Cmd) base.Out {
		if cmd.OutputFile != "" || !mergeReviewMainOnlyReads(cmd.Argv) {
			wrote.Store(true)
		}
		return run(cmd)
	}
	w.Lock = func(l base.LockSpec) (func(), error) {
		wrote.Store(true)
		return lock(l)
	}
	return wrote
}

type mergeUnreadTestWrites struct {
	base.FS
	wrote *atomic.Bool
}

func (x mergeUnreadTestWrites) WriteFile(path string, data []byte, mode uint32) error {
	x.wrote.Store(true)
	return x.FS.WriteFile(path, data, mode)
}

func (x mergeUnreadTestWrites) Append(path string, data []byte, mode uint32) error {
	x.wrote.Store(true)
	return x.FS.Append(path, data, mode)
}

func (x mergeUnreadTestWrites) Remove(path string) error {
	x.wrote.Store(true)
	return x.FS.Remove(path)
}

func (x mergeUnreadTestWrites) Mkdir(path string, mode uint32) error {
	x.wrote.Store(true)
	return x.FS.Mkdir(path, mode)
}

func (x mergeUnreadTestWrites) Rename(from, to string) error {
	x.wrote.Store(true)
	return x.FS.Rename(from, to)
}

// Whatever writes is seen, and what only reads is not: a scene is built anew after the first, and shared after the second.
func TestMergeUnreadWatch(t *testing.T) {
	w, _ := basetest.WorldToChange(t, basetest.OtherChange("git add is one of the calls that are told apart"))
	mergeRecordPut(t, w.Root+"/a", "a\n")
	git := func(args ...string) func() error {
		return func() error { return w.Run(base.Cmd{Argv: append([]string{"git"}, args...)}).Err }
	}
	reads := map[string]func() error{
		"ReadFile": func() error { _, err := w.FS.ReadFile(w.Root + "/a"); return err },
		"ReadTail": func() error { _, err := w.FS.ReadTail(w.Root+"/a", 1); return err },
		"Stat":     func() error { _, err := w.FS.Stat(w.Root + "/a"); return err },
		"Lstat":    func() error { _, err := w.FS.Lstat(w.Root + "/a"); return err },
		"Readlink": func() error { _, _ = w.FS.Readlink(w.Root + "/a"); return nil },
		"ReadDir":  func() error { _, err := w.FS.ReadDir(w.Root); return err },
		"Glob":     func() error { _, err := w.FS.Glob(w.Root + "/*"); return err },
		"SameFile": func() error { _, err := w.FS.SameFile(w.Root+"/a", w.Root+"/a"); return err },
	}
	writes := map[string]func() error{
		"WriteFile": func() error { return w.FS.WriteFile(w.Root+"/b", nil, 0o644) },
		"Append":    func() error { return w.FS.Append(w.Root+"/b", nil, 0o644) },
		"Remove":    func() error { return w.FS.Remove(w.Root + "/b") },
		"Mkdir":     func() error { return w.FS.Mkdir(w.Root+"/d", 0o755) },
		"Rename":    func() error { return w.FS.Rename(w.Root+"/d", w.Root+"/e") },
	}
	if n := reflect.TypeFor[base.FS]().NumMethod(); n != len(reads)+len(writes) {
		t.Errorf("base.FS has %d methods, and %d are told apart here", n, len(reads)+len(writes))
	}
	reads["git rev-parse"] = git("rev-parse", "--git-dir")
	reads["git show with settings"] = git("-c", "a.b=c", "show", "HEAD:a")
	reads["git diff of two commits"] = git("diff", "--name-only", "HEAD..HEAD")
	writes["git status, which refreshes the index"] = git("status")
	writes["git diff of the tree"] = git("diff")
	writes["git add"] = git("add", "a")
	writes["another program"] = func() error { return w.Run(base.Cmd{Argv: []string{"true"}}).Err }
	writes["a git whose output goes to a file"] = func() error {
		return w.Run(base.Cmd{Argv: []string{"git", "rev-parse", "--git-dir"}, OutputFile: w.Root + "/out"}).Err
	}
	writes["Lock"] = func() error {
		unlock, err := w.Lock(record.MergeGate3Lock(w.Root))
		if err == nil {
			unlock()
		}
		return err
	}
	plain := w
	for want, calls := range map[bool]map[string]func() error{false: reads, true: writes} {
		for _, name := range slices.Sorted(maps.Keys(calls)) { // Append, Remove and Rename need what stands before them
			w = plain
			wrote := mergeUnreadTestWatch(&w)
			if name == "Remove" || name == "Rename" {
				_ = os.WriteFile(w.Root+"/b", nil, 0o644)
				_ = os.Mkdir(w.Root+"/d", 0o755)
			}
			if err := calls[name](); err != nil || wrote.Load() != want {
				t.Errorf("%s: seen as a write: %v, want %v; %v", name, wrote.Load(), want, err)
			}
		}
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
	p := newMergeReviewPersistFx(t, basetest.BetweenRuns)
	plain := p.w
	for after, says := range []string{"PERSIST-REFUSED: git did not answer", "PERSIST-REFUSED: the records are committed after "} {
		p.w = plain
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
			p := newMergeReviewPersistFx(t, basetest.BetweenRuns)
			w := p.w
			for _, once := range []bool{false, true} { // it fails from there on, or that one time
				for after, failed := 0, true; failed && after < 6; after++ { // past the last question nothing fails, and more runs would ask the same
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
					failed = hit > after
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
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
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
