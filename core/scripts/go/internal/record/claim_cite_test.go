package record

import (
	"strings"
	"testing"
)

func TestClaimCandidateID(t *testing.T) {
	for _, s := range []string{"PC-S1", "PC-S324-A", "PC-S7-A.b_c-9", "PC-S1--x"} {
		if !ClaimCandidateID(s) {
			t.Errorf("%q is not read as an id", s)
		}
	}
	for _, s := range []string{"", "PC-S", "PC-Sx", "pc-s1", "PC-S1-", "PC-S1-a b", " PC-S1", "PC-S1\n", "PC-S1\nPC-S2",
		"PC-S1-\u00e9", "PC-S1-\xff", "PC-S1\x00", "PC-S\u0661", "BL-1"} {
		if ClaimCandidateID(s) {
			t.Errorf("%q is read as an id", s)
		}
	}
}

func TestClaimCandidateIDs(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"no id", ""},
		{"PC-S1", "PC-S1"},
		{"see PC-S1-A. Then (PC-S2), `PC-S3-x_y`", "PC-S1-A PC-S2 PC-S3-x_y"},
		{"PC-S1-A-_. end", "PC-S1-A"},
		{"PC-S1 and PC-S1 again", "PC-S1"},
		{"xPC-S1 _PC-S2 -PC-S3 9PC-S4", ""},
		{"PC-S1PC-S2", "PC-S1"},
		{"a\tPC-S1\r\nPC-S2", "PC-S1 PC-S2"},
		{"\u00a0PC-S1\u00e9PC-S2\xffPC-S3\x00PC-S4", "PC-S1 PC-S2 PC-S3 PC-S4"},
	} {
		if got := strings.Join(ClaimCandidateIDs(c.text), " "); got != c.want {
			t.Errorf("%q names %q, want %q", c.text, got, c.want)
		}
	}
}

func TestClaimNotDischarged(t *testing.T) {
	for _, id := range []string{"PC-S1", "PC-S22-SOME.slug_x"} {
		line := ClaimNotDischargedLine(id)
		if got, ok := ClaimNotDischarged(line); !ok || got != id {
			t.Errorf("%q reads as %q, %v", line, got, ok)
		}
		if ClaimNotDischargedNearMiss(line) {
			t.Errorf("%q is read as a near miss", line)
		}
	}
	near := []string{
		"not discharged: PC-S1", "NOT-DISCHARGED: PC-S1", "Not-discharged:PC-S1", "Not-discharged:  PC-S1",
		"Not-discharged: PC-S1 ", "Not-discharged: PC-S1\r", "Not-discharged: BL-1", "Not-discharged: ", "Not-discharged:",
		"- Not-discharged: PC-S1", "  * > `Not-discharged: PC-S1`", "\tNot-discharged: PC-S1", "\v\fnot__discharging",
		"Not-discharged: PC-S1, PC-S2", "Notdischarged", "Not-discharged: PC-S1-\u00e9", "Not-discharged: PC-S1\x00",
	}
	for _, line := range near {
		if _, ok := ClaimNotDischarged(line); ok {
			t.Errorf("%q is read as the exact form", line)
		}
		if !ClaimNotDischargedNearMiss(line) {
			t.Errorf("%q is not read as a near miss", line)
		}
	}
	for _, line := range []string{"", "The candidate is not discharged.", "``not discharged", "nothing discharged", "Not-dis charged",
		"\u00a0not discharged", "\u00d1ot discharged", "Consumer candidate: PC-S1"} {
		if _, ok := ClaimNotDischarged(line); ok || ClaimNotDischargedNearMiss(line) {
			t.Errorf("%q is read as a citation", line)
		}
	}
}
