package round

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// askedCount makes w count the git commands whose arguments hold every one of the words, in order.
func askedCount(w *base.World, words ...string) *int {
	n, run := new(int), w.Run
	w.Run = func(c base.Cmd) base.Out {
		at := 0
		for _, a := range c.Argv {
			if at < len(words) && a == words[at] {
				at++
			}
		}
		if c.Argv[0] == "git" && at == len(words) {
			*n++
		}
		return run(c)
	}
	return n
}

// A verb that has checked it stands in the lead's checkout knows from that check where the lead's records lie: git is
// asked for the shared directory once where the caller stands and once where the review lies, and not again.
func TestLeadRecordPlaceIsAskedOnce(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, mergeRecordHeldRole)
	dir := f.shards(f.manifest())
	f.script("pytest", "echo 1 passed\n")
	s, _, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	m := newMergeReviewMainFx(t, "qa", 2, mergeReviewMainInstall(), nil)
	mergeRecordPut(t, filepath.Join(m.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"), mergeReviewMainRecord(m))
	m.put()
	for _, c := range []struct {
		name string
		w    base.World
		verb func(base.World, []string) base.Result
		args []string
		want int
	}{
		{"a partition's record", f.w, MergeRecordPartition, []string{dir}, 2},
		{"a run's record", f.w, MergeRecordRun, []string{dir, "--", "./pytest"}, 2},
		{"a serial review over the lead's range", s.w, MergeCheckSerial, []string{s.out, "--gate", "qa", "--lead-range", "-", s.sha}, 2},
		{"a merged review", m.w, MergeReview, []string{m.dir, "--gate", "qa", "--out", m.out}, 5}, // three of them the seal's, one for each shard
	} {
		n := askedCount(&c.w, "rev-parse", "--git-common-dir")
		if r := c.verb(c.w, c.args); r.Exit != 0 || *n != c.want {
			t.Errorf("%s: exit %d, git was asked %d times, want %d", c.name, r.Exit, *n, c.want)
		}
	}
}

// The QA role file at the dispatch commit is read once for both of a partition's questions.
func TestPartitionReadsTheRoleFileOnce(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, mergeRecordHeldRole)
	dir := f.shards(f.manifest())
	n := askedCount(&f.w, "show", f.sha+":"+mergeRecordRole)
	if r, _ := f.run(MergeRecordPartition, dir); r.Exit != 0 || *n != 1 {
		t.Errorf("exit %d, read %d times", r.Exit, *n)
	}
}

// askedTableScene is the brief's subject with a table in its requirements file that is too long for one part and differs
// from the base in its first half: which parts a cut table makes is what the base decides in the digests.
func askedTableScene(t *testing.T) (b *tBriefSubject, write func(mark string)) {
	t.Helper()
	b = tBriefSubjectScene(t)
	write = func(mark string) {
		text := "# P\n\n## One\n\ntext one\n\n## Two\n\n| a | b |\n|---|---|\n"
		for i := range 900 {
			if i == 450 {
				mark = "x"
			}
			text += fmt.Sprintf("| row %d | %s |\n", i, strings.Repeat(mark, 60))
		}
		tWaitPut(t, b.w, "specs/prd.md", text)
	}
	git := func(args ...string) string {
		o := b.w.Run(base.Cmd{Dir: b.w.Root, Argv: append([]string{"git"}, args...)})
		if o.Err != nil || o.Exit != 0 {
			t.Fatalf("git %q: %v %s", args, o.Err, o.Stderr)
		}
		return strings.TrimSuffix(string(o.Stdout), "\n")
	}
	write("x")
	git("add", "specs/prd.md")
	git("commit", "-q", "-m", "table")
	man := record.PartSubjectManifest{Sprint: tBriefSprint, Trunk: "main", Base: git("rev-parse", "HEAD"),
		Files: []record.PartSubjectFile{{Stem: "SPEC", Path: "specs/SPEC.md"}, {Stem: "prd", Path: "specs/prd.md"}}}
	tWaitPut(t, b.w, b.manifest, string(record.PartSubjectManifestEncode(man)))
	write("y")
	return b, write
}

// A map of the subject and the digests of its parts ask git once what the base commit holds. The files themselves are
// read again: one that changed in between has its new bytes and its new scope in the digests.
func TestSubjectBaseIsAskedOnce(t *testing.T) {
	b, write := askedTableScene(t)
	w := b.w
	read, top := askedCount(&w, "cat-file", "blob"), askedCount(&w, "rev-parse", "--show-prefix")
	m, err := shard.PartSubjectMap(w, shard.PartSubjectAsk{Sprint: tBriefSprint, Manifest: b.manifest})
	if err != nil {
		t.Fatal(err)
	}
	if *read != 2 || *top != 1 { // the file is asked for from the root, then from its own directory
		t.Fatalf("the map read %d files of the base and asked for %d places", *read, *top)
	}
	d, err := shard.PartDigestRows(w, m)
	if err != nil || len(d.Parts) != len(m.Rows) || len(d.Runs) != 1 || *read != 2 || *top != 2 { // the spec is mapped with no scope, so its place is asked for here first
		t.Errorf("%v: %d digests, %d cut tables, %d reads, %d places", err, len(d.Parts), len(d.Runs), *read, *top)
	}
	// The same answers as from a map that carries nothing.
	bare, err := shard.PartDigestRows(w, shard.PartSubjectMapped{Root: m.Root, Rows: m.Rows, Base: m.Base})
	if err != nil || bare.Text() != d.Text() || *read != 3 {
		t.Errorf("%v: %d reads\n%s\nwant\n%s", err, *read, bare.Text(), d.Text())
	}
	write("x") // as the base holds it: the bytes are new and no part is in scope
	if moved, err := shard.PartDigestRows(w, m); err != nil || slices.Equal(moved.Parts, d.Parts) || len(moved.Runs) != 0 {
		t.Errorf("a file that changed after the map: %v, %d cut tables", err, len(moved.Runs))
	}
}

