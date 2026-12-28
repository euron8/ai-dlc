package update

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// An answer an update takes from a timed decision, over the real reader: a NUL hides neither the operator's reply nor the
// line that reversed the decision.
func TestApplyAnswerSeesPastANUL(t *testing.T) {
	basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
	})
	w, c := basetest.World(t, basetest.Installed())
	home := t.TempDir()
	c.SetEnv("HOME", home)
	c.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
	write := func(p, text string) {
		must(t, os.MkdirAll(filepath.Dir(p), 0o755))
		must(t, os.WriteFile(p, []byte(text), 0o644))
	}
	write(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(w.Root), "s-1.jsonl"), "{}\n")
	for _, k := range []struct {
		name, tag, line string
		released        bool
	}{
		{"a reply to another decision", "\x00DP-7-12", "", true},
		{"a reply with a NUL before the id", "\x00DP-7-1", "", false},
		{"another line after a NUL", "DP-7-12", "\x00**Note:** no\n", true},
		{"a Reversed line after a NUL", "DP-7-12", "\x00**Reversed:** no\n", false},
	} {
		write(record.DecPendingPaths(w)[0], "# Pending\n\n## E-1 2030-01-02T02:00:00Z which way\n**Status:** DECIDED_AUTONOMOUSLY\n"+
			"**Decision/Question:** source: recommendation; which way\n**Veto window:** open \u2014 DP-7-1\n**Filed at step:** requirements.md\n"+
			"**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n"+answersPull("Keep")+k.line)
		write(record.HistoryRequestsPath(w), record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- (none)",
			Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + k.tag}, Body: "stop"}))
		want := ""
		if k.released {
			want = "timed decision DP-7-1: Keep"
		}
		if got, err := applyAnsweredBy(w, ApplyAsk{Family: "fam", Path: "kept", Digest: answersDigest}, ApplyAnyAnswer); err != nil || got != want {
			t.Errorf("%s: %q, %v", k.name, got, err)
		}
	}
}
