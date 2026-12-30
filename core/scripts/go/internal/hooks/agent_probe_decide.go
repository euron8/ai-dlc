package hooks

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	agentProbeUnknown = "unknown"
	// agentProbeHead is how much of a teammate's transcript is read for its first time and its dispatched role.
	agentProbeHead = 262144
	// agentProbeCap is the most bytes of a final message that are kept, and agentProbeCut the line after a message
	// that was cut there.
	agentProbeCap = 65536
	agentProbeCut = "[ai-dlc-subagent-probe: final message truncated at the byte cap]"
)

// agentProbeTails are the ends of a transcript that are read in turn, until one holds a turn of the teammate.
var agentProbeTails = []int{1048576, 4194304, 16777216}

// agentProbeReading is what a teammate's own transcript says of its run. A text is "" where nothing was seen.
type agentProbeReading struct {
	Turns, Peak, Compactions    int64
	Model, Effort, Version, End string
}

// agentProbeRead reads the end of a transcript whose request copies are already left out: the copies are large
// and would push real lines out of it. The peak is the largest context any turn occupied. ok is false when no end
// holds a turn that used context, or when a turn's usage cannot be read: there is then no figure, not a zero.
func agentProbeRead(lines []record.TranscriptLine, tails []int) (r agentProbeReading, ok bool) {
	for _, size := range tails {
		if r, ok = agentProbeTail(agentProbeEnd(lines, size)); !ok || r.Turns > 0 {
			break
		}
	}
	return r, ok && r.Peak > 0
}

// agentProbeEnd are the last lines that fit in size bytes, their line ends counted.
func agentProbeEnd(lines []record.TranscriptLine, size int) []record.TranscriptLine {
	i := len(lines)
	for i > 0 && len(lines[i-1].Raw)+1 <= size {
		i--
		size -= len(lines[i].Raw) + 1
	}
	return lines[i:]
}

func agentProbeTail(lines []record.TranscriptLine) (r agentProbeReading, ok bool) {
	last := func(to *string, v string) {
		if v != "" {
			*to = v
		}
	}
	for _, l := range lines {
		last(&r.Version, agentText(l.Fields["version"]))
		last(&r.End, agentText(l.Fields["timestamp"]))
		if l.Type == "system" && l.Subtype == "compact_boundary" {
			r.Compactions++
		}
		if l.Type != "assistant" {
			continue
		}
		r.Turns++
		last(&r.Model, l.Model())
		last(&r.Effort, agentText(l.Fields["effort"]))
		if usage, has := l.Usage(); has {
			n, readable := record.TranscriptContextTokens(usage)
			if !readable {
				return agentProbeReading{}, false
			}
			r.Peak = max(r.Peak, n)
		}
	}
	return r, true
}

var agentProbeRoleRE = regexp.MustCompile(`team-roles/([a-z0-9-]+)\.md`)

// agentProbeOpen reads the start of a transcript: the first time in it, and the role file that the dispatch
// prompt, the first user record, names first. Lines before that record can name other role files.
func agentProbeOpen(lines []record.TranscriptLine, size int) (start, role string) {
	prompted := false
	for _, l := range lines {
		if size -= len(l.Raw); size < 0 {
			break
		}
		size-- // its line end
		if start == "" {
			start = agentText(l.Fields["timestamp"])
		}
		if prompted || l.Type != "user" {
			continue
		}
		var text string
		if text, prompted = agentProbePrompt(l); prompted {
			if m := agentProbeRoleRE.FindStringSubmatch(text); m != nil {
				role = m[1]
			}
		}
	}
	return start, role
}

// agentProbePrompt is the text of a user record's content; ok is false for a record that has none.
func agentProbePrompt(l record.TranscriptLine) (text string, ok bool) {
	content := l.Message()["content"]
	if len(content) == 0 || string(content) == "null" {
		content = l.Fields["content"]
	}
	if len(content) == 0 || string(content) == "null" {
		return "", false
	}
	if text = agentText(content); text != "" {
		return text, true
	}
	var blocks []json.RawMessage
	if json.Unmarshal(content, &blocks) != nil {
		return "", true
	}
	var parts []string
	for _, b := range blocks {
		if o := agentObject(b); o != nil {
			parts = append(parts, agentText(o["text"]))
		}
	}
	return strings.Join(parts, " "), true
}

// agentProbeLedgerRole is the role the dispatch guard recorded for a teammate, "" when no row says. The row is the
// last one with the teammate's tool use id: teammates end in another order than they were dispatched, so nothing
// about the order joins them. Only when no row has that id is it the row whose name the agent id holds, the
// longest such name.
func agentProbeLedgerRole(rows []record.SpawnRow, toolUseID, agentID string) string {
	if toolUseID != "" {
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].ToolUseID == toolUseID {
				return rows[i].Role
			}
		}
	}
	if agentID == agentProbeUnknown {
		return ""
	}
	role, longest := "", 0
	for _, r := range rows {
		n := utf8.RuneCountInString(r.Name)
		if n == 0 || n < longest || !strings.Contains(agentID, r.Name) || !r.Has("role") || string(r.Fields["role"]) == "null" {
			continue
		}
		role, longest = r.Role, n
	}
	return role
}

var agentProbeFraction = regexp.MustCompile(`\.[0-9]+Z$`)

// agentProbeSeconds is the whole seconds between two times, nil when either cannot be read or the end is before
// the start.
func agentProbeSeconds(start, end string) *int64 {
	at := func(s string) (time.Time, error) {
		return time.Parse("2006-01-02T15:04:05Z", agentProbeFraction.ReplaceAllString(s, "Z"))
	}
	a, errA := at(start)
	b, errB := at(end)
	if errA != nil || errB != nil || b.Before(a) {
		return nil
	}
	n := int64(b.Sub(a) / time.Second)
	return &n
}

// agentProbeSprint is a sprint id as a number, nil for one that is none.
func agentProbeSprint(id string, ok bool) *int64 {
	n, err := strconv.ParseInt(id, 10, 64)
	if !ok || err != nil {
		return nil
	}
	return &n
}

// agentProbeFileID says whether an agent id can name a file in one directory.
func agentProbeFileID(id string) bool {
	if id == "" || id[0] == '.' {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

// agentProbeFinal is a final message as it is kept: whole up to size bytes, otherwise its longest start of whole
// characters within size, a line end and the line that says it was cut.
func agentProbeFinal(message string, size int) string {
	if len(message) <= size {
		return message
	}
	for size > 0 && !utf8.RuneStart(message[size]) {
		size--
	}
	return message[:size] + "\n" + agentProbeCut + "\n"
}
