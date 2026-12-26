package hooks

import (
	"encoding/json"
	"strings"

	"ai-dlc/internal/record"
)

const (
	// agentHoldText is in the harness's answer to a dispatch that the limit on running agents refused.
	agentHoldText = "Concurrent subagent limit reached"
	// agentHoldTail is how many bytes of the transcript's end are read.
	agentHoldTail = 1 << 20
	// agentHoldExit opens the summary of a notification that an agent ended.
	agentHoldExit = `<summary>Agent "`
	agentHoldNote = "task-notification"
)

// agentHeld says whether a dispatch with this description was refused by the limit and nothing has freed a slot
// since: no agent was started in a later message and none ended. Another error's answer frees nothing, and neither
// does one started in the refused call's own message: that slot was free already.
func agentHeld(lines []record.TranscriptLine, description string) bool {
	type use struct{ description, message string }
	uses, held, message := map[string]use{}, false, ""
	for _, l := range lines {
		if l.Sidechain {
			continue
		}
		for _, b := range l.Blocks() {
			switch {
			case l.Type == "assistant" && b.Type == "tool_use" && (b.Name == "Agent" || b.Name == "Task"):
				uses[b.ID] = use{agentScalar(agentObject(b.Fields["input"])["description"]), agentScalar(l.Message()["id"])}
			case l.Type == "user" && b.Type == "tool_result":
				u, known := uses[b.ToolUseID]
				switch {
				case !known:
				case b.IsError:
					if u.description == description && strings.Contains(agentHoldResult(b.Fields["content"]), agentHoldText) {
						held, message = true, u.message
					}
				case !held || message == "" || u.message != message:
					held = false
				}
			}
		}
		if agentHoldExited(l) {
			held = false
		}
	}
	return held
}

// agentHoldResult is a result's text: its content, or the text of each part of it.
func agentHoldResult(content json.RawMessage) string {
	var parts []json.RawMessage
	if json.Unmarshal(content, &parts) != nil {
		return agentText(content)
	}
	var out []string
	for _, p := range parts {
		out = append(out, agentText(agentObject(p)["text"]))
	}
	return strings.Join(out, "\n")
}

// agentHoldExited says whether a line reports that an agent ended: the harness's queue entry at that moment, or the
// notification itself, which may be delivered later.
func agentHoldExited(l record.TranscriptLine) bool {
	attachment := agentObject(l.Fields["attachment"])
	kind := func(from json.RawMessage) bool { return agentText(agentObject(from)["kind"]) == agentHoldNote }
	if !(l.Type == "queue-operation" && agentText(l.Fields["operation"]) == "enqueue") &&
		!kind(l.Fields["origin"]) && !kind(attachment["origin"]) {
		return false
	}
	for _, text := range []json.RawMessage{l.Fields["content"], l.Message()["content"], attachment["prompt"]} {
		if strings.Contains(agentText(text), agentHoldExit) {
			return true
		}
	}
	return false
}
