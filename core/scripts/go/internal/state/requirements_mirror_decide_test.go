package state

import (
	"strings"
	"testing"
)

// Must-not 31, 33: the plan and its application, on written data.
func TestRequirementsMirrorApply(t *testing.T) {
	for _, c := range []struct {
		name, slot, prd, want, report string
	}{
		{"a bullet that differs is replaced where it stands",
			"- LR-S9-1 new\n", "a\n- LR-S9-1 old\nb\n", "a\n- LR-S9-1 new\nb\n", "MIRRORED LR-S9-1\n"},
		{"a missing one goes after the slot bullet before it",
			"- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z\n", "a\n- LR-S9-1 x\n- LR-S9-3 z\nb\n",
			"a\n- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z\nb\n", "MIRRORED LR-S9-2\n"},
		{"those missing before the first go in front of it, in slot order",
			"- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z\n", "a\n- LR-S9-3 z\n",
			"a\n- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z\n", "MIRRORED LR-S9-1\nMIRRORED LR-S9-2\n"},
		{"in front of the first line",
			"- LR-S9-1 x\n- LR-S9-2 y\n", "- LR-S9-2 y\nb", "- LR-S9-1 x\n- LR-S9-2 y\nb", "MIRRORED LR-S9-1\n"},
		{"at the end of a text with no last newline",
			"- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z", "- LR-S9-1 x", "- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z",
			"MIRRORED LR-S9-2\nMIRRORED LR-S9-3\n"},
		{"added ones are named before replaced ones",
			"- LR-S9-1 n\n- LR-S9-2 y\n", "- LR-S9-1 o\n", "- LR-S9-1 n\n- LR-S9-2 y\n", "MIRRORED LR-S9-2\nMIRRORED LR-S9-1\n"},
		{"an id with a letter that stands alone is kept whole",
			"- LR-S9-9a new\n- LR-S9-12 t\n", "- LR-S9-9a old\n- LR-S9-12 t\n- LR-S9-7 a\n- LR-S9-7b b\n", "- LR-S9-9a new\n- LR-S9-12 t\n- LR-S9-7 a\n- LR-S9-7b b\n", "MIRRORED LR-S9-9a\n"},
		{"an id is read to its last digit",
			"- LR-S9-1 new\n", "- LR-S9-12 twelve\n- LR-S9-1 old\n- LR-S9-11\n", "- LR-S9-12 twelve\n- LR-S9-1 new\n- LR-S9-11\n", "MIRRORED LR-S9-1\n"},
		{"another sprint's bullets, an indented one, a star and prose stay",
			"- LR-S9-1 new\n", "- LR-S91-1 a\n- LR-S8-1 b\n  - LR-S9-1 c\n* LR-S9-1 d\nLR-S9-1 e\n- lr-S9-1 f\n- LR-S9-1 old\n",
			"- LR-S91-1 a\n- LR-S8-1 b\n  - LR-S9-1 c\n* LR-S9-1 d\nLR-S9-1 e\n- lr-S9-1 f\n- LR-S9-1 new\n", "MIRRORED LR-S9-1\n"},
		{"nothing differs", "- LR-S9-1 x\n- LR-S9-1 x\n", "a\r\n\n- LR-S9-1 x\n\n\n", "a\r\n\n- LR-S9-1 x\n\n\n", "UNCHANGED\n"},
		{"a carriage return is part of the line",
			"- LR-S9-1 x\r\n", "- LR-S9-1 x\n", "- LR-S9-1 x\r\n", "MIRRORED LR-S9-1\n"},
	} {
		slot := requirementsPrecheckLines(c.slot)
		plan := requirementsMirrorCompare("9", slot, requirementsPrecheckLines(c.prd))
		if !plan.Anchored || len(plan.Clashes) != 0 || len(plan.Twice) != 0 || len(plan.Pairs) != 0 {
			t.Errorf("%s: anchored %v, clashes %v", c.name, plan.Anchored, plan.Clashes)
		}
		got := requirementsMirrorApply(c.prd, plan)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		if r := requirementsMirrorReport(plan.Changes); r != c.report {
			t.Errorf("%s: printed %q, want %q", c.name, r, c.report)
		}
		// What was applied leaves nothing to change, for the precheck as for a second call.
		if again := requirementsMirrorCompare("9", slot, requirementsPrecheckLines(got)); len(again.Changes) != 0 {
			t.Errorf("%s: a second pass still finds %v", c.name, again.Changes)
		}
	}
}

