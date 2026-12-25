package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The audit knows a hook's hold by one clause of the hook's standard error. The clause has one writer, in
// the hooks package; this join holds the writer to the audit's pattern, with and without the overlap note.
func TestSteerHoldSentenceMatchesTheAuditPattern(t *testing.T) {
	re := regexp.MustCompile(steer.HookHoldPattern)
	for _, overlap := range []bool{false, true} {
		for _, seconds := range []int{1, 150, 3600} {
			if s := hooks.FrameHoldSentence(seconds, overlap); !re.MatchString(s) {
				t.Errorf("the hold sentence for %ds, overlap %v, is not what the audit looks for: %q", seconds, overlap, s)
			}
		}
	}
	if hooks.FrameHoldSentence(150, false) == hooks.FrameHoldSentence(150, true) {
		t.Error("the two forms of the hold sentence are one: the join saw only one of them")
	}
	for _, near := range []string{"the line did not land within the safety net", "the line did not arrive within the 150s safety net", "did not land within the 150 s safety net"} {
		if re.MatchString(near) {
			t.Errorf("the audit's pattern takes %q for a hold", near)
		}
	}
}

// steerDeclaration reads the harness-origin declaration this tree holds, from above the test.
func steerDeclaration(t *testing.T) []byte {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const name = "harness-origin.json"
	for {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, name)); err == nil {
				return data
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal(name + " is in neither layout above the test")
		}
		d = filepath.Dir(d)
	}
}

func steerPut(t *testing.T, path string, data []byte, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func steerLines(t *testing.T, lines ...map[string]any) []byte {
	t.Helper()
	var out []byte
	for _, l := range lines {
		data, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, data...)
		out = append(out, '\n')
	}
	return out
}

// The decision check asks the steering check by name. This join runs the real one through to the real
// other, on a written transcript and a written escalation entry: a release, three refusals, and a
// transcript that cannot answer.
func TestSteerTimedThroughDecisionVerify(t *testing.T) {
	const id = "DP-7-1"
	const dash = "\u2014"
	block := "DECISION PENDING " + dash + " " + id + " " + dash + " proceeding on (Recommended) at 03:00Z unless you answer\n" +
		"- A: HOLD key " + steer.DecisionRecommended + "\n- B: wait for the operator"
	posted := map[string]any{"type": "assistant", "timestamp": "2030-01-02T02:00:00.000Z", "entrypoint": "cli",
		"message": map[string]any{"id": "m1", "role": "assistant", "stop_reason": "end_turn", "content": []map[string]any{{"type": "text", "text": block}}}}
	act := map[string]any{"type": "assistant", "timestamp": "2030-01-02T03:01:00.000Z", "entrypoint": "cli",
		"message": map[string]any{"id": "m2", "role": "assistant", "stop_reason": "tool_use", "content": []map[string]any{
			{"type": "tool_use", "id": "b1", "name": "Bash", "input": map[string]any{"command": "ai-dlc decision proceed " + id}}}}}
	done := map[string]any{"type": "user", "timestamp": "2030-01-02T03:01:05.000Z",
		"message": map[string]any{"role": "user", "content": []map[string]any{{"type": "tool_result", "tool_use_id": "b1", "content": "proceeded"}}}}
	spoke := map[string]any{"type": "user", "timestamp": "2030-01-02T02:30:00.000Z", "message": map[string]any{"role": "user", "content": "wait, not that one"}}
	hello := map[string]any{"type": "user", "timestamp": "2030-01-02T01:00:00.000Z", "message": map[string]any{"role": "user", "content": "good morning to you all"}}
	entry := "# Pending\n\n## E-1 2030-01-02T02:00:00Z which way\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n" +
		"**Veto window:** open " + dash + " " + id + "\n**Filed at step:** requirements.md\n**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n\n"
	released := "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"

	for _, c := range []struct {
		label   string
		lines   []map[string]any
		release []string
		exit    int
		outcome string
		token   string
	}{
		{"a release", []map[string]any{hello, posted, act, done}, []string{"HOLD", "key"}, 0, record.DecReleased, "MATCH"},
		{"no block for the decision", []map[string]any{hello, act, done}, []string{"HOLD", "key"}, 1, record.DecRefused, steer.TimedNoHeading},
		{"the operator replied inside the window", []map[string]any{hello, posted, spoke, act, done}, []string{"HOLD", "key"}, 1, record.DecRefused, steer.TimedOperatorSpoke},
		{"the release is not the recommended option", []map[string]any{hello, posted, act, done}, []string{"HOLD", "lock"}, 1, record.DecRefused, steer.TimedUnbound},
		{"a transcript with no record", nil, []string{"HOLD", "key"}, 2, record.DecUnverifiable, "TIMED-UNVERIFIABLE"},
	} {
		for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
			w, ctl := basetest.World(t, opt...)
			ctl.SetEnv("TZ", "UTC")
			p, err := record.StatefileOriginPath(w)
			if err != nil {
				t.Fatal(err)
			}
			steerPut(t, p, steerDeclaration(t), basetest.Start)
			steerPut(t, record.DecPendingPaths(w)[0], []byte(entry), basetest.Start)
			dir := filepath.Join(t.TempDir(), record.TranscriptSlug(w.Root))
			steerPut(t, filepath.Join(dir, "s.jsonl"), steerLines(t, c.lines...), basetest.Start)

			r := base.Call(w, record.DecVerifyVerb, append([]string{id, "--dir", dir, "--release"}, c.release...)...)
			if r.Exit != c.exit || r.Values["outcome"] != c.outcome || r.Values["token"] != c.token {
				t.Errorf("%s: exit %d outcome %q token %q, want %d %q %q\n%s%s", c.label, r.Exit, r.Values["outcome"], r.Values["token"], c.exit, c.outcome, c.token, r.Printed, r.PrintedErr)
				continue
			}
			if c.exit == 0 && (r.Values["line"] != released || r.Values["act"] != "2030-01-02T03:01:00Z" || strings.TrimSpace(string(r.Printed)) != released) {
				t.Errorf("%s: the release names %q, act %q, printed %q", c.label, r.Values["line"], r.Values["act"], r.Printed)
			}
		}
	}
}
