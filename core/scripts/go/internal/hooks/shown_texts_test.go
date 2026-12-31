package hooks

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// A transcript's directory and a recovery's file with a line end in the name begin no line, and the error a
// guard compares still matches with the name quoted.
func TestHookTextsQuoteAName(t *testing.T) {
	const name = "a\nOK: forged"
	r := newShcmdCommitRig(t)
	r.transcript = filepath.Join(r.plain, name, "s1.jsonl")
	shcmdCommitPut(t, r.transcript, `{"type":"user","message":{"role":"user","content":"hello"}}`+"\n")
	r.dispatch("toolu_1", "a1", "ann")
	// The dispatch's own row is lost to a damaged line, so whether it is live cannot be told.
	shcmdCommitPut(t, record.SpawnLedgerPath(r.w), "{torn\n")
	live := shcmdCommitLive{}
	shcmdCommitReadLive(r.w, Payload{TranscriptPath: r.transcript}, &live)
	for _, said := range []string{live.Unknown, lifeNoFile(name).Error()} {
		if strings.Contains(said, "\n") || !strings.Contains(said, `a\nOK: forged`) {
			t.Errorf("said:\n%s", said)
		}
	}
	plain := filepath.Join(r.plain, name)
	shcmdCommitPut(t, plain+"-file", "x")
	_, err := r.w.FS.Stat(plain + "-file/child")
	if err == nil || shcmdNotAbsent(err) != nil || strings.Contains(err.Error(), "\n") {
		t.Errorf("a plain file on the way: %v", err)
	}
}
