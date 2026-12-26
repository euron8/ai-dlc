package hooks

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/record"
)

const (
	agentPollTool = "ListAgents"
	// agentPollStep is how long one wait for the call's own line sleeps.
	agentPollStep = 200 * time.Millisecond
	// agentPollMost is the most seconds the wait may be set to, and agentPollSeconds what it is when it is not
	// set: a call's own line reached the transcript within 0.8 s nine times in ten.
	agentPollMost    = 10
	agentPollSeconds = 1
	// agentPollRefused opens the result of a tool call that a hook refused.
	agentPollRefused = "PreToolUse:"
)

const agentPollReason = "AI/DLC: back-to-back ListAgents. Your previous tool call was ListAgents and nothing has arrived since (no user message, task notification, queued command or task status), so the roster cannot have changed. End the turn (a teammate: stop polling and wait for the notification); a task notification or the armed beat re-invokes you."

// agentPollJudge walks a transcript back from the roster call id. repeat: the nearest tool call before it that no
// hook refused is a roster call too, with nothing arrived between them; a sibling ahead of it in its own message
// counts, with or without a result. own: the call's own line is on disk. It is the first line that holds the
// id as the text of an "id", whatever kind of line that is; when none does, the first that holds the call. data is the
// transcript that lines were read from. Without an own line the walk starts at the last line.
func agentPollJudge(lines []record.TranscriptLine, data []byte, id string) (repeat, own bool) {
	last, before, named := len(lines)-1, -1, agentPollNamed(data, id)
	own = named > 0
	for i, l := range lines {
		if own && l.N > named {
			last = i - 1
			break
		}
		at := agentPollUseAt(l, id)
		if own && l.N == named || !own && at >= 0 {
			last, before, own = i, at, true
			break
		}
	}
	refused := agentPollRefusedIDs(lines)
	for i := last; i >= 0; i-- {
		l := lines[i]
		if agentPollArrival(l) {
			return false, own
		}
		uses := agentPollUses(l)
		if i == last && before >= 0 {
			uses = uses[:before]
		}
		for k := len(uses) - 1; k >= 0; k-- {
			if refused[uses[k].ID] || uses[k].ID == id {
				continue
			}
			return uses[k].Name == agentPollTool, own
		}
	}
	return false, own
}

// agentPollFields are the call's id, the lead's transcript and the teammate's id in a payload. Null and false stand
// for no value, and any other value that is no text for what is written there. A text ends at its first line end, and
// the fields after it are then empty.
func agentPollFields(payload json.RawMessage) (id, transcript, agent string) {
	fields, got := agentObject(payload), [3]string{}
	for i, key := range []string{"tool_use_id", "transcript_path", "agent_id"} {
		v := fields[key]
		text := agentText(v)
		if raw := string(v); raw != "null" && raw != "false" && !strings.HasPrefix(raw, `"`) {
			text = raw
		}
		cut, _, ended := strings.Cut(text, "\n")
		if got[i] = cut; ended {
			break
		}
	}
	return got[0], got[1], got[2]
}

// agentPollNamed is the number of the first line whose text holds the id as an "id", 0 when none does. A line that is
// not JSON counts too.
func agentPollNamed(data []byte, id string) (number int) {
	record.TranscriptEachLine(data, func(n int, line []byte) {
		if number == 0 && bytes.Contains(line, []byte(`"id":"`+id+`"`)) {
			number = n
		}
	})
	return number
}

// agentPollUses are the tool calls of an assistant line, in order.
func agentPollUses(l record.TranscriptLine) []record.TranscriptBlock {
	if l.Type != "assistant" {
		return nil
	}
	var out []record.TranscriptBlock
	for _, b := range l.Blocks() {
		if b.Type == "tool_use" {
			out = append(out, b)
		}
	}
	return out
}

func agentPollUseAt(l record.TranscriptLine, id string) int {
	for k, u := range agentPollUses(l) {
		if u.ID == id {
			return k
		}
	}
	return -1
}

// agentPollArrival says whether a line is something that reached the session: a user record that holds no tool
// result (a typed prompt, a task notification), a queued command or a task status.
func agentPollArrival(l record.TranscriptLine) bool {
	switch l.Type {
	case "attachment":
		kind := agentText(agentObject(l.Fields["attachment"])["type"])
		return kind == "queued_command" || kind == "task_status"
	case "user":
		content := l.Message()["content"]
		var text string
		var list []json.RawMessage
		if len(content) == 0 || string(content) == "null" {
			return false
		}
		if json.Unmarshal(content, &text) == nil {
			return true
		}
		if json.Unmarshal(content, &list) != nil {
			return false
		}
		for _, b := range l.Blocks() {
			if b.Type == "tool_result" {
				return false
			}
		}
		return true
	}
	return false
}

// agentPollRefusedIDs are the tool calls whose result says that a hook refused them.
func agentPollRefusedIDs(lines []record.TranscriptLine) map[string]bool {
	out := map[string]bool{}
	for _, l := range lines {
		for _, b := range l.Blocks() {
			if b.Type == "tool_result" && b.IsError && b.ToolUseID != "" && strings.HasPrefix(agentPollResult(b), agentPollRefused) {
				out[b.ToolUseID] = true
			}
		}
	}
	return out
}

// agentPollResult is a result's text: its content when that is a string, else its text blocks joined by lines.
func agentPollResult(b record.TranscriptBlock) string {
	var text string
	if json.Unmarshal(b.Fields["content"], &text) == nil {
		return text
	}
	var list []json.RawMessage
	if json.Unmarshal(b.Fields["content"], &list) != nil {
		return ""
	}
	var parts []string
	for _, raw := range list {
		if o := agentObject(raw); agentText(o["type"]) == "text" {
			parts = append(parts, agentText(o["text"]))
		}
	}
	return strings.Join(parts, "\n")
}

// agentPollSteps is how many steps the wait may take, from its setting: whole seconds from 0 to agentPollMost.
// Anything else is the default.
func agentPollSteps(setting string) int {
	n := agentPollSeconds
	if setting != "" && strings.Trim(setting, "0123456789") == "" {
		if v, err := strconv.Atoi(setting); err == nil && v <= agentPollMost {
			n = v
		}
	}
	return n * int(time.Second/agentPollStep)
}

// agentPollAgain says whether to sleep one more step: taken steps are behind, most is the limit, and the step must
// end by the row's deadline. A zero deadline is none.
func agentPollAgain(taken, most int, now, deadline time.Time) bool {
	return taken < most && (deadline.IsZero() || !now.Add(agentPollStep).After(deadline))
}
