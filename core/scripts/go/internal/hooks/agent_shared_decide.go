package hooks

import "encoding/json"

// agentObject is a JSON object's keys as written, nil for anything else.
func agentObject(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// agentText is a JSON string's text, "" for anything else.
func agentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}
