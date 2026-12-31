package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A word that would stand on two lines is printed in the dollar-quoted form; an ordinary word is printed as before.
func TestQuotedWordOneLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"a\nb": `$'a\012b'`,
		"a b":  `'a b'`,
		"it's": `'it'\''s'`,
	} {
		if got := writeArtpathQuote(in); got != want {
			t.Errorf("writeArtpathQuote(%q): %s, want %s", in, got, want)
		}
		if got := shcmdCommitQuoted(in); got != want {
			t.Errorf("shcmdCommitQuoted(%q): %s, want %s", in, got, want)
		}
	}
}

// The row of the in-flight advice is one word on one line, whatever the role holds.
func TestAgentFlightAdviceRoleOneLine(t *testing.T) {
	t.Parallel()
	f := agentFlight{Use: "u1", Role: "a\nb"}
	_, word, ok := strings.Cut(agentFlightAdvice(f, "why", false), "--row-add ")
	if !ok || strings.Contains(word, "\n") || !strings.HasPrefix(word, "$'") || !strings.Contains(word, `a\012b`) || word != base.ShellControlWord(f.row()) {
		t.Errorf("the row word: %q", word)
	}
}
