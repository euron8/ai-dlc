package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The six old hook files each have one row, with the note and no verb: nothing a caller runs replaces them.
func TestWriteReplacedRows(t *testing.T) {
	want := map[string]bool{}
	for _, name := range []string{"core-guard", "snapshot-edit-deny", "artifact-path-guard", "protect", "content-seal", "derivation-capture"} {
		want["core/hooks/ai-dlc-"+name+".s"+"h"] = false
	}
	rows := writeReplaced()
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	for _, r := range rows {
		seen, ok := want[r.Old]
		if !ok || seen {
			t.Errorf("a row for %q: not one of the six, or twice", r.Old)
		}
		want[r.Old] = true
		if r.Verb != "" || r.Form != "" || r.Note != writeReplacedNote || !strings.Contains(r.Note, frameProgram) {
			t.Errorf("%s: %+v", r.Old, r)
		}
		got := base.Replaced(r.Old)
		if len(got) != 1 || got[0] != r {
			t.Errorf("%s: the registry holds %+v", r.Old, got)
		}
	}
}
