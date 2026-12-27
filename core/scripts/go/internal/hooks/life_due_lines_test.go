package hooks

import (
	"fmt"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A timed decision with a window line or a time written twice holds the stop when any window is open and any time
// of it has passed.
func TestLifeContinueDueLines(t *testing.T) {
	now := time.Now()
	past, later := now.Add(-time.Hour).UTC().Format("2006-01-02T15:04Z"), now.Add(time.Hour).UTC().Format("2006-01-02T15:04Z")
	const head = "## x\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation\n"
	const open = "**Veto window:** open \u2014 DP-1-1\n"
	at := func(s string) string { return "**Proceeds at:** " + s + "\n" }
	for _, c := range []struct {
		name, text string
		held       bool
	}{
		{"one window, one time", head + open + at(past), true},
		{"not yet", head + open + at(later), false},
		{"both times later", head + open + at(later) + at(later), false},
		{"a closed window of another id first", head + "**Veto window:** closed \u2014 DP-1-0\n" + open + at(past), true},
		{"every window closed", head + "**Veto window:** closed \u2014 DP-1-0\n**Veto window:** closed \u2014 DP-1-1\n" + at(past), false},
		{"a later time first", head + open + at(later) + at(past), true},
		{"a later time second", head + open + at(past) + at(later), true},
		{"a time that is none first", head + open + at("soon") + at(past), true},
		// Parts of one entry are read together; what the open part itself says is not undone by a part whose windows are closed.
		{"its own time ahead, a closed part's time passed", head + "### a\n**Veto window:** closed \u2014 DP-1-0\n" + at(past) + "### b\n" + open + at(later), false},
		{"its own time ahead, the time of a part with no window passed", head + "### a\n" + at(past) + "### b\n" + open + at(later), true},
		{"another status of its own, a closed part's fits", "## x\n**Decision/Question:** source: recommendation\n### a\n**Status:** DECIDED_AUTONOMOUSLY\n**Veto window:** closed \u2014 DP-1-0\n### b\n**Status:** RESOLVED\n" + open + at(past), false},
		{"its own time passed, a closed part's ahead", head + "### a\n**Veto window:** closed \u2014 DP-1-0\n" + at(later) + "### b\n" + open + at(past), true},
		{"no time of its own, a closed part's passed", head + "### a\n**Veto window:** closed \u2014 DP-1-0\n" + at(past) + "### b\n" + open, true},
		{"another part says it was carried out", head + "### a\n**Proceeded:** done\n### b\n" + open + at(past), false},
		{"its own time ahead, the passed time beside a window that opens and has no id", head + "### a\n**Veto window:** open\n" + at(past) + "### b\n" + open + at(later), true},
		{"a NUL and more after the time", head + open + "**Proceeds at:** " + past + "\x00 x\n", true},
		{"a NUL inside the time", head + open + "**Proceeds at:** " + past[:9] + "\x00" + past[9:] + "\n", false},
	} {
		r := newLifeRig(t, basetest.Installed())
		lifeSeriesIs(t, lifeSeries{})
		r.c.SetNow(now)
		r.p.Deadline = now.Add(time.Minute)
		r.put(record.DecPendingPaths(r.w)[0], c.text)
		r.put(record.LeasePath(r.w), fmt.Sprint(now.Unix()+300)+" 7\n")
		if held := r.stop().Deny != ""; held != c.held {
			t.Errorf("%s: held %v", c.name, held)
		}
	}
}
