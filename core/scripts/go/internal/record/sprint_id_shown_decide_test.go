package record

import (
	"strings"
	"testing"
)

// A view's path that would end the line is quoted in the refusal, each path by itself.
func TestSprintNoKeyTextShown(t *testing.T) {
	got := sprintNoKeyText([]string{"p\u2028/a.yaml", "b\r.yaml", "c.yaml"})
	if want := `the current-state record is gone: "p\u2028/a.yaml", "b\r.yaml", c.yaml exist with no top-level`; !strings.HasPrefix(got, want) {
		t.Errorf("%q", got)
	}
}
