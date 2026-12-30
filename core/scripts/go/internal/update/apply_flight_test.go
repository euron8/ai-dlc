package update

import (
	"maps"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A release after an unfinished one is refused with nothing written, and both ways out that the refusal names work.
func TestApplyFlight(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	refused := func(when string) {
		t.Helper()
		before := k.held(t)
		rep, err := k.bring(k.w, k.next)
		if err == nil || rep.Exit != 2 || rep.Wrote || !strings.Contains(err.Error(), "is not finished") ||
			!strings.Contains(err.Error(), NextStep(applyNextFinish, k.first.Base, k.first.Theirs)) {
			t.Errorf("%s: exit %d, wrote %v: %v", when, rep.Exit, rep.Wrote, err)
		}
		if !maps.Equal(before, k.held(t)) {
			t.Errorf("%s: something was written", when)
		}
	}
	start := k.held(t)
	k.mark(t, nil)
	refused("a marker and nothing else")
	_, err := k.bring(k.w, k.first)
	must(t, err)
	refused("applied")
	k.commit()
	refused("and committed")

	// Finished, and the next one starts at it. A marker that outlived its finish holds it until that finish has run again.
	marker, err := os.ReadFile(k.at(applyMarkerRel))
	must(t, err)
	k.finish("the first", k.first)
	put(t, k.w.Root, applyMarkerRel, string(marker))
	next := k.next
	next.Base = k.first.Theirs
	held := k.held(t)
	if rep, err := k.bring(k.w, next); err == nil || rep.Wrote || !strings.Contains(err.Error(), NextStep(applyNextFinish, k.first.Base, k.first.Theirs)) || !maps.Equal(held, k.held(t)) {
		t.Errorf("over a mark that stands after its stamp: %+v %v", rep, err)
	}
	k.finish("the first, again", k.first)
	_, err = k.bring(k.w, next)
	must(t, err)
	k.finish("the next, from the first", next)

	// Given up: its files are put back and its marker is removed.
	k.lay(t, k.from)
	_, err = k.bring(k.w, k.first)
	must(t, err)
	k.lay(t, k.from)
	if !maps.Equal(start, k.held(t)) {
		t.Fatal("the project is not as it was before the pull")
	}
	k.commit()
	_, err = k.bring(k.w, k.next)
	must(t, err)
	k.finish("the next, from the base", k.next)
}

// Which marker is of this pull: the core files of both its ends decide.
func TestApplyFlightSame(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	a, err := applyOpen(k.w, k.first)
	must(t, err)
	// A release with the core files of the first and another template.
	dist := k.r.Dist.Dir()
	git(t, k.w, dist, "checkout", "-q", "-f", "--detach", k.first.Theirs)
	put(t, dist, "templates/x", "x\n")
	git(t, k.w, dist, "add", "-A")
	git(t, k.w, dist, "commit", "-qm", "a template")
	template, err := k.r.Dist.Commit(strings.TrimSpace(git(t, k.w, dist, "rev-parse", "HEAD")))
	must(t, err)
	none := strings.Repeat("1", 40)
	for _, c := range []struct {
		name, base, theirs string
		same               bool
		says               string // in the refusal
	}{
		{"this pull", k.first.Base, k.first.Theirs, true, ""},
		{"from another base", k.next.Theirs, k.first.Theirs, false, ""},
		{"to the release the stamp names", k.first.Base, k.first.Base, false, ""},
		{"the same, from a base the clone lacks", none, k.first.Base, false, "look at each file of the release " + k.first.Base + " by hand"},
		{"to another release", k.first.Base, k.next.Theirs, false, "is not finished"},
		{"to one with another template", k.first.Base, template, false, "is not finished"},
		{"to a release the clone lacks", k.first.Base, none, false, "then run this again. To give"},
		{"from a base the clone lacks", none, k.first.Theirs, false, ""},
	} {
		k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = c.base, c.theirs })
		f, err := a.flight()
		if f.same != c.same || (err == nil) != (c.says == "") || err != nil && !strings.Contains(err.Error(), c.says) || f.marker.Theirs != c.theirs {
			t.Errorf("%s: %+v %v", c.name, f, err)
		}
		if c.name != "to one with another template" {
			continue
		}
		if rep, err := ApplyFinish(k.w, k.first); err != nil || rep.Outcome != ApplyMismatch {
			t.Errorf("%s: the finish is %s %v", c.name, rep.Outcome, err)
		}
		if rep, err := ApplyRun(k.w, k.first); err == nil || rep.Exit != 2 || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: before any question: %+v %v", c.name, rep, err)
		}
	}
}

