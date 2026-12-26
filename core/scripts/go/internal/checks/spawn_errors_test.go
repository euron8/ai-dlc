package checks

import (
	"testing"

	"ai-dlc/internal/basetest"
)

// An input that is not there is absent only when its name can be looked at.
func TestSpawnErrorsInput(t *testing.T) {
	w, _ := basetest.World(t)
	open := w.FS
	if _, there, err := spawnInput(w, "state/none.jsonl"); there || err != nil {
		t.Errorf("not there: %v %v", there, err)
	}
	w.FS = errorsFS{FS: open, lstat: []string{"state/none.jsonl"}}
	if _, _, err := spawnInput(w, "state/none.jsonl"); err == nil {
		t.Error("a name that cannot be looked at is absent")
	}
}
