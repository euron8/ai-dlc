package round

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const coverStep = "stories-test-strategy.md"

func (s *owedScene) storiesDir() string {
	return record.OutputPath(s.w, "planning-artifacts/s7/stories")
}

// cover writes the record of a round as the writers do, through the code they share.
func (s *owedScene) cover(word string) {
	s.t.Helper()
	plan, err := coverPlanned(s.w, coverRound{state: record.OutputDir(s.w), sprint: "7", word: word, seats: coverSeats(word, nil)}, s.storiesDir())
	if err == nil {
		err = plan.put(s.w)
	}
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *owedScene) covered(word, want string) {
	s.t.Helper()
	got, err := s.w.FS.ReadFile(s.seats + "/" + coverFileName(word))
	if err != nil || string(got) != want {
		s.t.Errorf("the %s cover record reads %q, %v; want %q", word, got, err, want)
	}
}

// marked closes every seat of an unsharded round with the mark verb, and writes its round record.
func (s *owedScene) marked(step, word, story string) {
	s.t.Helper()
	for _, seat := range owedSeatsOf(s.t, step) {
		s.mark(word, seat, "1/1 "+story)
	}
	s.record(word, step)
}

// unround removes the seat files and the round record of an unsharded round.
func (s *owedScene) unround(step, word string) {
	s.t.Helper()
	for _, seat := range owedSeatsOf(s.t, step) {
		s.unseat(word + "-" + seat + ".md")
	}
	s.unseat(word + "-round.md")
}

func (s *owedScene) silent(label, step, text string) {
	s.t.Helper()
	at := len(s.c.Stdout())
	res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step})
	said := s.c.Stdout()[at:]
	for _, f := range res.Findings {
		said += f.Text + "\n"
	}
	if strings.Contains(said, text) {
		s.t.Errorf("%s: %q in\n%s", label, text, said)
	}
}

func coverScene(t *testing.T, stories ...string) *owedScene {
	t.Helper()
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	for _, n := range stories {
		s.story(n)
	}
	return s
}

// A sharded round covers what its spawn rows name, per seat.
func TestSeatsOwedCoverSharded(t *testing.T) {
	basetest.Beside(t)
	s := coverScene(t, "s7-1.md", "s7-2.md", "s7-3.md")
	s.cover("stories")
	s.parts()
	s.want("a recorded story no part covers", coverStep, 1, "", "story file s7-3.md, which the cover record names, is covered by no part of seat(s) sm dev architect tea",
		"run it sharded over every story the record names")
	s.unstory("s7-3.md")
	s.want("recorded and no longer held", coverStep, 0, "", "the sprint does not hold: s7-3.md", "'stories' 12 seat file(s)")

	a := coverScene(t, "s7-1.md", "s7-2.md")
	a.cover("stories")
	a.parts()
	a.want("record and rows agree", coverStep, 0, "", "PASS")
	a.silent("record and rows agree", coverStep, "NOTE")
	a.story("s7-9.md")
	a.want("a story added after the round", coverStep, 0, "", "no record of the round names: s7-9.md")
	for _, seat := range owedSeatsOf(t, coverStep) {
		name := "stories-" + seat + "-3.md"
		a.seat(name, owedSeal("stories", seat, "3"))
		a.row(seat, "3/3 s7-9.md", name, 2100)
	}
	a.want("a part dispatched for an added story", coverStep, 0, "", "a seat of the round covers that the cover record does not name: s7-9.md")

	// Coverage is per seat: dev's second part is recorded over the first story, so dev alone leaves the second.
	d := coverScene(t, "s7-1.md", "s7-2.md")
	d.cover("stories")
	d.parts()
	d.row("dev", "2/2 s7-1.md", "stories-dev-2.md", 1000)
	d.want("one seat leaves a story", coverStep, 1, "", "story file s7-2.md, which the cover record names, is covered by no part of seat(s) dev:")

	// A part with no row that names a story is refused as that, not as a story missed.
	h := coverScene(t, "s7-1.md", "s7-2.md")
	h.cover("stories")
	for _, seat := range owedSeatsOf(t, coverStep) {
		for i, p := range []string{"1", "2", "cross"} {
			name := "stories-" + seat + "-" + p + ".md"
			h.seat(name, owedSeal("stories", seat, p))
			if seat != "dev" || p != "2" {
				h.row(seat, []string{"1/2 s7-1.md", "2/2 s7-2.md", "cross/2 g1/1 1,2"}[i], name, 900)
			}
		}
	}
	h.want("a part with no row", coverStep, 1, "", "part seat file stories-dev-2.md: the spawn ledger holds no row naming the story it covers")
	h.silent("a part with no row", coverStep, "covered by no part")
}

