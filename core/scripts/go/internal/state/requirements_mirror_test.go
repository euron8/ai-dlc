package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Must-not 31, 33: the PRD ends as the slot says, and the precheck then has nothing left to report.
func TestRequirementsMirrorLR(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{
		"distribution": {basetest.In("sub")}, "installed": {basetest.Installed(), basetest.In("sub")},
	} {
		t.Run(name, func(t *testing.T) {
			x := newRequirementsPrecheckFx(t, opts...)
			x.put(strings.Replace(requirementsPrecheckTestSlot, "s9", "s8", 1), "- LR-S8-1 theirs\n- LR-S8-2 theirs\n")
			x.put(requirementsPrecheckTestSlot, "- LR-S9-1 one\n- LR-S9-2 two\n")
			prd := x.put(requirementsPrecheckTestPRD, "# P\n- LR-S8-1 old\n- LR-S9-12 twelve\n- LR-S9-1 old\nend")
			if err := os.Chmod(prd, 0o640); err != nil {
				t.Fatal(err)
			}
			x.want(RequirementsMirrorLRVerb, 0, "MIRRORED LR-S9-2\nMIRRORED LR-S9-1\n", "9")
			if got := x.read(requirementsPrecheckTestPRD); got != "# P\n- LR-S8-1 old\n- LR-S9-12 twelve\n- LR-S9-1 one\n- LR-S9-2 two\nend" {
				t.Errorf("PRD: %q", got)
			}
			before, err := os.Stat(prd)
			if err != nil || before.Mode().Perm() != 0o640 {
				t.Errorf("mode: %v %v", before.Mode(), err)
			}
			x.precheck(0, "PRECHECK clean\n")
			x.want(RequirementsMirrorLRVerb, 0, "UNCHANGED\n", "9")
			if after, err := os.Stat(prd); err != nil || !os.SameFile(before, after) {
				t.Errorf("the PRD was written with nothing to change: %v", err)
			}
		})
	}
}

// Must-not 31: with no place for a bullet, or no one text for it, the PRD is not touched.
func TestRequirementsMirrorLRRefusals(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	for _, c := range []struct {
		slot, prd string
		exit      int
	}{
		{"- LR-S9-1 x\n", "- LR-S8-1 x\n", 1},
		{"- LR-S9-1 x\n", "- LR-S9-12 x\n", 1},
		{"no bullet\n", "- LR-S9-1 x\n", 1},
		{"- LR-S9-1 x\n- LR-S9-1 y\n", "- LR-S9-1 z\n", 2},
		{"- LR-S9-1 x\n", "- LR-S9-1 old\nb\n- LR-S9-1 x\n", 2},
		{"- LR-S9-1 x\n", "- LR-S9-1 a\n- LR-S9-1 b\n", 2},
		{"- LR-S9-9 a\n- LR-S9-9a z\n", "- LR-S9-9 a\n- LR-S9-9a z\n", 2},
		{"- LR-S9-9 a\n", "- LR-S9-9 a\n- LR-S9-9abc z\n", 2},
		{"- LR-S9-9 a\n- LR-S9-1 b\n", "- LR-S9-9a a\n- LR-S9-1 b\n", 2},
		{"- LR-S9-9a a\n- LR-S9-1 b\n", "- LR-S9-9 a\n- LR-S9-1 b\n", 2},
		{"- LR-S9-1 x\n", "- LR-S9-1 old\n\x00\n", 2},
		{"- LR-S9-1 x\n\x00", "- LR-S9-1 old\n", 2},
		{"- LR-S9-1 new\n", "- LR-S9-1\u00a0old\n", 2},
		{"- LR-S9-1 new\n", "- LR-S9-1 old\n- LR-S9-12\u2014x\n", 2},
		{"- LR-S9-1 new\n", "\xff\n- LR-S9-1 old\n", 2},
		{"- LR-S9-1\u00b2 new\n", "- LR-S9-1 old\n", 2},
		{"\xff\n- LR-S9-1 new\n", "- LR-S9-1 old\n", 2},
		{"- LR-S9-1\u00e9 old\n", "- LR-S9-1 old\n", 2},
		{"- LR-S9-1 new\n", "- LR-S9-1 old\nb \xff\n", 2},
		{"- LR-S9-1 new\nb \xff\n", "- LR-S9-1 old\n", 2},
	} {
		x.put(requirementsPrecheckTestSlot, c.slot)
		x.put(requirementsPrecheckTestPRD, c.prd)
		if e := x.want(RequirementsMirrorLRVerb, c.exit, "", "9"); e == "" {
			t.Errorf("%q: no reason given", c.prd)
		}
		if got := x.read(requirementsPrecheckTestPRD); got != c.prd {
			t.Errorf("the PRD was changed: %q", got)
		}
	}
}

// Must-not 31: text outside ASCII anywhere but directly after an id of the sprint is text like any other.
func TestRequirementsMirrorLROutsideASCII(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	const around = "\u2014 caf\u00e9\n- LR-S8-1\u00a0theirs\n- \u00e9 LR-S9-1\n"
	x.put(requirementsPrecheckTestSlot, "\u201cq\u201d\n- LR-S9-1 \u00e9 new \u2014\n")
	x.put(requirementsPrecheckTestPRD, around+"- LR-S9-1 \u2014 old\n")
	x.want(RequirementsMirrorLRVerb, 0, "MIRRORED LR-S9-1\n", "9")
	if got := x.read(requirementsPrecheckTestPRD); got != around+"- LR-S9-1 \u00e9 new \u2014\n" {
		t.Errorf("PRD: %q", got)
	}
}

func TestRequirementsMirrorLRFile(t *testing.T) {
	x := newRequirementsPrecheckFx(t)
	real := x.put("elsewhere/p.md", "- LR-S9-1 old\n")
	link := record.OutputPath(x.w, requirementsPrecheckTestPRD)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../elsewhere/p.md", link); err != nil {
		t.Fatal(err)
	}
	x.want(RequirementsMirrorLRVerb, 0, "MIRRORED LR-S9-1\n", "9")
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced: %v", err)
	}
	if got := x.read("elsewhere/p.md"); got != requirementsPrecheckTestLR {
		t.Errorf("the file behind the link: %q", got)
	}
	x.put("elsewhere/p.md", "- LR-S9-1 old\n")
	if err := os.Chmod(real, 0o444); err != nil {
		t.Fatal(err)
	}
	x.want(RequirementsMirrorLRVerb, 2, "", "9")
	if got := x.read("elsewhere/p.md"); got != "- LR-S9-1 old\n" {
		t.Errorf("a read-only PRD was changed: %q", got)
	}
}
