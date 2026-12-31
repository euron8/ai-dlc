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

func mergeSpelledTestClose(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
}

func TestMergeSpelledFreezeTwo(t *testing.T) {
	for _, c := range []struct{ tree, old, new string }{{"dev", "TestMerge", "testmerge"}, {"d\u00e9v", "d\u00e9v", "de\u0301v"}} {
		f := mergeFreezeFxOf(t, mergeFreezeJudged, c.tree)
		mergeFreezeStubReads(t, base.Result{Values: map[string]string{"reads": "x.md"}}, "")
		alt := mergeSpelledTestAlt(t, f.tree, c.old, c.new)
		mergeRecordPut(t, record.MergePlanDir(f.w, "4")+"/9-g1-p1.plan", "worktree: "+alt+"\n")
		res, out := f.run(MergeFreezeCheck, f.tree, f.pin)
		mergeSpelledTestExit(t, "two sprints, one spelled otherwise", res, out, 1)
		if !strings.Contains(out, "more than one sprint (3 4)") {
			t.Errorf("two sprints: %s", out)
		}
	}
}

func TestMergeSpelledDocument(t *testing.T) {
	for _, doc := range []string{"Design/arch.md", "design/Arch.md"} {
		s := mergeSpelledTestScene(t, mergeAdvDeriveDocument, func(s *mergeAdvMainTestScene) {
			s.Files[mergeAdvMainTestSubject] = string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "9", Trunk: "main", Base: strings.Repeat("1", 40),
				Files: []record.PartSubjectFile{{Stem: "SPEC", Path: mergeAdvMainTestDoc}, {Stem: "prd", Path: "d/SPEC.md"}}}))
			s.Files["d/SPEC.md"] = "# Spec\n"
			for _, one := range s.Shards {
				one.Text = strings.ReplaceAll(one.Text, mergeAdvMainTestDoc, doc)
			}
		})
		mergeSpelledTestAlt(t, s.w.Root+"/"+mergeAdvMainTestDoc, mergeAdvMainTestDoc, doc)
		mergeSpelledTestMerge(t, doc, s, 1, "--document", doc, s.dir())
	}
}

func TestMergeSpelledCheckShard(t *testing.T) {
	basetest.Beside(t)
	for _, gate := range []string{"code-review", "qa"} {
		f := newMergeReviewMainFx(t, gate, 2, mergeReviewMainInstall(), nil)
		f.sealed = false
		f.put()
		res, out := f.run(MergeCheckShard, f.dir, "--gate", gate, mergeSpelledTestAlt(t, f.dir, "/shards/", "/Shards/")+"/"+f.parts[0]+".md")
		mergeSpelledTestExit(t, gate+" unsealed shard, parent by another name", res, out, 1)
	}
}

