package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb this package registers or says why there is none, and every
// self-update verb is named by a row.
func TestReplacedRowsOfU2(t *testing.T) {
	mine := map[string]bool{}
	for _, n := range base.Names() {
		mine[n] = true
	}
	all := map[base.Replacement]bool{}
	for _, r := range base.ReplacedAll() {
		all[r] = true
	}
	rows := replacedU2()
	if len(rows) != 4 {
		t.Errorf("%d rows, want 4", len(rows))
	}
	named := map[string]bool{}
	for _, r := range rows {
		if !all[r] || (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: not in the table, or not exactly one of a verb and a note", r.Old, r.Form)
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc-update ")
		if r.Verb != "" && (!ok || !mine[verb]) {
			t.Errorf("row %s %q names %q, which is no verb", r.Old, r.Form, r.Verb)
		}
		named[verb] = true
	}
	for _, verb := range []string{"self-update gate", "self-update safe-stop", "self-update push"} {
		if !mine[verb] || !named[verb] {
			t.Errorf("%s: registered %v, named by a row %v", verb, mine[verb], named[verb])
		}
	}
}
