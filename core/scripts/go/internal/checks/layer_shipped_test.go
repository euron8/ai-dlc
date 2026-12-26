package checks

import (
	"os"
	"path"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
)

// The files core ships where the crosswalk is read, the place rows used to be in and the file a new project starts
// from, hold no row: every project would inherit it, and an id of its own with that number would read as cleared.
func TestLayerShippedFilesHoldNoRow(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	const skill = "core/skills/ai-dlc/"
	read := func(rel string) string {
		at, _ := base.InLayout(base.LayoutOf(root, has), skill+rel)
		text, err := os.ReadFile(filepath.Join(root, at))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	contract, err := LayerTopLevel(read("layer-contract.yaml"))
	declared := contract["consumer_crosswalk_file"]
	if err != nil || declared == "" {
		t.Fatalf("the contract names no crosswalk file: %v", err)
	}
	for _, rel := range []string{"extensions/README.md", "templates/" + path.Base(declared)} {
		text := read(rel)
		for _, sure := range []bool{true, false} {
			if rows := layerRows(text, sure); len(rows) != 0 {
				t.Errorf("%s ships %d crosswalk row(s), %v: put the example in a fence or take the row out", rel, len(rows), rows)
			}
			// The reader has to see a row put below this very text, or its zero says nothing.
			if rows := layerRows(text+"\n| 24 | a row | a reason |\n", sure); len(rows) != 1 || rows[0].ID != "24" {
				t.Errorf("%s with a row added: %v, want that row alone", rel, rows)
			}
		}
	}
}