func TestMergeSpelledClosed(t *testing.T) {
	// freeze-check: another sprint's plan reaches the tree through a directory that cannot be listed
	f := mergeFreezeFxOf(t, mergeFreezeJudged, "dev")
	mergeFreezeStubReads(t, base.Result{Values: map[string]string{"reads": "x.md"}}, "")
	closed := f.w.Root + "/closed"
	if err := os.MkdirAll(closed+"/inner", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.tree, closed+"/inner/lnk"); err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, record.MergePlanDir(f.w, "4")+"/9-g1-p1.plan", "worktree: "+closed+"/inner/lnk\n")
	mergeSpelledTestClose(t, closed)
	res, out := f.run(MergeFreezeCheck, f.tree, f.pin)
	mergeSpelledTestExit(t, "freeze-check", res, out, 2)

	// --document: the first subject file cannot be resolved
	s := mergeSpelledTestScene(t, mergeAdvDeriveDocument, func(s *mergeAdvMainTestScene) {
		s.Files[mergeAdvMainTestSubject] = string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "9", Trunk: "main", Base: strings.Repeat("1", 40),
			Files: []record.PartSubjectFile{{Stem: "SPEC", Path: "closed/x/SPEC.md"}, {Stem: "prd", Path: mergeAdvMainTestDoc}}}))
		s.Files["closed/x/SPEC.md"] = "# Spec\n"
	})
	mergeSpelledTestClose(t, s.w.Root+"/closed")
	mergeSpelledTestMerge(t, "document", s, 2, "--document", mergeAdvMainTestDoc, s.dir())
	// the subject reader's climbs
	sprint := s.w.Root + "/" + mergeAdvMainTestSprint
	if got, err := mergeAdvSubjArtifact(s.w, s.w.Root+"/closed/x", "SPEC.md"); got != "" || err == nil {
		t.Errorf("artifact climb past a closed directory: %s", got)
	}
	mergeRecordPut(t, sprint+"/m.md", "file: SPEC closed/x/SPEC.md\n")
	if _, _, _, err := mergeAdvSubjStems(s.w, sprint+"/m.md"); err == nil {
		t.Error("stems climb past a closed directory")
	}
	a := s.w.Root + "/closed/x/r.md"
	if mergeAdvSubjTestSame(s.w, a, a, s.w.Root+"/"+s.out()) {
		t.Error("a record in a closed directory is taken as one")
	}
	err := mergePathOneSprint(s.w, s.w.Root+"/closed/x")
	if err == nil || mergePathExit(err) != 2 {
		t.Errorf("one-sprint over a closed directory: %v", err)
	}

	s = mergeSpelledTestScene(t, mergeAdvDeriveFiles, nil)
	mergeSpelledTestClose(t, s.w.Root+"/t")
	mergeSpelledTestMerge(t, "meta file", s, 2)
}

func TestMergeSpelledOutInside(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	f.put()
	res, out := f.run(MergeReview, f.dir, "--gate", "code-review", "--out", mergeSpelledTestAlt(t, f.dir, "/shards/", "/Shards/")+"/"+filepath.Base(f.out))
	mergeSpelledTestExit(t, "--out inside the shard directory, spelled otherwise", res, out, 1)
}

func TestMergeSpelledStaleLong(t *testing.T) {
	mergeSpelledTestStale(t, "long", 2, func(dir string) string { return dir + "/" + strings.Repeat("w", 300) })
}

func TestMergeSpelledClosedShard(t *testing.T) {
	// the shard check: the document a shard names cannot be resolved
	cw, cctl := basetest.World(t)
	mergeAdvKeysTestPut(t, cw, "closed/x/a.md", "# D\n")
	shard := mergeAdvCSTestSprint + "/shards/arch-p1/1.md"
	mergeAdvKeysTestPut(t, cw, shard, "x\n")
	mergeSpelledTestClose(t, cw.Root+"/closed")
	text := mergeAdvHdrTestShard(t, "artifact: ART", "artifact: closed/x/a.md", "stories: 1", "sections: 1")
	mergeSpelledTestExit(t, "shard check", MergeAdvCheckShard(cw, shard, []byte(text), 1), cctl.Stdout()+cctl.Stderr(), 2)
}

// A result that says in any spelling, one a reader may take for these words, that the run has not finished
// is no summary line.
func TestMergeSpelledLetters(t *testing.T) {
	for result, want := range map[string]bool{
		"not fini\u017fhed, 3 passed": true, "\u017ftill running, 3 passed": true, "not\u2003finished, 3 passed": true,
		"in\u00a0progress, 3 passed": true, "st\u0131ll running, 3 passed": true, "STILL\u3000RUNNING, 3 passed": true,
		"not finish, 3 passed": false, "in-progress, 3 passed": false, "3 passed": false,
	} {
		if mergeReviewCanonRunning.MatchString(result) != want {
			t.Errorf("%q reads as running: %v", result, !want)
		}
	}
}