// What a map holds of its base is used for that base and those files alone.
func TestSubjectBaseIsHeldForItsOwnFiles(t *testing.T) {
	b := tBriefSubjectScene(t)
	w := b.w
	place := askedCount(&w, "rev-parse", "--show-prefix")
	asks := func(name string, m shard.PartSubjectMapped, want int) {
		t.Helper()
		*place = 0
		if _, err := shard.PartDigestRows(w, m); err != nil || *place != want {
			t.Errorf("%s: %v, git was asked for %d places, want %d", name, err, *place, want)
		}
	}
	mapped := func() shard.PartSubjectMapped {
		m, err := shard.PartSubjectMap(w, shard.PartSubjectAsk{Sprint: tBriefSprint, Manifest: b.manifest})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := mapped()
	asks("its own", m, 1)
	other := m
	other.Base = "HEAD"
	asks("another name for the commit", other, 2)
	other = m
	other.Root = filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(other.Root, os.DirFS(m.Root)); err != nil {
		t.Fatal(err)
	}
	asks("the files of another checkout", other, 2)
}

// The files a map holds its base for, asked for through a link or by another letter case of a directory above them, are
// still those files: git is asked nothing more and the digests are the same. A file whose own name is asked for in
// another letter case is asked about once more, and git, which holds names by their letter case, does not find it in the
// base: its parts have the same digests, and its cut table is not listed.
func TestSubjectBaseAskedByAnotherName(t *testing.T) {
	b, _ := askedTableScene(t)
	w := b.w
	place := askedCount(&w, "rev-parse", "--show-prefix")
	m, err := shard.PartSubjectMap(w, shard.PartSubjectAsk{Sprint: tBriefSprint, Manifest: b.manifest})
	if err != nil {
		t.Fatal(err)
	}
	digests := func(m shard.PartSubjectMapped) (shard.PartDocDigests, int) {
		t.Helper()
		*place = 0
		d, err := shard.PartDigestRows(w, m)
		if err != nil {
			t.Fatal(err)
		}
		return d, *place
	}
	want, _ := digests(m)
	if len(want.Runs) != 1 {
		t.Fatalf("the table is not cut: %q", want.Runs)
	}
	link := filepath.Join(t.TempDir(), "way")
	if err := os.Symlink(m.Root, link); err != nil {
		t.Fatal(err)
	}
	asked := m
	asked.Root = link
	if got, n := digests(asked); got.Text() != want.Text() || n != 1 {
		t.Errorf("through a link: %d places asked for\n%s\nwant\n%s", n, got.Text(), want.Text())
	}
	asked = m
	asked.Rows = slices.Clone(m.Rows)
	for i, r := range asked.Rows {
		if r.File == "specs/prd.md" {
			asked.Rows[i].File = "specs/PRD.md"
		}
	}
	above := filepath.Dir(m.Root)
	other := m
	other.Root = tBriefOtherName(t, above) + "/" + filepath.Base(m.Root)
	if got, n := digests(other); got.Text() != want.Text() || n != 1 {
		t.Errorf("%s: %d places asked for\n%s\nwant\n%s", other.Root, n, got.Text(), want.Text())
	}
	if got, n := digests(asked); !slices.Equal(got.Parts, want.Parts) || len(got.Runs) != 0 || n != 2 {
		t.Errorf("the file's own name: %d places asked for\n%s\nwant\n%s", n, got.Text(), want.Text())
	}
}

// A beat finds the session's transcript for its dispatches and for its own look with one question to git, and goes on
// looking for a transcript that is not there yet.
func TestWaitAsksForTheSharedDirectoryOnce(t *testing.T) {
	basetest.Beside(t)
	path := tWaitPlanning("s1/coe-repair-p1.md")
	b := waitBeatNew(t)
	b.agent("a1", 30, b.turn(5))
	n := askedCount(&b.w, "rev-parse", "--git-common-dir")
	r := b.run(path, WaitCompleteFlag, WaitDispatchFlag, "a1")
	if b.sleeps == 0 || *n != 1 {
		t.Errorf("exit %d after %d sleeps: git was asked %d times\n%s", r.Exit, b.sleeps, *n, r.Printed)
	}

	late := waitBeatNew(t)
	n = askedCount(&late.w, "rev-parse", "--git-common-dir")
	eyes := waitBeatEyesOf(late.w, waitOptions{Paths: []string{path}, Complete: true}, nil, new(string))
	for range 2 {
		if at := eyes.transcript(); at != "" {
			t.Fatalf("found %s", at)
		}
	}
	late.put(late.lead, "{}\n", 0)
	if at := eyes.transcript(); at != late.lead || *n != 1 {
		t.Errorf("a transcript that came later: %q, want %q; git was asked %d times", at, late.lead, *n)
	}
}

// Whether a sprint was dispatched is read with one question for the shared directory.
func TestSprintDispatchedAsksOnce(t *testing.T) {
	basetest.Beside(t)
	f := newMergeRecordFx(t, "")
	mergeRecordPut(t, filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"), "dispatch: "+f.sha+"\n")
	n := askedCount(&f.w, "rev-parse", "--git-common-dir")
	r := MergeSprintDispatched(f.w, "1")
	if r.Exit != 0 || r.Values["dispatched"] != "yes" || *n != 1 {
		t.Errorf("%+v, git was asked %d times", r, *n)
	}
}
