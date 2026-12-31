package record

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The numbers a record can hold and this program cannot: the largest one has no next, the second does not fit
// 64 bits, the third is longer still. numberMost is the largest that is read.
const (
	numberMost = "9223372036854775806"
	numberLast = "9223372036854775807"
	numberOver = "9223372036854775808"
	numberLong = "99999999999999999999"
)

var numberUnread = []string{numberLast, numberOver, numberLong}

// Every verb that answers from a status file refuses one whose own number cannot be read, and writes nothing.
// The same view with a number that fits is answered.
func TestSprintNumberVerbs(t *testing.T) {
	const evidence = "--evidence"
	views := []struct{ name, text string }{
		{"sprint", "sprint: %s\nstatus: done\nstories:\n" + entry("story-3-1", "review", "story-3-1-alpha.md")},
	}
	verbs := [][]string{
		{SprintIDVerb}, {SprintRollVerb, "--sprint", "4"}, {SprintCloseVerb, evidence, "e"}, {SprintCheckVerb}, {SprintCheckVerb, "--sprint", "3"},
		{SprintCheckVerb, "--sprint", "3", "--story", "story-9-9"}, {SprintDeriveVerb}, {SprintDeriveVerb, "--sprint", "3"}, {SprintDeriveVerb, "--sprint", "3", "--check"}, {SprintEdgesVerb},
	}
	// One tree for every row and verb: a verb that writes is reported, and spoils the ones after it.
	x := newWorld(t)
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("done"))
	for _, v := range views {
		for _, digits := range numberUnread {
			for _, at := range [][]string{{implView}, {planView}, {implView, planView}} {
				held := map[string]string{implView: viewText(3, "done", entry("story-3-1", "review", "story-3-1-alpha.md"))}
				held[planView] = held[implView]
				for _, p := range at {
					held[p] = fmt.Sprintf(v.text, digits)
				}
				for p, text := range held {
					x.put(p, text)
				}
				for _, verb := range verbs {
					if verb[0] == SprintEdgesVerb && at[0] == planView {
						continue // it reads the implementation view alone
					}
					name := fmt.Sprintf("%s %s in %v: %v", v.name, digits, at, verb)
					r, out, errOut := x.run(verb[0], verb[1:]...)
					if r.Exit != 2 || !strings.Contains(out+errOut, "the number "+digits+" is too large to read") || len(r.Findings) != 0 {
						t.Errorf("%s: exit %d\nstdout: %s\nstderr: %s", name, r.Exit, out, errOut)
					}
					for p, text := range held {
						if x.get(p) != text {
							t.Errorf("%s: %s was written", name, p)
						}
					}
					if x.exists(sprintSlotRel(SprintImplementation, 3)) || x.exists(sprintSlotRel(SprintPlanning, 3)) {
						t.Errorf("%s: a freeze was written", name)
					}
				}
			}
		}
	}
	// A tree is not rolled to a number no reader takes afterwards.
	y := newWorld(t)
	if r, _, _ := y.run(SprintRollVerb, "--sprint", numberLast); r.Exit != 2 || y.exists(implView) {
		t.Errorf("roll to %s: exit %d", numberLast, r.Exit)
	}
	if r, _, errOut := y.run(SprintRollVerb, "--sprint", numberMost); r.Exit != 0 || !y.exists(implView) {
		t.Errorf("roll to %s: exit %d %s", numberMost, r.Exit, errOut)
	}
	// The neighbours: the largest number that is read, and leading zeros, which add nothing to a number.
	for digits, next := range map[string]string{numberMost: numberLast, strings.Repeat("0", 30) + "3": "4"} {
		view := "sprint: " + digits + "\nstatus: done\nsprint_" + digits + "_housekeeping:\n  envelope_status: done\n"
		y.put(implView, view)
		y.put(planView, view)
		if r, out, errOut := y.run(SprintIDVerb); r.Exit != 0 || out != next+"\n" {
			t.Errorf("sprint %s: exit %d %q %q", digits, r.Exit, out, errOut)
		}
	}
}

