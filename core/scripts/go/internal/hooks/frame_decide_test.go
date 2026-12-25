package hooks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

func frameChecksOf(sel []frameSel) []string {
	var out []string
	for _, s := range sel {
		out = append(out, s.Row.Check)
	}
	return out
}

func frameReadPayload(t *testing.T, dir, name string) Payload {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", dir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(b)
	if err != nil {
		t.Fatalf("%s/%s: %v", dir, name, err)
	}
	return p
}

// A row runs for the names it is registered on and for no other; a name is matched whole.
func TestFrameMatches(t *testing.T) {
	for _, c := range []struct {
		match, name string
		want        bool
	}{
		{"", "anything", true},
		{"", "", true},
		{"*", "Bash", true},
		{"*", "", true},
		{"Edit|Write|MultiEdit", "Edit", true},
		{"Edit|Write|MultiEdit", "MultiEdit", true},
		{"Edit|Write|MultiEdit", "NotebookEdit", false}, // the nearest miss: a name that only contains one
		{"Edit|Write|MultiEdit", "Edi", false},
		{"Write", "TodoWrite", false},
		{"Bash", "BashOutput", false},
		{matchAdvisor, "mcp__github__merge_pull_request", true},
		{matchAdvisor, "mcp__another_server__merge_pull_request", true},
		{matchAdvisor, "mcp__github__merge_pull_request_now", false},
		{matchAdvisor, "mcp__github__create_pull_request", false},
		{matchAdvisor, "NotebookEdit", true},
		{"compact", "compact", true},
		{"compact", "startup", false},
		{matchCompact, "manual", true},
		{matchCompact, "", false},
	} {
		got, err := frameMatches(c.match, c.name)
		if err != nil || got != c.want {
			t.Errorf("frameMatches(%q, %q) = %v, %v; want %v", c.match, c.name, got, err, c.want)
		}
	}
	if _, err := frameMatches("a(", "a"); err == nil {
		t.Error("a matcher that is no pattern must be an error, not a miss")
	}
	// Every row's own matcher compiles, and takes every name it was written for.
	n := 0
	for _, r := range frameTable {
		if r.Match == "" || r.Match == "*" {
			continue
		}
		for _, name := range strings.Split(r.Match, "|") {
			if strings.ContainsAny(name, ".*") {
				continue // the one pattern among them; its names are tried above
			}
			n++
			if ok, err := frameMatches(r.Match, name); err != nil || !ok {
				t.Errorf("%s on %s: its matcher does not take %q (%v)", r.Check, r.Event, name, err)
			}
		}
	}
	if n < 40 {
		t.Fatalf("only %d written names were tried: the table was not read", n)
	}
	// A broken matcher is a row that could not run, never a row that is skipped.
	sel := frameSelect([]Row{{Check: "x", Event: evPre, Match: "a(", Phase: 1}}, evPre, "Bash", 1)
	if len(sel) != 1 || sel[0].Broken == "" {
		t.Errorf("a broken matcher: %+v", sel)
	}
}

