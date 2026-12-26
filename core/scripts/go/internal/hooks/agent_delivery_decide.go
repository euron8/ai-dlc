package hooks

import (
	"encoding/json"
	"strings"
)

// agentDeliveryFailed says whether a message tool's response reports that the message did not arrive: success is
// the boolean false. A key that is missing, null or a string reports nothing. The harness marks no such call as an
// error.
func agentDeliveryFailed(response json.RawMessage) bool {
	return string(agentObject(response)["success"]) == "false"
}

// agentDeliveryEntry is the flow log's entry for one undelivered message.
func agentDeliveryEntry(stamp, session string, input, response json.RawMessage) string {
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return s
	}
	return "## " + stamp + " -- ESCALATION_UNDELIVERED\n" +
		"- Session: " + agentDeliveryLine(session) + "\n" +
		"- Intended recipient: " + or(agentDeliveryValue(agentObject(input)["to"]), "<none recorded>") + "\n" +
		"- Harness reported: " + or(agentDeliveryValue(agentObject(response)["message"]), "<no message field>") + "\n" +
		"- The tool call itself did NOT error; the failure was inside the response body.\n\n"
}

// agentDeliveryValue is a field on one line: a string's text, "" for a field that is missing, null or false, and
// the JSON as written for any other kind.
func agentDeliveryValue(raw json.RawMessage) string {
	var s string
	switch {
	case len(raw) == 0 || string(raw) == "null" || string(raw) == "false":
		return ""
	case json.Unmarshal(raw, &s) != nil:
		s = string(raw)
	}
	return agentDeliveryLine(s)
}

// agentDeliveryLine puts a text on one line: a line end in it would open a second entry in a log whose entries are
// counted by their first line, and a NUL would make the log a binary file to the program that counts.
func agentDeliveryLine(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), "\n", " ")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return strings.Trim(s, " ")
}
