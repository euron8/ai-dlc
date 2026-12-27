package state

import (
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit names a verb this package registers, written out here and not taken from the verb
// constants.
func TestStrategyReplacedRows(t *testing.T) {
	want := map[string]string{
		"strategy-rows ":                 "strategy rows",
		"strategy-rows --rows":           "strategy rows",
		"strategy-rows --bind":           "strategy bind",
		"strategy-rows --check-strategy": "strategy check",
		"strategy-self-check --handoff":  "strategy handoff-check",
		"strategy-self-check ":           "strategy self-check",
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	got := 0
	for _, name := range []string{"strategy-rows", "strategy-self-check"} {
		for _, r := range base.Replaced("core/scripts/" + name + ".sh") {
			got++
			verb := want[name+" "+r.Form]
			if verb == "" || r.Verb != "ai-dlc "+verb || !registered[verb] {
				t.Errorf("row %+v: want the registered verb %q", r, verb)
			}
		}
	}
	if got != len(want) {
		t.Errorf("%d row(s), want %d", got, len(want))
	}
}
