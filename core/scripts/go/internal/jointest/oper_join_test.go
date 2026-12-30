package jointest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// operJoinEdit is a recorded payload with these fields put in place of its own, as a lead's call.
func operJoinEdit(t *testing.T, recorded []byte, fields map[string]any) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal(recorded, &p); err != nil {
		t.Fatal(err)
	}
	delete(p, "agent_id")
	delete(p, "agent_type")
	for k, v := range fields {
		p[k] = v
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The six checks on what the operator is asked and says, through the hook entry file and the built program
// with the rows the units attached: for each check one call it acts on, and its nearest call that it lets by.
// What the two recording checks wrote is read back from the files.
func TestOperJoinBuiltProgram(t *testing.T) {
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
	put := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(b)
	}
	for _, name := range []string{"harness-origin", "pause-routing", "operator-standing-rulings", "sprint-status"} {
		b, err := os.ReadFile(filepath.Join(moduleRoot(t), "..", "..", "schemas", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		put(filepath.Join(dir, "core", "schemas", name+".json"), string(b), 0o644)
	}
	// The first osascript on the path is this one, so that nothing is shown on the machine's screen. It writes
	// nothing for a home that is not the test's own.
	shown := filepath.Join(dir, "shown")
	put(filepath.Join(fp.tr.gobin, "osascript"), "#!/bin/sh\n[ \"$HOME\" = '"+fp.home+"' ] && [ \"$TMPDIR\" = '"+fp.home+"' ] || exit 9\nfor a; do last=$a; done\nprintf '%s\\n' \"$last\" >> '"+shown+"'\n", 0o755)

	const (
		typed  = `{"type":"user","message":{"role":"user","content":"<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>"}}` + "\n"
		routed = `{"message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/p/steps/route.md"}}]}}` + "\n"
	)
	transcript := filepath.Join(dir, "s", "one.jsonl")
	put(record.SnapshotPath(w), "# Snapshot\n", 0o644)
	flag := func(up bool) {
		t.Helper()
		if up {
			put(record.HandoffPauseFlagPath(w), "", 0o644)
		} else if err := os.RemoveAll(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
	}

	own := []string{"TMPDIR=" + fp.home}
	recorded := frameRecorded(t)
	if first := fp.hookRun(recorded["payloads/SessionStart-startup"], own, "SessionStart"); first.exit != 0 || fp.tr.builds() != 1 {
		t.Fatalf("the first SessionStart: %+v (builds %d)", first, fp.tr.builds())
	}
	type answer struct {
		H struct {
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
			Context  string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
		Terminal string `json:"terminalSequence"`
		Message  string `json:"systemMessage"`
	}
	call := func(name, event, payload string, fields map[string]any) (a answer) {
		t.Helper()
		if recorded[payload] == nil {
			t.Fatalf("%s: no payload %s", name, payload)
		}
		fields["cwd"], fields["transcript_path"] = dir, transcript
		r := fp.hookRun(operJoinEdit(t, recorded[payload], fields), own, event)
		if r.exit != 0 || r.stderr != "" {
			t.Errorf("%s: exit %d, standard error %q", name, r.exit, r.stderr)
		}
		if err := json.Unmarshal([]byte(r.stdout), &a); err != nil {
			t.Errorf("%s: %q: %v", name, r.stdout, err)
		}
		return a
	}
	refused := func(name string, a answer, text string) {
		t.Helper()
		if a.H.Decision != "deny" || !strings.Contains(a.H.Reason, text) {
			t.Errorf("%s: no refusal naming %q: %+v", name, text, a)
		}
	}
	passed := func(name string, a answer) {
		t.Helper()
		if a != (answer{}) {
			t.Errorf("%s: a call that passes was answered %+v", name, a)
		}
	}

	put(transcript, typed+routed, 0o644)

	// ask-shape
	refused("a question with no badge", call("a question with no badge", "PreToolUse", "built/PreToolUse-AskUserQuestion-no-badge", map[string]any{}), "(Recommended)")
	passed("a question with its badge", call("a question with its badge", "PreToolUse", "built/PreToolUse-AskUserQuestion", map[string]any{}))

	// answer-capture
	answered := func(name, text string) answer {
		t.Helper()
		return call(name, "PostToolUse", "built/PostToolUse-AskUserQuestion", map[string]any{"tool_response": map[string]any{"answers": map[string]any{"Which one?": text}}})
	}
	const words = "Zwei Wörter\n## no heading\n```\nend"
	passed("an answer", answered("an answer", words))
	if got := record.DecHistParse([]byte(get(record.HistoryAnswersPath(w))), nil, true).Entries; len(got) != 1 || got[0].Malformed || got[0].Body != words {
		t.Errorf("the history of answers reads back as %+v", got)
	}
	if _, err := os.Stat(record.HandoffPauseFlagPath(w)); err == nil {
		t.Error("an answer that asks for no handoff paused the pipeline")
	}
	if a := answered("an answer that asks for a handoff", "handoff"); a.H.Context == "" || a.H.Decision != "" {
		t.Errorf("a handoff gave the lead no routing text: %+v", a)
	}
	if _, err := os.Stat(record.HandoffPauseFlagPath(w)); err != nil {
		t.Errorf("a handoff asked for as an answer did not pause: %v", err)
	}

	// acknowledge: the write is to docs, where the lead may write; to product code another check refuses it
	write := func(name string) answer {
		t.Helper()
		return call(name, "PreToolUse", "built/PreToolUse-Write", map[string]any{"tool_input": map[string]any{"file_path": filepath.Join(dir, "docs", "a.txt"), "content": "x"}})
	}
	flag(true)
	refused("a task while paused", call("a task while paused", "PreToolUse", "built/PreToolUse-Write",
		map[string]any{"tool_name": "TaskCreate", "tool_input": map[string]any{"subject": "x"}}), "has not been acknowledged")
	passed("a write outside the state directory while paused", write("a write outside the state directory while paused"))
	flag(false)
	put(transcript, typed, 0o644)
	refused("a write before the router was read", write("a write before the router was read"), "has not read the router")
	put(transcript, typed+routed, 0o644)
	passed("a write after the router was read", write("a write after the router was read"))

	// pause
	prompt := func(name, text string) answer {
		t.Helper()
		return call(name, "UserPromptSubmit", "payloads/UserPromptSubmit", map[string]any{"prompt": text})
	}
	if a := prompt("a typed prompt", words); a.H.Context == "" || a.Message != "" {
		t.Errorf("a typed prompt gave the lead no routing text: %+v", a)
	}
	if _, err := os.Stat(record.HandoffPauseFlagPath(w)); err != nil {
		t.Errorf("a typed prompt did not pause: %v", err)
	}
	flag(false)
	var origin struct {
		Prefixes []string `json:"prefixes"`
	}
	if err := json.Unmarshal([]byte(get(filepath.Join(dir, "core", "schemas", "harness-origin.json"))), &origin); err != nil || len(origin.Prefixes) == 0 || origin.Prefixes[0] == "" {
		t.Fatalf("no prefix in the harness-origin declaration: %v", err)
	}
	passed("a prompt the harness raised", prompt("a prompt the harness raised", origin.Prefixes[0]+" x"))
	if _, err := os.Stat(record.HandoffPauseFlagPath(w)); err == nil {
		t.Error("a prompt the harness raised paused the pipeline")
	}
	if got := record.DecHistParse([]byte(get(record.HistoryRequestsPath(w))), nil, false).Entries; len(got) != 1 || got[0].Malformed || got[0].Body != words {
		t.Errorf("the history of requests reads back as %+v", got)
	}

	// notify
	notice := func(name string) answer {
		t.Helper()
		return call(name, "Notification", "built/Notification-idle_prompt", map[string]any{"message": "-e waiting"})
	}
	put(record.LeasePath(w), fmt.Sprintf("%d 42", time.Now().Unix()+600), 0o644)
	passed("idle on a live beat", notice("idle on a live beat"))
	if err := os.Remove(record.LeasePath(w)); err != nil {
		t.Fatal(err)
	}
	if a := notice("idle with no beat"); a != (answer{Terminal: "\a"}) {
		t.Errorf("idle with no beat: %+v", a)
	}
	if got := get(shown); got != "-e waiting\n" {
		t.Errorf("shown on the desktop: %q", got)
	}

	// standing-rulings: the record is made last, so that no question above meets it
	put(record.SprintViewPath(dir, record.SprintImplementation), "sprint: 7\nstatus: in_progress\n", 0o644)
	var g struct {
		Record  string `json:"record_path"`
		Answers string `json:"answers_history_path"`
		Marker  struct {
			Prefix string   `json:"prefix"`
			Class  string   `json:"class_prefix"`
			Names  []string `json:"classes"`
		} `json:"proposal_marker"`
	}
	if err := json.Unmarshal([]byte(get(filepath.Join(dir, "core", "schemas", "operator-standing-rulings.json"))), &g); err != nil || len(g.Marker.Names) == 0 {
		t.Fatalf("the standing-rulings declaration: %v", err)
	}
	put(record.HistoryAnswersPath(w), record.HistoryAnswersHeader+record.DecHistFormat(record.DecHistEntry{
		Heading: "2030-01-02T03:04:05Z -- AskUserQuestion",
		Before:  []string{"- Question (lead-authored, NOT covered by the hash): " + g.Marker.Prefix + "Deploy window" + g.Marker.Class + g.Marker.Names[0]},
		Body:    "Use the short one."}), 0o644)
	line := strings.Count(strings.SplitN(get(record.HistoryAnswersPath(w)), "## 2030", 2)[0], "\n") + 1
	put(filepath.Join(dir, filepath.FromSlash(g.Record)), fmt.Sprintf("# Rulings\n\n### SR-1\n- match: Deploy window\n- ruling: Use the short one.\n- source: %s:%d\n- scope: both\n- status: active\n- expires: S7\n", g.Answers, line), 0o644)
	ask := func(name, text string) answer {
		t.Helper()
		return call(name, "PreToolUse", "built/PreToolUse-AskUserQuestion", map[string]any{"tool_input": map[string]any{"questions": []any{map[string]any{
			"question": text, "header": "Deploy window", "multiSelect": false,
			"options": []any{map[string]any{"label": "a (Recommended)", "description": "x"}, map[string]any{"label": "b", "description": "x"}}}}}})
	}
	refused("a question already ruled on", ask("a question already ruled on", "Which window (made/a.md:12)?"), "SR-1")
	passed("the same question with the row's escape", ask("the same question with the row's escape", "Which window (made/a.md:12)? not SR-1: the window moved"))

	if fp.tr.builds() != 1 {
		t.Errorf("the program was built %d times for one source", fp.tr.builds())
	}
}
