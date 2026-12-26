package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb this package registers, each verb of the unit is named by a row, and
// the rows are the sixteen the card lists.
func TestCloseReplacedRows(t *testing.T) {
	mine := map[string]bool{}
	for _, v := range closeVerbs() {
		mine[v.Name] = true
	}
	if len(mine) != 15 {
		t.Fatalf("this unit has %d verbs, want the fifteen on the card", len(mine))
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	rows := closeReplaced()
	if len(rows) != 16 {
		t.Fatalf("%d rows, want 16", len(rows))
	}
	named := map[string]bool{}
	for _, r := range rows {
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if !ok || !mine[verb] || !registered[verb] {
			t.Errorf("the row for %s %q names %q, which is no registered verb of this unit", r.Old, r.Form, r.Verb)
		}
		named[verb] = true
		if !strings.HasPrefix(r.Old, "core/scripts/") || !strings.HasSuffix(r.Old, closeShell) {
			t.Errorf("row %q: not an old program's path", r.Old)
		}
		got := base.Replaced(r.Old)
		found := false
		for _, g := range got {
			if g == r {
				found = true
			}
		}
		if !found {
			t.Errorf("the row for %s %q is not among base's rows", r.Old, r.Form)
		}
	}
	for v := range mine {
		if !named[v] {
			t.Errorf("no row names the verb %q", v)
		}
	}
	// The near miss: a name no row carries has no replacement.
	if got := base.Replaced("core/scripts/" + closeOldAnchors + "-none" + closeShell); got != nil {
		t.Errorf("a name no row carries answered %v", got)
	}
}