// A housekeeping block whose number cannot be read is no sprint's block: each verb that answers from a status file answers as
// it does beside another sprint's block, and the block stays as it was written, in the freeze too.
func TestSprintNumberHousekeeping(t *testing.T) {
	text := func(status, digits string) string {
		return viewText(3, status, entry("story-3-1", "review", "story-3-1-alpha.md")) + "sprint_" + digits + "_housekeeping:\n  envelope_status: open\n"
	}
	answer := func(digits string, verb []string) string {
		x := newWorld(t)
		x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
		for _, p := range []string{implView, planView} {
			status := "in_progress"
			if verb[0] == SprintRollVerb {
				status = "done" // only a closed sprint is frozen
			}
			x.put(p, text(status, digits))
		}
		r, out, errOut := x.run(verb[0], verb[1:]...)
		if r.Exit == 2 {
			t.Errorf("%v beside a block of %s: exit 2 %s", verb, digits, errOut)
		}
		// The words name this world's own directory; a view and a freeze may hold the block's number.
		said := strings.ReplaceAll(fmt.Sprint(r.Exit, r.Values, out, errOut, x.get(implView), x.get(planView)), x.w.Root, "ROOT")
		holds := []string{x.get(implView), x.get(planView)}
		if verb[0] == SprintRollVerb {
			holds = nil
			for _, view := range SprintViews {
				slot := sprintSlotRel(view, 3)
				if r.Exit != 0 || !x.exists(slot) {
					t.Fatalf("%v beside a block of %s: exit %d, no freeze at %s", verb, digits, r.Exit, slot)
				}
				holds = append(holds, x.get(slot))
			}
			said += strings.Join(holds, "")
		}
		for _, held := range holds {
			if !strings.Contains(held, "sprint_"+digits+"_housekeeping:\n  envelope_status: open\n") {
				t.Errorf("%v: the block of %s is gone", verb, digits)
			}
		}
		return strings.ReplaceAll(said, "_"+digits+"_", "_N_")
	}
	for _, verb := range [][]string{
		{SprintIDVerb}, {SprintRollVerb, "--sprint", "4"}, {SprintCloseVerb, "--evidence", "e"}, {SprintCheckVerb}, {SprintDeriveVerb}, {SprintDeriveVerb, "--check"}, {SprintEdgesVerb},
	} {
		beside := answer("2", verb)
		for _, digits := range numberUnread {
			if got := answer(digits, verb); got != beside {
				t.Errorf("%v beside a block of %s:\n%s\nbeside a block of 2:\n%s", verb, digits, got, beside)
			}
		}
	}
	// It is not taken for the block of a sprint that can be asked for, and the block after it is read.
	f := sprintParseFile(schemaOf(t), []byte(text("in_progress", numberLong)+"sprint_3_housekeeping:\n  envelope_status: done\n"))
	if f.Unanswered != nil || len(f.Housekeeping) != 2 || f.Housekeeping[0].Sprint != -1 || f.Housekeeping[1].Sprint != 3 || f.Housekeeping[1].Fields["envelope_status"] != "done" {
		t.Errorf("the blocks: %v %+v", f.Unanswered, f.Housekeeping)
	}
}

// The readers with no verb give an error, never a file with no sprint.
func TestSprintNumberReaders(t *testing.T) {
	x := newWorld(t)
	x.put(implView, "sprint: 3\nstatus: done\nvalidation_intensity: high\n")
	slot := filepath.Dir(x.abs(sprintSlotRel(SprintPlanning, 3)))
	if got, from, _, err := SprintIntensity(x.w, slot, "3"); got != "high" || !strings.HasSuffix(from, implView) || err != nil {
		t.Errorf("%q %q %v", got, from, err)
	}
	for _, digits := range numberUnread {
		x.put(implView, "sprint: "+digits+"\nstatus: done\nvalidation_intensity: high\n")
		x.put(sprintSlotRel(SprintPlanning, 4), "sprint: "+digits+"\nstatus: done\n")
		root := x.w.Root
		_, found, err := SprintRead(x.w, root, SprintImplementation)
		_, _, frozen, ferr := SprintFrozen(x.w, root, SprintPlanning, 4)
		_, has, derr := SprintOnDisk(x.w, root)
		_, from, unread, ierr := SprintIntensity(x.w, slot, "3")
		_, serr := SprintStories(x.w, root, false)
		if err == nil || found || ferr == nil || frozen || derr == nil || has || ierr == nil || from+unread != "" || serr == nil {
			t.Errorf("%s: read %v %v, frozen %v %v, on disk %v %v, intensity %q %v, stories %v", digits, found, err, frozen, ferr, has, derr, from+unread, ierr, serr)
		}
	}
}

