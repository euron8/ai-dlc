package checks

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The rows name the five old rules of this unit, written out here, and each names a command that is registered and
// takes the arguments the row gives it.
func TestReplacedC5(t *testing.T) {
	old := map[string]bool{}
	notes := 0
	for _, r := range replacedC5() {
		old[r.Old] = true
		found := false
		for _, row := range base.Replaced(r.Old) {
			found = found || row == r
		}
		if !found {
			t.Errorf("%s %q is not in the table", r.Old, r.Form)
		}
		if r.Verb == "" {
			notes++
			if r.Note == "" {
				t.Errorf("%s %q has neither a command nor a note", r.Old, r.Form)
			}
			continue
		}
		w, _ := basetest.World(t)
		call, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		words := base.FieldsAwk(call)
		name := strings.Join(words[:2], " ")
		if got := base.Call(w, name, append(words[2:], "--no-such-flag")...); !ok || got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "usage: "+name) {
			t.Errorf("%s %q: %q is no registered command: exit %d %s", r.Old, r.Form, r.Verb, got.Exit, got.PrintedErr)
		}
	}
	want := []string{"artifact-budget", "compact-window", "held-stories", "reattach-budget", "snapshot-conservation"}
	for i, rule := range want {
		want[i] = "core/scripts/validate-" + rule + "." + "sh"
	}
	if got := slices.Sorted(maps.Keys(old)); !slices.Equal(got, want) || notes != 1 {
		t.Errorf("the rows name %q with %d notes, want %q and 1", got, notes, want)
	}
	rows := base.Replaced(replacedC5()[0].Old)
	for args, want := range map[string]string{
		"--only pipeline-snapshot.md":                "ai-dlc check artifact-budget --only pipeline-snapshot.md",
		"--warn-only --fail-on pipeline-snapshot.md": "ai-dlc check artifact-budget --warn-only --fail-on pipeline-snapshot.md",
		"--check-evidence":                           "",
		"":                                           "ai-dlc check artifact-budget",
	} {
		if r, _, ok := base.PickReplacement(rows, args); ok != (want != "") || r.Verb != want {
			t.Errorf("%q picks %q, want %q", args, r.Verb, want)
		}
	}
}
