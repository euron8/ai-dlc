package update

import (
	"reflect"
	"slices"
	"testing"

	"ai-dlc/internal/record"
)

func TestPullNames(t *testing.T) {
	n := pullNames([]string{"always"}, []ApplyRow{
		{Kind: "NOTE", Code: "reconcile-log-name", Subject: "the log"}, {Kind: "NOTE", Code: "other", Subject: "only told"},
		{Kind: "RESOLVED", Subject: "resolved"}, {Kind: "DECISION", Subject: "scripts/a.sh"}, {Kind: "WORKLIST", Subject: "core/scripts/b.sh"}, {Kind: "WORKLIST", Code: applyKeptCode, Subject: "core/scripts/old.sh"}, {Kind: "WORKLIST", Subject: "always"}, {Kind: "WORKLIST", Subject: "-"},
	}, []string{"asked", ""})
	var strong, keep []string
	for p := range n.Keep {
		keep = append(keep, p)
		if n.Strong[p] {
			strong = append(strong, p)
		}
	}
	slices.Sort(keep)
	slices.Sort(strong)
	if want := []string{"always", "asked", "core/scripts/b.sh", "resolved", "scripts/a.sh", pullScripts + "a.sh", pullScripts + "b.sh", "the log"}; !reflect.DeepEqual(keep, want) {
		t.Errorf("kept %q", keep)
	}
	if want := []string{"always", "the log"}; !reflect.DeepEqual(strong, want) {
		t.Errorf("strong %q", strong)
	}
}

func TestPullDecisionPaths(t *testing.T) {
	row, err := ApplyDecisionLine(ApplyDecision{Kind: "k", Path: "a b", Digest: "-", Decider: "script", Verdict: "v", Evidence: "e"})
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string][]string{"": nil, ApplyDecisionHead + "\n": nil, ApplyDecisionHead + "\n" + row + "\n\n" + row + "\n": {"a b", "a b"}} {
		if got, err := pullDecisionPaths([]byte(text)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q %v", text, got, err)
		}
	}
	for _, text := range []string{row + "\n", ApplyDecisionHead + "\njunk\n"} {
		if got, err := pullDecisionPaths([]byte(text)); err == nil {
			t.Errorf("%q: %q", text, got)
		}
	}
}

func TestPullStateOf(t *testing.T) {
	led := []record.StatefileLedger{{Name: "l"}}
	state, ledgers := pullStateOf(record.StatefileSchema{Entries: []record.StatefileEntry{
		{Name: "gates", Path: "out/gates", Inside: true, Ledgers: led}, {Name: "specs", Path: "out/specs", Inside: true, Ledgers: led}, {Path: "*.log"}}})
	if !reflect.DeepEqual(state, []string{"out/gates"}) || !reflect.DeepEqual(ledgers, map[string]bool{"out/gates/l": true, "out/specs/l": true}) {
		t.Errorf("%q %v", state, ledgers)
	}
}
