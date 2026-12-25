package shard

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb THIS package registers, exactly; every verb this
// package registers under "part" is named by a row; and the rows with no command are exactly the list below.
func TestReplacedRowsOfS1(t *testing.T) {
	const scripts = "core/scripts/"
	ours := map[string]bool{}
	for _, n := range []string{"partition-document", "partition-subject", "partition-review-diff", "record-only-diff"} {
		ours[scripts+n+".sh"] = true
	}
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "part ") {
			mine[n] = true
		}
	}
	if len(mine) != 8 {
		t.Fatalf("this package registers %d verbs, want the eight on the card: %v", len(mine), mine)
	}
	wantEmpty := []string{
		"partition-document --assemble",
		"partition-document --part-sha",
		"partition-document --reassemble",
		"partition-review-diff --gate1-rerun",
		"partition-review-diff --narrow",
		"partition-review-diff --route",
		"partition-review-diff --route-g3",
		"partition-subject --assemble",
		"record-only-diff ",
	}
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	wantVerb := map[string]string{
		"partition-document --map":          "part map",
		"partition-document --split":        "part split",
		"partition-document --shard-dir":    "part dir",
		"partition-document --cross-groups": "part cross-groups",
		"partition-document --cross-owner":  "part cross-owner",
		"partition-subject --map":           "part subject map",
		"partition-subject --split":         "part subject split",
		"partition-review-diff --map":       "part diff map",
	}
	named := map[string]bool{}
	var empty []string
	rows := 0
	for _, r := range base.ReplacedAll() {
		if !ours[r.Old] {
			continue
		}
		rows++
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: exactly one of a verb and a note", r.Old, r.Form)
		}
		name := strings.TrimSuffix(strings.TrimPrefix(r.Old, scripts), ".sh")
		if r.Verb == "" {
			empty = append(empty, name+" "+r.Form)
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if want := wantVerb[name+" "+r.Form]; verb != want {
			t.Errorf("row %s %q names %q, want %q", r.Old, r.Form, verb, want)
		}
		if !ok || !mine[verb] {
			t.Errorf("row %s %q names %q, which is no verb this package registers", r.Old, r.Form, r.Verb)
		}
		if named[verb] {
			t.Errorf("verb %q is named by two rows", verb)
		}
		named[verb] = true
	}
	if rows != 17 {
		t.Errorf("%d rows, want 17", rows)
	}
	sort.Strings(empty)
	if strings.Join(empty, "\n") != strings.Join(wantEmpty, "\n") {
		t.Errorf("rows with no command:\n%s\nwant:\n%s", strings.Join(empty, "\n"), strings.Join(wantEmpty, "\n"))
	}
	for v := range mine {
		if !named[v] {
			t.Errorf("verb %q is registered and no row names it", v)
		}
	}
}
