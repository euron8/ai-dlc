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

// mergeSpelledTestAlt is p by another name of the same file.
func mergeSpelledTestAlt(t *testing.T, p, old, new string) string {
	t.Helper()
	q := strings.Replace(p, old, new, 1)
	if q == p {
		t.Fatalf("%q holds no %q to spell another way", p, old)
	}
	a, aerr := os.Stat(p)
	b, berr := os.Stat(q)
	if aerr != nil || berr != nil || !os.SameFile(a, b) {
		t.Skipf("%q and %q are not two names of one file here", p, q)
	}
	return q
}

// mergeSpelledTestAbove respells a part of the temporary directory's name, above every root and worktree.
func mergeSpelledTestAbove(t *testing.T, p string) string {
	t.Helper()
	if strings.Contains(p, "TestMerge") {
		return mergeSpelledTestAlt(t, p, "TestMerge", "testmerge")
	}
	return mergeSpelledTestAlt(t, p, "/copy", "/Copy") // the directory of a prepared copy
}

func mergeSpelledTestIn(w base.World, cwd string) base.World {
	w.Cwd, w.FS = cwd, base.OSFS(cwd)
	return w
}

func mergeSpelledTestExit(t *testing.T, name string, res base.Result, out string, exit int) {
	t.Helper()
	if res.Exit != exit {
		t.Errorf("%s: exit %d, want %d: %s", name, res.Exit, exit, out)
	}
}

func TestMergeSpelledSerial(t *testing.T) {
	basetest.Beside(t)
	f, _, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	ask := func(name, file string, exit int) {
		res, out := f.run(MergeCheckSerial, file, "--gate", "qa", "--lead-range", "-", f.sha)
		mergeSpelledTestExit(t, name, res, out, exit)
	}
	ask("docs by another name", mergeSpelledTestAlt(t, f.out, "/docs/", "/Docs/"), 1)
	ask("above the top", mergeSpelledTestAbove(t, f.out), 1)
	dir := filepath.Dir(f.out)
	if err := os.Rename(dir, filepath.Join(filepath.Dir(dir), "S1")); err != nil {
		t.Fatal(err)
	}
	ask("stored S1, asked s1", f.out, 0)
}

func TestMergeSpelledRecord(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	mergeRecordPut(t, f.tree+"/pytest", "#!/bin/"+"sh\necho '4 passed'\n")
	serial := f.tree + "/" + mergePathReviews + "s1/1-1-qa-validation.md"
	mergeRecordPut(t, serial, "x\n")
	dir := f.shards(f.manifest())
	run := func(name, target string) {
		res, out := f.run(MergeRecordRun, target, "--frozen", f.sha, "--", "./pytest")
		mergeSpelledTestExit(t, name, res, out, 1)
	}
	part := func(name, d string) {
		res, out := f.run(MergeRecordPartition, d)
		mergeSpelledTestExit(t, name, res, out, 1)
	}
	run("serial, docs by another name", mergeSpelledTestAlt(t, serial, "/docs/", "/Docs/"))
	run("serial, above the top", mergeSpelledTestAbove(t, serial))
	part("partition, above the top", mergeSpelledTestAbove(t, dir))
	f.w = mergeSpelledTestIn(f.w, mergeSpelledTestAbove(t, f.w.Root))
	run("cwd by another name", serial)
	part("partition, cwd by another name", dir)
}

func TestMergeSpelledReview(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	f.put()
	upper := f.dir[:len(f.dir)-12] + mergeASCIIUpperTest(f.sha[:12])
	if upper != f.dir {
		mergeSpelledTestAlt(t, f.dir, f.dir[len(f.dir)-12:], mergeASCIIUpperTest(f.sha[:12]))
		res, out := f.run(MergeReview, upper, "--gate", "code-review", "--out", f.out)
		mergeSpelledTestExit(t, "the sha in the directory name by another name", res, out, 1)
	}
}

func TestMergeSpelledFreeze(t *testing.T) {
	for _, c := range []struct{ tree, old, new string }{{"dev", "TestMerge", "testmerge"}, {"d\u00e9v", "d\u00e9v", "de\u0301v"}} {
		f := mergeFreezeFxOf(t, mergeFreezeJudged, c.tree)
		mergeFreezeStubReads(t, base.Result{Values: map[string]string{"reads": "x.md"}}, "")
		alt := mergeSpelledTestAlt(t, f.tree, c.old, c.new)
		res, out := f.story(alt)
		mergeSpelledTestExit(t, "story "+c.new, res, out, 1)
		res, out = f.run(MergeFreezeCheck, alt, f.pin)
		mergeSpelledTestExit(t, "check "+c.new, res, out, 1)
	}
}

