package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// Every row of this unit names a verb THIS package registers, the five forms are all there, and every verb
// this unit registers is named by a row.
func TestReplacedRowsOfD4(t *testing.T) {
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if n == "round mark" || n == "round wait" || strings.HasPrefix(n, "round wait-") {
			mine[n] = true
		}
	}
	if len(mine) != 4 {
		t.Fatalf("this unit registers %d verbs, want four: %v", len(mine), mine)
	}
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	want := map[string]string{
		"":              "round wait",
		"--status":      "round wait-status",
		"--dispatch-ts": "round wait-dispatch-ts",
		"--mark":        "round mark",
		"--mark-repair": "round mark --repair",
	}
	rows, named := 0, map[string]bool{}
	for _, r := range base.ReplacedAll() {
		if r.Old != waitReplacedOld() {
			continue
		}
		rows++
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if w, known := want[r.Form]; !ok || !known || verb != w {
			t.Errorf("row %q names %q, want %q", r.Form, r.Verb, "ai-dlc "+want[r.Form])
		}
		registered := ""
		for n := range mine {
			if (verb == n || strings.HasPrefix(verb, n+" ")) && len(n) > len(registered) {
				registered = n
			}
		}
		if registered == "" {
			t.Errorf("row %q names %q, which is no verb this unit registers", r.Form, r.Verb)
		}
		named[registered] = true
	}
	if rows != len(want) {
		t.Errorf("%d rows, want %d", rows, len(want))
	}
	for v := range mine {
		if !named[v] {
			t.Errorf("verb %q is registered and no row names it", v)
		}
	}
}

// The words of the two marks are the texts the seal reads a role file for.
func TestWaitMarkWordsAreTheSealsInstructions(t *testing.T) {
	if got := WaitMarkVerb + " "; got != seal.MarkInstruction {
		t.Errorf("the mark is %q, the seal reads for %q", got, seal.MarkInstruction)
	}
	if got := WaitMarkRepairVerb + " "; got != seal.MarkRepairInstruction {
		t.Errorf("the repair mark is %q, the seal reads for %q", got, seal.MarkRepairInstruction)
	}
}
