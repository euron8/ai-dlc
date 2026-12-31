package round

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// mergeUnreadTestMore is more scenes and rows of TestMergeUnread: the readers a sound run does not come to, and what is asked again.
func mergeUnreadTestMore() (map[string]mergeUnreadTestScene, []mergeUnreadTest) {
	later := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s = s.merged().next("2", mergeAdvMainTestSame)
		s.edit("body of the finding", "quote: S01: line 3 of story 1 says what it says\nbody of the finding", "1")
		return s
	}
	resolves := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s.write(mergeAdvMainTestSprint+"/a.md", "x\n")
		s.edit("mode: sharded", "resolves_divergence: "+mergeAdvMainTestSprint+"/a.md\nmode: sharded", "1")
		s.edit("mode: sharded", "resolves_divergence: ./"+mergeAdvMainTestSprint+"/a.md\nmode: sharded", "2")
		return s
	}
	marked := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s.marks()
		return s
	}
	document := func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveDocument, "1", 0)
		s.marks()
		s.save()
		one := s.Shards[0]
		return mergeUnreadTestKept(&s.w), func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), 2)
		}
	}
	keys := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		file := "_bmad" + "-output/planning-artifacts/s9/stories-adversarial-p2.md"
		mergeAdvKeysTestPut(t, f.w, file, "## Findings\n\n### CRITICAL\n\n#### nope\n")
		return mergeUnreadTestKept(&f.w), func() base.Result { return MergeCheckKeys(f.w, []string{f.w.Root + "/" + file}) }
	}
	inside := func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0)
		s.save()
		dir := mergeAdvMainTestSprint + "/shards/prd-p1"
		s.write(dir+"/1.md", "x")
		return mergeUnreadTestKept(&s.w), func() base.Result { return MergeAdversarial(s.w, []string{"--document", "d/prd.md", dir}) }
	}
	two := func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
		s.marks()
		s.save()
		one := s.Shards[0]
		return mergeUnreadTestKept(&s.w), func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), 2)
		}
	}
	record1 := func(role string, disk bool, more ...string) mergeUnreadTestBuild {
		return func(t *testing.T) (*base.World, func() base.Result) {
			f := newMergeRecordFx(t, role)
			dir := f.shards(f.manifest())
			if disk {
				mergeRecordPut(t, filepath.Join(f.tree, mergeRecordRole), mergeRecordHeldRole)
			}
			return mergeUnreadTestKept(&f.w), func() base.Result { r, _ := f.run(MergeRecordPartition, dir); return r }
		}
	}
	sent := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		f.w.Cwd = f.w.Root
		return mergeUnreadTestKept(&f.w), func() base.Result { r, _ := f.run(MergeRecordDispatch, "s1-1-1", "HEAD"); return r }
	}
	beside := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeReviewMainFx(t, "code-review", 3, mergeReviewMainInstall(), nil)
		pair := mergeReviewMainFinding("Critical", "2,3", "")
		f.files["cross-1.md"] = f.text("cross-1", "NEEDS_REWORK", pair)
		f.put()
		return &f.w, func() base.Result {
			f.forget()
			r, _ := f.run(MergeCheckShard, f.dir, "--gate", f.gate, f.dir+"/cross-1.md")
			return r
		}
	}
	narrowed := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
		f.put()
		path := record.PartDiffManifestPath(f.dir)
		data, err := f.w.FS.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		mergeRecordPut(t, path, string(data)+"narrow-from\tprior.md\n")
		mergeRecordPut(t, f.tree+"/prior.md", "x\n")
		return &f.w, func() base.Result { f.forget(); r, _ := f.merge(); return r }
	}
	recorded := func(f *mergeFreezeFx) { // the QA record's commit is past the pin through records alone
		f.review("1-1-qa-validation", "no sha\n")
		past := f.commit()
		f.review("1-1-qa-validation", "reviewed-sha: "+past+"\n")
		f.commit()
	}
	atRoot := func(f *mergeFreezeFx) {
		mergeRecordPut(f.t, filepath.Join(f.w.Root, mergePathReviews+"s3/1-1-qa-validation.md"), "reviewed-sha: "+f.pin+"\n")
	}
	verdict := func(t *testing.T) (*base.World, func() base.Result) {
		f, _, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
		return &f.w, func() base.Result { f.forget(); return MergeReadVerdict(f.w, f.out, "qa") }
	}
	waived := func(t *testing.T) (*base.World, func() base.Result) {
		f, more := mergeUnreadTestWaived(t)
		return &f.w, func() base.Result { f.forget(); r, _ := f.merge(more...); return r }
	}
	series := func(run func(s *mergeAdvMainTestScene) base.Result) mergeUnreadTestBuild {
		return func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2).merged().next("2", mergeAdvMainTestSame).merged()
			s.save()
			return mergeUnreadTestKept(&s.w), func() base.Result { return run(s) }
		}
	}
	repair := func(s *mergeAdvMainTestScene) base.Result { return MergeRepairIntroduced(s.w, []string{s.out()}) }
	remerge := func(s *mergeAdvMainTestScene) base.Result { r, _ := s.merge(); return r }
	mode := func(mode string) mergeUnreadTestBuild {
		return func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeAdvMainTestNew(t, mode, "1", 0)
			s.save()
			return mergeUnreadTestKept(&s.w), func() base.Result { r, _ := s.merge(); return r }
		}
	}
	serial := func(t *testing.T) (*base.World, func() base.Result) {
		f, rec, run := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
		mergeRecordPut(t, rec, run+"dispatch: "+f.base+"\n")
		return &f.w, func() base.Result {
			f.forget()
			r, _ := f.run(MergeCheckSerial, f.out, "--gate", "qa", "--lead-range", "-", f.sha)
			return r
		}
	}
	counts := func(s *mergeAdvMainTestScene) base.Result {
		if _, err := MergeAdvBodyCounts(s.w, []string{s.out()}); err != nil {
			return base.Result{Exit: 2}
		}
		return base.Result{}
	}
	return map[string]mergeUnreadTestScene{
		"merge of a second pass under a rulebook":     {0, mergeUnreadTestRuled(later)},
		"merge of shards that name one divergence":    {0, mergeUnreadTestAdv(resolves)},
		"merge of marked shards":                      {0, mergeUnreadTestAdv(marked)},
		"merge again":                                 {0, series(remerge)},
		"merge --document":                            {0, mode(mergeAdvDeriveDocument)},
		"merge of a subject":                          {0, mode(mergeAdvDeriveSubject)},
		"merge --document of a subject's file":        {1, inside},
		"shard check of a document":                   {0, document},
		"shard check of two stories":                  {0, two},
		"check-keys of a second pass":                 {0, keys},
		"body counts":                                 {0, series(counts)},
		"repair-introduced":                           {0, series(repair)},
		"record-partition of an old role":             {0, record1(mergeRecordOldRole, false)},
		"record-partition of a role on disk":          {0, record1("", true)},
		"record-dispatch":                             {0, sent},
		"review shard check of a cross shard":         {0, beside},
		"review merge of a narrowed manifest":         {1, narrowed},
		"QA merge of a waiver":                        {0, waived},
		"the verdict of a file":                       {0, verdict},
		"serial check":                                {0, serial},
		"freeze of a story with records past the pin": {0, mergeUnreadTestFreeze(mergeFreezePinned, recorded, mergeUnreadTestStory, basetest.OnlyThisTest)},
		"freeze of a story judged in the root":        {0, mergeUnreadTestFreeze(mergeFreezePinned, atRoot, mergeUnreadTestStory)},
	}, []mergeUnreadTest{
		{Name: "merge, the passes beside it", Scene: "merge of a pass that diverges", Op: "list", Path: "/s9", In: "divergence", Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, whether an earlier pass is a file", Scene: "merge of a pass that diverges", Op: "stat", Path: "/stories-adversarial-p1.md", After: 2, Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, the divergence two shards name", Scene: "merge of shards that name one divergence", Op: "lstat", Path: "/s9", In: "mergeAdvSubjSameRecord", Wrote: "stories-adversarial-p1.md"},
		{Name: "shard check, the document's parts", Scene: "shard check of a document", Op: "read", Path: ".md", In: "mergeAdvCSSplits"},
		{Name: "check-keys, the first pass's shards", Scene: "check-keys of a second pass", Op: "stat", Path: "/stories-p1"},
		{Name: "record-partition, an entry and its commit", Scene: "record-partition of an old role", Git: " ls-tree | rev-parse -q ", After: 2},
		{Name: "record-partition, the role file on disk", Scene: "record-partition of a role on disk", Op: "read", Path: "/dev/" + mergeRecordRole},
		{Name: "record-dispatch, the commit", Scene: "record-dispatch", Git: " rev-parse -q "},
		{Name: "review shard check, a shard beside it", Scene: "review shard check of a cross shard", Op: "read", Path: "/cross-3.md"},
		{Name: "review merge, what the manifest is narrowed from", Scene: "review merge of a narrowed manifest", Op: "stat", Path: "/prior.md"},
		{Name: "QA merge, the role file at the frozen sha", Scene: "QA merge", Git: " ls-tree ", After: 2, Again: []int{2}},
		{Name: "QA merge of a waiver, the project", Scene: "QA merge of a waiver", Op: "stat", Path: "/skills/ai-dlc/SKILL.md", Again: []int{0}},
		{Name: "QA merge of a waiver, the project of its range", Scene: "QA merge of a waiver", Op: "stat", Path: "/skills/ai-dlc/SKILL.md", After: 1, Again: []int{0}},
		{Name: "freeze of a story, the commit QA reviewed", Scene: "freeze of a story with records past the pin", Git: " rev-parse -q "},
		{Name: "freeze of a story, that commit's past", Scene: "freeze of a story with records past the pin", Git: " merge-base ", After: 1},
		{Name: "freeze of a story, the QA record in the root", Scene: "freeze of a story judged in the root", Op: "stat", Path: "/1-1-qa-validation.md", After: 1, Again: []int{0}},

		{Name: "shard check, the place of the shard", Scene: "shard check", Op: "lstat", Path: "/stories-p1", Again: []int{1}},
		{Name: "shard check, the names beside it", Scene: "shard check", Op: "list", Path: "/stories-p1"},
		{Name: "shard check, the directory of the stories", Scene: "shard check", Op: "stat", Path: "/s9/stories"},
		{Name: "shard check, a story's place", Scene: "shard check", Op: "lstat", Path: "/stories"},
		{Name: "body counts, the file's place", Scene: "body counts", Op: "lstat", Path: "/s9"},
		{Name: "repair-introduced, the pass's place", Scene: "repair-introduced", Op: "lstat", Path: "/s9"},
		{Name: "repair-introduced, a snapshot", Scene: "repair-introduced", Op: "read", Path: "/" + record.MergeSnapshotDir + "/", Again: []int{0}},
		{Name: "repair-introduced, the pass", Scene: "repair-introduced", Op: "stat", Path: "/stories-adversarial-p2.md"},
		{Name: "check-keys, the pass's place", Scene: "check-keys of a second pass", Op: "lstat", Path: "/s9"},
		{Name: "check-keys, its place for the era", Scene: "check-keys of a second pass", Op: "lstat", Path: "/s9", After: 1},
		{Name: "merge, the place of the shards", Scene: "merge", Op: "lstat", Path: "/stories-p1", Again: []int{0}},
		{Name: "merge, the names of the shards", Scene: "merge", Op: "list", Path: "/stories-p1"},
		{Name: "merge, the stat of a reviewed file", Scene: "merge", Op: "stat", Path: "/stories/S01.md", After: 3},
		{Name: "merge, the directory of the stories", Scene: "merge", Op: "stat", Path: "/s9/stories"},
		{Name: "merge, the names of the stories", Scene: "merge", Op: "list", Path: "/s9/stories"},
		{Name: "merge, a story's place", Scene: "merge", Op: "lstat", Path: "/stories"},
		{Name: "merge, a shard's place", Scene: "merge", Op: "lstat", Path: "/stories-p1"},
		{Name: "merge --document, the document's place", Scene: "merge --document", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc)},
		{Name: "merge --document, its place for its hash", Scene: "merge --document", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), After: 1},
		{Name: "merge of a subject, its manifest's stat", Scene: "merge of a subject", Op: "stat", Path: "/requirements-subject.md"},
		{Name: "merge of a subject, its manifest again", Scene: "merge of a subject", Op: "read", Path: "/requirements-subject.md", After: 1},
		{Name: "merge of a subject, one of its files", Scene: "merge of a subject", Op: "lstat", Path: "/s9", After: 1},
		{Name: "freeze-check, the pin", Scene: "freeze-check of a story that moved on", Git: " rev-parse -q ", After: 1},
		{Name: "freeze-check, the commits' order", Scene: "freeze-check of a story that moved on", Git: " merge-base "},
		{Name: "freeze-check, what changed", Scene: "freeze-check of a story that moved on", Git: " diff "},
		{Name: "freeze of a story, the commits' order", Scene: "freeze of a story that moved on", Git: " merge-base "},
		{Name: "record-partition, the manifest", Scene: "record-partition of an old role", Op: "read", Path: "/.manifest"},
		{Name: "record-partition, the shard directory", Scene: "record-partition of an old role", Op: "stat", Path: "/shards/"},
		{Name: "record-partition, the sha", Scene: "record-partition of an old role", Git: " rev-parse -q "},
		{Name: "record-run, its target", Scene: "record-run", Op: "stat", Path: "/shards/"},
		{Name: "review merge, the manifest", Scene: "review merge", Op: "stat", Path: "/.manifest"},
		{Name: "serial check, the file", Scene: "serial check", Op: "stat", Path: "/1-1-qa-validation.md"},
		{Name: "serial check, the role file at the base", Scene: "serial check", Git: " ls-tree "},
		{Name: "serial check, the order of its range", Scene: "serial check", Git: " merge-base "},
		{Name: "serial check, the conventions", Scene: "serial check", Op: "stat", Path: "/" + mergeReviewCanonConv},

		{Name: "check-keys, the first pass", Scene: "check-keys of a second pass", Op: "stat", Path: "/stories-adversarial-p1.md"},
		{Name: "merge, a place of the rulebook above the series", Scene: "merge of a second pass under a rulebook", Op: "stat", Path: "/" + convEraRulebook, In: "convEraResolveIn", Wrote: "stories-adversarial-p2.md"},
		{Name: "shard check, one of two stories counted", Scene: "shard check of two stories", Op: "stat", Path: "/S02.md", In: "mergeAdvCSHasStories"},
		{Name: "merge --document of a subject's file, the document as held", Scene: "merge --document of a subject's file", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true},
		{Name: "merge --document of a subject's file, the document as asked for", Scene: "merge --document of a subject's file", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, After: 1},
		{Name: "merge --document of a subject's file, that file as held", Scene: "merge --document of a subject's file", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, After: 2},
		{Name: "merge --document of a subject's file, that file as asked for", Scene: "merge --document of a subject's file", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, After: 3},
		{Name: "check-keys, whether the first pass has shards, again", Scene: "check-keys of a second pass", Op: "stat", Path: "/stories-p1", After: 1},
		{Name: "merge --document, the document again", Scene: "merge --document", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), After: 3},
		{Name: "merge, a reviewed file for its shard", Scene: "merge", Op: "read", Path: "/stories/S02.md", After: 1, Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the pass before, again", Scene: "merge again", Op: "read", Path: "/stories-adversarial-p1.md", After: 1},
		{Name: "merge, a story of a later pass", Scene: "merge of a second pass under a rulebook", Op: "lstat", Path: "/planning-artifacts", In: "mergeAdvKeysSha", Once: true},
		{Name: "merge, a story of a later pass, for the record", Scene: "merge of a second pass under a rulebook", After: 3, Op: "lstat", Path: "/planning-artifacts", In: "mergeAdvKeysSha", Once: true},
		{Name: "merge, a subagent's meta file", Scene: "merge", Op: "stat", Path: ".meta.json"},
		{Name: "merge of a subject, a file of the subject", Scene: "merge of a subject", Op: "lstat", Path: "/d", In: "mergeAdvSubjStems"},
		{Name: "merge --document, the document for its hash", Scene: "merge --document", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), In: "mergeAdvKeysSha", Once: true},
		{Name: "merge of a subject, a file again", Scene: "merge of a subject", Op: "lstat", Path: "/d", In: "mergeAdvKeysSha", Once: true, Again: []int{2}},
		{Name: "shard check, the marker of a shard beside it", Scene: "shard check", Op: "read", Path: "-p1/2.md", After: 2},
		{Name: "shard check, a sealed shard beside it", Scene: "shard check", Op: "read", Path: "-p1/2.md", After: 1},
		{Name: "merge, a shard its content seal reads", Scene: "merge", Op: "read", Path: "-p1/2.md", In: "sealed"},
		{Name: "merge, a shard its marker admission reads", Scene: "merge of marked shards", Op: "read", Path: "-p1/2.md", In: "AdmitMarker"},
		{Name: "shard check, a story again", Scene: "shard check", Op: "read", Path: "/S01.md", After: 1},
		{Name: "shard check, the place of the shard for its era", Scene: "shard check", Op: "lstat", Path: "/stories-p1", After: 1},
		{Name: "shard check, the sprint again", Scene: "shard check", Op: "list", Path: "/s9", In: "mergeAdvCSHasStories"},
		{Name: "record-partition, whether the manifest is there", Scene: "record-partition of an old role", Op: "stat", Path: "/.manifest"},
		{Name: "record-run, HEAD after the run", Scene: "record-run", Git: " HEAD^{commit} ", After: 1},
		{Name: "record-run, the run directory", Scene: "record-run", Op: "stat", Path: "/dev", After: 1},
		{Name: "review merge, whether --out is below the shards", Scene: "review merge", Op: "list", Path: "/docs/reviews", After: 2, Again: []int{2}},
		{Name: "review merge, the worktree of a narrowed manifest", Scene: "review merge of a narrowed manifest", Git: " rev-parse --show-toplevel "},
		{Name: "QA merge, the role file of the run's era", Scene: "QA merge", Git: " ls-tree ", After: 3},
		{Name: "QA merge, the severity the frozen sha holds", Scene: "QA merge", Git: " ls-tree ", After: 1, Again: []int{2}},
		{Name: "QA merge, the lead record", Scene: "QA merge", Op: "read", Path: "/s1-1-1", After: 4},
		{Name: "serial check, its commits", Scene: "serial check", Git: " rev-parse -q "},
		{Name: "serial check, its worktree", Scene: "serial check", Git: " rev-parse --show-toplevel "},
		{Name: "freeze-check, the worktree", Scene: "freeze-check of a story that moved on", Op: "stat", Path: "/dev", Again: []int{1}},
		{Name: "freeze of a story, the plan's worktree", Scene: "freeze of a story that moved on", Op: "stat", Path: "/dev", After: 1, Again: []int{1}},
		{Name: "freeze of a story, no commit answered", Scene: "freeze of a story that moved on", Git: " rev-parse "},
		{Name: "freeze of a story, the story file's entry", Scene: "freeze of a story that moved on", Git: " show | ls-tree "},
		{Name: "next-gate3, a plan's worktree", Scene: "next-gate3 of a story that moved on", Op: "stat", Path: "/dev"},
		{Name: "record-partition, the lead record's place", Scene: "record-partition of an old role", Git: " --git-common-dir ", After: 1},
		{Name: "freeze-check, the worktree entered", Scene: "freeze-check of a story that moved on", Op: "stat", Path: "/dev", After: 1},
		{Name: "the verdict of a file", Scene: "the verdict of a file", Op: "stat", Path: "/1-1-qa-validation.md"},
	}
}