// The rows chosen for the recorded payloads, and for the built ones where no recording reaches the matcher.
func TestFrameSelectOnPayloads(t *testing.T) {
	for _, c := range []struct {
		dir, file string
		phase     int
		want      []string
	}{
		{"payloads", "PreToolUse-Bash", 1, []string{"foreground-budget", "commit-inflight-guard", "advisor-gate", "recover-gate"}},
		{"payloads", "PreToolUse-Bash", 2, []string{"advisor-gate", "recover-gate"}},
		{"payloads", "PreToolUse-Read", 1, []string{"recover-gate"}},
		{"payloads", "PreToolUse-Agent", 1, []string{"dispatch-guard", "acknowledge", "recover-gate"}},
		{"payloads", "PreToolUse-Agent", 2, []string{"dispatch-guard", "recover-gate"}},
		{"built", "PreToolUse-Write", 1, []string{"core-guard", "gate-remediation-guard", "snapshot-edit-deny", "artifact-path-guard", "advisor-gate", "acknowledge", "recover-gate"}},
		{"built", "PreToolUse-NotebookEdit", 1, []string{"snapshot-edit-deny", "advisor-gate", "acknowledge", "recover-gate"}},
		{"built", "PreToolUse-merge", 1, []string{"advisor-gate", "recover-gate"}},
		{"payloads", "PostToolUse-Bash", 1, []string{"artifact-path-guard"}},
		{"payloads", "PostToolUse-Agent", 1, []string{"inflight-row"}},
		{"payloads", "PostToolUse-Read", 1, []string{"handoff-entry"}},
		{"payloads", "UserPromptSubmit", 1, []string{"pause"}},
		{"payloads", "Stop-first", 1, []string{"continue", "driver-signal", "context-sensor"}},
		{"payloads", "SubagentStop-general-purpose", 1, []string{"subagent-probe", "inflight-row"}},
		{"payloads", "PostToolBatch", 1, []string{"context-sensor"}},
		{"payloads", "PreCompact-manual", 1, []string{"precompact"}},
		{"built", "PreCompact-auto", 1, []string{"precompact"}},
		{"payloads", "SessionStart-compact", 1, []string{"recover", "rules-floor"}},
		{"payloads", "SessionStart-startup", 1, []string{"rules-floor"}},
		{"payloads", "SessionStart-resume", 1, []string{"rules-floor"}},
		{"payloads", "PostCompact-manual", 1, []string{"postcompact"}},
		{"built", "Notification-permission_prompt", 1, []string{"notify"}},
	} {
		p := frameReadPayload(t, c.dir, c.file)
		got := frameChecksOf(frameSelect(frameTable, p.Event, p.MatchField, c.phase))
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s phase %d: rows %v, want %v", c.file, c.phase, got, c.want)
		}
	}
	// No row of one event is chosen for another.
	if got := frameSelect(frameTable, evStop, "Bash", 1); len(got) != 3 {
		t.Errorf("Stop with a tool's name as match field: %v", frameChecksOf(got))
	}
	if got := frameSelect(frameTable, "NoSuchEvent", "Bash", 1); len(got) != 0 {
		t.Errorf("an unknown event chose rows: %v", frameChecksOf(got))
	}
}

