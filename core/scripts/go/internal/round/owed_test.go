package round

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// owedSeal is a finished seat file of a step's seat under a shard word.
func owedSeal(word, seat, shard string) string {
	return "## Findings\n\nNone.\nseat-complete: " + word + " " + seat + " " + shard + " findings=0\n"
}

// owedScene is a project of sprint 7 with its snapshot, one story and the rulebook that carries the row's sentence.
type owedScene struct {
	*joinSeatScene
	c *basetest.Control
}

func owedSceneOf(t *testing.T, w base.World, c *basetest.Control, intensity, variant string) *owedScene {
	t.Helper()
	s := &owedScene{&joinSeatScene{t: t, w: w, seats: record.OutputPath(w, joinSeatParty+"/s7")}, c}
	s.snapshot(intensity, variant)
	for _, name := range []string{"provenance-block.json", "sprint-status.json"} {
		schema, err := os.ReadFile("../../../../schemas/" + name)
		if err != nil {
			t.Fatal(err)
		}
		s.put(w.Root+"/.claude/schemas/"+name, string(schema))
	}
	return s
}

func owedSceneNew(t *testing.T, intensity, variant string) *owedScene {
	t.Helper()
	w, c := basetest.World(t, basetest.Installed())
	return owedSceneOf(t, w, c, intensity, variant)
}

func (s *owedScene) snapshot(intensity, variant string) {
	s.put(record.OutputPath(s.w, record.SnapshotName), "## Sprint Context\n- sprint_id: 7\n- validation_intensity: "+intensity+
		"\n- pipeline_variant: "+variant+"\n")
}

func (s *owedScene) story(name string) {
	s.put(record.OutputPath(s.w, "planning-artifacts/s7/stories/"+name), "# S\n")
}

func (s *owedScene) sentence() { s.put(s.w.Root+"/"+joinSeatRulebook, "x\nThe "+owedToken+".\n") }

// whole writes the unsharded seat files of the step's seats, all but those named.
func (s *owedScene) whole(word, shard string, seats []string, without ...string) {
	for _, seat := range seats {
		if !slices.Contains(without, seat) {
			s.seat(word+"-"+seat+".md", owedSeal(word, seat, shard))
		}
	}
}

func owedBlock(skill, mode, lead string) string {
	return "<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: " + skill + "\ninvoked_at: 2030-01-02T03:04:05Z\ntool_use_id: toolu_abcdef123456\nmode: " + mode +
		"\nlead_role: " + lead + "\nfindings_critical: 0\nfindings_major: 0\nfindings_minor: 0\nSKILL_INVOCATION_PROVENANCE_END -->\n"
}

func (s *owedScene) record(word, lead string) {
	s.seat(word+"-round.md", owedBlock("bmad-party-mode", "subagent", lead))
}

// want runs the verb for a step and holds its exit, skip reason and each text its output has.
func (s *owedScene) want(label, step string, exit int, reason string, texts ...string) {
	s.t.Helper()
	at, et := len(s.c.Stdout()), len(s.c.Stderr())
	res := SeatsOwed(s.w, []string{"--sprint", "7", "--step", step})
	said := s.c.Stdout()[at:] + s.c.Stderr()[et:]
	for _, f := range res.Findings {
		said += f.Text + "\n"
	}
	if res.Exit != exit || res.Reason != reason {
		s.t.Errorf("%s: exit %d reason %q, want %d %q\n%s", label, res.Exit, res.Reason, exit, reason, said)
	}
	for _, text := range texts {
		if !strings.Contains(said, text) {
			s.t.Errorf("%s: no %q in\n%s", label, text, said)
		}
	}
}

func owedSeatsOf(t *testing.T, step string) []string {
	t.Helper()
	row, ok := owedStepNamed(step)
	if !ok {
		t.Fatal("no row " + step)
	}
	return row.Seats
}