// An unsharded round covers the one story its seats close under; the record is written by the first seat's mark.
func TestSeatsOwedCoverUnsharded(t *testing.T) {
	basetest.Beside(t)
	s := coverScene(t, "s7-2.md", "s7-1.md")
	s.marked(coverStep, "stories", "s7-1.md")
	s.covered("stories", "s7-1.md\ns7-2.md\n")
	s.want("two stories, one covered", coverStep, 1, "", "story file s7-2.md, which the cover record names, is covered by no seat",
		"generate the briefs with round brief party and run it sharded")
	s.unstory("s7-2.md")
	s.want("the uncovered one no longer held", coverStep, 0, "", "the sprint does not hold: s7-2.md")

	// A record stays while a finished seat of its round stands, and is replaced once none does.
	k := coverScene(t, "s7-1.md")
	k.mark("stories", "sm", "1/1 s7-1.md")
	k.story("s7-2.md")
	k.mark("stories", "dev", "1/1 s7-1.md")
	k.covered("stories", "s7-1.md\n")
	k.mark("stories", "architect", "1/1 s7-1.md")
	k.mark("stories", "tea", "1/1 s7-1.md")
	k.record("stories", coverStep)
	k.want("a story added during the round", coverStep, 0, "", "no record of the round names: s7-2.md")
	k.unround(coverStep, "stories")
	k.marked(coverStep, "stories", "s7-1.md")
	k.covered("stories", "s7-1.md\ns7-2.md\n")
	k.want("a new round that misses the added story", coverStep, 1, "", "story file s7-2.md, which the cover record names")

	// With no record the round is noted, and its seats are still owed.
	g := coverScene(t, "s7-1.md")
	g.one()
	g.want("no record", coverStep, 0, "", "no cover record stands, so its coverage was not judged")
	g.unseat("stories-dev.md")
	g.want("no record, a seat short", coverStep, 1, "", "stories-dev.md is missing")
}

// Following the remedy of a mixed round leaves the cover record standing, so the round run again is still judged over it.
func TestSeatsOwedCoverAfterMixedRemedy(t *testing.T) {
	basetest.Beside(t)
	s := coverScene(t, "s7-1.md", "s7-2.md", "s7-3.md")
	s.cover("stories")
	s.one()
	s.parts()
	at := len(s.c.Stdout())
	res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", coverStep})
	var mixed string
	for _, f := range res.Findings {
		if strings.Contains(f.Text, "sharded and unsharded seat files are mixed") {
			mixed = f.Text
		}
	}
	const remedy = "commit and delete every seat file of the round, both shapes, and its round record, then run the round again"
	if res.Exit != 1 || !strings.Contains(mixed, remedy) || strings.Contains(mixed, "cover record") {
		t.Errorf("mixed: exit %d, finding %q\n%s", res.Exit, mixed, s.c.Stdout()[at:])
	}

	s.unround(coverStep, "stories")
	for _, seat := range owedSeatsOf(t, coverStep) {
		for _, p := range []string{"1", "2", "cross"} {
			s.unseat("stories-" + seat + "-" + p + ".md")
		}
	}
	// The remedy left the record standing, and the writer rewrites the same names.
	s.covered("stories", "s7-1.md\ns7-2.md\ns7-3.md\n")
	s.cover("stories")
	s.covered("stories", "s7-1.md\ns7-2.md\ns7-3.md\n")
	s.parts()
	s.want("run again over two of three", coverStep, 1, "", "story file s7-3.md, which the cover record names, is covered by no part")
	s.silent("run again over two of three", coverStep, "no cover record stands")
}