func TestFrameParseAndEvent(t *testing.T) {
	for _, bad := range []string{"", "  \n", "not json", "[1]", "null", `"x"`, `{"a":`} {
		if _, err := frameParse([]byte(bad)); err == nil {
			t.Errorf("frameParse(%q) gave no error", bad)
		}
	}
	p, err := frameParse([]byte(`{"hook_event_name":"Stop","stop_hook_active":true,"custom_instructions":null,"tool_input":null,"session_id":7}`))
	if err != nil || p.Event != evStop || !p.StopHookActive || p.SessionID != "" || p.ToolInput != nil {
		t.Errorf("a payload with a null and a wrongly typed field: %+v, %v", p, err)
	}
	rec := frameReadPayload(t, "payloads", "Stop-active")
	if !rec.StopHookActive || rec.SessionID == "" || rec.TranscriptPath == "" || rec.Cwd == "" {
		t.Errorf("the recorded already-blocked stop: %+v", rec)
	}
	if first := frameReadPayload(t, "payloads", "Stop-first"); first.StopHookActive {
		t.Error("the recorded first stop reads as already blocked")
	}
	pre := frameReadPayload(t, "payloads", "PreToolUse-Bash")
	if pre.ToolName != "Bash" || pre.MatchField != "Bash" || len(pre.ToolInput) == 0 || pre.ToolUseID == "" || pre.PermissionMode == "" {
		t.Errorf("the recorded tool call: %+v", pre)
	}
	sub := frameReadPayload(t, "payloads", "SubagentStop-general-purpose")
	if sub.AgentID == "" || sub.AgentType != "general-purpose" {
		t.Errorf("the recorded subagent stop: %+v", sub)
	}
	if pc := frameReadPayload(t, "payloads", "PostCompact-manual"); pc.CompactSummary == "" || pc.Trigger != "manual" {
		t.Errorf("the recorded PostCompact: %+v", pc)
	}

	known := base.FrameIsEvent
	boom := errors.New("boom")
	for _, c := range []struct {
		label, payload string
		perr           error
		arg            string
		event          string
		ok             bool
		exit           int // when not ok
		note           bool
	}{
		{"payload and argument agree", evStop, nil, evStop, evStop, true, 0, false},
		{"no argument", evPre, nil, "", evPre, true, 0, false},
		{"they differ: the payload wins and says so", evStop, nil, evPre, evStop, true, 0, true},
		{"unreadable on PreToolUse", "", boom, evPre, evPre, false, 2, false},
		{"unreadable on Stop", "", boom, evStop, evStop, false, 1, false},
		{"unreadable on SessionStart", "", boom, evStart, evStart, false, 1, false},
		{"unreadable on PreCompact", "", boom, evPreC, evPreC, false, 1, false},
		{"unreadable with no argument", "", boom, "", "", false, 2, false},
		{"unreadable with an argument that is no event", "", boom, "Bogus", "Bogus", false, 2, false},
		{"readable, no event name, PreToolUse", "", nil, evPre, evPre, false, 2, false},
		{"readable, no event name, Stop", "", nil, evStop, evStop, false, 1, false},
		{"readable, an event we are not registered on", "TaskCompleted", nil, evPost, evPost, false, 1, false},
		{"readable, no event name, no argument", "", nil, "", "", false, 2, false},
	} {
		ev, ok, why, note := frameEvent(c.payload, c.perr, c.arg, known)
		if ev != c.event || ok != c.ok || (note != "") != c.note || (!ok && why == "") {
			t.Errorf("%s: frameEvent = %q, %v, %q, %q", c.label, ev, ok, why, note)
		}
		if !ok {
			if got := frameFailExit(ev, known); got != c.exit {
				t.Errorf("%s: exit %d, want %d", c.label, got, c.exit)
			}
		}
	}
	// The frame's own failure never exits 2 where that would block what no check denied.
	for _, e := range base.FrameEvents {
		want := 1
		if e == evPre {
			want = 2
		}
		if got := frameFailExit(e, known); got != want {
			t.Errorf("frameFailExit(%s) = %d, want %d", e, got, want)
		}
	}
}

func TestFrameWithInput(t *testing.T) {
	p, _ := frameParse([]byte(`{"hook_event_name":"PreToolUse","tool_name":"Agent","tool_input":{"a":1,"b":2}}`))
	q, err := frameWithInput(p, json.RawMessage(`{"a":9}`))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	json.Unmarshal(q.Raw, &m)
	if string(q.ToolInput) != `{"a":9}` || string(m["tool_input"]) != `{"a":9}` || string(m["tool_name"]) != `"Agent"` {
		t.Errorf("the rewritten payload: input %s raw %s", q.ToolInput, q.Raw)
	}
	if string(p.ToolInput) != `{"a":1,"b":2}` {
		t.Errorf("the payload as sent was changed: %s", p.ToolInput)
	}
	if _, err := frameWithInput(p, json.RawMessage(`{"a":`)); err == nil {
		t.Error("a rewrite that is not JSON was taken")
	}
}

func rowOf(check, event string, phase int) Row {
	for _, r := range frameTable {
		if r.Check == check && r.Event == event && r.Phase == phase {
			return r
		}
	}
	panic("no row " + check + " " + event)
}

