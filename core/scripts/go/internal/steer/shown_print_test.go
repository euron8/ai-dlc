package steer

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The transcripts read are listed one a line, whatever their names hold.
func TestAuditListsNamesOnOneLine(t *testing.T) {
	w, _ := world(t)
	dir := corpus(t, map[string][]byte{
		"a\nforged row.jsonl": jsonl(t, userText(1, "good morning")),
		"b c.jsonl":           jsonl(t, userText(1, "good morning")),
	})
	r := base.Call(w, VerbAudit, "--dir", dir)
	out := string(r.Printed)
	if r.Exit != 0 || !strings.Contains(out, `a\nforged row.jsonl"`+"\n") || !strings.Contains(out, "b c.jsonl\n") || strings.Contains(out, "\nforged") {
		t.Errorf("exit %d\n%s%s", r.Exit, out, r.PrintedErr)
	}
}
