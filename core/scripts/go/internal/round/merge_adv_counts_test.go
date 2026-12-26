package round

import (
	"testing"

	"ai-dlc/internal/basetest"
)

// Must-not 1, 4: the counts are the findings headed, and an unreadable file is an error, not a zero.
func TestMergeAdvBodyCounts(t *testing.T) {
	w, _ := basetest.World(t)
	mergeAdvKeysTestPut(t, w, "a.md", "## Findings\n### F-1 — CRITICAL\n### MAJOR x\n### F-3 MINOR\n```\n### F-4 MAJOR\n```\n### F-5 MAJOR\n## Notes\n### F-6 MAJOR\n")
	mergeAdvKeysTestPut(t, w, "b.md", "")
	rows, err := MergeAdvBodyCounts(w, []string{"a.md", "b.md"})
	if err != nil || len(rows) != 2 || rows[0].Line() != "a.md\t1\t2" || rows[1].Line() != "b.md\t0\t0" {
		t.Errorf("%v %v", rows, err)
	}
	if rows, err = MergeAdvBodyCounts(w, []string{"b.md", "none.md"}); err == nil || len(rows) != 1 {
		t.Errorf("a file that is not there: %v %v", rows, err)
	}
	if _, err = MergeAdvBodyCounts(w, nil); err == nil {
		t.Error("no file named is no answer")
	}
}
