package hooks

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
)

func TestOperReplacedRows(t *testing.T) {
	olds := operReplacedOld()
	distinct := map[string]bool{}
	for _, o := range olds {
		distinct[o] = true
	}
	if len(olds) != 6 || len(distinct) != 6 {
		t.Fatalf("%d old files, %d of them distinct, want six", len(olds), len(distinct))
	}
	for _, f := range shcmdReplacedFaults(base.ReplacedAll(), olds, shcmdRegistered) {
		t.Error(f)
	}
	for _, o := range olds {
		bare := o[len("core/hooks/"):]
		rows := base.Replaced(bare)
		if len(rows) != 1 || rows[0].Verb != "" || rows[0].Note != shcmdReplacedNote {
			t.Errorf("%s: looked up by its bare name gives %+v", bare, rows)
		}
	}
}

// Every row names a file of the distribution for as long as the old hooks are there at all.
func TestOperReplacedFilesExist(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, "VERSION")); err != nil {
		t.Skip("not in the distribution")
	}
	there := 0
	for _, o := range operReplacedOld() {
		if _, err := os.Stat(filepath.Join(root, o)); err == nil {
			there++
		}
	}
	if there != 0 && there != len(operReplacedOld()) {
		t.Errorf("%d of the %d old files are there: a row names no file", there, len(operReplacedOld()))
	}
}
