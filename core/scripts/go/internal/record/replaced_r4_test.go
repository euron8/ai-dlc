package record_test

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// replacedOurs: the files whose rows this package adds.
func replacedOurs() []string {
	out := []string{"core/scripts/gate-slice" + ".sh", "core/scripts/gate-checkpoint" + ".sh", "core/scripts/wfd-start-of" + ".sh"}
	for _, lib := range []string{"handoff-pending", "protected-set", "prepush-refusal", "window", "gate-pending", "usage-tokens", "context-provenance", "advisor-detect"} {
		out = append(out, "core/hooks/ai-dlc-"+lib+".sh")
	}
	return out
}

// Every row of this unit that names a command names a verb THIS package registers, exactly; and every verb
// this package registers is named by a row.
func TestReplacedRowsOfR4(t *testing.T) {
	ours := map[string]bool{}
	for _, o := range replacedOurs() {
		ours[o] = true
	}
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "record ") {
			mine[n] = true
		}
	}
	if len(mine) != 7 {
		t.Fatalf("this package registers %d verbs, want the seven on the card: %v", len(mine), mine)
	}
	seen := map[string]int{}
	named := map[string]bool{}
	for _, r := range base.ReplacedAll() {
		if !ours[r.Old] {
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
	for _, o := range replacedOurs() {
		want := 1
		if strings.HasSuffix(o, "gate-checkpoint"+".sh") {
			want = 10
		}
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
	// the old spelling of one use finds its verb
	rows := base.Replaced("gate-checkpoint" + ".sh")
	if r, _, ok := base.PickReplacement(rows, "record 5 PASS"); !ok || r.Verb != "ai-dlc "+record.CheckpointPutVerb {
		t.Errorf("the old record form: %+v %v", r, ok)
	}
	// The step files write the nonce BEFORE the mode word. base's reader takes the first word as the mode,
	// so that spelling finds no row until base skips leading options; pinned here so the day it does, this
	// line is turned round.
	if _, _, ok := base.PickReplacement(rows, "--nonce n record 5 PASS"); ok {
		t.Error("base now reads the mode after leading options: assert the verb here instead")
	}
	// a form nothing replaces gives no command to run
	if r, _, ok := base.PickReplacement(rows, "clear --nonce n"); ok {
		t.Errorf("the old clear form was given a command: %+v", r)
	}
}
