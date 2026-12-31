package record

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A ruling refusal is one line whatever ends a line in the error it carries.
func TestDecRulingRefusalIsOneLine(t *testing.T) {
	for _, end := range []string{"\n", "\r", "\u2028"} {
		var said strings.Builder
		got := decRulingRefuse(base.World{Stderr: &said}, "ruling check", "", errors.New("a"+end+"TAIL"))
		line := said.String()
		if got.Exit != 2 || !strings.HasPrefix(line, `ruling check: "a\`) || !strings.HasSuffix(line, "TAIL\"\n") || strings.Count(line, "\n") != 1 {
			t.Errorf("%q: exit %d, said %q", end, got.Exit, line)
		}
	}
}

// A story's row reason is printed by other packages, and is one line.
func TestSprintRowWhyIsOneLine(t *testing.T) {
	for _, hits := range [][]sprintRowHit{nil, {{Key: "a"}, {Key: "b"}}} {
		var at SprintStoryAt
		sprintRowDecide(&at, hits, "view", "a\nTAIL.md", "abc", 1)
		if !strings.Contains(at.RowWhy, `"a\nTAIL.md"`) || strings.Contains(at.RowWhy, "\n") {
			t.Errorf("%d hits: %q", len(hits), at.RowWhy)
		}
	}
}
