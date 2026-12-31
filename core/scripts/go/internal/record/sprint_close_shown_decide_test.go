package record

import (
	"strings"
	"testing"
)

// The line that says what a view needs quotes a view path that would end the line.
func TestSprintViewLinesShown(t *testing.T) {
	for label, got := range map[string][]string{
		"no sprint": sprintNoSprintLine("p\u2028/a.yaml", 3, true),
		"no status": sprintNoStatusLine("p\u2028/a.yaml"),
	} {
		if !strings.Contains(got[0], ` at the left margin of "p\u2028/a.yaml". Write`) {
			t.Errorf("%s: %q", label, got[0])
		}
	}
}