// A file in a freeze slot that carries a sprint key is a freeze, its number read or not: roll neither moves
// nor removes it.
func TestSprintNumberFreezeIsNoPlannersCopy(t *testing.T) {
	s := schemaOf(t)
	const planner = "development_status:\n  a: done\n"
	for _, digits := range append([]string{"3"}, numberUnread...) {
		if sprintIsBmadCopy(s, []byte("sprint: "+digits+"\n"+planner)) {
			t.Errorf("sprint %s: a freeze was taken for a planner's file", digits)
		}
	}
	if !sprintIsBmadCopy(s, []byte(planner)) {
		t.Error("a planner's file was not known")
	}
}

// At a commit: the view, the two ends of a history and the view the roll left behind.
func TestSprintNumberAtARef(t *testing.T) {
	x := newRefRepoToChange(t, basetest.BetweenRuns)
	root, big := x.w.Root, "sprint: "+numberLong+"\nstatus: in_progress\nstories:\n"+entry("story-3-1", "review", "story-3-1-alpha.md")
	unread := func(what string, err error) {
		t.Helper()
		if se, ok := err.(*SprintError); !ok || se.Exit != 2 || !strings.Contains(se.Msg, numberLong) {
			t.Errorf("%s: %v", what, err)
		}
	}
	x.put(implView, big)
	at := x.commit("a number too large")
	_, found, err := SprintReadAt(x.w, root, at)
	unread("the view", err)
	if found {
		t.Error("the view was found")
	}
	_, err = SprintStoriesAt(x.w, root, at)
	unread("the stories", err)
	_, err = SprintStoryStatusAt(x.w, root, at, x.alpha)
	unread("a story's row", err)
	_, err = SprintViewHistory(x.w, root, at, "", 3, x.alpha, false)
	unread("the history's end", err)
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	last := x.commit("back to 3")
	_, err = SprintViewHistory(x.w, root, last, at, 3, x.alpha, true)
	unread("the history's base", err)
	if _, err = SprintViewHistory(x.w, root, last, x.born, 3, x.alpha, true); err != nil {
		t.Errorf("a history whose ends are read: %v", err)
	}

	// The sprint before the roll, in a history of its own: the story is born at the roll.
	y := newWorldToChange(t, basetest.OnlyThisTest)
	alpha := y.storyRel(3, "story-3-1-alpha.md")
	y.put(implView, big)
	y.commit("the sprint before")
	y.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	y.put(alpha, storyText("review"))
	_, err = SprintViewHistory(y.w, y.w.Root, y.commit("roll to 3"), "", 3, alpha, false)
	unread("the view the roll left behind", err)
}