// mergeUnreadTestWaived is a QA merge whose canonical run the story waives, run with an entry directory set.
func mergeUnreadTestWaived(t *testing.T) (f *mergeReviewMainFx, more []string) {
	t.Helper()
	w := base.World{Root: t.TempDir(), Layout: base.Installed, FS: base.OSFS("/")}
	schema, _ := base.InLayout(base.Installed, "core/schemas/sprint-status.json")
	mergeRecordPut(t, w.Root+"/"+schema, mergeReviewBindTestSchema(t))
	stories, err := record.SprintStoriesDir(w, 1)
	if err != nil {
		t.Fatal(err)
	}
	own := "story-1-1-one.md"
	install := mergeReviewMainInstall()
	install[schema] = mergeReviewBindTestSchema(t)
	install[stories+"/"+own] = "---\nstatus: ready-for-dev\n---\n## Canonical-run waivers\n- **AC-1** waives the canonical run: docs only\n"
	install[mergeReviewBindTestStories+"sprint-status.yaml"] = mergeReviewBindTestView("story-1-1-1", own)
	f = newMergeReviewMainFx(t, "qa", 2, install, nil)
	f.reset()
	if res, out := f.run(MergeRecordPartition, f.dir); res.Exit != 0 {
		t.Fatal(out)
	}
	f.files["cross.md"] = strings.Replace(f.files["cross.md"], mergeReviewMainRun, "Canonical run: none, AC-1 waives it\n", 1)
	f.put()
	f.c.SetEnv("AI_DLC_ENTRY_DIR", f.w.Root+"/scripts/ai-dlc")
	return f, []string{"--story", stories + "/" + own}
}

