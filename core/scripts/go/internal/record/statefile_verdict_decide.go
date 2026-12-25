package record

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf16"
)

// StatefileVerdictWrite is one write of a gate verdict file by a dispatched agent, taken when the write was
// asked for.
type StatefileVerdictWrite struct {
	V              int
	TS             string
	Stem           string // the verdict file's name without its ending: the gate nonce
	AgentID        string
	Session        string
	Tool           string
	ToolUseID      string
	TranscriptPath string // the parent session's, never an identity of the agent
	AgentHasOwn    bool   // "agent_transcript": the agent's own transcript existed at that moment
}

// StatefileVerdictLine is the row's one line, newline included: compact, today's keys in today's order.
func StatefileVerdictLine(r StatefileVerdictWrite) []byte {
	q := func(s string) string { return statefileQuote(s, false) }
	return fmt.Appendf(nil,
		`{"v":%d,"ts":%s,"stem":%s,"agent_id":%s,"session":%s,"tool":%s,"tool_use_id":%s,"transcript_path":%s,"agent_transcript":%t}`+"\n",
		r.V, q(r.TS), q(r.Stem), q(r.AgentID), q(r.Session), q(r.Tool), q(r.ToolUseID), q(r.TranscriptPath), r.AgentHasOwn)
}

// StatefileVerdictParse reads the ledger's bytes: every row in file order. A line that is not a JSON object is
// skipped and counted; a blank line is neither. An object is a row whatever its fields hold: a reader that
// asks for the earliest time must not lose one because another field is odd.
func StatefileVerdictParse(data []byte) (rows []StatefileVerdictWrite, skipped int) {
	for _, l := range splitLines(data) {
		l = strings.Trim(l, " \t\r\n") // what JSON allows around a value, and no other space
		if l == "" {
			continue
		}
		var m map[string]json.RawMessage
		if !strings.HasPrefix(l, "{") || json.Unmarshal([]byte(l), &m) != nil {
			skipped++
			continue
		}
		r := StatefileVerdictWrite{
			TS: statefileText(m["ts"]), Stem: statefileText(m["stem"]), AgentID: statefileText(m["agent_id"]),
			Session: statefileText(m["session"]), Tool: statefileText(m["tool"]), ToolUseID: statefileText(m["tool_use_id"]),
			TranscriptPath: statefileText(m["transcript_path"]), AgentHasOwn: string(m["agent_transcript"]) == "true",
		}
		json.Unmarshal(m["v"], &r.V)
		rows = append(rows, r)
	}
	return rows, skipped
}

// statefileText is a JSON value as text: a string's own text, "" for null or nothing, else the value as
// written.
func statefileText(raw json.RawMessage) string {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// statefileQuote writes s as a JSON string, leaving "<", ">" and "&" alone. With ascii set every character
// outside printable ASCII is \uXXXX, a pair of them above U+FFFF, as the gate runner has always written its
// rows; without it only what JSON requires is escaped, and DEL.
func statefileQuote(s string, ascii bool) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 0x20 && r < 0x7f || !ascii && r > 0x7f:
			b.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
