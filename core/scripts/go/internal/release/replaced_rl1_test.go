package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb this package registers or says why there is none, and every release
// step is named by a row.
func TestReplacedRowsOfRL1(t *testing.T) {
	mine := map[string]bool{}
	for _, n := range base.Names() {
		mine[n] = true
	}
	all := map[base.Replacement]bool{}
	for _, r := range base.ReplacedAll() {
		all[r] = true
	}
	said := ""
	rows := replacedRL1()
	if len(rows) != 14 {
		t.Errorf("%d rows, want 14", len(rows))
	}
	for _, r := range rows {
		if !all[r] || (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: not in the table, or not exactly one of a verb and a note", r.Old, r.Form)
		}
		if verb, ok := strings.CutPrefix(r.Verb, "ai-dlc-release "); r.Verb != "" && (!ok || !mine[verb]) {
			t.Errorf("row %s %q names %q, which is no verb", r.Old, r.Form, r.Verb)
		}
		said += r.Verb + "\n" + r.Note + "\n"
	}
	for n := range mine {
		if strings.HasPrefix(n, "release ") && !strings.Contains(said, "ai-dlc-release "+n) {
			t.Errorf("no row names %s", n)
		}
	}
}
