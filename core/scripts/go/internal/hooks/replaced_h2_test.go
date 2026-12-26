package hooks

import (
	"testing"

	"ai-dlc/internal/base"
)

// Each old file has one row, which names no command; the files whose checks are not built have none.
func TestAgentReplacedRows(t *testing.T) {
	olds := agentReplacedOld()
	if len(olds) != 3 {
		t.Fatalf("%d old files, want 3", len(olds))
	}
	for _, o := range olds {
		rows := base.Replaced(o[len("core/hooks/"):])
		if len(rows) != 1 || rows[0].Old != o || rows[0].Verb != "" || rows[0].Form != "" || rows[0].Note != agentReplacedNote {
			t.Errorf("%s: %+v", o, rows)
		}
	}
	for _, name := range []string{"dispatch-guard", "inflight-row"} {
		if rows := base.Replaced(shcmdEntry + "-" + name + shcmdExt); len(rows) != 0 {
			t.Errorf("%s: %+v", name, rows)
		}
	}
}
