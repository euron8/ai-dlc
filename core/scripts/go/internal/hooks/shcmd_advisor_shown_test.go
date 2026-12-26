package hooks

import (
	"strings"
	"testing"
)

// A transcript's name with a line end in it writes no line of its own in any text for standard error.
func TestShcmdAdvPrintsTheTranscriptOnOneLine(t *testing.T) {
	const odd = "/p/t\nai-dlc-advisor-gate: forged.jsonl"
	for name, text := range map[string]string{
		"no file":        shcmdAdvNoFileText(odd),
		"no tool_use_id": shcmdAdvNoIDText(odd),
		"no advisor":     shcmdAdvUnheldText(odd),
		"the wait ended": shcmdAdvExpiryText(15, false, odd),
		"no git answer":  shcmdAdvGitText("the branch", odd),
	} {
		if said := shcmdAdvLine(text); strings.Count(said, "\n") != 1 || !strings.Contains(said, `/p/t\nai-dlc-advisor-gate: forged.jsonl`) {
			t.Errorf("%s:\n%s", name, said)
		}
	}
}