func frameObjectOf(t *testing.T, out []byte) map[string]any {
	t.Helper()
	if strings.Count(strings.TrimSpace(string(out)), "\n") != 0 {
		t.Fatalf("more than one line on standard output: %q", out)
	}
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(out)))
	if err := dec.Decode(&m); err != nil {
		t.Fatalf("standard output is not one JSON object: %q: %v", out, err)
	}
	if dec.More() {
		t.Fatalf("text after the object: %q", out)
	}
	return m
}

func frameSpecificOf(m map[string]any) map[string]any {
	s, _ := m["hookSpecificOutput"].(map[string]any)
	return s
}

// Deny beats allow beats none; a deny is never lost, never beside a rewrite; every reason is kept in order.
func TestFrameCombinePreToolUse(t *testing.T) {
	core, snap, disp2, adv2 := rowOf("core-guard", evPre, 1), rowOf("snapshot-edit-deny", evPre, 1), rowOf("dispatch-guard", evPre, 2), rowOf("advisor-gate", evPre, 2)

	t.Run("one deny among allows and context", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: core, Answer: Answer{Allow: "fine by core", Context: "ctx one"}})
		tot.add(frameResult{Row: snap, Answer: Answer{Deny: "snapshot is read-only", Context: "ctx two", Message: "msg"}})
		tot.add(frameResult{Row: disp2, Answer: Answer{Allow: "ok", Rewrite: json.RawMessage(`{"x":1}`)}})
		out, _ := frameRender(tot)
		m := frameObjectOf(t, out)
		s := frameSpecificOf(m)
		if s["permissionDecision"] != "deny" || s["permissionDecisionReason"] != "snapshot is read-only" {
			t.Errorf("the deny was lost or beaten: %s", out)
		}
		if _, has := s["updatedInput"]; has {
			t.Errorf("a rewrite went out beside a deny: %s", out)
		}
		if s["additionalContext"] != "ctx one\n\nctx two" || m["systemMessage"] != "msg" || s["hookEventName"] != evPre {
			t.Errorf("context or message lost beside the deny: %s", out)
		}
	})
	t.Run("two denies, both reasons in order", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: core, Answer: Answer{Deny: "first"}})
		tot.add(frameResult{Row: snap, Answer: Answer{Deny: "second"}})
		out, _ := frameRender(tot)
		if got := frameSpecificOf(frameObjectOf(t, out))["permissionDecisionReason"]; got != "first\n\nsecond" {
			t.Errorf("reasons: %q", got)
		}
	})
	t.Run("allow with no deny, reasons joined", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: core, Answer: Answer{Allow: "a"}})
		tot.add(frameResult{Row: snap, Answer: Answer{}})
		tot.add(frameResult{Row: disp2, Answer: Answer{Allow: "b", Rewrite: json.RawMessage(`{"x":1}`)}})
		out, _ := frameRender(tot)
		s := frameSpecificOf(frameObjectOf(t, out))
		if s["permissionDecision"] != "allow" || s["permissionDecisionReason"] != "a\n\nb" {
			t.Errorf("the allow: %s", out)
		}
		if in, _ := json.Marshal(s["updatedInput"]); string(in) != `{"x":1}` {
			t.Errorf("the rewrite beside an allow: %s", out)
		}
	})
	t.Run("a rewrite alone is no allow", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: adv2, Answer: Answer{Rewrite: json.RawMessage(`{"y":2}`)}})
		out, _ := frameRender(tot)
		s := frameSpecificOf(frameObjectOf(t, out))
		if _, has := s["permissionDecision"]; has || s["updatedInput"] == nil {
			t.Errorf("a rewrite with no decision: %s", out)
		}
	})
	t.Run("a later rewrite replaces the earlier whole", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: disp2, Answer: Answer{Rewrite: json.RawMessage(`{"x":1,"keep":true}`)}})
		tot.add(frameResult{Row: adv2, Answer: Answer{Rewrite: json.RawMessage(`{"x":2}`)}})
		if string(tot.Rewrite) != `{"x":2}` {
			t.Errorf("rewrites were merged: %s", tot.Rewrite)
		}
	})
	t.Run("a rewrite in phase 1 is not used", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: core, Answer: Answer{Rewrite: json.RawMessage(`{"x":1}`)}})
		if len(tot.Rewrite) != 0 || len(tot.Message) != 1 {
			t.Errorf("phase-1 rewrite: %+v", tot)
		}
	})
	t.Run("a rewrite that is not JSON is a row that could not run", func(t *testing.T) {
		tot := frameTotal{Event: evPre}
		tot.add(frameResult{Row: adv2, Answer: Answer{Rewrite: json.RawMessage(`{"x":`)}})
		if !tot.denied() || !strings.Contains(tot.Deny[0], "advisor-gate could not run") {
			t.Errorf("a broken rewrite: %+v", tot)
		}
	})
	t.Run("nothing to say is the empty object", func(t *testing.T) {
		out, errb := frameRender(frameTotal{Event: evPre})
		if strings.TrimSpace(string(out)) != "{}" || errb != nil {
			t.Errorf("no answer: %q", out)
		}
	})
}

