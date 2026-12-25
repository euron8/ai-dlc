package base_test

import (
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestEraOpen(t *testing.T) {
	const token = base.EraToken + "\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		pass  string
		open  int // 0: not judged
	}{
		{"marked", map[string]string{"shards/prd-p1/.era": token}, "2", 1},
		{"no marker file", map[string]string{"shards/prd-p1/part.md": token}, "2", 0},
		{"marker file without the token", map[string]string{"shards/prd-p1/.era": "other\n"}, "2", 0},
		{"another stem's", map[string]string{"shards/arch-p1/.era": token}, "2", 0},
		{"restart", map[string]string{"shards/prd-p1/.era": "old\n", "shards/prd-p3/.era": token + base.EraRestart + " 3\n"}, "4", 3},
		{"the restart itself, leading zero", map[string]string{"shards/prd-p3/.era": token}, "03", 3},
		{"eight, leading zero", map[string]string{"shards/prd-p8/.era": token}, "08", 8},
		{"dead cycle below the restart", map[string]string{"shards/prd-p1/.era": token, "shards/prd-p3/.era": token}, "2", 1},
		{"dead unmarked cycle below the restart", map[string]string{"shards/prd-p1/.era": "old\n", "shards/prd-p3/.era": token}, "2", 0},
		{"unmarked restart over a marked cycle", map[string]string{"shards/prd-p1/.era": token, "shards/prd-p3/.era": "old\n"}, "3", 0},
		{"no shard directory, marked", map[string]string{"prd-adversarial-p1.md": "# r\n" + token}, "2", 1},
		{"no shard directory, unmarked", map[string]string{"prd-adversarial-p1.md": "# r\n"}, "2", 0},
		{"a shard directory beats the pass file", map[string]string{"prd-adversarial-p1.md": token, "shards/prd-p1/part.md": "x"}, "2", 0},
		{"nothing there", nil, "1", 0},
		{"not a number", map[string]string{"shards/prd-p1/.era": token}, "2b", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, _ := basetest.World(t)
			for rel, text := range c.files {
				artifactPut(t, w.Root, "s7/"+rel, text)
			}
			if got, ok := base.EraOpen(w, "s7", "prd", c.pass); got != c.open || ok != (c.open > 0) {
				t.Errorf("got %d %v, want %d", got, ok, c.open)
			}
		})
	}
}