// The two layered counts of a done story: a count, or a sum, that cannot be read ends the check with exit 2.
func TestSprintNumberLayeredCounts(t *testing.T) {
	basetest.Stub(t, sprintDefersVerb, func(w base.World, args []string) base.Result { return base.Result{} })
	inline := func(a, b string) string {
		return "layered_ac_count: { unit: 1, live_ops: " + a + ", manual_operator: " + b + " }"
	}
	block := func(a, b string) string {
		return "layered_ac_count:\n  unit: 1\n  live_ops: " + a + "\n  manual_operator: " + b
	}
	x := newWorld(t)
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "done", "story-3-1-alpha.md")))
	for name, form := range map[string]func(a, b string) string{"inline": inline, "block": block} {
		for _, c := range []struct {
			a, b, says string
			exit       int
		}{
			{"1", "2", "3 live_ops/manual_operator AC(s)", 0},
			{"0", "0", "PASS", 0},
			{numberMost, "0", numberMost + " live_ops/manual_operator AC(s)", 0},
			{numberMost, "1", numberLast + " live_ops/manual_operator AC(s)", 0},
			{numberMost, "2", "the sum of live_ops and manual_operator is too large to read", 2},
			{numberMost, numberMost, "the sum of live_ops and manual_operator is too large to read", 2},
			{numberOver, "0", "live_ops: the number " + numberOver + " is too large to read", 2},
			{"0", numberLong, "manual_operator: the number " + numberLong + " is too large to read", 2},
		} {
			x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("done", form(c.a, c.b)))
			r, out, errOut := x.run(SprintCheckVerb)
			if r.Exit != c.exit || !strings.Contains(out, c.says) || c.exit == 2 && strings.Contains(out, "PASS") {
				t.Errorf("%s %s+%s: exit %d\n%s%s", name, c.a, c.b, r.Exit, out, errOut)
			}
		}
	}
	// A count that is not one of the two is not read.
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("done", "layered_ac_count: { unit: "+numberLong+", live_ops: 1 }"))
	if r, out, errOut := x.run(SprintCheckVerb); r.Exit != 0 || !strings.Contains(out, "1 live_ops/manual_operator AC(s)") {
		t.Errorf("another count: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

// A gate entry whose sprint number cannot be read is still an entry, and is no sprint's.
func TestGatelogNumber(t *testing.T) {
	for _, digits := range append([]string{"12", numberMost}, numberUnread...) {
		s := GatelogSections([]byte("## Gate Log: Sprint " + digits + " — story\nGate: g\n"))[0]
		fits := len(digits) < 3 || digits == numberMost
		if !s.Entry || s.Title != "story" || s.Gate != "g" || (s.SprintErr == nil) != fits || (sprintItoa(s.Sprint) == digits) != fits || !fits && s.Sprint != -1 {
			t.Errorf("%s: %+v", digits, s)
		}
	}
}

// A part map whose row count does not fit is refused at its own line.
func TestPartMapNumber(t *testing.T) {
	text := "map\tv1\nkind\tdocument\nsprint\t3\npass\t1\nanswer\tmap\t%s\nrow\t1\t1\t1\tA\nrow\t2\t2\t2\tB\ncross\t1\t1,2\n"
	if r, err := PartMapParse([]byte(fmt.Sprintf(text, "2"))); err != nil || len(r.Rows) != 2 {
		t.Errorf("two rows: %+v %v", r, err)
	}
	for _, digits := range []string{numberOver, numberLong} {
		if _, err := PartMapParse([]byte(fmt.Sprintf(text, digits))); err == nil || !strings.Contains(err.Error(), "line 5 cannot be read") {
			t.Errorf("%s rows: %v", digits, err)
		}
	}
}

// The refusal names its file on one line, whatever the name holds.
func TestSprintNumberShownPath(t *testing.T) {
	x := newWorld(t)
	x.put("a\nb/"+implView, "sprint: "+numberLong+"\nstatus: done\n")
	_, _, err := SprintRead(x.w, x.w.Root+"/a\nb", SprintImplementation)
	if err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), `/a\nb/`) {
		t.Errorf("a reader: %v", err)
	}
	var v sprintVerdict
	views := []sprintStoryView{{Path: "/a\nb/view", File: sprintParseFile(x.s, []byte("sprint: "+numberLong+"\n"))}}
	if !sprintUnreadDecide(SprintCheckVerb, views, &v) || len(v.Lines) != 1 || !strings.Contains(v.Lines[0], `: "/a\nb/view": `) {
		t.Errorf("a verdict: %q", v.Lines)
	}
}

// A ruling whose last sprint cannot be read is neither past nor in force: no later row is taken for it.
func TestDecRulingNumber(t *testing.T) {
	g := decRulingReal(t)
	s := decRulingAnswerSeed(g)
	first := s.record
	second := strings.Replace(strings.Replace(decRulingRow1(g.Answers+":3"), "SR-1", "SR-2", 1), "S7", "S9", 1)
	x := decRulingWorld(t, g, s)
	for _, digits := range numberUnread {
		x.put(g.Record, strings.Replace(first, "S7", "S"+digits, 1)+"\n"+second)
		r, out, errOut := x.run(DecRulingLookupVerb, decRulingTestHeader)
		if r.Exit != 2 || out != "" || !strings.Contains(errOut, "SR-1: expires: the number "+digits+" is too large to read") {
			t.Errorf("S%s: exit %d %q %q", digits, r.Exit, out, errOut)
		}
	}
}