// A row that could not run: a deny for a CanDeny row, a message for any other, and on an already-blocked
// stop a message for both. A deny the check itself decides is never let through.
func TestFrameCombineCouldNotRun(t *testing.T) {
	cont, sensor := rowOf("continue", evStop, 1), rowOf("context-sensor", evStop, 1)
	for _, c := range []struct {
		label      string
		event      string
		stopActive bool
		res        frameResult
		deny       bool
	}{
		{"a CanDeny row's panic on PreToolUse denies", evPre, false, frameResult{Row: rowOf("core-guard", evPre, 1), Failed: "nil map"}, true},
		{"a CanDeny row out of time on PreToolUse denies", evPre, false, frameResult{Row: rowOf("recover-gate", evPre, 2), Failed: frameTimeUp}, true},
		{"continue's panic on a first stop denies", evStop, false, frameResult{Row: cont, Failed: "boom"}, true},
		{"continue's panic on an already-blocked stop is let through", evStop, true, frameResult{Row: cont, Failed: "boom"}, false},
		{"continue's own deny on an already-blocked stop still denies", evStop, true, frameResult{Row: cont, Answer: Answer{Deny: "work remains"}}, true},
		{"a row that cannot deny: its panic is a message", evStop, false, frameResult{Row: sensor, Failed: "boom"}, false},
		{"the same on PostToolUse", evPost, false, frameResult{Row: rowOf("content-seal", evPost, 1), Failed: "boom"}, false},
	} {
		tot := frameTotal{Event: c.event, StopActive: c.stopActive}
		tot.add(c.res)
		if tot.denied() != c.deny {
			t.Errorf("%s: denied %v, want %v (%+v)", c.label, tot.denied(), c.deny, tot)
		}
		if c.res.Failed != "" {
			all := strings.Join(append(append([]string{}, tot.Deny...), tot.Message...), "|")
			if !strings.Contains(all, c.res.Row.Check+" could not run: "+c.res.Failed) {
				t.Errorf("%s: the failure is not named: %q", c.label, all)
			}
		}
	}
}

