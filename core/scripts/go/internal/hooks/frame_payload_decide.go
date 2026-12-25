package hooks

import (
	"encoding/json"
	"errors"

	"ai-dlc/internal/base"
)

// frameParse reads one payload. It fails when the text is not one JSON object. A field of the wrong kind is
// left empty and does not fail the payload: the checks that read it decide what its absence means.
func frameParse(raw []byte) (Payload, error) {
	if len(base.TrimSpaceC(string(raw))) == 0 {
		return Payload{}, errors.New("the payload is empty")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return Payload{}, errors.New("the payload is not a JSON object: " + err.Error())
	}
	if m == nil {
		return Payload{}, errors.New("the payload is not a JSON object")
	}
	p := Payload{Raw: json.RawMessage(raw)}
	str := func(key string, to *string) {
		if v, ok := m[key]; ok {
			var s string
			if json.Unmarshal(v, &s) == nil {
				*to = s
			}
		}
	}
	rawOf := func(key string, to *json.RawMessage) {
		if v, ok := m[key]; ok && string(v) != "null" {
			*to = v
		}
	}
	str("hook_event_name", &p.Event)
	str("session_id", &p.SessionID)
	str("transcript_path", &p.TranscriptPath)
	str("cwd", &p.Cwd)
	str("permission_mode", &p.PermissionMode)
	str("agent_id", &p.AgentID)
	str("agent_type", &p.AgentType)
	str("tool_name", &p.ToolName)
	str("tool_use_id", &p.ToolUseID)
	rawOf("tool_input", &p.ToolInput)
	rawOf("tool_response", &p.ToolResponse)
	str("prompt", &p.Prompt)
	if v, ok := m["stop_hook_active"]; ok {
		var b bool
		if json.Unmarshal(v, &b) == nil {
			p.StopHookActive = b
		}
	}
	str("last_assistant_message", &p.LastAssistantMessage)
	str("source", &p.Source)
	str("trigger", &p.Trigger)
	str("custom_instructions", &p.CustomInstructions)
	str("compact_summary", &p.CompactSummary)
	str("notification_type", &p.NotificationType)
	str("message", &p.Message)
	str("title", &p.Title)
	p.MatchField = frameMatchField(p)
	return p, nil
}

// frameEvent settles which event a call is for. The payload's own name is used when it is one the hook is
// registered on; the registration's argument is used only to choose the exit when the payload gives none.
// ok is false when the frame cannot go on, and why says what is missing. note is set when both name an
// event and they differ: the payload's wins and the operator is told.
func frameEvent(payloadEvent string, parseErr error, arg string, known func(string) bool) (event string, ok bool, why, note string) {
	if parseErr != nil {
		return arg, false, parseErr.Error(), ""
	}
	if !known(payloadEvent) {
		if payloadEvent == "" {
			return arg, false, "the payload names no event", ""
		}
		return arg, false, "the payload names an event the hook is not registered on: " + payloadEvent, ""
	}
	if arg != "" && arg != payloadEvent {
		note = "ai-dlc-hook: registered for " + arg + " but the payload is for " + payloadEvent + "; the payload's event is used"
	}
	return payloadEvent, true, "", note
}

// frameFailExit is the exit when the frame itself cannot answer: 2 where the call could be a tool call
// about to run (PreToolUse, or no event known at all), which refuses it; 1 on every other event, where
// exit 2 would block something no check denied.
func frameFailExit(event string, known func(string) bool) int {
	if event == evPre || !known(event) {
		return 2
	}
	return 1
}

// frameWithInput is the payload with the tool input replaced, in the named field and in Raw: what the rows
// after a rewrite are given.
func frameWithInput(p Payload, input json.RawMessage) (Payload, error) {
	if !json.Valid(input) {
		return p, errors.New("the rewritten input is not JSON")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(p.Raw, &m); err != nil || m == nil {
		return p, errors.New("the payload cannot take a rewritten input")
	}
	m["tool_input"] = input
	raw, err := json.Marshal(m)
	if err != nil {
		return p, err
	}
	p.Raw = raw
	p.ToolInput = append(json.RawMessage(nil), input...)
	return p, nil
}
