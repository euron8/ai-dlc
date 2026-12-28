package round

import (
	"testing"

	"ai-dlc/internal/record"
)

// A ruling that cites a timed decision, over the real reader: a NUL hides neither the operator's reply nor the line that
// reversed the decision.
func TestJoinRulingSeesPastANUL(t *testing.T) {
	for _, c := range []struct {
		name, tag, line string
		released        bool
	}{
		{"a reply to another decision", "\x00DP-7-12", "", true},
		{"a reply with a NUL before the id", "\x00DP-7-1", "", false},
		{"another line after a NUL", "DP-7-12", "\x00**Note:** no\n", true},
		{"a Reversed line after a NUL", "DP-7-12", "\x00**Reversed:** no\n", false},
	} {
		s := joinRulingTestTimed(t, c.line)
		joinRulingTestPut(t, record.HistoryRequestsPath(s.w), "# H\n\n## 2030-01-02T02:30:00Z -- (typed)\n- Pending decision: "+c.tag+"\n\nno\n")
		if refusals, _, fault := s.check(); fault != "" || (len(refusals) == 0) != c.released {
			t.Errorf("%s: %q %q", c.name, refusals, fault)
		}
	}
}