func mergeSpelledTestScene(t *testing.T, mode string, change func(*mergeAdvMainTestScene)) *mergeAdvMainTestScene {
	t.Helper()
	s := mergeAdvMainTestNew(t, mode, "1", 3)
	if change != nil {
		change(s)
	}
	s.save()
	return s
}

func mergeSpelledTestMerge(t *testing.T, name string, s *mergeAdvMainTestScene, exit int, args ...string) {
	t.Helper()
	had := len(s.ctl.Stdout())
	if len(args) == 0 {
		args = append(append([]string{}, s.Args...), s.dir())
	}
	res := MergeAdversarial(s.w, args)
	mergeSpelledTestExit(t, name, res, s.ctl.Stdout()[had:]+s.ctl.Stderr(), exit)
}

func TestMergeSpelledJoinTree(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name   string
		stored bool
		exit   int
	}{{"ledger and merge spelled alike", false, 0}, {"ledger stored, merge otherwise", true, 1}} {
		s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
		alt := mergeSpelledTestAbove(t, s.w.Root)
		if !c.stored {
			for _, one := range s.Shards {
				for _, rows := range [][]mergeAdvMainTestObject{one.Writes, one.Seals} {
					for _, r := range rows {
						r["root"] = alt
					}
				}
			}
		}
		s.save()
		s.w = mergeSpelledTestIn(s.w, alt)
		s.w.Root = alt
		mergeSpelledTestMerge(t, c.name, s, c.exit)
	}
}

func TestMergeSpelledAdv(t *testing.T) {
	basetest.Beside(t)
	s := mergeSpelledTestScene(t, mergeAdvDeriveSubject, func(s *mergeAdvMainTestScene) {
		s.edit("artifact: "+mergeAdvMainTestSubject, "artifact: "+strings.Replace(mergeAdvMainTestSubject, "planning-", "Planning-", 1))
	})
	mergeSpelledTestMerge(t, "shard artifact by another name", s, 1)
	s = mergeSpelledTestScene(t, mergeAdvDeriveFiles, nil)
	mergeSpelledTestMerge(t, "another name before a step to a parent", s, 1, mergeAdvMainTestState+"/"+"Planning-artifacts/s9/../s9/shards/"+s.Dir)
	mergeRecordPut(t, s.w.Root+"/rec/r.md", "x\n")
	a := s.w.Root + "/rec/r.md"
	if mergeAdvSubjTestSame(s.w, a, mergeSpelledTestAlt(t, a, "/rec/", "/REC/"), s.w.Root+"/"+s.out()) {
		t.Error("two spellings of a record directory are one record")
	}
}

// mergeSpelledTestStale asks the freeze check about a tree while another sprint's plan names a tree below
// the path put gives.
func mergeSpelledTestStale(t *testing.T, kind string, want int, put func(dir string) string) {
	t.Helper()
	f := mergeFreezeFxOf(t, mergeFreezeJudged, "dev")
	mergeFreezeStubReads(t, base.Result{Values: map[string]string{"reads": "x.md"}}, "")
	gone := put(filepath.Dir(f.tree))
	mergeRecordPut(t, record.MergePlanDir(f.w, "4")+"/9-g1-p1.plan", "worktree: "+gone+"/dev\n")
	res, out := f.run(MergeFreezeCheck, f.tree, f.pin)
	mergeSpelledTestExit(t, "a stale plan of another sprint, "+kind, res, out, want)
}

func TestMergeSpelledStalePlan(t *testing.T) {
	mergeSpelledTestStale(t, "file", 0, func(dir string) string {
		mergeRecordPut(t, dir+"/was", "a file\n")
		return dir + "/was"
	})
	mergeSpelledTestStale(t, "loop", 0, func(dir string) string {
		if err := os.Symlink("was", dir+"/was"); err != nil {
			t.Fatal(err)
		}
		return dir + "/was"
	})
}

func TestMergeSpelledFileInClimb(t *testing.T) {
	basetest.Beside(t)
	s := mergeSpelledTestScene(t, mergeAdvDeriveSubject, func(s *mergeAdvMainTestScene) {
		s.Files[mergeAdvMainTestSprint+"/d"] = "a note\n"
	})
	mergeSpelledTestMerge(t, "a plain file named as a directory of the subject", s, 0)
}
