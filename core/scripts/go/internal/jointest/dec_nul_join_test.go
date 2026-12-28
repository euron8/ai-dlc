package jointest

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// A NUL hides neither the operator's reply nor the line that reversed the decision, from the decision verbs over the real
// steering check and from that check asked alone. The shell program releases both.
func TestTimedDecisionSeesPastANUL(t *testing.T) {
	for _, c := range []struct {
		name, tag, line string
		released, asked bool // by decision verify; by the steering check, which reads no history
	}{
		{"a reply to another decision", "\x00DP-7-12", "", true, true},
		{"a reply with a NUL before the id", "\x00" + timedID, "", false, true},
		{"another line after a NUL", "DP-7-12", "\x00**Note:** no\n", true, true},
		{"a Reversed line after a NUL", "DP-7-12", "\x00**Reversed:** no\n", false, false},
	} {
		x := newTimed(t)
		x.call("03:01", "p1", timedProceed)
		x.want(c.name+", the proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
		x.result("03:01:03", "p1", false)
		entry := x.entry()
		if strings.Count(entry, "**Proceeded:** ") != 1 {
			t.Fatalf("the entry is %q", entry)
		}
		steerPut(t, x.pending(), []byte(strings.TrimRight(entry, "\n")+"\n"+c.line), basetest.Start)
		steerPut(t, record.HistoryRequestsPath(x.w), []byte(record.DecHistFormat(record.DecHistEntry{Heading: timedAt("02:30") + " -- (none)",
			Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + c.tag}, Body: "stop"})), basetest.Start)
		r := x.ask("03:20", record.DecVerifyVerb)
		if (r.Exit == 0) != c.released || (r.Values["outcome"] == record.DecReleased) != c.released {
			t.Errorf("%s: exit %d %q", c.name, r.Exit, r.Values["line"])
		}
		a := steer.Timed(x.w, steer.TimedQuery{Corpus: steer.Corpus{Dir: x.dir}, ID: timedID, BindsBadged: []string{"HOLD key"}})
		if (a.Exit == 0) != c.asked {
			t.Errorf("%s: the steering check: exit %d %q", c.name, a.Exit, a.Answer)
		}
	}
}
