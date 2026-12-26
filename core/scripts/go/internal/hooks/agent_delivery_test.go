package hooks

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestAgentDeliveryFailed(t *testing.T) {
	for response, want := range map[string]bool{
		`{"success":false}`: true, `{"message":"x","success" : false }`: true, `{"success":true}`: false, `{"success":"false"}`: false,
		`{"success":null}`: false, `{}`: false, `{"Success":false}`: false, `{"success":0}`: false, `{"r":{"success":false}}`: false,
		`"success false"`: false, `[false]`: false, ``: false,
	} {
		if got := agentDeliveryFailed(json.RawMessage(response)); got != want {
			t.Errorf("%s: %v", response, got)
		}
	}
}

func TestAgentDeliveryEntry(t *testing.T) {
	const tail = "- The tool call itself did NOT error; the failure was inside the response body.\n\n"
	for _, k := range []struct{ input, response, want string }{
		{`{"to":"boss"}`, `{"success":false,"message":"No agent\nnamed   'boss'."}`, "- Intended recipient: boss\n- Harness reported: No agent named 'boss'.\n"},
		{`{}`, `{"success":false}`, "- Intended recipient: <none recorded>\n- Harness reported: <no message field>\n"},
		{`{"to":""}`, `{"message":" \n "}`, "- Intended recipient: <none recorded>\n- Harness reported: <no message field>\n"},
		{`{"to":7}`, `{"message":{"a":1}}`, "- Intended recipient: 7\n- Harness reported: {\"a\":1}\n"},
		{`{"to":"x\n## 2030 -- BLOCKED"}`, `{"message":"a\u0000b\n"}`, "- Intended recipient: x ## 2030 -- BLOCKED\n- Harness reported: ab\n"},
		{`null`, `{"message":null}`, "- Intended recipient: <none recorded>\n- Harness reported: <no message field>\n"},
	} {
		want := "## T -- ESCALATION_UNDELIVERED\n- Session: s1\n" + k.want + tail
		if got := agentDeliveryEntry("T", "s1", json.RawMessage(k.input), json.RawMessage(k.response)); got != want {
			t.Errorf("%s %s: got\n%s", k.input, k.response, got)
		}
	}
}

func TestAgentDeliveryRow(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		log := record.HandoffLogPath(w)
		send := func(tool string, response any) Answer {
			return agentDeliveryRow(w, agentTestPayload(t, map[string]any{"hook_event_name": evPost, "session_id": "s1", "tool_name": tool,
				"tool_input": map[string]any{"to": "boss"}, "tool_response": response}))
		}
		bad := map[string]any{"success": false, "message": "gone"}
		send("SendMessage", map[string]any{"success": true})
		send("Agent", bad)
		if _, err := os.Stat(log); err == nil {
			t.Fatal("a message that arrived, or another tool, is recorded")
		}
		entry := "## 2030-01-02T03:04:05Z -- ESCALATION_UNDELIVERED\n- Session: s1\n- Intended recipient: boss\n- Harness reported: gone\n" +
			"- The tool call itself did NOT error; the failure was inside the response body.\n\n"
		for n := 1; n <= 2; n++ {
			if a := send("SendMessage", bad); a.Message != "" || a.Deny != "" || a.Context != "" || a.Feedback != "" {
				t.Errorf("answer %+v", a)
			}
			got, err := os.ReadFile(log)
			if err != nil || string(got) != record.HandoffLogHeader+strings.Repeat(entry, n) {
				t.Errorf("after %d: %v\n%s", n, err, got)
			}
		}
		// A log that cannot be written: the operator is told, and the call is not touched.
		if err := os.Remove(log); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(log, 0o755); err != nil {
			t.Fatal(err)
		}
		if a := send("SendMessage", bad); !strings.Contains(a.Message, "could not be recorded") || a.Deny != "" || a.Feedback != "" {
			t.Errorf("a log that cannot be written: %+v", a)
		}
	}
}
