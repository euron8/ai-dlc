package record

import (
	"os"
	"path/filepath"
	"testing"
)

// transcriptOldGone: an old shell file a comparison needs was not found. Skip in an installed project; fail
// in the distribution (a VERSION file beside core/), where not finding it means the lookup is broken.
func transcriptOldGone(t *testing.T, what string) {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		_, e1 := os.Stat(filepath.Join(d, "VERSION"))
		st, e2 := os.Stat(filepath.Join(d, "core"))
		if e1 == nil && e2 == nil && st.IsDir() {
			t.Fatalf("%s was not found in the distribution at %s: the comparison did not run", what, d)
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	t.Skip(what + " is not in this tree; nothing to compare with")
}