// One story, sprint review: four of five seat files fail, the missing one not the last of the list; five pass.
func TestSeatsOwedOneStory(t *testing.T) {
	basetest.Beside(t)
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-1.md")
	seats := owedSeatsOf(t, "sprint-review.md")
	s.want("no seat file", "sprint-review.md", 1, "", "no seat file")
	// Every seat is closed by the mark verb itself, so its line carries the sha of the text above it.
	for _, seat := range seats {
		if seat != "dev" {
			s.mark("sprint-review", seat, "1/1 s7-1.md")
		}
	}
	s.record("sprint-review", "sprint-review.md")
	s.want("four of five", "sprint-review.md", 1, "", "seat file sprint-review-dev.md is missing")
	s.mark("sprint-review", "dev", "1/1 s7-1.md")
	s.want("five of five", "sprint-review.md", 0, "", "PASS", "'sprint-review' 5 seat file(s)")
	sealed, err := s.w.FS.ReadFile(s.seats + "/sprint-review-dev.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sealed), " sha=") {
		t.Fatalf("the mark wrote no sha:\n%s", sealed)
	}
	s.seat("sprint-review-dev.md", "One more finding.\n"+string(sealed))
	s.want("text added above a sealed line", "sprint-review.md", 1, "", "sprint-review-dev.md is not finished")
	for label, c := range map[string]struct{ text, want string }{
		"unfinished":     {"## Findings\n", "is not finished"},
		"another seat":   {owedSeal("sprint-review", "qa", "1/1 s7-1.md"), "is closed for step"},
		"another step":   {owedSeal("stories", "dev", "1/1 s7-1.md"), "is closed for step"},
		"serial word":    {owedSeal("sprint-review", "dev", "none (serial-document)"), "shard word"},
		"the walk's one": {owedSeal("sprint-review", "dev", "none"), "shard word 'none'"},
		"another story":  {owedSeal("sprint-review", "dev", "1/1 s7-2.md"), "shard word"},
	} {
		s.seat("sprint-review-dev.md", c.text)
		s.want(label, "sprint-review.md", 1, "", c.want)
	}
}

// The round record of an unsharded round.
func TestSeatsOwedRoundRecord(t *testing.T) {
	basetest.Beside(t)
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.whole("discovery", owedSerial, owedSeatsOf(t, "discovery.md"))
	s.want("no record", "discovery.md", 1, "", "discovery-round.md is missing")
	s.seat("discovery-round.md", "# round\n")
	s.want("no block", "discovery.md", 1, "", "does not hold")
	s.seat("discovery-round.md", owedBlock("bmad-party-mode", "solo", "discovery.md"))
	s.want("mode solo", "discovery.md", 1, "", "discovery-round.md")
	s.record("discovery", "requirements.md")
	s.want("another step", "discovery.md", 1, "", "lead_role: discovery.md")
	s.seat("discovery-round.md", owedBlock("bmad-advanced-elicitation", "subagent", "discovery.md"))
	s.want("another skill", "discovery.md", 1, "", "no block cites it")
	s.seat("discovery-round.md", owedBlock("bmad-advanced-elicitation", "subagent", "discovery.md")+owedBlock("bmad-party-mode", "subagent", "requirements.md"))
	s.want("the party block names another step", "discovery.md", 1, "", "lead_role: discovery.md")
	// The taught example, pasted unfilled, is no record.
	s.seat("discovery-round.md", owedBlock("bmad-party-mode", "subagent", "<the step file that invoked or dispatched the evaluation>"))
	s.want("taught example", "discovery.md", 1, "", "discovery-round.md")
	s.record("discovery", "discovery.md")
	s.want("good", "discovery.md", 0, "", "'discovery' 4 seat file(s)")
}

