package round

import (
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb THIS package registers, each of the six join verbs
// is named by exactly one row, and the one row with no command is the seat-round form.
func TestReplacedRowsOfD3(t *testing.T) {
	join, worklist := joinReplacedOld()
	short := map[string]string{join: "join", worklist: "worklist"}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	wantVerb := map[string]string{
		"join ":               "round join",
		"join --sources":      "round join-sources",
		"join --escalations":  "round join-escalations",
		"join --check-part":   "round join-part",
		"join --agent-writes": "round join-writes",
		"worklist ":           "round join-worklist",
	}
	seen := map[string]int{}
	var empty []string
	for _, r := range base.ReplacedAll() {
		name, ours := short[r.Old]
		if !ours {
			continue
		}
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: exactly one of a verb and a note", r.Old, r.Form)
		}
		key := name + " " + r.Form
		if r.Verb == "" {
			empty = append(empty, key)
			continue
		}
		const program = "ai-dlc "
		if len(r.Verb) < len(program) || r.Verb[:len(program)] != program {
			t.Errorf("row %s names %q, which does not open with the program", key, r.Verb)
			continue
		}
		verb := r.Verb[len(program):]
		if want := wantVerb[key]; verb != want {
			t.Errorf("row %s names %q, want %q", key, verb, want)
		}
		if !registered[verb] {
			t.Errorf("row %s names %q, which this package does not register", key, verb)
		}
		seen[verb]++
	}
	for key, verb := range wantVerb {
		if seen[verb] != 1 {
			t.Errorf("%d rows name %q (form %s), want one", seen[verb], verb, key)
		}
	}
	if len(seen) != len(wantVerb) {
		t.Errorf("rows name %d verbs, want %d: %v", len(seen), len(wantVerb), seen)
	}
	if len(empty) != 1 || empty[0] != "join --seat-round" {
		t.Errorf("rows with no command: %v, want only the seat-round form", empty)
	}
}
