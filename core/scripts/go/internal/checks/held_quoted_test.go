package checks

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// A story key with a control character or a line end stands quoted in its label and in the finding lines.
func TestHeldKeyQuoted(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"a\x01b", "a\u2028b"} {
		q := strconv.Quote(key)
		draft := heldStoryOf(record.SprintStory{Key: key, Status: "draft", File: ""}, heldTestPlace)
		if got := draft.label(); got != q+" (-)" {
			t.Errorf("label: %q", got)
		}
		var snap heldSnapshot
		snap.Impl, snap.Owed = true, true
		a := heldDecide(heldInput{Stories: []heldStory{draft}, Snap: snap, Now: 100000, MaxHours: 4})
		if len(a.Lines) != 1 || a.Lines[0] != "UNACCOUNTED "+q+" (-)" {
			t.Errorf("unaccounted: %q", a.Lines)
		}

		ready := heldStoryOf(record.SprintStory{Key: key, Status: heldReady, File: "x/s7/stories/story-1-3-login" + ".md"}, heldTestPlace)
		it, _ := heldItemOf("- held: 1.3 until dev/sprint-7/story-2-1 since 99999")
		it.Line = 1
		snap.Items = append(snap.Items, it)
		snap.Raw = []byte("## Open Items\n" + it.Text + "\n")
		a = heldDecide(heldInput{Stories: []heldStory{ready}, Snap: snap, Now: 100000, MaxHours: 4,
			Edges: []record.SprintEdge{{Key: key, Pred: "p", Branch: "dev/sprint-7/story-1-30"}}})
		if len(a.Lines) == 0 || a.Lines[0] != "UNDECLARED-HOLD "+q+" dev/sprint-7/story-2-1" || strings.Contains(strings.Join(a.Lines, ""), key) {
			t.Errorf("undeclared: %q", a.Lines)
		}
	}
}