// Must-not 31: the line that keeps a document from being read is named.
func TestRequirementsMirrorUnread(t *testing.T) {
	for _, c := range []struct {
		text string
		line int
	}{
		{"a\n- LR-S9-1\u00a0x\n", 2}, {"- LR-S9-1 x\n- LR-S9-12\u00b2\n", 2}, {"- LR-S9-1\u0661 x\n", 1}, {"a\nb \xff\n", 2}, {"- LR-S9-1 x \xc3\n", 1},
		{"", 0}, {"- LR-S9-1\n- LR-S9-2 \u00e9\n- LR-S9-3, \u2014\n", 0}, {"\u2014\n- LR-S8-1\u00a0x\n- LR-S91-1\u00a0x\n  - LR-S9-1\u00a0x\n", 0},
	} {
		if line, why := requirementsMirrorUnread("9", requirementsPrecheckLines(c.text)); line != c.line || (why == "") != (line == 0) {
			t.Errorf("%q: line %d %q, want %d", c.text, line, why, c.line)
		}
	}
}

func TestRequirementsMirrorAnchor(t *testing.T) {
	slot := []string{"- LR-S9-1 x", "- LR-S9-2 y"}
	for prd, want := range map[string][2]bool{
		"- LR-S8-1 x\n- LR-S91-1 x": {false, false},
		"- LR-S9-12 x":              {true, false},
		"- LR-S9-2 other":           {true, true},
		"":                          {false, false},
	} {
		plan := requirementsMirrorCompare("9", slot, requirementsPrecheckLines(prd))
		if got := [2]bool{plan.Sprinted, plan.Anchored}; got != want {
			t.Errorf("%q: sprinted, anchored %v, want %v", prd, got, want)
		}
	}
	plan := requirementsMirrorCompare("9", []string{"- LR-S9-1 x", "", "- LR-S9-1 y"}, []string{"- LR-S9-1 x"})
	if len(plan.Clashes) != 1 || plan.Clashes[0] != (requirementsMirrorClash{"LR-S9-1", 1, 3}) {
		t.Errorf("an id with two texts: %v", plan.Clashes)
	}
	for _, c := range []struct {
		prd  []string
		line int
	}{{[]string{"- LR-S9-1 old", "b", "- LR-S9-1 x"}, 3}, {[]string{"- LR-S9-1 x", "- LR-S9-1 see FR 4", "- LR-S9-1 third"}, 2}} {
		plan = requirementsMirrorCompare("9", []string{"- LR-S9-1 x"}, c.prd)
		if len(plan.Twice) != 1 || plan.Twice[0] != (requirementsMirrorClash{"LR-S9-1", 1, c.line}) || len(plan.Changes) != 0 {
			t.Errorf("%q: %v, changes %v", c.prd, plan.Twice, plan.Changes)
		}
	}
	for _, prd := range [][]string{{"- LR-S9-1 x", "- LR-S9-1 x"}, {"- LR-S9-1 x", "- LR-S9-3 a", "- LR-S9-3 b"}} {
		if plan = requirementsMirrorCompare("9", []string{"- LR-S9-1 x"}, prd); len(plan.Twice) != 0 || len(plan.Pairs) != 0 {
			t.Errorf("%q: %v", prd, plan.Twice)
		}
	}
	if strings.Join(slot, "") != "- LR-S9-1 x- LR-S9-2 y" {
		t.Error("the slot's lines were changed")
	}
}
