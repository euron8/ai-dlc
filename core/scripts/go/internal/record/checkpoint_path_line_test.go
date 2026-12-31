package record_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The read refusal of a ledger under a directory whose name holds a line end is one line.
func TestCheckpointPathIsOneLine(t *testing.T) {
	w, _ := basetest.World(t)
	const nonce = "story-20260715T140322Z"
	root := filepath.Join(w.Root, "a\nTAIL")
	at := w
	at.Root = root
	if err := os.MkdirAll(record.CheckpointLedgerPath(at, nonce), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errOut strings.Builder
	w.Stdout, w.Stderr = &out, &errOut
	exit := base.RunProgram(w, "ai-dlc", []string{"record", "checkpoint", "list", "--nonce", nonce, "--root", root})
	said := errOut.String()
	if exit != 2 || out.Len() != 0 || !strings.Contains(said, "cannot read ") || !strings.Contains(said, `a\nTAIL`) {
		t.Fatalf("exit %d, printed %q, said %q", exit, out.String(), said)
	}
	if strings.Count(said, "\n") != 1 || !strings.HasSuffix(said, "\n") {
		t.Errorf("the refusal is not one line: %q", said)
	}
}