// What each event may carry, and that it carries its own name.
func TestFrameRenderPerEvent(t *testing.T) {
	full := func(event string) frameTotal {
		tot := frameTotal{Event: event}
		r := Row{Check: "x", Event: event, Phase: 1}
		tot.add(frameResult{Row: r, Answer: Answer{Context: "ctx", Message: "msg", Feedback: "fb", Terminal: "\a", Deny: "no"}})
		return tot
	}
	allowed := map[string][]string{
		evPre:    {"hookSpecificOutput", "systemMessage", "terminalSequence"},
		evPost:   {"decision", "reason", "hookSpecificOutput", "systemMessage", "terminalSequence"},
		evPrompt: {"hookSpecificOutput", "systemMessage", "terminalSequence"},
		evStop:   {"decision", "reason", "suppressOutput", "hookSpecificOutput", "systemMessage", "terminalSequence"},
		evSub:    {"decision", "reason", "hookSpecificOutput", "systemMessage", "terminalSequence"},
		evBatch:  {"hookSpecificOutput", "systemMessage", "terminalSequence"},
		evStart:  {"hookSpecificOutput", "systemMessage", "terminalSequence"},
		evNotify: {"systemMessage", "terminalSequence"},
	}
	for event, want := range allowed {
		out, errb := frameRender(full(event), "note from launch")
		if errb != nil {
			t.Errorf("%s: standard error used: %q", event, errb)
		}
		m := frameObjectOf(t, out)
		var got []string
		for k := range m {
			got = append(got, k)
		}
		sort.Strings(got)
		sort.Strings(want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: fields %v, want %v", event, got, want)
		}
		if s := frameSpecificOf(m); s != nil && s["hookEventName"] != event {
			t.Errorf("%s: the object names event %v", event, s["hookEventName"])
		}
		if msg, _ := m["systemMessage"].(string); !strings.HasPrefix(msg, "note from launch\n\n") {
			t.Errorf("%s: the note is not ahead of the rows' messages: %q", event, msg)
		}
		if m["terminalSequence"] != "\a" {
			t.Errorf("%s: terminalSequence %q", event, m["terminalSequence"])
		}
	}
	// PostToolUse: feedback is decision block with the feedback as reason, beside context and message.
	m := frameObjectOf(t, first(frameRender(full(evPost))))
	if m["decision"] != "block" || m["reason"] != "fb" || frameSpecificOf(m)["additionalContext"] != "ctx" || !strings.Contains(m["systemMessage"].(string), "msg") {
		t.Errorf("PostToolUse feedback: %v", m)
	}
	// ...and a deny there is not a decision: it is told to the operator.
	if !strings.Contains(m["systemMessage"].(string), "x answered a deny, which PostToolUse cannot take: no") {
		t.Errorf("a deny on PostToolUse: %v", m["systemMessage"])
	}
	// No feedback, no decision.
	tot := frameTotal{Event: evPost}
	tot.add(frameResult{Row: Row{Check: "x", Event: evPost, Phase: 1}, Answer: Answer{Context: "ctx"}})
	if m := frameObjectOf(t, first(frameRender(tot))); m["decision"] != nil {
		t.Errorf("PostToolUse with no feedback: %v", m)
	}
	// Feedback on any other event is a message and blocks nothing.
	for _, event := range []string{evSub, evStop, evPrompt, evBatch, evStart} {
		tot := frameTotal{Event: event}
		tot.add(frameResult{Row: Row{Check: "x", Event: event, Phase: 1}, Answer: Answer{Feedback: "fb"}})
		m := frameObjectOf(t, first(frameRender(tot)))
		if m["decision"] != nil || m["systemMessage"] != "fb" {
			t.Errorf("%s: feedback outside PostToolUse: %v", event, m)
		}
	}
	// Stop: block with the reason, output suppressed; SubagentStop: block, not suppressed.
	m = frameObjectOf(t, first(frameRender(full(evStop))))
	if m["decision"] != "block" || m["reason"] != "no" || m["suppressOutput"] != true {
		t.Errorf("Stop deny: %v", m)
	}
	m = frameObjectOf(t, first(frameRender(full(evSub))))
	if m["decision"] != "block" || m["suppressOutput"] != nil {
		t.Errorf("SubagentStop deny: %v", m)
	}
	// The compaction events take plain text, and nothing at all when there is nothing to say.
	out, errb := frameRender(full(evPreC), "note")
	if string(out) != "ctx\n" || !strings.Contains(string(errb), "note") || !strings.Contains(string(errb), "msg") {
		t.Errorf("PreCompact: out %q err %q", out, errb)
	}
	if out, errb := frameRender(frameTotal{Event: evPreC}); out != nil || errb != nil {
		t.Errorf("PreCompact with nothing to say printed %q %q", out, errb)
	}
	tot = frameTotal{Event: evPreC}
	tot.add(frameResult{Row: Row{Check: "x", Event: evPreC, Phase: 1}, Answer: Answer{Message: "only a message"}})
	// Observed: an object printed here became the compaction's instructions. A message alone prints nothing
	// on standard output.
	if out, errb := frameRender(tot); out != nil || string(errb) != "only a message\n" {
		t.Errorf("PreCompact with a message and no context: out %q err %q", out, errb)
	}
	out, _ = frameRender(full(evPostC), "note")
	if !strings.HasPrefix(string(out), "note\n") || strings.HasPrefix(strings.TrimSpace(string(out)), "{") {
		t.Errorf("PostCompact: %q", out)
	}
	if out, _ := frameRender(frameTotal{Event: evPostC}); out != nil {
		t.Errorf("PostCompact with nothing to say printed %q", out)
	}
}

