package extract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A session's name is a file's name: a line that reports it begins no line with what follows a line end.
func TestAWrongLineNamesTheSessionOnOneLine(t *testing.T) {
	const session = "s\nWRONG: forged"
	k := newCorpus(t)
	fill(t, k, "claude-opus-5-6")
	for _, end := range []string{".jsonl", ""} {
		if err := os.Rename(filepath.Join(k.transcripts, "s1"+end), filepath.Join(k.transcripts, session+end)); err != nil {
			t.Fatal(err)
		}
	}
	k.agent(t, session, "a3", "", "", (&tape{}).run(60, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false))
	same(t, "exit", k.run(t), 1)
	checks := k.file(t, "checks.txt")
	if !strings.Contains(checks, `WRONG: agent a3 of session "s\nWRONG: forged" made 1 calls`) || strings.Contains(checks, "\nWRONG: forged") {
		t.Error(checks)
	}
}
