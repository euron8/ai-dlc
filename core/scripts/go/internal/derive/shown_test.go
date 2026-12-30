package derive

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A living document's name with a line end in it writes no line of its own in the report.
func TestOwedPrintsADocumentOnOneLine(t *testing.T) {
	x := owedWorldToChange(t, basetest.OnlyThisTest)
	x.put(plan+"a\nOPEN\tforged.md", doc("grep -c alpha scripts/ai-dlc/tool.txt", "9"))
	x.commit()
	r, got, errOut := x.run(OwedVerb)
	wantExit(t, r, 1, got, errOut)
	if strings.Contains(got, "\nOPEN\tforged") || strings.Count(got, "\n") != 2 || !strings.Contains(got, `a\nOPEN\tforged.md:`) {
		t.Errorf("printed:\n%s", got)
	}
	wantValues(t, r, map[string]string{"outcome": "open", "open": "1", "unmeasured": "1"})
}

func TestUnmeasuredIsOneLine(t *testing.T) {
	for _, l := range []string{unmeasuredAbsent("a\nOPEN\tb"), unmeasuredEmpty("a\nOPEN\tb")} {
		if strings.Contains(l, "\n") || !strings.Contains(l, `a\nOPEN\tb`) {
			t.Errorf("printed:\n%s", l)
		}
	}
}
