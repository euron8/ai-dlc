package base_test

import (
	"os"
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
		open  int // the answer while it can be read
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
			if got, ok, err := base.EraOpenRead(w, "s7", "prd", c.pass); got != c.open || ok != (c.open > 0) || err != nil {
				t.Errorf("got %d %v %v, want %d", got, ok, err, c.open)
			}
			if got, ok := base.EraOpen(w, "s7", "prd", c.pass); got != c.open || ok != (c.open > 0) {
				t.Errorf("EraOpen: %d %v, want %d", got, ok, c.open)
			}
		})
	}
}

// What decides the era and cannot be read is an error. What is not there, or lies under a file, is not.
func TestEraOpenRead(t *testing.T) {
	const token = base.EraToken + "\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		shut  string
		mode  os.FileMode
		root  bool // the superuser gets the error too
		open  int  // the answer while it can be read
		old   int  // what EraOpen answers when it cannot, 0 for not judged
	}{
		{name: "the shards directory cannot be listed", files: map[string]string{"shards/prd-p1/.era": token}, open: 1, old: 1, shut: "shards", mode: 0o111},
		{name: "a pass directory cannot be entered", files: map[string]string{"shards/prd-p1/.era": token}, open: 1, old: 0, shut: "shards/prd-p1"},
		{name: "the shards directory can be listed and not entered", files: map[string]string{"shards/arch-p1/.era": token, "prd-adversarial-p1.md": token}, open: 1, old: 1, shut: "shards", mode: 0o444},
		{name: "the marker file cannot be read", files: map[string]string{"shards/prd-p1/.era": token}, open: 1, old: 0, shut: "shards/prd-p1/.era"},
		{name: "the pass file cannot be read", files: map[string]string{"prd-adversarial-p1.md": token}, open: 1, old: 0, shut: "prd-adversarial-p1.md"},
		{name: "a later pass directory cannot be entered", files: map[string]string{"shards/prd-p1/.era": token, "shards/prd-p2/.era": token}, open: 2, old: 1, shut: "shards/prd-p2"},
		{name: "the marker file is a link that leads round to itself", files: map[string]string{"shards/prd-p1/part.md": "x"}, root: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if os.Getuid() == 0 && !c.root {
				t.Skip("the superuser reads every file and directory")
			}
			w, _ := basetest.World(t)
			for rel, text := range c.files {
				artifactPut(t, w.Root, "s7/"+rel, text)
			}
			if c.shut == "" {
				os.Symlink(".era", w.Root+"/s7/shards/prd-p1/.era")
			} else {
				at := w.Root + "/s7/" + c.shut
				st, err := os.Stat(at)
				if err != nil {
					t.Fatal(err)
				}
				if got, ok, err := base.EraOpenRead(w, "s7", "prd", "2"); got != c.open || !ok || err != nil {
					t.Fatalf("while it can be read: %d %v %v", got, ok, err)
				}
				os.Chmod(at, c.mode)
				t.Cleanup(func() { os.Chmod(at, st.Mode().Perm()) })
			}
			if got, ok, err := base.EraOpenRead(w, "s7", "prd", "2"); err == nil || ok || got != 0 {
				t.Errorf("%d %v %v, want an error", got, ok, err)
			}
			if got, ok := base.EraOpen(w, "s7", "prd", "2"); got != c.old || ok != (c.old > 0) {
				t.Errorf("EraOpen: %d %v, want %d", got, ok, c.old)
			}
		})
	}
	w, _ := basetest.World(t)
	artifactPut(t, w.Root, "s7", "a file\n")
	if got, ok, err := base.EraOpenRead(w, "s7", "prd", "2"); got != 0 || ok || err != nil {
		t.Errorf("a sprint directory that is a file: %d %v %v", got, ok, err)
	}
}