func first(a, _ []byte) []byte { return a }

// The joined context's cap: quiet at the cap, a message one character over; ContextLeft counts the join.
func TestFrameContextCap(t *testing.T) {
	r1, r2 := Row{Check: "recover", Event: evStart, Phase: 1}, Row{Check: "rules-floor", Event: evStart, Phase: 1}
	tot := frameTotal{Event: evStart}
	if tot.contextLeft() != FrameContextCap {
		t.Errorf("an empty total leaves %d", tot.contextLeft())
	}
	tot.add(frameResult{Row: r1, Answer: Answer{Context: strings.Repeat("a", 6000)}})
	if got := tot.contextLeft(); got != FrameContextCap-6000-2 {
		t.Errorf("after 6000 characters: %d left", got)
	}
	at := tot
	at.add(frameResult{Row: r2, Answer: Answer{Context: strings.Repeat("é", tot.contextLeft())}})
	if at.contextSize() != FrameContextCap || len(at.messages()) != 0 || at.contextLeft() != 0 {
		t.Errorf("exactly at the cap: size %d, messages %v", at.contextSize(), at.messages())
	}
	over := tot
	over.add(frameResult{Row: r2, Answer: Answer{Context: strings.Repeat("b", tot.contextLeft()+1)}})
	msgs := over.messages()
	if over.contextSize() != FrameContextCap+1 || len(msgs) != 1 || !strings.Contains(msgs[0], "10001 characters") || !strings.Contains(msgs[0], "recover, rules-floor") {
		t.Errorf("one over the cap: size %d, messages %v", over.contextSize(), msgs)
	}
	// The frame never cuts.
	out, _ := frameRender(over)
	if got := frameSpecificOf(frameObjectOf(t, out))["additionalContext"].(string); len(got) != FrameContextCap+1 {
		t.Errorf("the context was cut to %d", len(got))
	}
}

// frameUncovered names each event whose rows may wait longer than its limit less the frame's margin. It
// adds the waits up itself, apart from frameLimitOf.
func frameUncovered(rows []Row, limit func(event string) time.Duration) []string {
	first, second := map[string]time.Duration{}, map[string]time.Duration{}
	var events, out []string
	for _, r := range rows {
		if _, ok := first[r.Event]; !ok {
			first[r.Event] = 0
			events = append(events, r.Event)
		}
		if r.Phase == 2 {
			if r.Wait > second[r.Event] {
				second[r.Event] = r.Wait
			}
			continue
		}
		first[r.Event] += r.Wait
	}
	for _, e := range events {
		if need := first[e] + second[e]; need > limit(e)-frameClockMargin {
			out = append(out, e+": rows may wait "+need.String()+", the limit is "+limit(e).String())
		}
	}
	return out
}