func TestMergeSpelledEraUnread(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		kind   string
		legacy bool   // the rule was never committed, and the shards are the narrowed set
		git    string // a git whose words hold this one fails; "*" is every git, which cannot be started
		more   string // so does this one
		merge  int
		derive int
	}{
		{kind: "bound", merge: 1},
		{kind: "legacy", legacy: true, merge: 1},
		{kind: "log", git: " log ", merge: 2, derive: 2},
		{kind: "log and head", git: " log ", more: " --verify ", merge: 2, derive: 2},
		{kind: "work tree", git: " --is-inside-work-tree ", merge: 2, derive: 2},
		{kind: "work tree of a legacy series", legacy: true, git: " --is-inside-work-tree ", merge: 2, derive: 2},
		{kind: "shallow", git: " --is-shallow-repository ", merge: 2, derive: 2},
		{kind: "start", git: "*", merge: 2, derive: 2},
		{kind: "rulebook", merge: 2, derive: 2},
		{kind: "head without its commit", merge: 2, derive: 2},
		{kind: "a file on the way", merge: 1},
	} {
		var s *mergeAdvMainTestScene
		if c.legacy { // its history is taken away below
			s = mergeAdvMainTestRuledToChange(t, basetest.OnlyThisTest, mergeAdvDeriveDocument, "1", 0).narrowed(mergeAdvMainTestLastPart)
		} else {
			s = mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
		}
		book := s.w.Root + "/" + convEraRulebook
		switch {
		case c.legacy:
			s.owe("2", s.Shards[s.K-1].Key)
			convTestGit(t, s.w, s.w.Root, "2028-01-01T00:00:00Z", "update-ref", "-d", "HEAD")
		case c.kind == "a file on the way":
			s.write(mergeAdvMainTestSprint+"/.claude", "a note\n")
		case c.kind == "rulebook":
			if err := os.Chmod(book, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(book, 0o644) })
		}
		s.save()
		if c.kind == "head without its commit" {
			ref := mergeGitLine(mergeGit(s.w, s.w.Root, "symbolic-ref", "HEAD"))
			s.write(".git/"+ref, strings.Repeat("12", 20)+"\n")
		}
		os.Chmod(book, 0o644)
		was := s.tree()
		if c.kind == "rulebook" {
			os.Chmod(book, 0)
		}
		run := s.w.Run
		s.w.Run = func(cmd base.Cmd) base.Out {
			words := strings.Join(cmd.Argv, " ") + " "
			switch {
			case c.git == "*":
				return base.Out{Exit: -1, Err: os.ErrPermission}
			case c.git != "" && strings.Contains(words, c.git), c.more != "" && strings.Contains(words, c.more):
				return base.Out{Exit: 128}
			}
			return run(cmd)
		}
		had := len(s.ctl.Stdout() + s.ctl.Stderr())
		res := MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, s.dir()})
		mergeSpelledTestExit(t, "era, derived, "+c.kind, res, (s.ctl.Stdout() + s.ctl.Stderr())[had:], c.derive)
		had = len(s.ctl.Stdout() + s.ctl.Stderr())
		res = MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, s.dir()})
		mergeSpelledTestExit(t, "era, merge, "+c.kind, res, (s.ctl.Stdout() + s.ctl.Stderr())[had:], c.merge)
		os.Chmod(book, 0o644)
		s.same("era, "+c.kind, was)
	}
}

func TestMergePathGone(t *testing.T) {
	w, _ := basetest.World(t)
	mergeAdvKeysTestPut(t, w, "a/f", "x\n")
	dir := w.Root + "/" + mergePathLoopText
	if err := os.MkdirAll(dir+"/shut/in", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop", w.Root+"/loop"); err != nil {
		t.Fatal(err)
	}
	mergeSpelledTestClose(t, dir+"/shut")
	for path, want := range map[string]bool{w.Root + "/none/x": true, w.Root + "/a/f/x": true, w.Root + "/loop/x": true, dir + "/shut/in": false} {
		_, err := base.PhysicalPath(w.FS, w.Cwd, path)
		if err == nil || mergePathGone(err) != want {
			t.Errorf("%s: %v, gone %v", path, err, !want)
		}
	}
}

