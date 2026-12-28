package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// TestPauseTextNamesNoDeletedFile judges what the hooks tell the lead at a pause. The declaration that holds it is among
// the schemas the name join leaves out, and the hooks give its text on as it stands.
func TestPauseTextNamesNoDeletedFile(t *testing.T) {
	class, f := nameList(t)
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "core", "schemas", "pause-routing.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r record.HandoffRouting
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	told := r.PromptPreamble + "\n" + r.AnswerPreamble + "\n" + r.BranchText
	for _, h := range f.Find(told) {
		t.Errorf("the pause text names %s (%s)", h.Old, class[h.Old])
	}
	for _, verb := range []string{steer.VerbSessionClearPause, state.SessionResumeRangesVerb} {
		if !strings.Contains(told, round.WaitCommand(verb)) {
			t.Errorf("the pause text does not give the command %q", verb)
		}
	}
	// The same text with a deleted script put back is reported.
	old := strings.Replace(told, round.WaitCommand(steer.VerbSessionClearPause), "scripts/ai-dlc/handoff-run"+".sh clear-pause", 1)
	if len(f.Find(old)) != 1 {
		t.Errorf("a deleted script in the text is not found: %v", f.Find(old))
	}
}
