package update

import (
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyRowLine(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		row  ApplyRow
		line string
	}{
		{ApplyRow{Kind: ApplyNote, Code: "restamp", Subject: "", Detail: ""}, "NOTE\trestamp\t"},
		{ApplyRow{Kind: ApplyResolved, Code: "scaffold", Subject: "a b"}, "RESOLVED\tscaffold\ta b"},
		{ApplyRow{Kind: ApplyWorklist, Code: "c", Detail: "do  it"}, "WORKLIST\tc\t\tdo  it"},
	} {
		got, err := ApplyRowLine(c.row)
		if err != nil || got != c.line {
			t.Errorf("line of %+v = %q, %v; want %q", c.row, got, err, c.line)
		}
		if back, ok := ApplyRowParse(got); !ok || back != c.row {
			t.Errorf("%q reads back as %+v, %v", got, back, ok)
		}
	}
	for _, bad := range []ApplyRow{{Kind: ApplyNote}, {Kind: "GATE", Code: "c"}, {Code: "c"}} {
		if l, err := ApplyRowLine(bad); err == nil {
			t.Errorf("%+v was written as %q", bad, l)
		}
	}
	for _, bad := range []string{"a\tb", "a\nb", "a\r", "\x00"} {
		if l, err := ApplyRowLine(ApplyRow{Kind: ApplyNote, Code: "c", Subject: bad}); err == nil {
			t.Errorf("subject %q was written as %q", bad, l)
		}
	}
	for _, bad := range []string{"", "NOTE", "NOTE\tc", "NOTE\t\ts", "note\tc\ts", "NOTE\tc\ts\td\te", "NOTE\tc\ts\r", "GATE\tc\ts"} {
		if r, ok := ApplyRowParse(bad); ok {
			t.Errorf("%q was read as %+v", bad, r)
		}
	}
}

func TestApplyDecisionLine(t *testing.T) {
	basetest.Beside(t)
	d := ApplyDecision{"override-drift", "a b.md", "-", "script", "merged", "clean"}
	l, err := ApplyDecisionLine(d)
	if back, ok := ApplyDecisionParse(l); err != nil || !ok || back != d {
		t.Errorf("%q, %v reads back as %+v, %v", l, err, back, ok)
	}
	for _, bad := range []ApplyDecision{{Path: "p"}, {"kind", "path", "digest", "decider", "verdict", "evidence"}} {
		if l, err := ApplyDecisionLine(bad); err == nil {
			t.Errorf("%+v was written as %q", bad, l)
		}
	}
	d.Evidence = "two\tfields"
	if l, err := ApplyDecisionLine(d); err == nil {
		t.Errorf("a tab was written: %q", l)
	}
	for _, bad := range []string{ApplyDecisionHead, "", "a\tb\tc\td\te", "\tb\tc\td\te\tf", "a\tb\tc\td\te\tf\tg"} {
		if r, ok := ApplyDecisionParse(bad); ok {
			t.Errorf("%q was read as %+v", bad, r)
		}
	}
}
