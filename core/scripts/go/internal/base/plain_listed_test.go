package base_test

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A pipe where the file stands that says which era a series opened in counts as a file that cannot be read: EraOpenRead
// gives the error that names it, EraOpen says the series is not judged and names no earlier pass. It is never opened.
func TestEraOpenPipe(t *testing.T) {
	const token = base.EraToken + "\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		at    string // the file, then a pipe in its place
		open  int    // the answer with the file
	}{
		{"the marker file", nil, "shards/prd-p1/.era", 1},
		{"the first pass's own file", nil, "prd-adversarial-p1.md", 1},
		{"a later marker file over a marked first pass", map[string]string{"shards/prd-p1/.era": token}, "shards/prd-p3/.era", 3},
	} {
		for _, pipe := range []bool{false, true} {
			w, _ := basetest.World(t)
			for rel, text := range c.files {
				artifactPut(t, w.Root, "s7/"+rel, text)
			}
			want := c.open
			if pipe {
				want = 0
				basetest.Pipe(t, filepath.Join(w.Root, "s7", c.at))
			} else {
				artifactPut(t, w.Root, "s7/"+c.at, token)
			}
			w, opened := basetest.PlainOnly(w)
			got, ok, err := base.EraOpenRead(w, "s7", "prd", "4")
			if got != want || ok == pipe || (err != nil) != pipe || pipe && !strings.Contains(err.Error(), "s7/"+c.at+" is neither a plain file nor a directory") {
				t.Errorf("%s, a pipe %v: %d %v %v, want %d", c.name, pipe, got, ok, err, want)
			}
			if got, ok := base.EraOpen(w, "s7", "prd", "4"); got != want || ok == pipe {
				t.Errorf("%s, a pipe %v: EraOpen %d %v, want %d", c.name, pipe, got, ok, want)
			}
			if got := opened(); len(got) != 0 {
				t.Errorf("%s: opened %q", c.name, got)
			}
		}
	}
}
