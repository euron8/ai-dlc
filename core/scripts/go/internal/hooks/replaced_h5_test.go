package hooks

import (
	"testing"

	"ai-dlc/internal/base"
)

// lifeReplacedFaults judges the unit's rows: one row for each old file, no verb, the unit's note, and a check
// that the hook table carries.
func lifeReplacedFaults(rows []base.Replacement, checks []string, table []Row) []string {
	var faults []string
	for _, c := range checks {
		n := 0
		for _, r := range rows {
			if r.Old != lifeReplacedOld(c) {
				continue
			}
			n++
			if r.Verb != "" || r.Form != "" || r.Note != lifeReplacedNote {
				faults = append(faults, c+": the row is not one with no verb, no form and the unit's note")
			}
		}
		if n != 1 {
			faults = append(faults, c+": not exactly one row")
		}
		inTable := false
		for _, r := range table {
			inTable = inTable || r.Check == c
		}
		if !inTable {
			faults = append(faults, c+": the hook table has no such check")
		}
	}
	return faults
}

func TestLifeReplacedRows(t *testing.T) {
	checks := lifeReplacedChecks()
	if len(checks) != 9 {
		t.Fatalf("%d checks, want nine", len(checks))
	}
	for _, f := range lifeReplacedFaults(base.ReplacedAll(), checks, frameTable) {
		t.Error(f)
	}
}

func TestLifeReplacedFaultsFire(t *testing.T) {
	checks := []string{"continue", "recover"}
	table := []Row{{Check: "continue"}, {Check: "recover"}}
	good := func() []base.Replacement {
		return []base.Replacement{{Old: lifeReplacedOld("continue"), Note: lifeReplacedNote}, {Old: lifeReplacedOld("recover"), Note: lifeReplacedNote}}
	}
	if f := lifeReplacedFaults(good(), checks, table); len(f) != 0 {
		t.Fatalf("two good rows: %v", f)
	}
	verb := good()
	verb[1].Verb = "ai-dlc hook run"
	note := good()
	note[0].Note = "library; no command"
	for name, c := range map[string]struct {
		rows  []base.Replacement
		table []Row
	}{
		"a missing row":            {good()[:1], table},
		"two rows for one file":    {append(good(), good()[0]), table},
		"a row with a verb":        {verb, table},
		"another note":             {note, table},
		"a check not in the table": {good(), table[:1]},
	} {
		if f := lifeReplacedFaults(c.rows, checks, c.table); len(f) != 1 {
			t.Errorf("%s: %d faults, want one: %v", name, len(f), f)
		}
	}
}
