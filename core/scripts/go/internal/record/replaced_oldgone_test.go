package record_test

import (
	"os"
	"path/filepath"
	"testing"
)

// replacedOldGone is what a test that compares with an old shell file does when it does not find the file.
// In an installed project the old file may be gone, and there is nothing to compare with: skip. In the
// distribution (a VERSION file beside core/) the file is there until the release that deletes it deletes the
// comparison too, so not finding it means the lookup is broken: fail, never a silent pass.
func replacedOldGone(t *testing.T, what string) {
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
