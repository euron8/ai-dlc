package jointest

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/round"
)

// The QA role file that ships holds, on one line, the sentence by which the merge tells that a recorded run is owed.
// Without it a review is read as one written before the recorder, and no recorded run is asked for.
func TestShippedQARoleHoldsTheRunSentinel(t *testing.T) {
	text, err := os.ReadFile(repoRoot(t) + "/core/team-roles/qa.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), round.MergeRunSentinel) {
		t.Errorf("core/team-roles/qa.md does not hold %q", round.MergeRunSentinel)
	}
}