// The range of a waived run, and a directory git names that is not there.
func TestMergeUnreadGit(t *testing.T) {
	basetest.Beside(t)
	f, _, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	a := mergeReviewCanonAsk{File: "r.md", Owner: mergeReviewSerialOwner, Repo: f.w.Root, Base: f.base, Frozen: f.sha, Story: "docs" + "/x.md"}
	w := f.w
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	if bad := mergeReviewCanonExempt(w, a, &mergeReviewBind{ask: a}, "none, x"); bad == nil || bad.Exit != 2 {
		t.Errorf("the ends' order: %+v", bad)
	}

	w.Run = func(cmd base.Cmd) base.Out {
		return base.Out{Exit: 128, Err: errors.New("no git")}
	}
	if is, known, err := mergeGitPast(w, w.Root, f.base, f.sha); is || known || err == nil || !strings.Contains(err.Error(), "git did not start in "+w.Root+": no git") {
		t.Errorf("a git that does not start: %v %v %v", is, known, err)
	}

	m, hit := newMergeRecordFx(t, ""), 0
	mergeRecordPut(t, filepath.Join(m.tree, mergeRecordRole), mergeRecordHeldRole)
	m.w.FS = mergeUnreadTestFS{m.w.FS, "read", "/" + mergeRecordRole, 0, &hit, "", false}
	if at, err := mergeEraQAAt(m.w, m.tree, m.sha, mergeEraQA); err == nil || hit == 0 {
		t.Errorf("a role file on disk, %d failed: %+v", hit, at)
	}

	w, _ = basetest.World(t)
	w.Run = func(base.Cmd) base.Out { return base.Out{Stdout: []byte("/none/x\n")} }
	if at, err := mergePathTop(w, w.Root); !errors.Is(err, errMergePathNoGit) {
		t.Errorf("a top that is not there: %s %v", at, err)
	}
}

