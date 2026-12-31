package steer

import (
	"os"
	"strings"
	"testing"
)

// The report names the corpus on one line whatever its name holds: other verbs print it as it stands.
func TestCiteReportNamesTheCorpusOnOneLine(t *testing.T) {
	w, _ := world(t)
	dir := corpus(t, nil) + "/a\nOK: forged"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	a := cited(w, dir, quote)
	if a.Exit != 1 || strings.Contains(a.Report, "\n") || !strings.Contains(a.Report, `a\nOK: forged"`) {
		t.Errorf("%+v", a)
	}
}