func TestSeatsOwedCoverFolded(t *testing.T) {
	basetest.Beside(t)
	const oneShot = "bug-fix-oneshot-crash.md"
	block := func(story string) string {
		return "<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: bmad-x\nartifact: " + record.OutputName + "/planning-artifacts/s7/stories/" + story + "\nSKILL_INVOCATION_PROVENANCE_END -->\n"
	}
	seed := func(stories ...string) *owedScene {
		s := coverScene(t, stories...)
		dir := record.OutputPath(s.w, "planning-artifacts/s7/")
		s.put(dir+"/"+oneShot, block("s7-bug.md"))
		// The legacy name declares no folded story.
		s.put(dir+"/bug-fix-oneshot.md", block("s7-1.md"))
		return s
	}
	s := seed("s7-1.md", "s7-bug.md")
	s.marked(coverStep, "stories", "s7-1.md")
	s.covered("stories", "s7-1.md\n")
	s.want("a folded story left out of the story round", coverStep, 0, "", "PASS")
	s.marked("sprint-review.md", "sprint-review", "s7-1.md")
	s.covered("sprint-review", "s7-1.md\ns7-bug.md\n")
	s.want("sprint review covers it too", "sprint-review.md", 1, "", "story file s7-bug.md, which the cover record names")

	// Every story folded: the record keeps them all, or no re-run could satisfy it.
	all := seed("s7-bug.md")
	all.marked(coverStep, "stories", "s7-bug.md")
	all.covered("stories", "s7-bug.md\n")
	all.want("every story folded", coverStep, 0, "", "PASS")
}

func TestSeatsOwedCoverRecordFaults(t *testing.T) {
	basetest.Beside(t)
	s := coverScene(t, "s7-1.md", "s7-2.md")
	s.marked(coverStep, "stories", "s7-1.md")
	path := s.seats + "/" + coverFileName("stories")
	for _, bad := range []string{"a/s7-1.md\n", "s7-1.txt\n", "s7-1.md\n\n", "s7\t1.md\n"} {
		s.put(path, bad)
		s.want("a malformed record "+bad, coverStep, 2, "", "is malformed", "the next writer replaces the malformed record")
	}
	s.put(path, "")
	s.want("an empty record", coverStep, 1, "", "names no story")

	s.put(path, "s7-1.md\ns7-2.md\n")
	dir := s.storiesDir()
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	s.want("stories unread", coverStep, 0, "", "the story files could not be read and were not compared",
		"not judged while the story files cannot be read: s7-2.md")
	s.silent("stories unread", coverStep, "covered by no")
}

// coverShutFS fails the write of a cover record and passes every other call on.
type coverShutFS struct{ base.FS }

func (f coverShutFS) WriteFile(path string, data []byte, mode uint32) error {
	if strings.HasSuffix(path, "-cover.md") {
		return errors.New("no room")
	}
	return f.FS.WriteFile(path, data, mode)
}

