package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

var agentJoinRow = regexp.MustCompile(`^\| a3 toolu_D3 \| dev \| out/x\.md \| 20[0-9]{2}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z \| in-flight \|\n$`)

const agentJoinEra = "rows are written by the ai-dlc-" + "inflight-row hook"

// The dispatch guard, the In-Flight row, the roster poll, the ended teammate's record and the undelivered message, through the hook entry file and the
// built program with the rows the units attached. The recorded payloads hold no roster call and no failed
// message, so those two are built here from the fields the checks read.
func TestAgentJoinBuiltProgram(t *testing.T) {
	basetest.Beside(t)
	fp := newFrameProject(t, false, false)
	if err := os.Remove(filepath.Join(fp.tr.src, "internal", "hooks", "zz_join_attach.go")); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(fp.dir)
	if err != nil {
		t.Fatal(err)
	}
	w := base.World{Root: dir}
	put := func(path string, lines ...string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(b)
	}
	use := func(id, name string) string {
		return `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":{}}]}}`
	}
	recorded := frameRecorded(t)
	if first := fp.hookRun(recorded["payloads/SessionStart-startup"], nil, "SessionStart"); first.exit != 0 || fp.tr.builds() != 1 {
		t.Fatalf("the first SessionStart: %+v (builds %d)", first, fp.tr.builds())
	}
	transcript := filepath.Join(dir, "home", "s1.jsonl")
	ask := func(event string, fields map[string]any) string {
		t.Helper()
		fields["hook_event_name"], fields["transcript_path"], fields["cwd"], fields["session_id"] = event, transcript, dir, "s1"
		payload, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		r := fp.hookRun(payload, nil, event)
		if r.exit != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, stderr %q", event, r.exit, r.stderr)
		}
		return r.stdout
	}

	roster := map[string]any{"tool_name": "ListAgents", "tool_use_id": "L2", "tool_input": map[string]any{}}
	put(transcript, use("L1", "ListAgents"), use("L2", "ListAgents"))
	if out := ask("PreToolUse", roster); !strings.Contains(out, `"permissionDecision":"deny"`) || !strings.Contains(out, "back-to-back ListAgents") {
		t.Errorf("a second roster call: %q", out)
	}
	put(transcript, use("L1", "ListAgents"), use("B1", "Bash"), use("L2", "ListAgents"))
	if out := ask("PreToolUse", roster); out != "{}\n" {
		t.Errorf("a roster call after another tool: %q", out)
	}

	put(record.InflightSnapshotPath(w), "- sprint_id: 7")
	put(record.TranscriptSubagentPath(transcript, "a1"), `{"type":"assistant","message":{"model":"m","usage":{"input_tokens":60}}}`)
	if out := ask("SubagentStop", map[string]any{"agent_id": "a1", "last_assistant_message": "bye"}); out != "{}\n" {
		t.Errorf("a teammate that ended: %q", out)
	}
	if got := read(record.SpawnStoppedPath(w)); strings.Count(got, "\n") != 1 || !strings.Contains(got, `"sprint":7,"agent_id":"a1","model":"m"`) {
		t.Errorf("its line: %q", got)
	}
	if got := read(record.OutputPath(w, ".subagent-final/a1.txt")); got != "bye" {
		t.Errorf("its last message: %q", got)
	}

	// The nearest quiet case: a teammate whose own transcript is not there gets no line; its last message is kept.
	if out := ask("SubagentStop", map[string]any{"agent_id": "a2", "last_assistant_message": "done"}); out != "{}\n" {
		t.Errorf("a teammate with no transcript: %q", out)
	}
	if got := read(record.SpawnStoppedPath(w)); strings.Count(got, "\n") != 1 || strings.Contains(got, `"a2"`) {
		t.Errorf("a line for a teammate with no transcript: %q", got)
	}
	if got := read(record.OutputPath(w, ".subagent-final/a2.txt")); got != "done" {
		t.Errorf("the last message of a teammate with no transcript: %q", got)
	}

	for _, ok := range []bool{true, false} {
		out := ask("PostToolUse", map[string]any{"tool_name": "SendMessage", "tool_input": map[string]any{"to": "boss"},
			"tool_response": map[string]any{"success": ok, "message": "gone"}})
		if out != "{}\n" {
			t.Errorf("a message with success %v: %q", ok, out)
		}
		if got := read(record.HandoffLogPath(w)); (got == "") != ok || !ok && !strings.Contains(got, " -- ESCALATION_UNDELIVERED\n- Session: s1\n- Intended recipient: boss\n- Harness reported: gone\n") {
			t.Errorf("the flow log after success %v: %q", ok, got)
		}
	}
	// Dispatches: a refused one leaves no row, a corrected one goes out whole with its row, and one with nothing to
	// correct is not answered.
	put(filepath.Join(dir, "core", "skills", "ai-"+"dlc", "steps", "_gate-procedures.md"), agentJoinEra)
	put(filepath.Join(dir, ".claude", ".ai-dlc-version"), "1")
	put(filepath.Join(dir, ".claude", "settings.json"), `{"aiDlcModels":{"sonnet":"m-sonnet"},"aiDlcRoles":{"dev":{"model":"sonnet"},"adversary":{"model":"sonnet"}}}`)
	for _, role := range []string{"dev", "adversary"} {
		put(filepath.Join(dir, ".claude", "team-roles", role+".md"), "# "+role)
	}
	put(record.InflightSnapshotPath(w), "- sprint_id: 7", "", "## In-Flight Teammates", "| agent | role | deliverable | dispatched-at | status |", "|---|---|---|---|---|")
	call := func(id, role, more, model string) map[string]any {
		return map[string]any{"tool_name": "Agent", "tool_use_id": id, "tool_input": map[string]any{
			"prompt": "Read ./.claude/team-roles/" + role + ".md first.\nDeliverable: out/x.md" + more, "model": model, "keep": 1.5}}
	}
	if out := ask("PreToolUse", call("toolu_D1", "adversary", "\nshard: none (it is small)", "sonnet")); !strings.Contains(out, `"permissionDecision":"deny"`) {
		t.Errorf("an invented shard exception: %q", out)
	}
	if got := read(record.SpawnLedgerPath(w)); got != "" {
		t.Errorf("the ledger after a refused dispatch: %q", got)
	}
	if out := ask("PreToolUse", call("toolu_D2", "dev", "", "opus")); !strings.Contains(out, `"permissionDecision":"allow"`) ||
		!strings.Contains(out, `"model":"sonnet"`) || !strings.Contains(out, `"keep":1.5`) {
		t.Errorf("a dispatch on another model: %q", out)
	}
	if out := ask("PreToolUse", call("toolu_D3", "dev", "", "sonnet")); out != "{}\n" {
		t.Errorf("a dispatch with nothing to correct: %q", out)
	}
	if got := read(record.SpawnLedgerPath(w)); strings.Count(got, "\n") != 2 || strings.Count(got, `"tool_use_id":"toolu_D2"`) != 1 || strings.Count(got, `"tool_use_id":"toolu_D3"`) != 1 {
		t.Errorf("the ledger after two dispatches that run: %q", got)
	}

	// The In-Flight row: its writer asks the budget check, and exactly one row goes in. The lead is told nothing.
	before := read(record.InflightSnapshotPath(w))
	launched := call("toolu_D3", "dev", "", "sonnet")
	launched["tool_response"] = map[string]any{"status": "async_launched", "agentId": "a3"}
	if out := ask("PostToolUse", launched); out != "{}\n" {
		t.Errorf("a dispatch in the background: %q", out)
	}
	got := read(record.InflightSnapshotPath(w))
	if added, kept := strings.CutPrefix(got, before); !kept || !agentJoinRow.MatchString(added) {
		t.Errorf("the snapshot after its row: %q", got)
	}
	if out := ask("PostToolUse", map[string]any{"tool_name": "Agent", "tool_use_id": "toolu_D3", "tool_input": map[string]any{"prompt": "x"},
		"tool_response": map[string]any{"status": "error"}}); out != "{}\n" {
		t.Errorf("a dispatch that failed: %q", out)
	}

	if fp.tr.builds() != 1 {
		t.Errorf("the program was built %d times for one source", fp.tr.builds())
	}
}
