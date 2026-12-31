package prov

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The error of a schema that is not there is returned to other packages, and is one line.
func TestLoadSchemaErrorIsOneLine(t *testing.T) {
	w, _ := basetest.World(t)
	w.Root += "/a\nTAIL"
	_, err := LoadSchema(w)
	if err == nil {
		t.Fatal("a schema was read from a root that is not there")
	}
	if said := err.Error(); !strings.Contains(said, ` not found under "`) || !strings.Contains(said, `a\nTAIL`) || strings.Contains(said, "\n") {
		t.Errorf("%q", said)
	}
}