func TestFrameLimits(t *testing.T) {
	want := map[string]int{evPre: 355, evPost: 600, evPrompt: 30, evStop: 600, evSub: 600, evBatch: 30, evPreC: 90, evStart: 300, evPostC: 30, evNotify: 30}
	for _, e := range base.FrameEvents {
		if got := FrameLimit(e); got != want[e] {
			t.Errorf("FrameLimit(%s) = %d, want %d", e, got, want[e])
		}
		if c := frameClockOf(frameTable, frameFloor, e); c != time.Duration(want[e]-5)*time.Second {
			t.Errorf("clock of %s = %v", e, c)
		}
	}
	// From rows and floor, both ways round.
	rows := []Row{{Event: "E", Wait: 100 * time.Second}, {Event: "E", Wait: 50 * time.Second}, {Event: "F", Wait: 500 * time.Second}}
	if got := frameLimitOf(rows, map[string]time.Duration{"E": 170 * time.Second}, "E"); got != 180*time.Second {
		t.Errorf("rows above the floor: %v", got)
	}
	if got := frameLimitOf(rows, map[string]time.Duration{"E": 181 * time.Second}, "E"); got != 181*time.Second {
		t.Errorf("floor above the rows: %v", got)
	}
	// The waits themselves, as the hook units stated them: a floor or a larger wait beside a row hides a lost
	// one from the limits above, and the row's Deadline would move with it.
	waits := map[string]time.Duration{
		"listagents-poll PreToolUse 1": 10 * time.Second, "advisor-gate PreToolUse 2": 315 * time.Second,
		"recover-gate PreToolUse 2": 300 * time.Second, "inflight-row PostToolUse 1": 45 * time.Second,
		"inflight-row SubagentStop 1": 45 * time.Second, "precompact PreCompact 1": 60 * time.Second,
		"rules-floor SessionStart 1": 70 * time.Second,
	}
	found := 0
	for _, r := range frameTable {
		key := r.Check + " " + r.Event + " " + string(rune('0'+r.Phase))
		if r.Wait != waits[key] {
			t.Errorf("%s: Wait %v, want %v", key, r.Wait, waits[key])
		}
		if _, ok := waits[key]; ok {
			found++
		}
	}
	if found != len(waits) {
		t.Errorf("%d of the %d rows with a stated wait are in the table", found, len(waits))
	}
	// Every event's limit covers what its rows may wait: the first-phase waits added up and the largest
	// second-phase wait fit before the frame's own clock runs out.
	if f := frameUncovered(frameTable, func(e string) time.Duration { return time.Duration(FrameLimit(e)) * time.Second }); len(f) != 0 {
		t.Errorf("the table's waits pass a limit: %v", f)
	}
	held := []Row{{Event: "E", Phase: 1, Wait: 100 * time.Second}, {Event: "E", Phase: 2, Wait: 200 * time.Second}, {Event: "E", Phase: 2, Wait: 150 * time.Second}}
	if f := frameUncovered(held, func(string) time.Duration { return 304 * time.Second }); len(f) != 1 {
		t.Errorf("waits of 300 s under a limit of 304 s: %v", f)
	}
	if f := frameUncovered(held, func(string) time.Duration { return 305 * time.Second }); len(f) != 0 {
		t.Errorf("waits of 300 s under a limit of 305 s: %v", f)
	}
	// A row's Deadline: its own Wait from now, never later than the end of the process clock.
	now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	end := now.Add(100 * time.Second)
	for _, c := range []struct {
		wait time.Duration
		want time.Time
	}{{0, end}, {10 * time.Second, now.Add(10 * time.Second)}, {300 * time.Second, end}, {100 * time.Second, end}} {
		if got := frameDeadline(now, end, time.Time{}, c.wait); !got.Equal(c.want) {
			t.Errorf("frameDeadline(wait %v) = %v, want %v", c.wait, got, c.want)
		}
	}
}
