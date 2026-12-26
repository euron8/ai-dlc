package hooks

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

// The lines of a transcript as the harness writes them.
func agentTestUse(name string, ids ...string) string {
	var blocks []string
	for _, id := range ids {
		n := name
		if tool, rest, ok := strings.Cut(id, "="); ok {
			n, id = tool, rest
		}
		blocks = append(blocks, fmt.Sprintf(`{"type":"tool_use","id":%q,"name":%q,"input":{}}`, id, n))
	}
	return `{"type":"assistant","message":{"content":[` + strings.Join(blocks, ",") + `]}}`
}

func agentTestResult(id, content string, isError bool) string {
	return fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":%s,"is_error":%v}]}}`, id, content, isError)
}

func agentTestAttachment(kind string) string {
	return fmt.Sprintf(`{"type":"attachment","attachment":{"type":%q,"prompt":"x"}}`, kind)
}

func agentTestFile(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func agentTestPayload(t *testing.T, fields map[string]any) Payload {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func agentTestPoll(t *testing.T, w base.World, transcript, agent string) Answer {
	t.Helper()
	return agentPollRow(w, agentTestPayload(t, map[string]any{"hook_event_name": evPre, "tool_name": "ListAgents",
		"tool_use_id": "L2", "tool_input": map[string]any{}, "transcript_path": transcript, "agent_id": agent}))
}

func TestAgentRowsAreAttached(t *testing.T) {
	open := map[string]bool{}
	for _, r := range FrameUnattached() {
		open[r] = true
	}
	for _, r := range []string{"listagents-poll PreToolUse 1", "subagent-probe SubagentStop 1", "escalation-delivery PostToolUse 1"} {
		if open[r] {
			t.Errorf("%s has no function", r)
		}
	}
	// Not built: they stay without a function, so that no dispatch is let through by half a check.
	for _, r := range []string{"dispatch-guard PreToolUse 1", "dispatch-guard PreToolUse 2", "inflight-row PostToolUse 1", "inflight-row SubagentStop 1"} {
		if !open[r] {
			t.Errorf("%s has a function", r)
		}
	}
}

// agentTestBlanks is the call L2 with a blank after each colon.
const agentTestBlanks = `{"type": "assistant", "message": {"content": [{"type": "tool_use", "id": "L2", "name": "ListAgents"}]}}`

func TestAgentPollJudge(t *testing.T) {
	first := []string{agentTestUse("ListAgents", "L1"), agentTestResult("L1", `"roster"`, false)}
	own := agentTestUse("ListAgents", "L2")
	refused := `"PreToolUse:Bash hook error: no"`
	for _, k := range []struct {
		name        string
		repeat, own bool
		lines       []string
	}{
		{"two roster calls", true, true, append(first[:2:2], own)},
		{"a first roster call", false, true, []string{agentTestUse("Bash", "B0"), own}},
		{"nothing before it", false, true, []string{own}},
		{"a Bash call that failed", false, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestResult("B1", `"Exit code 1"`, true), own)},
		{"a Bash call a hook refused", true, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestResult("B1", refused, true), own)},
		{"a refusal in text blocks", true, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestResult("B1", `[{"type":"text","text":"PreToolUse: no"}]`, true), own)},
		{"a Bash call whose output opens like a refusal", false, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestResult("B1", refused, false), own)},
		{"a refusal named only later in the text", false, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestResult("B1", `"x PreToolUse:"`, true), own)},
		{"a roster call a hook refused", true, true, append(first[:2:2], agentTestUse("ListAgents", "L9"), agentTestResult("L9", refused, true), own)},
		{"a typed prompt", false, true, append(first[:2:2], `{"type":"user","message":{"content":"go on"}}`, own)},
		{"a typed prompt with half a character pair", false, true, append(first[:2:2], `{"type":"user","message":{"content":"hi \ud83d"}}`, own)},
		{"another call with half a character pair", false, true, append(first[:2:2], `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"B1","name":"Bash","input":{"command":"\ud83d"}}]}}`, own)},
		{"a notification in text blocks", false, true, append(first[:2:2], `{"type":"user","message":{"content":[{"type":"text","text":"n"}]}}`, own)},
		{"a user record with no content", true, true, append(first[:2:2], `{"type":"user","message":{}}`, `{"type":"user","message":{"content":null}}`, `{"type":"user","message":{"content":{"a":1}}}`, own)},
		{"a queued command", false, true, append(first[:2:2], agentTestAttachment("queued_command"), own)},
		{"a task status", false, true, append(first[:2:2], agentTestAttachment("task_status"), own)},
		{"what hooks leave behind", true, true, append(first[:2:2], agentTestAttachment("hook_success"), agentTestAttachment("hook_additional_context"), own)},
		{"a sibling before it", true, true, []string{agentTestUse("ListAgents", "L1", "L2")}},
		{"another tool's sibling before it", false, true, append(first[:2:2], agentTestUse("ListAgents", "Bash=B1", "L2"))},
		{"a message that ends with a roster call", true, true, []string{agentTestUse("Bash", "B1", "ListAgents=L1"), own}},
		{"a message that ends with another call", false, true, []string{agentTestUse("ListAgents", "L1", "Bash=B1"), own}},
		{"a sibling after it", false, true, []string{agentTestUse("Bash", "B1"), agentTestUse("ListAgents", "L2", "L3")}},
		{"a line that is not JSON", true, true, append(first[:2:2], `{"type":"us`, own)},
		{"a line with a NUL in it", true, true, append(first[:2:2], "{\"type\":\"us\x00er\"}", own)},
		{"its line not there, a roster call last", true, false, first},
		{"its line not there, a Bash call last", false, false, append(first[:2:2], agentTestUse("Bash", "B1"))},
		{"no lines", false, false, nil},
		{"its id in another kind of record only", true, true, append(first[:2:2], `{"type":"progress","data":{"id":"L2"}}`)},
		{"a longer id in another kind of record", true, false, append(first[:2:2], `{"type":"progress","data":{"id":"L22"}}`)},
		{"its id under another key", true, false, append(first[:2:2], `{"type":"progress","toolUseID":"L2"}`)},
		{"its id in another record, then a Bash call and its own line", true, true, append(first[:2:2], `{"type":"progress","data":{"id":"L2"}}`, agentTestUse("Bash", "B1"), own)},
		{"its id in a line that is not JSON, then a Bash call", true, true, append(first[:2:2], `{"id":"L2"`, agentTestUse("Bash", "B1"))},
		{"its id in a typed prompt's record", false, true, append(first[:2:2], `{"type":"user","id":"L2","message":{"content":"x"}}`)},
		{"its id in the input of a Bash call", false, true, append(first[:2:2], `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"B1","name":"Bash","input":{"id":"L2"}}]}}`)},
		{"its own line written with blanks, then a roster call and the id in another record", true, true, []string{agentTestUse("Bash", "B1"), agentTestBlanks, agentTestUse("ListAgents", "L1"), `{"type":"progress","data":{"id":"L2"}}`}},
		{"its own line written with blanks, then the id in another record", false, true, append(first[:2:2], agentTestUse("Bash", "B1"), agentTestBlanks, `{"type":"progress","data":{"id":"L2"}}`)},
		{"its own line written with blanks", true, true, append(first[:2:2], agentTestBlanks)},
	} {
		data := []byte(strings.Join(k.lines, "\n"))
		lines, _ := record.TranscriptParse(data, record.TranscriptOptions{})
		if repeat, own := agentPollJudge(lines, data, "L2"); repeat != k.repeat || own != k.own {
			t.Errorf("%s: repeat %v own %v, want %v %v", k.name, repeat, own, k.repeat, k.own)
		}
	}
}