// A mark that cannot list the stories writes nothing, and one that cannot write the record says so.
func TestWaitMarkCoverRecordFailures(t *testing.T) {
	basetest.Beside(t)
	const text = "## Findings\n\nNone.\n"
	s := coverScene(t, "s7-1.md")
	s.seat("stories-sm.md", text)
	args := []string{s.seats + "/stories-sm.md", "stories", "sm", "1/1 s7-1.md", "findings=0"}
	dir := s.storiesDir()
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	if res := waitMarkRun(s.w, args); res.Exit != 2 || !strings.Contains(s.c.Stderr(), "the cover record of the round cannot be prepared") {
		t.Errorf("unlisted stories: exit %d\n%s", res.Exit, s.c.Stderr())
	}
	if got := tWaitRead(t, s.seats+"/stories-sm.md"); got != text {
		t.Errorf("the refused mark wrote %q", got)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s.w.FS = coverShutFS{s.w.FS}
	if res := waitMarkRun(s.w, args); res.Exit != 2 || !strings.Contains(s.c.Stderr(), "was not written") {
		t.Errorf("unwritable record: exit %d\n%s", res.Exit, s.c.Stderr())
	}
	// A part of a sharded round writes no record.
	p := coverScene(t, "s7-1.md", "s7-2.md")
	p.seat("stories-sm-1.md", text)
	if res := waitMarkRun(p.w, []string{p.seats + "/stories-sm-1.md", "stories", "sm", "1", "findings=0"}); res.Exit != 0 {
		t.Fatalf("a part's mark: %d %s", res.Exit, p.c.Stderr())
	}
	if _, err := p.w.FS.ReadFile(p.seats + "/" + coverFileName("stories")); err == nil {
		t.Error("a part's mark wrote a cover record")
	}
}

// brief party records what stands in --subject-dir, whatever its map lists.
func TestBriefPartyWritesTheCoverRecord(t *testing.T) {
	w, c := basetest.World(t)
	tBriefCurrent(t, false)
	_, out := tBriefFiles(t, w)
	tWaitPut(t, w, "in/cited.txt", "SUFFIX a b\n")
	tWaitPut(t, w, "stories/c.md", "# C\n")
	tWaitPut(t, w, "stories/.hidden.md", "# H\n")
	tWaitPut(t, w, "stories/notes.txt", "n\n")
	seats := record.OutputPath(w, joinSeatParty+"/s"+tBriefSprint)
	path := seats + "/" + coverFileName("stories-party")
	run := func(want int) {
		t.Helper()
		if r := BriefParty(w, tBriefPartyArgs(out)); r.Exit != want {
			t.Fatalf("exit %d, want %d: %s", r.Exit, want, c.Stderr())
		}
	}
	run(0)
	if got := tWaitRead(t, path); got != "a.md\nb.md\nc.md\n" {
		t.Errorf("the record reads %q", got)
	}
	tWaitPut(t, w, record.OutputName+"/"+joinSeatParty+"/s"+tBriefSprint+"/stories-party-pm-1.md", "## Findings\n")
	tWaitPut(t, w, "stories/d.md", "# D\n")
	run(0)
	if got := tWaitRead(t, path); got != "a.md\nb.md\nc.md\nd.md\n" {
		t.Errorf("with no finished seat the record reads %q", got)
	}
	tWaitPut(t, w, record.OutputName+"/"+joinSeatParty+"/s"+tBriefSprint+"/stories-party-pm-1.md", owedSeal("stories-party", "pm", "1"))
	tWaitPut(t, w, "stories/e.md", "# E\n")
	run(0)
	if got := tWaitRead(t, path); got != "a.md\nb.md\nc.md\nd.md\n" {
		t.Errorf("with a finished seat the record reads %q", got)
	}

	tWaitPut(t, w, "stories/f\tg.md", "# F\n")
	before := tWaitTree(t, w)
	run(2)
	tWaitSameTree(t, "a name the record cannot hold", before, tWaitTree(t, w))
	if err := os.Remove(w.Root + "/stories/f\tg.md"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.FS = coverShutFS{w.FS}
	at := len(c.Stderr())
	run(2)
	if said := c.Stderr()[at:]; !strings.Contains(said, "the cover record of the round was not written") {
		t.Errorf("an unwritable record said %q", said)
	}
}
