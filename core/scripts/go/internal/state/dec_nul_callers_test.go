package state

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The deploy and retro checks over the real reader of timed decisions: a NUL hides neither the operator's reply nor the
// line that reversed the decision.
func TestDeployDecisionSeesPastANUL(t *testing.T) {
	reply := func(tag string) record.DecHistEntry {
		return record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- (none)", Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + tag}, Body: "stop"}
	}
	const reversed, note = "\x00**Reversed:** 2030-01-02T03:02:00Z no", "\x00**Note:** 2030-01-02T03:02:00Z no"
	route := []string{"retro", "7", "DP-7-1"}
	for _, c := range []struct {
		name, tag, line string
		released        bool
	}{
		{"a reply to another decision", "\x00DP-7-12", "", true},
		{"a reply with a NUL before the id", "\x00DP-7-1", "", false},
		{"another line after a NUL", "DP-7-12", note, true},
		{"a Reversed line after a NUL", "DP-7-12", reversed, false},
	} {
		var extra []string
		if c.line != "" {
			extra = []string{c.line}
		}
		x := routeNew(t)
		x.put(x.live, routeEntry("DP-7-1", "retro", "7", extra...))
		x.history(reply(c.tag))
		want, outcome := 0, "routed"
		if !c.released {
			want, outcome = 1, "not-released"
		}
		x.want("route, "+c.name, want, outcome, DeployRoute, route)

	}

	// These two refuse an escalation file with any NUL: the neighbour is the line without one.
	plain := strings.TrimPrefix(note, "\x00")
	for _, c := range []struct {
		tag, line        string
		routed, waived   int
		outcome, verdict string
	}{
		{"\x00DP-7-12", plain, 0, 0, "released", "passed"},
		{"\x00DP-7-1", plain, 1, 1, "open", "failed"},
		{"DP-7-12", reversed, 2, 2, "reader", ""},
	} {
		x := routeNew(t)
		x.put(x.live, routeEntry("DP-7-1", "retro", "7", c.line))
		x.history(reply(c.tag))
		x.want("routed, "+c.tag+c.line, c.routed, c.outcome, func(w base.World, _ []string) base.Result { return RetroRouted(w, "7") }, nil)

		x = routeNew(t)
		x.put(retroStateRel(retroImpl, "gate-log"+".md"), "discharge: st AC1 x WAIVED-BY-RULING E-1\n")
		x.put(x.live, strings.Replace(routeEntry("DP-7-1", "retro", "7", c.line), "ROUTE retro S7", "WAIVE st AC1", 1)+"## [E-1] x\n**Timed decision:** DP-7-1\n")
		x.binds = "WAIVE st AC1"
		x.history(reply(c.tag))
		x.want("discharge, "+c.tag+c.line, c.waived, c.verdict, DeployDischarge, []string{"7"})
	}

	// The route asks for every decision whose act cannot be undone first.
	for tag, want := range map[string]int{"\x00DP-7-22": 0, "\x00DP-7-2": 1} {
		x := routeNew(t)
		x.binds = ""
		x.put(x.live, routeEntry("DP-7-1", "retro", "7")+routeEntry("DP-7-2", "next", "7", "**Irreversible act:** `gh pr merge 5`", "**Act performer:** lead"))
		x.history(reply(tag))
		x.want("arm, "+strings.TrimPrefix(tag, "\x00"), want, map[int]string{0: "routed", 1: "arm"}[want], DeployRoute, route)
	}

	for line, want := range map[string]int{"\x00**Note:** no": 0, "**Reversed:** no": 0, reversed: 1} {
		x := routeNew(t)
		x.binds = ""
		x.put(x.live, routeEntry("DP-7-1", "retro", "7")+routeEntry("DP-7-2", "next", "7", "**Irreversible act:** `gh pr merge 5`", "**Act performer:** lead", line))
		x.want(strings.TrimPrefix("arm, "+line, "\x00"), want, map[int]string{0: "routed", 1: "arm"}[want], DeployRoute, route)
	}
}