// What is owed, by intensity, route and fast track.
func TestSeatsOwedWhenOwed(t *testing.T) {
	basetest.Beside(t)
	s := owedSceneNew(t, "lightweight", "feature")
	s.sentence()
	s.want("unknown step", "retro.md", 2, "", "no row of the program")
	s.want("no party round", "codebase-inventory.md", 0, OwedSkipNoParty)
	for _, step := range []string{"discovery.md", "research-requirements.md", "requirements.md", "architecture.md", "doc-repair-backfill.md", "sprint-review.md"} {
		s.want("lightweight "+step, step, 0, OwedSkipLightweight)
	}
	s.want("carry-over evaluation at lightweight", "carry-over-evaluation.md", 1, "", "'coe': no seat file")
	// Story validation party mode is owed at every intensity.
	v := owedSceneNew(t, "lightweight", "feature")
	v.sentence()
	v.story("s7-1.md")
	v.whole("stories", "1/1 s7-1.md", owedSeatsOf(t, "stories-test-strategy.md"), "dev")
	v.record("stories", "stories-test-strategy.md")
	v.want("lightweight story gate, one seat short", "stories-test-strategy.md", 1, "", "seat file stories-dev.md is missing")
	v.seat("stories-dev.md", owedSeal("stories", "dev", "1/1 s7-1.md"))
	v.want("lightweight story gate, all seats", "stories-test-strategy.md", 0, "", "'stories' 4 seat file(s)")
	s.snapshot("", "feature")
	s.want("no intensity", "discovery.md", 1, "", "validation_intensity")
	s.snapshot("heavy", "feature")
	s.want("unknown intensity", "discovery.md", 1, "", "validation_intensity")
	s.want("carry-over evaluation asks no intensity", "carry-over-evaluation.md", 1, "", "no seat file")
	s.snapshot("standard", "feature")
	s.want("standard", "discovery.md", 1, "", "'discovery': no seat file")

	impact := record.OutputPath(s.w, "planning-artifacts/s7/"+owedImpactFile)
	s.want("architecture, no impact file", "architecture.md", 1, "", "'architecture': no seat file")
	s.put(impact, "- FR-1: architecture_impact: adds a queue\n")
	s.want("architecture, an impact", "architecture.md", 1, "", "'architecture': no seat file")
	s.put(impact, "- FR-1: architecture_impact: none\n")
	s.want("fast track", "architecture.md", 0, OwedSkipFastTrack, "was not checked")
	s.snapshot("standard", "carry-over")
	s.want("fast track on carry-over still owes requirements", "architecture.md", 1, "", "'requirements': no seat file")
	s.whole("requirements", owedSerial, owedSeatsOf(t, "requirements.md"))
	s.record("requirements", "requirements.md")
	s.want("requirements judged under the fast track", "architecture.md", 0, "", "'requirements' 4 seat file(s)", "was not checked")
	s.put(impact, "- FR-1: architecture_impact: adds a queue\n")
	s.want("carry-over owes both", "architecture.md", 1, "", "'architecture': no seat file")
}

// Sharded rounds: every seat at every part and its cross file; K from the story count, or from the closing lines or
// the spawn rows.
func TestSeatsOwedSharded(t *testing.T) {
	basetest.Beside(t)
	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-1.md")
	s.story("s7-2.md")
	seats := owedSeatsOf(t, "stories-test-strategy.md")
	part := func(seat, ord string) { s.seat("stories-"+seat+"-"+ord+".md", owedSeal("stories", seat, ord)) }
	for _, seat := range seats {
		part(seat, "1")
		part(seat, "2")
		if seat != "dev" {
			part(seat, "cross")
		}
	}
	s.want("a cross file is missing", "stories-test-strategy.md", 1, "", "seat file stories-dev-cross.md is missing")
	part("dev", "cross")
	s.want("all there, no round record owed", "stories-test-strategy.md", 0, "", "'stories' 12 seat file(s)")
	s.seat("stories-sm.md", owedSeal("stories", "sm", "1/1 s7-1.md"))
	s.want("mixed", "stories-test-strategy.md", 1, "", "mixed", "commit and delete every seat file of the round, both shapes")
	if err := s.w.FS.Remove(s.seats + "/stories-sm.md"); err != nil {
		t.Fatal(err)
	}
	s.story("s7-3.md")
	// No closing line of these states a number of parts and no row does, so today's count of stories is used. With a
	// record of it a story added after the round owes nothing: TestSeatsOwedRecords.
	s.want("a third story, no third part and no record of the parts", "stories-test-strategy.md", 1, "", "seat file stories-sm-3.md is missing")

	// A document round: no closing line states K, so the spawn rows do.
	d := owedSceneNew(t, "standard", "feature")
	d.sentence()
	for _, seat := range owedSeatsOf(t, "discovery.md") {
		for _, ord := range []string{"1", "2", "cross"} {
			if seat != "ux" || ord != "2" {
				d.seat("discovery-"+seat+"-"+ord+".md", owedSeal("discovery", seat, ord))
			}
		}
	}
	d.want("no record of K", "discovery.md", 1, "", "no seat's closing line and no spawn-ledger row")
	d.row("pm", "1/2 ## A", "discovery-pm-1.md", 2000)
	d.want("K from a row", "discovery.md", 1, "", "seat file discovery-ux-2.md is missing")
	d.seat("discovery-ux-2.md", owedSeal("discovery", "ux", "2"))
	d.want("all there", "discovery.md", 0, "", "'discovery' 12 seat file(s)")
	d.row("pm", "1/3 ## A", "discovery-pm-2.md", 2001)
	d.want("the rows disagree", "discovery.md", 1, "", "disagree on the number of parts: 2 3")
	d.seat("discovery-pm-1.md", owedSeal("discovery", "pm", "1/3 ## A"))
	d.want("the closing lines state K first", "discovery.md", 1, "", "discovery-pm-3.md is missing")
}

