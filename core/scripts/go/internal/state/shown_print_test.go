package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Something that is no plain file, under a name with a line end in it, is refused on one line.
func TestSyncTaughtRefusesOnOneLine(t *testing.T) {
	w, _ := basetest.World(t)
	top, _ := syncTestTaught(t, w)
	at := filepath.Join(w.Root, filepath.FromSlash(top), "skills", "x\nsync: ok.md")
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/dev/null", at); err != nil {
		t.Fatal(err)
	}
	r := base.Call(w, SyncTaughtSchemaVerb, "--check")
	if said := string(r.PrintedErr); r.Exit != 2 || !strings.Contains(said, `x\nsync: ok.md`) || strings.Count(said, "\n") != 1 {
		t.Errorf("exit %d\n%s", r.Exit, said)
	}
}