// A path a commit does not hold, and a commit there is none of, are no failure; a git that does not answer is.
func TestMergeUnreadEntry(t *testing.T) {
	basetest.Beside(t)
	f := newMergeFreezeFx(t, "dev")
	tree := mergeFreezeTreeAt(f.w, f.w.Cwd, f.tree)
	none, run := strings.Repeat("0", 40), f.w.Run
	for _, c := range []struct {
		sha, path, git string
		bad            bool
	}{
		{f.pin, "no/such.md", "", false}, {none, "no/such.md", "", false},
		{f.pin, "no/such.md", " ls-tree ", true}, {none, "no/such.md", "git", true},
	} {
		f.w.Run = func(cmd base.Cmd) base.Out {
			if c.git != "" && strings.Contains(strings.Join(cmd.Argv, " ")+" ", c.git) {
				return base.Out{Exit: 128}
			}
			return run(cmd)
		}
		if entry, err := mergeGitEntry(f.w, tree.At, c.sha, c.path); entry != "" || (err != nil) != c.bad {
			t.Errorf("the entry, %+v: %q %v", c, entry, err)
		}
		if _, ok, err := mergeFreezeShow(f.w, tree, c.sha, c.path); ok || (err != nil) != c.bad {
			t.Errorf("the file, %+v: %v %v", c, ok, err)
		}
	}
}