// Every step of the table, standard and lightweight.
func TestSeatsOwedEveryStep(t *testing.T) {
	basetest.Beside(t)
	for _, row := range OwedSteps() {
		s := owedSceneNew(t, "standard", "feature")
		s.sentence()
		if row.NoParty {
			s.want(row.Step, row.Step, 0, OwedSkipNoParty)
			continue
		}
		shard := owedSerial
		if row.Axis == OwedFiles {
			s.story("s7-1.md")
			shard = "1/1 s7-1.md"
		}
		s.whole(row.Word, shard, row.Seats, row.Seats[0])
		s.record(row.Word, row.Step)
		s.want("one seat short "+row.Step, row.Step, 1, "", "seat file "+row.Word+"-"+row.Seats[0]+".md is missing")
		s.seat(row.Word+"-"+row.Seats[0]+".md", owedSeal(row.Word, row.Seats[0], shard))
		s.want("all "+row.Step, row.Step, 0, "", "PASS")
		s.snapshot("lightweight", "feature")
		if row.Always {
			s.want("lightweight "+row.Step, row.Step, 0, "", "PASS")
		} else {
			s.want("lightweight "+row.Step, row.Step, 0, OwedSkipLightweight)
		}
	}
}

// A round finished and committed before the row's install is not judged, a partial one too; a file that is not
// committed or not clean is, and so is one changed at or after it.
func TestSeatsOwedAdoption(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	s := owedSceneOf(t, w, c, "standard", "feature")
	seats := owedSeatsOf(t, "discovery.md")
	s.whole("discovery", "none", seats, "cis")
	s.want("no rulebook", "discovery.md", 0, OwedSkipPreAdoption, "does not carry")
	s.sentence()
	s.want("no history", "discovery.md", 1, "", "cis")
	s.git(500, "add", "--", "_bmad-output")
	s.git(500, "commit", "-q", "-m", "seats")
	s.want("the sentence committed by no commit", "discovery.md", 0, OwedSkipPreAdoption, "no commit dates")
	s.commit(1000)
	s.want("a partial round from before the install", "discovery.md", 0, OwedSkipPreAdoption, "last changed before")
	s.seat("discovery-pm.md", owedSeal("discovery", "pm", "none")+"\n")
	s.want("dirty", "discovery.md", 1, "", "discovery-cis.md is missing")
	s.commit(2000)
	s.want("changed after the install", "discovery.md", 1, "", "discovery-cis.md is missing")

	// A shallow clone dates no install: committed and clean seats are not judged, though their commit is the later one.
	cut, control, _ := convShallowOlder.CopyToChange(t, basetest.BetweenRuns)
	cut.Root += "/shallow"
	sh := owedSceneOf(t, cut, control, "standard", "feature")
	sh.sentence()
	sh.commit(1000)
	sh.whole("discovery", "none", seats, "cis")
	sh.want("shallow, not committed", "discovery.md", 1, "", "discovery-cis.md is missing")
	sh.commit(2000)
	sh.want("shallow, committed", "discovery.md", 0, OwedSkipPreAdoption, "no commit dates")
}

func TestFastTrackNone(t *testing.T) {
	basetest.Beside(t)
	for text, want := range map[string]bool{
		"architecture_impact: none\n": true, "- a: architecture_impact: none\nother\n- b: architecture_impact: none": true,
		"": false, "architecture_impact: None\n": false, "architecture_impact: none \n": false, "architecture_impact: none\r\n": false,
		"architecture_impact: x\narchitecture_impact: none\n": false, "architecture_impact: none\x00\n": false,
	} {
		if FastTrackNone([]byte(text)) != want {
			t.Errorf("%q", text)
		}
	}
}