func TestAgentPollRow(t *testing.T) {
	w, _ := basetest.World(t)
	lead := filepath.Join(w.Root, "s.jsonl")
	pair := []string{agentTestUse("ListAgents", "L1"), agentTestUse("ListAgents", "L2")}
	agentTestFile(t, lead, pair...)
	if a := agentTestPoll(t, w, lead, ""); a.Deny != agentPollReason || a.Message != "" {
		t.Errorf("the lead's second roster call: %+v", a)
	}
	// A teammate is judged on its own transcript, and with none it is not judged.
	if a := agentTestPoll(t, w, lead, "a1"); a.Deny != "" {
		t.Error("a teammate is judged on the lead's transcript")
	}
	agentTestFile(t, record.TranscriptSubagentPath(lead, "a1"), pair...)
	agentTestFile(t, lead, agentTestUse("Bash", "B1"), pair[1])
	if agentTestPoll(t, w, lead, "a1").Deny == "" || agentTestPoll(t, w, lead, "").Deny != "" {
		t.Error("the lead's transcript and the teammate's are exchanged")
	}
	agentTestFile(t, lead, pair...)
	for name, change := range map[string]map[string]any{
		"another tool": {"tool_name": "Bash"}, "no call id": {"tool_use_id": ""}, "no transcript": {"transcript_path": ""},
		"a transcript that is not there": {"transcript_path": lead + "x"}, "a directory": {"transcript_path": w.Root},
	} {
		m := map[string]any{"hook_event_name": evPre, "tool_name": "ListAgents", "tool_use_id": "L2", "transcript_path": lead}
		for k, v := range change {
			m[k] = v
		}
		if a := agentPollRow(w, agentTestPayload(t, m)); a.Deny != "" || a.Message != "" {
			t.Errorf("%s: %+v", name, a)
		}
	}
	// A number is its digits, and a text ends at its first line end: the lead's pair is 1 and 2, the teammates' L1 and L2.
	agentTestFile(t, lead, agentTestUse("ListAgents", "1"), agentTestUse("ListAgents", "2"))
	agentTestFile(t, record.TranscriptSubagentPath(lead, "7"), pair...)
	agentTestFile(t, record.TranscriptSubagentPath(lead, "true"), pair...)
	for _, k := range []struct {
		id, path, agent any
		deny            bool
	}{
		{"2", lead, "", true}, {2, lead, "", true}, {2, lead, nil, true}, {3, lead, "", false}, {true, lead, "", false}, {"2\n", lead, "", false},
		{"2", lead + "\n", "", true}, {"2", lead + "\n", "a1", true}, {"L2", lead + "\n", "a1", false}, {"2", 5, "", false},
		{"L2", lead, "a1", true}, {"L2", lead, "a1\n", true}, {"L2", lead, "a1\nx", true}, {"L2", lead, 7, true}, {"2", lead, 7, false}, {"L2", lead, true, true}, {"2", lead, false, true},
	} {
		p := agentTestPayload(t, map[string]any{"hook_event_name": evPre, "tool_name": "ListAgents", "tool_use_id": k.id, "transcript_path": k.path, "agent_id": k.agent})
		if a := agentPollRow(w, p); (a.Deny != "") != k.deny || a.Message != "" {
			t.Errorf("call id %v, transcript %q, teammate %v: %+v", k.id, k.path, k.agent, a)
		}
	}
}

