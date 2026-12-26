package state

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb THIS package registers, every story, review and requirements verb this
// package registers is named by a row, and no row is without a command.
func TestReplacedRowsOfT1(t *testing.T) {
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	want := map[string]string{
		"story-transition ":                    "ai-dlc story transition",
		"dispatch-story ":                      "ai-dlc story dispatch",
		"sprint-integration-check ":            "ai-dlc story integrate",
		"sprint-review-seats ":                 "ai-dlc review seats",
		"check-sprint-review-verdicts ":        "ai-dlc review verdicts",
		"requirements-bookkeeping --precheck":  "ai-dlc requirements precheck",
		"requirements-bookkeeping --rederive":  "ai-dlc requirements rederive",
		"requirements-bookkeeping --mirror-lr": "ai-dlc requirements mirror-lr",
		"requirements-bookkeeping --seal":      "ai-dlc requirements seal",
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	mine := map[string]bool{}
	for _, row := range storyReplacedRows() {
		mine[row[0]] = true
	}
	got := map[string]string{}
	for _, r := range base.ReplacedAll() {
		if !mine[r.Old] {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(r.Old, "core/scripts/"), "."+"sh")
		key := name + " " + r.Form
		if _, twice := got[key]; twice {
			t.Errorf("row %q is there twice", key)
		}
		got[key] = r.Verb
		if r.Note != "" {
			t.Errorf("row %q carries a note %q: every form of this unit has a command", key, r.Note)
		}
		verb := strings.TrimPrefix(r.Verb, "ai-dlc ")
		if verb == r.Verb || !registered[verb] {
			t.Errorf("row %q names %q, which this package does not register", key, r.Verb)
		}
	}
	for key, verb := range want {
		if got[key] != verb {
			t.Errorf("row %q names %q, want %q", key, got[key], verb)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d rows, want %d: %v", len(got), len(want), got)
	}
	var named []string
	for _, verb := range got {
		named = append(named, strings.TrimPrefix(verb, "ai-dlc "))
	}
	sort.Strings(named)
	var ours []string
	for n := range registered {
		for _, noun := range []string{"story ", "review ", "requirements "} {
			if strings.HasPrefix(n, noun) {
				ours = append(ours, n)
			}
		}
	}
	sort.Strings(ours)
	if strings.Join(named, "|") != strings.Join(ours, "|") {
		t.Errorf("rows name %v; the package registers %v", named, ours)
	}
}