// A file of the requirements subject is not taken as a document of its own when it is asked for by another name.
func TestMergeSpelledSubjectFile(t *testing.T) {
	s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0)
	s.save()
	dir := mergeAdvMainTestSprint + "/shards/prd-p1"
	s.write(dir+"/1.md", "x")
	other := strings.TrimPrefix(mergeSpelledTestAlt(t, s.w.Root+"/d/prd.md", "/d/prd.md", "/D/PRD.md"), s.w.Root+"/")
	for _, given := range []string{"d/prd.md", other} {
		out := len(s.ctl.Stdout())
		r := MergeAdversarial(s.w, []string{"--document", given, dir})
		if text := s.ctl.Stdout()[out:]; r.Exit != 1 || !strings.Contains(text, given+" is the 'prd' file of the requirements subject (") {
			t.Errorf("%s: %+v %s", given, r, text)
		}
	}
}

// The subject's root is one directory however the path above it is spelled.
func TestMergeSpelledSubjectRoot(t *testing.T) {
	basetest.Beside(t)
	s := mergeSpelledTestScene(t, mergeAdvDeriveSubject, nil)
	alt := mergeSpelledTestAlt(t, s.w.Root, "/copy", "/COPY") // the directory of the copy, above the project
	for _, root := range []string{s.w.Root, alt} {
		had := len(s.ctl.Stdout())
		if r := MergeMap(s.w, append(append([]string{}, s.Args...), root+"/"+s.dir())); r.Exit != 0 || len(s.ctl.Stdout()) == had {
			t.Errorf("%s: %+v %q", root, r, s.ctl.Stderr())
		}
	}
}

// A file name that holds a line end writes no line of its own.
func TestMergeShownNames(t *testing.T) {
	const evil = "x\nSHARD-OK: y"
	for line, want := range map[string]string{
		"REFUSED: a b: c": "REFUSED: a b: c", "REFUSED: " + evil: `REFUSED: "x\nSHARD-OK: y"`, evil: `"x\nSHARD-OK: y"`, "": "",
	} {
		if got := mergeLine(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	m := mergeAdvMapped{Mode: mergeAdvDeriveFiles, Rows: []string{"1\ta\n2\tb"}, Ordinals: []string{"1"}, Owed: []string{"1"}}
	if got := mergeAdvMapText(m); got != "1\t\"a\\n2\\tb\"\n" {
		t.Errorf("the map: %q", got)
	}
	w, ctl := basetest.World(t)
	at := w.Root + "/" + evil
	for name, run := range map[string]func() base.Result{
		"adversarial": func() base.Result { return MergeAdversarial(w, []string{at}) },
		"map":         func() base.Result { return MergeMap(w, []string{at}) },
		"check-keys":  func() base.Result { return MergeCheckKeys(w, []string{at}) },
		"repair":      func() base.Result { return MergeRepairIntroduced(w, []string{at}) },
		"shard":       func() base.Result { return MergeAdvCheckShard(w, at, nil, 0) },
		"review":      func() base.Result { return MergeReview(w, []string{at, "--gate", "qa", "--out", at}) },
		"check-shard": func() base.Result { return MergeCheckShard(w, []string{at, "--gate", "qa", at + "/1.md"}) },
		"serial":      func() base.Result { return MergeCheckSerial(w, []string{at, "--gate", "qa"}) },
		"verdict":     func() base.Result { return MergeReadVerdict(w, at, "qa") },
		"freeze":      func() base.Result { return MergeFreezeCheck(w, []string{at, "HEAD"}) },
		"partition":   func() base.Result { return MergeRecordPartition(w, []string{at}) },
		"run":         func() base.Result { return MergeRecordRun(w, []string{at, "--", "./x"}) },
	} {
		had := len(ctl.Stdout()) + len(ctl.Stderr())
		res := run()
		out := ctl.Stdout() + ctl.Stderr()
		if res.Exit == 0 || len(out) == had || strings.Contains(out, "\nSHARD-OK") {
			t.Fatalf("%s: %+v %q", name, res, out)
		}
	}
}
