package round

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// A worklist fragment and a citing line that would not print on one line are quoted in the plan's items.
func TestJoinLaneTextQuoted(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"abc": `"abc"`, "a\x01b": strconv.Quote("a\x01b")} {
		hits, _ := joinLaneItems(joinLaneWork{Hits: []joinLaneHit{{text, []joinLaneSpot{{"x.md", 1}}}}}, nil)
		if len(hits) != 1 || hits[0].text != "HIT "+want+" at x.md:1" {
			t.Errorf("%q: %+v", text, hits)
		}
		s := &joinLaneSections{document: "d.md", lines: []string{text}}
		if _, _, quote := s.move(joinLaneMove{joinLaneSpot{"d.md", 1}, "o.md", 1, 0}, "gone"); quote != " "+want {
			t.Errorf("%q: quoted %q", text, quote)
		}
	}
}

// The note of a late reply and the line of a gap fill keep each name on one line. The escalation's own line, which is
// copied back into a closes: line, is written as the contract reads the heading, a tab of it a blank.
func TestJoinNoteNamesQuoted(t *testing.T) {
	t.Parallel()
	got := joinRulingLate(joinRulingCite{File: "a\x01.md", Cite: "DP-7-1"}, "LATE-OPERATOR-RECORD h\nBODY y\x1bz")
	want := "NOTE: " + strconv.Quote("a\x01.md") + ": DP-7-1: LATE-OPERATOR-RECORD h\n" + strconv.Quote("BODY y\x1bz") +
		" -- read that message; when it answers this decision write **Reversed:** in its entry"
	if got != want {
		t.Errorf("late: %q, want %q", got, want)
	}
	r := joinContractTestTell("### F-4\x01x\n- disposition: repaired\n- edit: a.md:3\n- claim now asserted: a gap fill\n### F-9\ty\n- disposition: escalated\n", false)
	if len(r.Refusals) != 0 || len(r.Gaps) != 1 || !strings.HasPrefix(r.Gaps[0], "GAPFILL: f.md "+strconv.Quote("F-4\x01x")+" -- ") {
		t.Errorf("gap fill: %q %q", r.Refusals, r.Gaps)
	}
	if !slices.Equal(r.Escalated, []string{"ESCALATED: f.md F-9 y"}) {
		t.Errorf("escalated: %q", r.Escalated)
	}
}

// The path of a subject split that no line can hold is named, whether it is the section copy or the file.
func TestJoinSplitOddPath(t *testing.T) {
	t.Parallel()
	for want, part := range map[string]record.PartSubjectPart{
		"":      {Section: "s.md", File: "f.md"},
		"s\nmd": {Section: "s\nmd", File: "f.md"},
		"f\nmd": {Section: "s.md", File: "f\nmd"},
	} {
		if got := joinSplitOddPath([]record.PartSubjectPart{{Section: "a.md", File: "b.md"}, part}); got != want {
			t.Errorf("%+v: %q, want %q", part, got, want)
		}
	}
}
