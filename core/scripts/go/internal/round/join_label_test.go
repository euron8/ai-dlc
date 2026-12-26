package round

import (
	"strings"
	"testing"
)

// The join and the check of a part read the three repair labels through the convergence rule's own function.
func TestJoinLabelForms(t *testing.T) {
	for _, c := range []struct {
		open, end string // what stands before each label, and after it
		reads     bool
	}{
		{"- ", ":", true}, {"- **", "**:", true}, {"- `", "`:", true}, {"- __", "__:", true}, {"   - ", ":", true}, {"", ":", true},
		{"- ***", "***:", false}, {"* ", ":", false}, {"- ", " :", false}, {"-\u00a0", ":", false}, {"> - ", ":", false}, {"- x", ":", false},
		{"- ", ":\xff", false}, {"- ", ":\xe2\x80", false},
	} {
		s := joinTestNew(t)
		part := joinPartTestGood
		for _, l := range joinPartLabels {
			part = strings.Replace(part, "- "+l+":", c.open+l+c.end, 1)
		}
		joinPartTestPut(t, s.w, s.dir+"/1.md", part)
		alone := JoinCheckPart(s.w, s.dir+"/1.md", []byte(part))
		res, _, errs := s.join()
		if (res.Exit == 0) != c.reads || (len(alone.Refusals) == 0) != c.reads || alone.Fault != "" {
			t.Errorf("%qlabel%q: the join exit %d, the part check %+v\n%s", c.open, c.end, res.Exit, alone, errs)
		}
		for _, l := range joinPartLabels {
			says := "1.md has no '" + l + ":' field"
			if strings.Contains(errs, says) == c.reads || strings.Contains(strings.Join(alone.Refusals, "\n"), says) == c.reads {
				t.Errorf("%qlabel%q, %s:\n%s\n%q", c.open, c.end, l, errs, alone.Refusals)
			}
		}
	}
}
