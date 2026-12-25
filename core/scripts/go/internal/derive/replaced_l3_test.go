package derive_test

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
)

// Every row of this unit that names a command names a verb THIS package registers, exactly; every verb
// this package registers is named by a row; a form only programs called carries a note and no command.
func TestReplacedRowsOfL3(t *testing.T) {
	ours := map[string]int{"core/scripts/validate-artifact-derivations" + ".sh": 6, "core/scripts/check-owed-derivations" + ".sh": 4}
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "derivation ") {
			mine[n] = true
		}
	}
	if len(mine) != 2 || !mine[derive.CheckVerb] || !mine[derive.OwedVerb] {
		t.Fatalf("this package registers %v, want the two verbs on the card", mine)
	}
	seen := map[string]int{}
	named := map[string]bool{}
	for _, r := range base.ReplacedAll() {
		if _, ok := ours[r.Old]; !ok {
			continue
		}
		seen[r.Old]++
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: exactly one of a verb and a note", r.Old, r.Form)
		}
		if r.Verb == "" {
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if !ok || !mine[verb] {
			t.Errorf("row %s %q names %q, which is no verb this package registers", r.Old, r.Form, r.Verb)
		}
		named[verb] = true
	}
	for o, want := range ours {
		if seen[o] != want {
			t.Errorf("%s has %d rows, want %d", o, seen[o], want)
		}
	}
	var unnamed []string
	for v := range mine {
		if !named[v] {
			unnamed = append(unnamed, v)
		}
	}
	sort.Strings(unnamed)
	if len(unnamed) > 0 {
		t.Errorf("verbs no row names: %v", unnamed)
	}
	// The old spelling of one use finds its verb; a form only programs called is given no command.
	rows := base.Replaced("validate-artifact-derivations" + ".sh")
	if r, _, ok := base.PickReplacement(rows, "--all docs"); !ok || r.Verb != "ai-dlc "+derive.CheckVerb {
		t.Errorf("the old --all form: %+v %v", r, ok)
	}
	if r, _, ok := base.PickReplacement(rows, "docs/a.md"); !ok || r.Verb != "ai-dlc "+derive.CheckVerb {
		t.Errorf("the old plain form: %+v %v", r, ok)
	}
	if r, _, ok := base.PickReplacement(rows, "--run-cmd x"); ok {
		t.Errorf("the old --run-cmd form was given a command: %+v", r)
	}
	rows = base.Replaced("check-owed-derivations" + ".sh")
	if r, _, ok := base.PickReplacement(rows, "--summary out.txt"); !ok || r.Verb != "ai-dlc "+derive.OwedVerb {
		t.Errorf("the old --summary form: %+v %v", r, ok)
	}
	if r, _, ok := base.PickReplacement(rows, "--scope a.md"); ok {
		t.Errorf("the old --scope form was given a command: %+v", r)
	}
}