// The sentence that installs the row stands on one line of the shipped rulebook, once.
func TestOwedTokenInRulebook(t *testing.T) {
	basetest.Beside(t)
	text, err := os.ReadFile("../../../../skills/ai-dlc/steps/_gate-procedures.md")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(text), owedToken); n != 1 {
		t.Errorf("%d times", n)
	}
}

// mark writes a seat file and closes it with the mark verb.
func (s *owedScene) mark(word, seat, shard string) {
	s.t.Helper()
	name := word + "-" + seat + ".md"
	s.seat(name, "## Findings\n\nNone.\n")
	if res := waitMarkRun(s.w, []string{s.seats + "/" + name, word, seat, shard, "findings=0"}); res.Exit != 0 {
		s.t.Fatalf("mark %s: %+v %s", name, res, s.c.Stderr())
	}
}

// parts writes a stories round over two stories and the spawn rows that record its number of parts.
func (s *owedScene) parts() {
	s.t.Helper()
	for _, seat := range owedSeatsOf(s.t, "stories-test-strategy.md") {
		for _, p := range [][2]string{{"1", "1/2 s7-1.md"}, {"2", "2/2 s7-2.md"}, {"cross", "cross/2 g1/1 1,2"}} {
			name := "stories-" + seat + "-" + p[0] + ".md"
			s.seat(name, owedSeal("stories", seat, p[0]))
			s.row(seat, p[1], name, 900)
		}
	}
}

// one writes an unsharded stories round over the first story, with its record.
func (s *owedScene) one() {
	s.t.Helper()
	s.whole("stories", "1/1 s7-1.md", owedSeatsOf(s.t, "stories-test-strategy.md"))
	s.record("stories", "stories-test-strategy.md")
}

