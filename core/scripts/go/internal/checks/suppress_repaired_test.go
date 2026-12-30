package checks

import (
	"slices"
	"testing"
)

// Only the expired lifetime of a named core check is set aside, with the failing row behind it: every other
// finding stands, and the same words through the verb keep every one of them.
func TestSuppressRepaired(t *testing.T) {
	five, seven := suppressEntry("e", "5", "1", suppressAt), suppressEntry("s", "7", "1", suppressAt)
	ext := suppressEntry("x", "[ext] 5", "1", suppressAt)
	red := func(catalog, check string) string {
		return suppressLine(suppressG1, catalog, check, "FAIL", "") + suppressLine(suppressG2, catalog, check, "FAIL", `,"gate":"planning"`)
	}
	for _, c := range []struct {
		name, pending, metrics string
		named                  []string
		rules                  string
		aside                  []SuppressAside
	}{
		{"the named one", five, red("core", "5"), []string{"5"}, "", []SuppressAside{{Check: "5", At: suppressG2, Gate: "planning"}}},
		{"none named", five, red("core", "5"), nil, SuppressRuleExpired, nil},
		{"another check expired too", five + seven, red("core", "5") + red("core", "7"), []string{"5"}, SuppressRuleExpired, []SuppressAside{{Check: "5", At: suppressG2, Gate: "planning"}}},
		{"another catalog's", ext, red("ext", "5"), []string{"5"}, SuppressRuleExpired, nil},
		{"a suppression that is gone", "## x\n", suppressLine(suppressG1, "core", "5", "FAIL", suppressVerdictFile), []string{"5"}, SuppressRuleRemoved, nil},
		{"within its lifetime", five, suppressLine(suppressG1, "core", "5", "FAIL", ""), []string{"5"}, "", nil},
		{"no escalation file", "", "", []string{"5"}, "", nil},
	} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, c.pending)
		stubPut(t, w, suppressLedger, c.metrics)
		r, aside := SuppressRepaired(w, []string{"--escalations", suppressEsc}, c.named)
		if got := suppressRules(r); got != c.rules || (r.Exit == 0) != (c.rules == "") {
			t.Errorf("%s: exit %d, findings %q, want %q", c.name, r.Exit, got, c.rules)
		}
		if !slices.Equal(aside, c.aside) {
			t.Errorf("%s: set aside %+v, want %+v", c.name, aside, c.aside)
		}
	}
}

// The prefix a carried row opens with comes off however often it stands there; text that only resembles it stays.
func TestAdjudEvidenceOwn(t *testing.T) {
	once := adjudCarryEvidence("story-20290101T000000Z")
	for in, want := range map[string]string{
		"SKIPPED: not loaded":                 "SKIPPED: not loaded",
		once + "SKIPPED: not loaded":          "SKIPPED: not loaded",
		once + once + "SKIPPED: x":            "SKIPPED: x",
		once + "seen":                         "seen",
		"carried from memory: SKIPPED: y":     "carried from memory: SKIPPED: y",
		"seen, " + once + "SKIPPED: not mine": "seen, " + once + "SKIPPED: not mine",
	} {
		if got := AdjudEvidenceOwn(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
