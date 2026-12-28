package jointest

import (
	"testing"

	"ai-dlc/internal/base"
	_ "ai-dlc/internal/checks"
	_ "ai-dlc/internal/derive"
	_ "ai-dlc/internal/gate"
	_ "ai-dlc/internal/hooks"
	_ "ai-dlc/internal/prov"
	_ "ai-dlc/internal/push"
	_ "ai-dlc/internal/record"
	_ "ai-dlc/internal/release"
	_ "ai-dlc/internal/round"
	_ "ai-dlc/internal/seal"
	_ "ai-dlc/internal/shard"
	_ "ai-dlc/internal/state"
	_ "ai-dlc/internal/steer"
	_ "ai-dlc/internal/update"
)

// TestEveryDeletedFileHasARow: a reader who meets the name of a listed file is told what took its place, and no row
// is about a file that stays. The old tests need no row.
func TestEveryDeletedFileHasARow(t *testing.T) {
	class, _ := nameList(t)
	rows := map[string]bool{}
	for _, r := range base.ReplacedAll() {
		rows[r.Old] = true
		if class[r.Old] == "" {
			t.Errorf("a row is about %s, which is on no list", r.Old)
		}
	}
	for path, c := range class {
		if c != classTest && !rows[path] {
			t.Errorf("%s has no row", path)
		}
	}
}