// Only a call that would be refused waits for its own line, never past its limit or its deadline, and it is judged
// again when the line is there.
func TestAgentPollWait(t *testing.T) {
	w, c := basetest.World(t)
	path := filepath.Join(w.Root, "s.jsonl")
	roster, bash := agentTestUse("ListAgents", "L1"), agentTestUse("Bash", "B1")
	own := agentTestUse("ListAgents", "L2")
	slept, land := 0, 0
	var landing []string
	w.Sleep = func(d time.Duration) {
		if d != agentPollStep {
			t.Errorf("slept %v", d)
		}
		c.Advance(d)
		if slept++; slept == land {
			agentTestFile(t, path, landing...)
		}
	}
	for _, k := range []struct {
		name, setting string
		lines         []string
		land          int
		landing       []string
		left          time.Duration
		slept         int
		deny          bool
	}{
		{"would be allowed", "", []string{roster, bash}, 0, nil, 0, 0, false},
		{"never lands, by default", "", []string{roster}, 0, nil, 0, 5, false},
		{"never lands, two seconds", "2", []string{roster}, 0, nil, 0, 10, false},
		{"no wait", "0", []string{roster}, 0, nil, 0, 0, false},
		{"lands", "", []string{roster}, 2, []string{roster, own}, 0, 2, true},
		{"lands at the last step", "", []string{roster}, 5, []string{roster, own}, 0, 5, true},
		{"lands behind another call", "", []string{roster}, 3, []string{roster, bash, own}, 0, 3, false},
		{"another line lands, not its own", "", []string{roster}, 1, []string{roster, agentTestAttachment("hook_success")}, 0, 5, false},
		{"its id lands in another kind of record", "", []string{roster}, 1, []string{roster, `{"type":"progress","data":{"id":"L2"}}`}, 0, 1, true},
		{"the deadline comes first", "10", []string{roster}, 0, nil, 500 * time.Millisecond, 2, false},
		{"a step that ends on the deadline", "10", []string{roster}, 0, nil, 400 * time.Millisecond, 2, false},
	} {
		slept, land, landing = 0, k.land, k.landing
		c.SetEnv(agentPollWaitEnv, k.setting)
		agentTestFile(t, path, k.lines...)
		p := agentTestPayload(t, map[string]any{"hook_event_name": evPre, "tool_name": "ListAgents", "tool_use_id": "L2", "transcript_path": path})
		if k.left > 0 {
			p.Deadline = w.Now().Add(k.left)
		}
		if a := agentPollRow(w, p); (a.Deny != "") != k.deny || slept != k.slept {
			t.Errorf("%s: refused %v after %d sleeps, want %v after %d", k.name, a.Deny != "", slept, k.deny, k.slept)
		}
	}
}

func TestAgentPollSteps(t *testing.T) {
	for setting, want := range map[string]int{"": 5, "0": 0, "1": 5, "10": 50, "08": 40, "11": 5, "-1": 5, "x": 5, "2s": 5, " 2": 5, "+2": 5, "٣": 5, "99999999999999999999": 5} {
		if got := agentPollSteps(setting); got != want {
			t.Errorf("%q: %d steps, want %d", setting, got, want)
		}
	}
}

// A call that is on disk before the line that says a hook refused it does not end the wait: the roster call behind it
// is judged when its own line is there.
func TestAgentPollWaitsForARefusal(t *testing.T) {
	w, c := basetest.World(t)
	path := filepath.Join(w.Root, "s.jsonl")
	lines := []string{agentTestUse("ListAgents", "L1"), agentTestUse("Bash", "B1"), agentTestResult("B1", `"PreToolUse:Bash hook error: x"`, true), agentTestUse("ListAgents", "L2")}
	n := 1
	agentTestFile(t, path, lines[:n]...)
	w.Sleep = func(d time.Duration) {
		c.Advance(d)
		if n < len(lines) {
			n++
			agentTestFile(t, path, lines[:n]...)
		}
	}
	if a := agentTestPoll(t, w, path, ""); a.Deny == "" || n != len(lines) {
		t.Errorf("refused %v with %d of %d lines on disk", a.Deny != "", n, len(lines))
	}
}
