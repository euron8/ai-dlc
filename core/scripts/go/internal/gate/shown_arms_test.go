package gate

import (
	"strings"
	"testing"
)

// A pattern that matches nothing begins no line of the refusal.
func TestArmsRefusalQuotesThePattern(t *testing.T) {
	t.Parallel()
	w, _ := armsProject(t)
	_, got := armsFirstDir(atRoot(w, w.Root), "a\nOK: forged/*")
	if !strings.Contains(got, `"a\nOK: forged/*" matches no directory`) || strings.Contains(got, "\nOK: forged") {
		t.Error(got)
	}
}
