package round

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// joinCovTestLinked is a link to a World's root, from outside it.
func joinCovTestLinked(t *testing.T, root string) string {
	t.Helper()
	link := t.TempDir() + "/way"
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	return link
}

// Must-not 26, 48: a project reached through a link is the same project, and a cited file is the ledger's file in
// every spelling of its place, and in no other.
func TestJoinCovLinkedRoot(t *testing.T) {
	basetest.Beside(t)
	const file = "/planning-artifacts/s7/tree/a.md"
	for _, c := range []struct {
		name string
		cite func(link, real string) string
		ok   bool
	}{
		{"by the link", func(link, _ string) string { return link + "/" + record.OutputName + file }, true},
		{"by the real place", func(_, real string) string { return real + "/" + record.OutputName + file }, true},
		{"by the link with slashes doubled", func(link, _ string) string {
			return strings.ReplaceAll(link+"/"+record.OutputName+file, "/", "//")
		}, true},
		{"as the ledger spells it", func(_, _ string) string { return record.OutputName + file }, true},
		{"by a place of the same name elsewhere", func(_, real string) string { return real + "/other/" + record.OutputName + file }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := joinTestNew(t)
			real := s.w.Root
			link := joinCovTestLinked(t, real)
			joinPartTestPut(t, s.w, s.dir+"/1.md", strings.Replace(joinPartTestGood, "- edit: tree/a.md", "- edit: "+c.cite(link, real), 1))
			if got, err := seal.RecordTool(s.w, record.OutputDir(s.w), seal.ToolWrite{Tool: "Write", FilePath: s.dir + "/1.md", AgentID: "a1"}); err != nil || got.Status != seal.RecordAppended {
				t.Fatalf("%+v %v", got, err)
			}
			w := s.w
			w.Root, w.Cwd, w.FS = link, link, base.OSFS(link)
			dir := link + strings.TrimPrefix(s.dir, real)
			res, out, errs := joinCovTestRun(w, s.c, s.args...)
			if !c.ok {
				joinCovTestRefused(t, w, dir, 1, "REFUSED: 1.md cites other/", res, out, errs)
				return
			}
			body := joinCovTestJoined(t, w, dir, res, out, errs)
			if !strings.Contains(body, " from "+strings.TrimPrefix(s.dir, real+"/")+"; window ") || !strings.Contains(out, "\nLANE: 1 files: "+record.OutputName+file+" parts: 1.md\n") || errs != "" {
				t.Errorf("out %s\nerr %s\nthe record\n%s", out, errs, body)
			}
		})
	}
	t.Run("a part changed after its seal", func(t *testing.T) {
		s := joinTestNew(t)
		if got, err := seal.RecordTool(s.w, record.OutputDir(s.w), seal.ToolWrite{Tool: "Write", FilePath: s.dir + "/1.md", AgentID: "a1"}); err != nil || got.Status != seal.RecordAppended {
			t.Fatalf("%+v %v", got, err)
		}
		if err := s.w.FS.Append(s.dir+"/1.md", []byte("late\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		w := s.w
		w.Root = joinCovTestLinked(t, s.w.Root)
		dir := w.Root + strings.TrimPrefix(s.dir, s.w.Root)
		res, out, errs := joinCovTestRun(w, s.c, s.args...)
		joinCovTestRefused(t, w, dir, 1, "REFUSED: "+dir+"/1.md ", res, out, errs)
	})
}

// Must-not 21, 48: a document round of a project reached through a link names the document from the root.
func TestJoinCovLinkedRootDocument(t *testing.T) {
	s := joinDocTestNew(t)
	_, now := s.repaired()
	w := s.w
	w.Root = joinCovTestLinked(t, s.w.Root)
	at := func(p string) string { return w.Root + strings.TrimPrefix(p, s.w.Root) }
	res, out, errs := joinCovTestRun(w, s.c, "--document", at(s.doc), at(s.dir), "--since", s.one[0], "--until", s.one[1])
	body := joinCovTestJoined(t, w, at(s.dir), res, out, errs)
	if !strings.Contains(body, "\n- artifact: "+s.slotRel+"/prd.md\n") || !strings.Contains(out, "\nLANE-ARTIFACT-PATH: "+s.slotRel+"/prd.md\n") || s.read(s.docReal) != now {
		t.Errorf("out %s\nthe record\n%s", out, body)
	}
}

// Must-not 48: a join run in a second worktree of a repository reads and writes that worktree alone.
func TestJoinCovSecondWorktree(t *testing.T) {
	basetest.Beside(t)
	wt := t.TempDir() + "/wt"
	main, c := mergeMadeOf(map[string]string{"a": "a\n"}, nil, false).copy(t, wt, []basetest.WhyChange{basetest.BetweenRuns})
	s := joinTestOver(t, main, c)
	git := &joinSeatScene{t: t, w: main}
	real, err := base.PhysicalPath(main.FS, main.Cwd, wt)
	if err != nil {
		t.Fatal(err)
	}

	// The first worktree holds the round done wrong: two writers of the file, and a part with no fields.
	s.wrote("a9", "tree/a.md", s.args[9])
	joinPartTestPut(t, main, s.dir+"/1.md", "# nothing\n")
	joinPartTestPut(t, main, s.slot+"/stories-adversarial-p1.md", base.EraToken+"\n")
	joinPartTestPut(t, main, joinCovTestRecord(s.dir), "round one\n")
	git.commit(1100)

	two := *s
	two.w.Root, two.w.Cwd, two.w.FS = real, real, base.OSFS(real)
	two.slot = record.OutputPath(two.w, "planning-artifacts/s7")
	two.dir = two.slot + "/shards/stories-repair-p2"
	joinPartTestPut(t, two.w, two.dir+"/1.md", joinPartTestGood)
	two.wrote("a1", "tree/a.md", s.args[9])
	joinPartTestPut(t, two.w, two.slot+"/stories-adversarial-p1.md", base.EraToken+"\n")
	joinPartTestPut(t, two.w, two.slot+"/stories-repair-p1.md", "round one\n")

	args := append(slices.Clone(s.args), "--pass", "2")
	res, out, errs := joinCovTestRun(two.w, s.c, args...)
	joinCovTestRefused(t, two.w, two.dir, 1, "round 1's accepted repair record stories-repair-p1.md is uncommitted (?? ", res, out, errs)
	(&joinSeatScene{t: t, w: two.w}).commit(1200)
	res, out, errs = joinCovTestRun(two.w, s.c, args...)
	joinCovTestJoined(t, two.w, two.dir, res, out, errs)
	joinCovTestNothing(t, main, s.slot+"/shards/stories-repair-p2")

	res, out, errs = joinCovTestRun(main, s.c, append(slices.Clone(s.args), "--artifact", "epics")...)
	joinCovTestRefused(t, main, s.slot+"/shards/epics-repair-p1", 1, "no shard records at "+s.slot+"/shards/epics-repair-p1/", res, out, errs)
}

// Must-not 21: a document is the file it is named as; a link to it is another name.
func TestJoinCovDocumentLink(t *testing.T) {
	basetest.Beside(t)
	t.Run("a link to the document that was split", func(t *testing.T) {
		s := joinDocTestNew(t)
		s.repaired()
		link := s.slot + "/way.md"
		if err := os.Symlink(s.doc, link); err != nil {
			t.Fatal(err)
		}
		s.refused(1, "--document "+link+" is not the document "+s.dir+"/sections/.manifest was split from ("+s.docReal+")", func() (base.Result, string, string) {
			return s.run("--document", link, s.dir, "--since", s.one[0], "--until", s.one[1])
		})
	})
	t.Run("a document that is itself a link", func(t *testing.T) {
		s := joinDocTestNew(t)
		_, now := s.repaired()
		joinPartTestPut(t, s.w, s.slot+"/kept.md", joinDocTestText)
		if err := s.w.FS.Remove(s.doc); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("kept.md", s.doc); err != nil {
			t.Fatal(err)
		}
		res, out, errs := s.join()
		body := joinCovTestJoined(t, s.w, s.dir, res, out, errs)
		if s.read(s.doc) != now || !strings.Contains(body, "\n- artifact: "+s.slotRel+"/prd.md\n") || !strings.Contains(body, "\n- artifact_sha_after: "+seal.Sha([]byte(now))+"\n") {
			t.Errorf("the document\n%s\nthe record\n%s", s.read(s.doc), body)
		}
	})
}
