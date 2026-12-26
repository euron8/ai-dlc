package round

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb THIS package registers; every verb this package
// registers under "round merge" is named by a row; and the rows with no command are exactly the list below.
func TestReplacedRowsOfD1(t *testing.T) {
	adv, review := mergeReplacedOld()
	short := map[string]string{adv: "adversarial", review: "review"}
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "round merge ") {
			mine[n] = true
		}
	}
	if len(mine) != 12 {
		t.Fatalf("this package registers %d merge verbs, want the twelve on the card: %v", len(mine), mine)
	}
	// Written here and not taken from the verb constants: a row naming another form's verb fails.
	wantVerb := map[string]string{
		"adversarial <shard-dir>":         "round merge adversarial",
		"adversarial --map":               "round merge map",
		"adversarial --derived-map":       "round merge map --derived",
		"adversarial --check-keys":        "round merge check-keys",
		"adversarial --repair-introduced": "round merge repair-introduced",
		"review <shard-dir> --gate --out": "round merge review",
		"review --check-shard":            "round merge check-shard",
		"review --check-serial":           "round merge check-serial",
		"review --record-dispatch":        "round merge record-dispatch",
		"review --record-partition":       "round merge record-partition",
		"review --record-run":             "round merge record-run",
		"review --next-gate3":             "round merge next-gate3",
		"review --freeze-check":           "round merge freeze-check",
	}
	wantEmpty := []string{
		"adversarial --batch",
		"adversarial --body-counts",
		"adversarial --check-header",
		"adversarial --check-shard",
		"adversarial --check-shard-dir",
		"adversarial --derived-set",
		"adversarial --pair-sep",
		"adversarial parse_shard (sourced)",
		"review --freeze-story",
		"review --read-verdict",
		"review --sprint-dispatched",
	}
	named := map[string]bool{}
	var empty []string
	rows := 0
	for _, r := range base.ReplacedAll() {
		name, ours := short[r.Old]
		if !ours {
			continue
		}
		rows++
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: exactly one of a verb and a note", r.Old, r.Form)
		}
		key := name + " " + r.Form
		if r.Verb == "" {
			empty = append(empty, key)
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if want := wantVerb[key]; verb != want {
			t.Errorf("row %s names %q, want %q", key, verb, want)
		}
		registered := ""
		for n := range mine {
			if (verb == n || strings.HasPrefix(verb, n+" ")) && len(n) > len(registered) {
				registered = n
			}
		}
		if !ok || registered == "" {
			t.Errorf("row %s names %q, which is no verb this package registers", key, r.Verb)
		}
		if named[verb] {
			t.Errorf("command %q is named by two rows", verb)
		}
		named[verb] = true
		named[registered] = true
	}
	if rows != len(wantVerb)+len(wantEmpty) {
		t.Errorf("%d rows, want %d", rows, len(wantVerb)+len(wantEmpty))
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
