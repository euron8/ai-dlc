package round

import (
	"strings"
	"testing"
)

// Must-not 4: the text a findings file is written by says what the reader and the checks do, by its examples.
func TestMergeFindingGrammarText(t *testing.T) {
	for _, c := range []struct{ example, id, severity string }{
		{"### F-1 (MAJOR)", "F-1", "MAJOR"},
		{"### MAJOR: x", "", "MAJOR"},
		{"### F-7 — INFO", "F-7", ""},
		{"### F-1 (major)", "F-1", ""},
		{"### **F-1** — MAJOR", "F-1", "MAJOR"},
		{"### F-1. — MINOR", "F-1", "MINOR"},
		{"### MAJOR — wiring check", "", "MAJOR"},
	} {
		if !strings.Contains(MergeFindingGrammarText, "`"+c.example+"`") {
			t.Errorf("the text does not show %q", c.example)
		}
		if id, _ := MergeFindingID(c.example); id != c.id || mergeAdvSeverity(c.example) != c.severity {
			t.Errorf("%q: id %q, severity %q", c.example, id, mergeAdvSeverity(c.example))
		}
	}
	for _, heading := range []string{"FINDING GRAMMAR (", "\nTHE FINDING ID ("} {
		if strings.Count(MergeFindingGrammarText, heading) != 1 {
			t.Errorf("no one section %q", heading)
		}
	}
	if strings.Contains(MergeFindingGrammarText, ".s"+"h") {
		t.Error("the text names a script")
	}
}
