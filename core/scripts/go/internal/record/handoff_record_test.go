package record_test

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func handoffWords() string { return "HANDOFF" + " " + "POINT" }

// Every shape of a record line, and the nearest lines that are not one.
func handoffRecordCases() (yes, no []string) {
	hp := handoffWords()
	yes = []string{
		"## " + hp,
		"###### " + hp + " (operator-requested)",
		"**" + hp + " (operator-requested, mid gate-3).**",
		hp + ": step 4",
		"  \t" + hp,
		"- " + hp + " at story 3",
		"-   ## **" + hp + "**",
		"##" + hp,
		"## " + strings.ToLower(hp),
		"- **Handoff Point** now",
	}
	no = []string{
		"see the " + hp + " section below",
		"####### " + hp,
		"* " + hp,
		"-" + hp,
		"## The " + hp,
		"> " + hp,
		"HANDOFF" + "  " + "POINT",
		"HANDOFF" + "-" + "POINT",
		"",
	}
	return yes, no
}

func TestHandoffRecordLine(t *testing.T) {
	yes, no := handoffRecordCases()
	for _, l := range yes {
		if !record.HandoffRecordLine(l) {
			t.Errorf("a record line was missed: %q", l)
		}
	}
	for _, l := range no {
		if record.HandoffRecordLine(l) {
			t.Errorf("not a record line: %q", l)
		}
	}
	snap := "# S\n" + yes[0] + "\nprose\n" + no[0] + "\n" + yes[2] + "\n" + yes[5]
	if got := record.HandoffRecordLines([]byte(snap)); !reflect.DeepEqual(got, []string{yes[0], yes[2], yes[5]}) {
		t.Errorf("lines, verbatim and in order, the last with no newline: %q", got)
	}
	if got := record.HandoffRecordLines([]byte("# S\nnothing\n")); got != nil {
		t.Errorf("no record: %q", got)
	}
}
