package round

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// tBriefUnlooked puts a link that leads round to itself at a path, where the system answers neither that a
// file is there nor that none is, runs a verb, puts back what stood there, and holds the run to exit 2, to a
// message that names the path, and to a tree as it was.
func tBriefUnlooked(t *testing.T, w base.World, name, rel string, said func() string, run func() base.Result) {
	t.Helper()
	at := filepath.Join(w.Root, rel)
	before := tWaitTree(t, w)
	aside := filepath.Join(t.TempDir(), "aside")
	if err := os.Rename(at, aside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(at), at); err != nil {
		t.Fatal(err)
	}
	old := len(said())
	r := run()
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(aside, at); err != nil {
		t.Fatal(err)
	}
	tBriefRefused(t, name, r, 2, "")
	if text := said()[old:]; !strings.Contains(text, filepath.Base(rel)) {
		t.Errorf("%s: the refusal does not name %s: %q", name, rel, text)
	}
	tWaitSameTree(t, name, before, tWaitTree(t, w))
}

// A findings directory that lists its files and lets none be looked at holds findings no one has read.
func TestBriefRepairIsNotWrittenOverFindingsThatCannotBeLookedAt(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, _, _, args := tBriefRepair(t, w)
	before := tWaitTree(t, w)
	dir := filepath.Join(w.Root, "in/find")
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := os.Chmod(dir, 0o444); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "1.txt")); err == nil {
		t.Skip("this user looks into a directory that is closed to it")
	}
	r := BriefRepair(w, args)
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tBriefRefused(t, "findings that cannot be looked at", r, 2, "")
	if !strings.Contains(c.Stderr(), "in/find/1.txt") {
		t.Errorf("the refusal does not name the findings file: %s", c.Stderr())
	}
	tWaitSameTree(t, "findings that cannot be looked at", before, tWaitTree(t, w))
	// The part with no findings file is a part with no finding.
	if r := BriefRepair(w, args); r.Exit != 0 || r.Values[BriefValueBriefs] != "1" {
		t.Errorf("exit %d values %v with the directory open: %s", r.Exit, r.Values, c.Stderr())
	}
}

// The render rule follows the memlog beside a spec: with none there is no rule, also where a plain file
// stands in the place of the spec's directory; one that cannot be looked at stops the brief.
func TestBriefSingleIsNotWrittenOverAMemlogThatCannotBeLookedAt(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/single.txt", "x/1.md#F-1\n")
	tWaitPut(t, w, "spec/SPEC.md", "# S\n")
	tWaitPut(t, w, "spec/"+record.JoinMemlogName, "- (decision) x\n")
	tWaitPut(t, w, "bare/SPEC.md", "# S\n")
	tWaitPut(t, w, "held/SPEC.md", "# S\n")
	tWaitPut(t, w, "held/"+record.JoinMemlogName+"/keep", "")
	args := func(spec, out string) []string {
		return []string{"--sprint", tBriefSprint, "--artifact", "stories", "--pass", "2", "--deliverable", "stories/stories-repair-p2.md",
			"--findings", "in/single.txt", "--subject", spec, "--out-dir", out}
	}
	tBriefUnlooked(t, w, "a memlog", "spec/"+record.JoinMemlogName, c.Stderr, func() base.Result { return BriefSingle(w, args("spec/SPEC.md", out)) })
	if c.Stdout() != "" {
		t.Errorf("a refused run printed:\n%s", c.Stdout())
	}
	for i, row := range []struct {
		spec string
		rule bool
	}{{"spec/SPEC.md", true}, {"bare/SPEC.md", false}, {"in/focus.txt/SPEC.md", false}, {"held/SPEC.md", false}, {"in/focus.txt/deep/SPEC.md", false}} {
		dir := tBriefRounds("look" + strconv.Itoa(i))
		if r := BriefSingle(w, args(row.spec, dir)); r.Exit != 0 {
			t.Errorf("%s: exit %d: %s", row.spec, r.Exit, c.Stderr())
			continue
		}
		names, err := os.ReadDir(filepath.Join(w.Root, dir))
		if err != nil || len(names) != 1 {
			t.Fatalf("%s: %d files, %v", row.spec, len(names), err)
		}
		if got := strings.Contains(tWaitRead(t, filepath.Join(w.Root, dir, names[0].Name())), "\nrender: "); got != row.rule {
			t.Errorf("%s: the brief carries the render rule: %v, want %v", row.spec, got, row.rule)
		}
	}
}

