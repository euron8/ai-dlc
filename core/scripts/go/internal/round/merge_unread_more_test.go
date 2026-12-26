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

// The readers a sound run does not come to: each scene leads to one of them.
func TestMergeUnreadMore(t *testing.T) {
	type built = func(t *testing.T) (*base.World, func() base.Result)
	critical := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s = s.merged().next("2", mergeAdvMainTestSame)
		s.critical("1")
		return s
	}
	later := func(t *testing.T, s *mergeAdvMainTestScene) *mergeAdvMainTestScene {
		s.rulebook()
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
		return &s.w, func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), 2)
		}
	}
	keys := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		file := "_bmad" + "-output/planning-artifacts/s9/stories-adversarial-p2.md"
		mergeAdvKeysTestPut(t, f.w, file, "## Findings\n\n### CRITICAL\n\n#### nope\n")
		return &f.w, func() base.Result { return MergeCheckKeys(f.w, []string{f.w.Root + "/" + file}) }
	}
	inside := func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0)
		s.save()
		dir := mergeAdvMainTestSprint + "/shards/prd-p1"
		s.write(dir+"/1.md", "x")
		return &s.w, func() base.Result { return MergeAdversarial(s.w, []string{"--document", "d/prd.md", dir}) }
	}
	two := func(t *testing.T) (*base.World, func() base.Result) {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2)
		s.marks()
		s.save()
		one := s.Shards[0]
		return &s.w, func() base.Result {
			return MergeAdvCheckShard(s.w, s.w.Root+"/"+s.dir()+"/"+one.Name, []byte(one.Text), 2)
		}
	}
	record1 := func(role string, disk bool, more ...string) built {
		return func(t *testing.T) (*base.World, func() base.Result) {
			f := newMergeRecordFx(t, role)
			dir := f.shards(f.manifest())
			if disk {
				mergeRecordPut(t, filepath.Join(f.tree, mergeRecordRole), mergeRecordHeldRole)
			}
			return &f.w, func() base.Result { r, _ := f.run(MergeRecordPartition, dir); return r }
		}
	}
	sent := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeRecordFx(t, "")
		f.w.Cwd = f.w.Root
		return &f.w, func() base.Result { r, _ := f.run(MergeRecordDispatch, "s1-1-1", "HEAD"); return r }
	}
	beside := func(t *testing.T) (*base.World, func() base.Result) {
		f := newMergeReviewMainFx(t, "code-review", 3, mergeReviewMainInstall(), nil)
		pair := mergeReviewMainFinding("Critical", "2,3", "")
		f.files["cross-1.md"] = f.text("cross-1", "NEEDS_REWORK", pair)
		f.put()
		return &f.w, func() base.Result {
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
		return &f.w, func() base.Result { r, _ := f.merge(); return r }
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
		return &f.w, func() base.Result { return MergeReadVerdict(f.w, f.out, "qa") }
	}
	waived := func(t *testing.T) (*base.World, func() base.Result) {
		f, more := mergeUnreadTestWaived(t)
		return &f.w, func() base.Result { r, _ := f.merge(more...); return r }
	}
	series := func(run func(s *mergeAdvMainTestScene) base.Result) built {
		return func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2).merged().next("2", mergeAdvMainTestSame).merged()
			s.save()
			return &s.w, func() base.Result { return run(s) }
		}
	}
	repair := func(s *mergeAdvMainTestScene) base.Result { return MergeRepairIntroduced(s.w, []string{s.out()}) }
	remerge := func(s *mergeAdvMainTestScene) base.Result { r, _ := s.merge(); return r }
	mode := func(mode string) built {
		return func(t *testing.T) (*base.World, func() base.Result) {
			s := mergeAdvMainTestNew(t, mode, "1", 0)
			s.save()
			return &s.w, func() base.Result { r, _ := s.merge(); return r }
		}
	}
	moved := func(verb func(f *mergeFreezeFx) base.Result) built {
		return mergeUnreadTestFreeze(func(f *mergeFreezeFx) {
			f.passed()
			f.put(mergeFreezeTestStory, "status: done\n## Acceptance Criteria\n1. one\n")
			f.commit()
		}, verb)
	}
	check := func(f *mergeFreezeFx) base.Result { r, _ := f.run(MergeFreezeCheck, f.tree, f.pin); return r }
	serial := func(t *testing.T) (*base.World, func() base.Result) {
		f, rec, run := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
		mergeRecordPut(t, rec, run+"dispatch: "+f.base+"\n")
		return &f.w, func() base.Result {
			r, _ := f.run(MergeCheckSerial, f.out, "--gate", "qa", "--lead-range", "-", f.sha)
			return r
		}
	}
	mergeUnreadTestAll(t, []mergeUnreadTest{
		{Name: "merge, the passes beside it", Op: "list", Path: "/s9", In: "divergence", Build: mergeUnreadTestAdv(critical), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, whether an earlier pass is a file", Op: "stat", Path: "/stories-adversarial-p1.md", After: 2, Build: mergeUnreadTestAdv(critical), Wrote: "stories-adversarial-p2.md"},
		{Name: "merge, the divergence two shards name", Op: "lstat", Path: "/s9", In: "mergeAdvSubjSameRecord", Build: mergeUnreadTestAdv(resolves), Wrote: "stories-adversarial-p1.md"},
		{Name: "shard check, the document's parts", Op: "read", Path: ".md", In: "mergeAdvCSSplits", Build: document},
		{Name: "check-keys, the first pass's shards", Op: "stat", Path: "/stories-p1", Build: keys},
		{Name: "record-partition, an entry and its commit", Git: " ls-tree | rev-parse -q ", After: 2, Build: record1(mergeRecordOldRole, false)},
		{Name: "record-partition, the role file on disk", Op: "read", Path: "/dev/" + mergeRecordRole, Build: record1("", true)},
		{Name: "record-dispatch, the commit", Git: " rev-parse -q ", Build: sent},
		{Name: "review shard check, a shard beside it", Op: "read", Path: "/cross-3.md", Build: beside},
		{Name: "review merge, what the manifest is narrowed from", Op: "stat", Path: "/prior.md", Readable: 1, Build: narrowed},
		{Name: "QA merge, the role file at the frozen sha", Git: " ls-tree ", After: 2, Readable: 1, Again: []int{2}, Build: mergeUnreadTestReview("qa", "merge", func(*mergeReviewMainFx) {})},
		{Name: "QA merge of a waiver, the project", Op: "stat", Path: "/skills/ai-dlc/SKILL.md", Again: []int{0}, Build: waived},
		{Name: "QA merge of a waiver, the project of its range", Op: "stat", Path: "/skills/ai-dlc/SKILL.md", After: 1, Again: []int{0}, Build: waived},
		{Name: "freeze of a story, the commit QA reviewed", Git: " rev-parse -q ", Build: mergeUnreadTestFreeze(recorded, mergeUnreadTestStory)},
		{Name: "freeze of a story, that commit's past", Git: " merge-base ", After: 1, Build: mergeUnreadTestFreeze(recorded, mergeUnreadTestStory)},
		{Name: "freeze of a story, the QA record in the root", Op: "stat", Path: "/1-1-qa-validation.md", After: 1, Again: []int{0}, Build: mergeUnreadTestFreeze(atRoot, mergeUnreadTestStory)},

		{Name: "shard check, the place of the shard", Op: "lstat", Path: "/stories-p1", Again: []int{1}, Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the names beside it", Op: "list", Path: "/stories-p1", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the directory of the stories", Op: "stat", Path: "/s9/stories", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, a story's place", Op: "lstat", Path: "/stories", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "body counts, the file's place", Op: "lstat", Path: "/s9", Build: series(func(s *mergeAdvMainTestScene) base.Result {
			if _, err := MergeAdvBodyCounts(s.w, []string{s.out()}); err != nil {
				return base.Result{Exit: 2}
			}
			return base.Result{}
		})},
		{Name: "repair-introduced, the pass's place", Op: "lstat", Path: "/s9", Build: series(repair)},
		{Name: "repair-introduced, a snapshot", Op: "read", Path: "/" + record.MergeSnapshotDir + "/", Again: []int{0}, Build: series(repair)},
		{Name: "repair-introduced, the pass", Op: "stat", Path: "/stories-adversarial-p2.md", Build: series(repair)},
		{Name: "check-keys, the pass's place", Op: "lstat", Path: "/s9", Build: keys},
		{Name: "check-keys, its place for the era", Op: "lstat", Path: "/s9", After: 1, Build: keys},
		{Name: "merge, the place of the shards", Op: "lstat", Path: "/stories-p1", Again: []int{0}, Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, the names of the shards", Op: "list", Path: "/stories-p1", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, the stat of a reviewed file", Op: "stat", Path: "/stories/S01.md", After: 3, Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, the directory of the stories", Op: "stat", Path: "/s9/stories", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, the names of the stories", Op: "list", Path: "/s9/stories", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, a story's place", Op: "lstat", Path: "/stories", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, a shard's place", Op: "lstat", Path: "/stories-p1", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge --document, the document's place", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), Build: mode(mergeAdvDeriveDocument)},
		{Name: "merge --document, its place for its hash", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), After: 1, Build: mode(mergeAdvDeriveDocument)},
		{Name: "merge of a subject, its manifest's stat", Op: "stat", Path: "/requirements-subject.md", Build: mode(mergeAdvDeriveSubject)},
		{Name: "merge of a subject, its manifest again", Op: "read", Path: "/requirements-subject.md", After: 1, Build: mode(mergeAdvDeriveSubject)},
		{Name: "merge of a subject, one of its files", Op: "lstat", Path: "/s9", After: 1, Build: mode(mergeAdvDeriveSubject)},
		{Name: "freeze-check, the pin", Git: " rev-parse -q ", After: 1, Build: moved(check)},
		{Name: "freeze-check, the commits' order", Git: " merge-base ", Build: moved(check)},
		{Name: "freeze-check, what changed", Git: " diff ", Build: moved(check)},
		{Name: "freeze of a story, the commits' order", Git: " merge-base ", Build: moved(mergeUnreadTestStory)},
		{Name: "record-partition, the manifest", Op: "read", Path: "/.manifest", Build: record1(mergeRecordOldRole, false)},
		{Name: "record-partition, the shard directory", Op: "stat", Path: "/shards/", Build: record1(mergeRecordOldRole, false)},
		{Name: "record-partition, the sha", Git: " rev-parse -q ", Build: record1(mergeRecordOldRole, false)},
		{Name: "record-run, its target", Op: "stat", Path: "/shards/", Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "review merge, the manifest", Op: "stat", Path: "/.manifest", Build: mergeUnreadTestReview("code-review", "merge", func(*mergeReviewMainFx) {})},
		{Name: "serial check, the file", Op: "stat", Path: "/1-1-qa-validation.md", Build: serial},
		{Name: "serial check, the role file at the base", Git: " ls-tree ", Build: serial},
		{Name: "serial check, the order of its range", Git: " merge-base ", Build: serial},
		{Name: "serial check, the conventions", Op: "stat", Path: "/" + mergeReviewCanonConv, Build: serial},

		{Name: "check-keys, the first pass", Op: "stat", Path: "/stories-adversarial-p1.md", Build: keys},
		{Name: "merge, a place of the rulebook above the series", Op: "stat", Path: "/" + convEraRulebook, In: "convEraResolve", Build: mergeUnreadTestAdv(later), Wrote: "stories-adversarial-p2.md"},
		{Name: "shard check, one of two stories counted", Op: "stat", Path: "/S02.md", In: "mergeAdvCSHasStories", Build: two},
		{Name: "merge --document of a subject's file, the document as held", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, Readable: 1, Build: inside},
		{Name: "merge --document of a subject's file, the document as asked for", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, Readable: 1, After: 1, Build: inside},
		{Name: "merge --document of a subject's file, that file as held", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, Readable: 1, After: 2, Build: inside},
		{Name: "merge --document of a subject's file, that file as asked for", Op: "lstat", Path: "/d", In: "mergeAdvMapFile", Once: true, Readable: 1, After: 3, Build: inside},
		{Name: "check-keys, whether the first pass has shards, again", Op: "stat", Path: "/stories-p1", After: 1, Build: keys},
		{Name: "merge --document, the document again", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), After: 3, Build: mode(mergeAdvDeriveDocument)},
		{Name: "merge, a reviewed file for its shard", Op: "read", Path: "/stories/S02.md", After: 1, Build: mergeUnreadTestAdv(nil), Wrote: "stories-adversarial-p1.md"},
		{Name: "merge, the pass before, again", Op: "read", Path: "/stories-adversarial-p1.md", After: 1, Build: series(remerge)},
		{Name: "merge, a story of a later pass", Op: "lstat", Path: "/planning-artifacts", In: "mergeAdvKeysSha", Once: true, Build: mergeUnreadTestAdv(later)},
		{Name: "merge, a story of a later pass, for the record", After: 3, Op: "lstat", Path: "/planning-artifacts", In: "mergeAdvKeysSha", Once: true, Build: mergeUnreadTestAdv(later)},
		{Name: "merge, a subagent's meta file", Op: "stat", Path: ".meta.json", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge of a subject, a file of the subject", Op: "lstat", Path: "/d", In: "mergeAdvSubjStems", Build: mode(mergeAdvDeriveSubject)},
		{Name: "merge --document, the document for its hash", Op: "lstat", Path: "/" + filepath.Dir(mergeAdvMainTestDoc), In: "mergeAdvKeysSha", Once: true, Build: mode(mergeAdvDeriveDocument)},
		{Name: "merge of a subject, a file again", Op: "lstat", Path: "/d", In: "mergeAdvKeysSha", Once: true, Again: []int{2}, Build: mode(mergeAdvDeriveSubject)},
		{Name: "shard check, the marker of a shard beside it", Op: "read", Path: "-p1/2.md", After: 2, Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, a sealed shard beside it", Op: "read", Path: "-p1/2.md", After: 1, Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "merge, a shard its content seal reads", Op: "read", Path: "-p1/2.md", In: "sealed", Build: mergeUnreadTestAdv(nil)},
		{Name: "merge, a shard its marker admission reads", Op: "read", Path: "-p1/2.md", In: "AdmitMarker", Build: mergeUnreadTestAdv(marked)},
		{Name: "shard check, a story again", Op: "read", Path: "/S01.md", After: 1, Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the place of the shard for its era", Op: "lstat", Path: "/stories-p1", After: 1, Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "shard check, the sprint again", Op: "list", Path: "/s9", In: "mergeAdvCSHasStories", Build: mergeUnreadTestShard(mergeAdvDeriveFiles, 2)},
		{Name: "record-partition, whether the manifest is there", Op: "stat", Path: "/.manifest", Build: record1(mergeRecordOldRole, false)},
		{Name: "record-partition, the run's role file on disk", Op: "read", Path: "/dev/" + mergeRecordRole, After: 1, Build: record1("", true)},
		{Name: "record-run, HEAD after the run", Git: " HEAD^{commit} ", After: 1, Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "record-run, the run directory", Op: "stat", Path: "/dev", After: 1, Build: mergeUnreadTestRecord(MergeRecordRun, "--", "./pytest")},
		{Name: "review merge, whether --out is below the shards", Op: "list", Path: "/docs/reviews", After: 2, Again: []int{2}, Build: mergeUnreadTestReview("code-review", "merge", func(*mergeReviewMainFx) {})},
		{Name: "review merge, the worktree of a narrowed manifest", Git: " rev-parse --show-toplevel ", Readable: 1, Build: narrowed},
		{Name: "QA merge, the role file of the run's era", Git: " ls-tree ", After: 3, Readable: 1, Build: mergeUnreadTestReview("qa", "merge", func(*mergeReviewMainFx) {})},
		{Name: "QA merge, the severity the frozen sha holds", Git: " ls-tree ", After: 1, Readable: 1, Again: []int{2}, Build: mergeUnreadTestReview("qa", "merge", func(*mergeReviewMainFx) {})},
		{Name: "QA merge, the lead record", Op: "read", Path: "/s1-1-1", After: 4, Readable: 1, Build: mergeUnreadTestReview("qa", "merge", func(*mergeReviewMainFx) {})},
		{Name: "serial check, its commits", Git: " rev-parse -q ", Build: serial},
		{Name: "serial check, its worktree", Git: " rev-parse --show-toplevel ", Build: serial},
		{Name: "freeze-check, the worktree", Op: "stat", Path: "/dev", Again: []int{1}, Build: moved(check)},
		{Name: "freeze of a story, the plan's worktree", Op: "stat", Path: "/dev", After: 1, Again: []int{1}, Build: moved(mergeUnreadTestStory)},
		{Name: "freeze of a story, no commit answered", Git: " rev-parse ", Build: moved(mergeUnreadTestStory)},
		{Name: "freeze of a story, the story file's entry", Git: " show | ls-tree ", Build: moved(mergeUnreadTestStory)},
		{Name: "next-gate3, a plan's worktree", Op: "stat", Path: "/dev", Build: moved(mergeUnreadTestNext)},
		{Name: "record-partition, the lead record's place", Op: "stat", Path: "/shards/", In: "MergeLeadPath", Build: record1(mergeRecordOldRole, false)},
		{Name: "freeze-check, the worktree entered", Op: "stat", Path: "/dev", After: 1, Build: moved(check)},
		{Name: "the verdict of a file", Op: "stat", Path: "/1-1-qa-validation.md", Build: verdict},
	})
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