// A sealed shard beside the one checked is compared with it, whichever one read of it fails.
func TestMergeUnreadNeighbour(t *testing.T) {
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
	s.Shards = s.Shards[:2]
	s.edit("\nskill: ", "\nskill: other-", "2")
	s.marks()
	s.save()
	one, inner := s.Shards[0], s.w.FS
	for after := -1; after < 5; after++ {
		hit := 0
		if s.w.FS = inner; after >= 0 {
			s.w.FS = mergeUnreadTestFS{inner, "read", "-p1/2.md", after, &hit, "", true}
		}
		r := MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), 2)
		if r.Exit == 0 || after < 0 && r.Exit != 1 || after == 0 && hit == 0 {
			t.Errorf("failed after %d, %d asked: %+v", after, hit, r)
		}
	}
}

// The subject's files are those of the first directory above the manifest that holds one, or the map is not made.
func TestMergeUnreadSubjectRoot(t *testing.T) {
	basetest.Beside(t)
	s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0)
	s.save()
	for _, name := range []string{"d/SPEC.md", "d/prd.md"} {
		s.write("_bmad-output/"+name, s.Files[name])
	}
	inner, stop := s.w.FS, false
	for after := -1; !stop; after++ {
		hit := 0
		if s.w.FS = inner; after >= 0 {
			s.w.FS = mergeUnreadTestFS{inner, "stat", "/_bmad" + "-output/d/SPEC.md", after, &hit, "PartSubjectMap", true}
		}
		r := MergeMap(s.w, append(append([]string{}, s.Args...), s.dir()))
		if stop = after >= 0 && hit <= after; stop && after == 0 {
			t.Error("nothing failed")
		} else if want := after < 0 || stop; (r.Exit == 0) != want {
			t.Errorf("failed after %d, %d asked: %+v %q", after, hit, r, s.ctl.Stderr())
		}
	}
}