// A merge made between two runs of one pull counts: the second run keeps what the first recorded before it.
func TestApplyFlightAgain(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	put(t, k.w.Root, applyOpenBoth, "a mine\nb\nc\nd\ne\nf\ng\n")
	_, err := k.bring(k.w, k.first)
	must(t, err)
	k.finish("not merged", k.first, "finish-classify-unmerged")
	put(t, k.w.Root, applyOpenBoth, "a mine\nb\nc\nd\ne\nf\ng 2\n")
	_, err = k.bring(k.w, k.first)
	must(t, err)
	k.finish("merged, and applied again", k.first)
}

// A pull that starts at another release than the stamp names is refused, and one from the stamp's goes on over the
// marker of such a pull and hands its merges back.
func TestApplyFlightBase(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	put(t, k.w.Root, applyOpenBoth, "a mine\nb\nc\nd\ne\nf\ng\n")
	wrong := k.first
	wrong.Base = k.next.Theirs
	before := k.held(t)
	for name, run := range map[string]func() (ApplyReport, error){
		"the whole apply": func() (ApplyReport, error) { return ApplyRun(k.w, wrong) },
		"its writing":     func() (ApplyReport, error) { return k.bring(k.w, wrong) },
	} {
		if rep, err := run(); err == nil || rep.Exit != 2 || rep.Wrote || !strings.Contains(err.Error(), NextStep(applyNextApply, k.first.Base, wrong.Theirs)) {
			t.Errorf("%s: %+v %v", name, rep, err)
		}
	}
	if !maps.Equal(before, k.held(t)) {
		t.Error("something was written")
	}
	k.mark(t, func(m *applyMarker) { m.Base = wrong.Base })
	if rep, err := ApplyFinish(k.w, k.first); err != nil || rep.Outcome != ApplyMismatch || !applyRowSays(rep.Rows, "restamp-base-mismatch", NextStep(applyNextApply, k.first.Base, k.first.Theirs)) {
		t.Errorf("the finish of a pull from another base: %+v %v", rep, err)
	}
	_, err := k.bring(k.w, k.first)
	must(t, err)
	k.finish("the merge the other base did not ask for", k.first, "finish-classify-unmerged")

}

// The stamp moved and the finish was stopped: a merge that was made is not asked for again, and the finish that the
// apply names ends the pull.
func TestApplyFlightArrived(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	put(t, k.w.Root, applyOpenBoth, "a mine\nb\nc\nd\ne\nf\ng\n")
	_, err := k.bring(k.w, k.first)
	must(t, err)
	put(t, k.w.Root, applyOpenBoth, "a mine\nb\nc\nd\ne\nf\ng 2\n")
	marker, err := os.ReadFile(k.at(applyMarkerRel))
	must(t, err)
	k.finish("merged", k.first)
	arrived := func(when, says string, not string) {
		t.Helper()
		before := k.held(t)
		rep, err := ApplyRun(k.w, k.first)
		if err != nil || rep.Outcome != ApplyAlreadyApplied || rep.Wrote || !strings.Contains(rep.Cause, says) || not != "" && strings.Contains(rep.Cause, not) {
			t.Errorf("%s: %+v %v", when, rep, err)
		}
		if !maps.Equal(before, k.held(t)) {
			t.Errorf("%s: something was written", when)
		}
	}
	arrived("finished", "nothing to apply", "still stands")
	put(t, k.w.Root, applyMarkerRel, string(marker))
	arrived("the marker still stands", NextStep(applyNextFinish, k.first.Base, k.first.Theirs), "")
	k.finish("as it was told", k.first)
	stamp, _, err := StampRead(k.r.Proj)
	must(t, err)
	// The marker of a later pull: its own finish is named.
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.first.Theirs, k.next.Theirs })
	arrived("a later pull is unfinished", NextStep(applyNextFinish, stamp.Commit.Value, k.next.Theirs), "")
}

func applyRowSays(rows []ApplyRow, code, says string) bool {
	for _, r := range rows {
		if r.Code == code && strings.Contains(r.Detail, says) {
			return true
		}
	}
	return false
}