// A skill file is missing when nothing is there, also where a plain file stands in the place of its
// directory; one that cannot be looked at is not called missing.
func TestBriefElicitationDoesNotCallASkillItCannotLookAtMissing(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	sdir := tBriefShards("stories-elicitation")
	skills := "." + "claude" + "/skills/"
	tWaitPut(t, w, skills+"ai-dlc/steps/"+"_gate-procedures"+".md", tBriefRegion("elicitation")+"\n")
	args := tBriefSet(tBriefSet(tBriefReviewArgs(sdir, out), "--round", "elicitation"), "--shard-dir", sdir)
	skill := skills + "some-skill/SKILL" + ".md"
	tWaitPut(t, w, skill, "# skill\n")
	tBriefUnlooked(t, w, "a skill file", skill, c.Stderr, func() base.Result { return BriefAdversary(w, args) })
	if strings.Contains(c.Stderr(), "WARNING") || c.Stdout() != "" {
		t.Errorf("a refused run said %q and printed %q", c.Stderr(), c.Stdout())
	}
	if err := os.RemoveAll(filepath.Join(w.Root, skills+"some-skill")); err != nil {
		t.Fatal(err)
	}
	tWaitPut(t, w, skills+"some-skill", "a file\n")
	if r := BriefAdversary(w, args); r.Exit != 0 || r.Values[BriefValueSkillMissing] != skill {
		t.Errorf("a file where the skill's directory belongs: exit %d values %v: %s", r.Exit, r.Values, c.Stderr())
	}
}

// Each record a round is joined to is refused by its own word when it is not there (the tests of each axis
// hold that) and is exit 2 when it cannot be looked at.
func TestBriefRecordsThatCannotBeLookedAtAreNotCalledAbsent(t *testing.T) {
	t.Run("subject", func(t *testing.T) {
		b := tBriefSubjectScene(t)
		tBriefCurrent(t, false)
		w, out, said := b.w, tBriefRounds("r1"), func() string { return b.said.String() }
		tBriefUnlooked(t, w, "the subject manifest", b.manifest, said, func() base.Result { return BriefAdversary(w, b.reviewArgs(out)) })
		rd := tBriefShards("requirements-repair-p1")
		split := record.PartSubjectSplit{Sprint: tBriefSprint, Base: b.base, Manifest: b.manifest}
		copied := ""
		for _, row := range b.rows {
			part := record.PartSubjectPart{PartSubjectRow: row, Section: "-"}
			if row.Heading != record.PartSubjectWhole {
				part.Section = rd + "/sections/" + row.Stem + "-" + row.Ordinal + ".md"
				tWaitPut(t, w, part.Section, "copy\n")
				copied = part.Section
			}
			tWaitPut(t, w, "in/sfind/"+row.Ordinal+".txt", "x/"+row.Ordinal+".md#F-1\n")
			split.Parts = append(split.Parts, part)
		}
		if copied == "" {
			t.Fatalf("the scene has no part with a section copy: %+v", b.rows)
		}
		rec := rd + "/." + "subject"
		tWaitPut(t, w, rec, string(record.PartSubjectSplitEncode(split)))
		args := []string{"--axis", "subject", "--sprint", tBriefSprint, "--artifact", "requirements", "--pass", "1", "--shard-dir", rd,
			"--map", "in/smap.tsv", "--findings-dir", "in/sfind", "--out-dir", out}
		repair := func() base.Result { return BriefRepair(w, args) }
		tBriefUnlooked(t, w, "the split record", rec, said, repair)
		tBriefUnlooked(t, w, "a section copy", copied, said, repair)
		tBriefUnlooked(t, w, "a spec part's memlog", "specs/"+record.JoinMemlogName, said, repair)
		if r := repair(); r.Exit != 0 {
			t.Errorf("exit %d with every record there: %s", r.Exit, said())
		}
	})
	t.Run("sections", func(t *testing.T) {
		w, _ := basetest.World(t)
		said := &bytes.Buffer{}
		w.Stderr = said
		tBriefCurrent(t, false)
		_, out := tBriefFiles(t, w)
		rd := tBriefShards("prd-repair-p1")
		tWaitPut(t, w, "in/prd.md", "# P\n\n## One\n\ntext\n\n## Two\n\ntext\n")
		tWaitPut(t, w, "in/map.tsv", "1\t1\t5\tOne\n2\t6\t9\tTwo\n")
		tWaitPut(t, w, "in/find/2.txt", "x/2.md#F-1\n")
		manifest := rd + "/sections/." + "manifest"
		tWaitPut(t, w, manifest, "part\t1\t1\t5\tOne\npart\t2\t6\t9\tTwo\n")
		tWaitPut(t, w, rd+"/sections/2.md", "## Two\n")
		args := []string{"--axis", "sections", "--sprint", tBriefSprint, "--artifact", "prd", "--pass", "1", "--shard-dir", rd,
			"--map", "in/map.tsv", "--findings-dir", "in/find", "--out-dir", out, "--doc", "in/prd.md"}
		repair := func() base.Result { return BriefRepair(w, args) }
		tBriefUnlooked(t, w, "the section manifest", manifest, said.String, repair)
		tBriefUnlooked(t, w, "a section file", rd+"/sections/2.md", said.String, repair)
		if r := repair(); r.Exit != 0 {
			t.Errorf("exit %d with every record there: %s", r.Exit, said.String())
		}
	})
}
