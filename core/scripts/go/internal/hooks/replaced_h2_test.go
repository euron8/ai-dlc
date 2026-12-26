package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Six rows for five old files, none of which names a command; the guard has one more for the mode that is gone.
func TestAgentReplacedRows(t *testing.T) {
	files := map[string]bool{}
	for _, want := range agentReplaced() {
		if want.Verb != "" || want.Note == "" {
			t.Errorf("a row names a command, or gives no reason: %+v", want)
		}
		found := 0
		for _, got := range base.Replaced(strings.TrimPrefix(want.Old, "core/hooks/")) {
			if got == want {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%+v is registered %d times", want, found)
		}
		files[want.Old] = true
	}
	if len(agentReplaced()) != 6 || len(files) != 5 {
		t.Errorf("%d rows for %d files, want 6 for 5", len(agentReplaced()), len(files))
	}
}