func (s *owedScene) unstory(name string) {
	s.t.Helper()
	if err := s.w.FS.Remove(record.OutputPath(s.w, "planning-artifacts/s7/stories/"+name)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *owedScene) unseat(name string) {
	s.t.Helper()
	if err := s.w.FS.Remove(s.seats + "/" + name); err != nil {
		s.t.Fatal(err)
	}
}

// What a round covered is read from its own records and judged over its cover record. A story file of today that the
// record does not name, or a recorded one the sprint no longer holds, is only noted.
func TestSeatsOwedRecords(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	const unnamed, gone = "no record of the round names: ", "the sprint does not hold: "

	s := owedSceneNew(t, "standard", "feature")
	s.sentence()
	s.story("s7-1.md")
	s.story("s7-2.md")
	s.cover("stories")
	s.parts()
	at := len(s.c.Stdout())
	s.want("the records name the stories", step, 0, "", "'stories' 12 seat file(s)")
	if said := s.c.Stdout()[at:]; strings.Contains(said, "NOTE") {
		t.Errorf("a note where records and stories agree:\n%s", said)
	}
	s.story("s7-3.md")
	s.want("2 stories to 3", step, 0, "", "NOTE", unnamed+"s7-3.md", "'stories' 12 seat file(s)")
	s.unseat("stories-dev-1.md")
	s.want("the note beside a failure", step, 1, "", "NOTE", unnamed+"s7-3.md", "stories-dev-1.md is missing")
	s.seat("stories-dev-1.md", owedSeal("stories", "dev", "1"))
	s.unstory("s7-3.md")
	s.unstory("s7-2.md")
	s.want("2 stories to 1", step, 0, "", "NOTE", gone+"s7-2.md")
	s.story("s7-9.md")
	s.want("a story replaced", step, 0, "", unnamed+"s7-9.md", gone+"s7-2.md")
	for _, seat := range owedSeatsOf(t, step) {
		name := "stories-" + seat + "-3.md"
		s.seat(name, owedSeal("stories", seat, "3"))
		s.row(seat, "3/3 s7-9.md", name, 2100)
	}
	s.want("an added part dispatched", step, 0, "", "'stories' 16 seat file(s)")
	s.unseat("stories-dev-3.md")
	s.want("one added part missing", step, 1, "", "stories-dev-3.md is missing")

	l := owedSceneNew(t, "standard", "feature")
	l.sentence()
	l.story("s7-1.md")
	l.cover("stories")
	l.parts()
	for _, seat := range owedSeatsOf(t, step) {
		l.unseat("stories-" + seat + "-2.md")
	}
	l.want("the last part missing for every seat", step, 1, "", "stories-sm-2.md is missing", "stories-dev-2.md is missing",
		"stories-architect-2.md is missing", "stories-tea-2.md is missing")

	u := owedSceneNew(t, "standard", "feature")
	u.sentence()
	u.story("s7-1.md")
	u.one()
	u.story("s7-2.md")
	// This round has no cover record, so what it covered beyond the story it names is not judged.
	u.want("1 story to 2", step, 0, "", "NOTE", unnamed+"s7-2.md")
	u.unstory("s7-1.md")
	u.want("the one story replaced", step, 0, "", unnamed+"s7-2.md", gone+"s7-1.md")
	u.seat("stories-dev.md", owedSeal("stories", "dev", "1/1 s7-2.md"))
	u.want("seats that name different stories", step, 1, "", "stories-dev.md is closed under the shard word '1/1 s7-2.md'")
}

// A round finished before the install under the step file's name is from before the row; the same files not
// committed are not.
func TestSeatsOwedOldWord(t *testing.T) {
	basetest.Beside(t)
	for _, step := range []string{"carry-over-evaluation.md", "stories-test-strategy.md"} {
		word := strings.TrimSuffix(step, ".md")
		for _, committed := range []bool{true, false} {
			w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
			s := owedSceneOf(t, w, c, "standard", "feature")
			s.story("s7-1.md")
			s.whole(word, "none", owedSeatsOf(t, step))
			if committed {
				s.commit(400)
			}
			s.sentence()
			s.git(500, "add", "--", ".claude")
			s.git(500, "commit", "-q", "-m", "install")
			if committed {
				s.want(step+", committed before", step, 0, OwedSkipPreAdoption, "before this row was installed")
			} else {
				s.want(step+", not committed", step, 1, "", "no seat file")
			}
		}
	}
}

// The architecture round skipped at lightweight says that the assessment was not checked.
func TestSeatsOwedLightweightArchitecture(t *testing.T) {
	basetest.Beside(t)
	s := owedSceneNew(t, "lightweight", "feature")
	s.sentence()
	s.want("architecture", "architecture.md", 0, OwedSkipLightweight, "was not checked")
}

// Story files that cannot be read stop the row only where their count is the only record of a round's parts.
func TestSeatsOwedStoriesUnread(t *testing.T) {
	basetest.Beside(t)
	const step = "stories-test-strategy.md"
	const note = "the story files could not be read and were not compared"
	shut := func(s *owedScene) {
		s.t.Helper()
		dir := record.OutputPath(s.w, "planning-artifacts/s7/stories")
		s.t.Cleanup(func() { os.Chmod(dir, 0o755) })
		if err := os.Chmod(dir, 0); err != nil {
			s.t.Fatal(err)
		}
	}

	// Unread story files are not compared, and an absent seat still fails the row.
	judged := func(s *owedScene, what, passed, absent string) {
		s.t.Helper()
		at := len(s.c.Stdout())
		s.want(what, step, 0, "", "NOTE", note, passed)
		if said := s.c.Stdout()[at:]; strings.Contains(said, "the sprint does not hold") {
			s.t.Errorf("%s: unread story files were compared:\n%s", what, said)
		}
		s.unseat(absent)
		s.want(what+", a seat absent", step, 1, "", note, absent+" is missing")
	}

	u := owedSceneNew(t, "standard", "feature")
	u.sentence()
	u.story("s7-1.md")
	u.one()
	u.cover("stories")
	shut(u)
	judged(u, "a complete unsharded round", "'stories' 4 seat file(s)", "stories-dev.md")

	r := owedSceneNew(t, "standard", "feature")
	r.sentence()
	r.story("s7-1.md")
	r.parts()
	r.cover("stories")
	shut(r)
	judged(r, "a sharded round whose rows state its parts", "'stories' 12 seat file(s)", "stories-dev-2.md")

	n := owedSceneNew(t, "standard", "feature")
	n.sentence()
	n.story("s7-1.md")
	for _, seat := range owedSeatsOf(t, step) {
		for _, p := range []string{"1", "2", "cross"} {
			n.seat("stories-"+seat+"-"+p+".md", owedSeal("stories", seat, p))
		}
	}
	shut(n)
	n.want("a sharded round with no recorded number of parts", step, 2, "", "cannot be read")
}
