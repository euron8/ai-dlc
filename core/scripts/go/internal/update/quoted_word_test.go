package update

import (
	"strconv"
	"testing"
)

// A printed or recorded field that would not stand on one line is quoted; an ordinary one is as before.
func TestUpdateRowsOneLine(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"c\td": "c d", "x\x01": strconv.Quote("x\x01"), "a\u2028b": strconv.Quote("a\u2028b")} {
		if got := selfupRowLine(SelfupRow{Word: "A", Subject: "b", Text: text}); got != "A\tb\t"+want {
			t.Errorf("selfupRowLine %q: %q", text, got)
		}
		if got := classifyRow("A", text); got != "A\t"+want {
			t.Errorf("classifyRow %q: %q", text, got)
		}
	}
	for reason, want := range map[string]string{"a\nb": "a b", "a\x01": strconv.Quote("a\x01")} {
		if got := (pullApprovalAnswer{Exit: 1, Reason: reason}).line(); got != "MERGE-NOT-PREAPPROVED "+want {
			t.Errorf("line %q: %q", reason, got)
		}
	}
	for ref, want := range map[string]bool{"abc123": true, "a\x01b": false, "a\u2028b": false, "a b": false} {
		if got := reportRef(ref); got != want {
			t.Errorf("reportRef(%q): %v", ref, got)
		}
	}
}
