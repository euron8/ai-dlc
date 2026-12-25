package record

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// TranscriptOptions says which lines of a session transcript a reader wants. The zero value keeps every line
// of the whole file.
type TranscriptOptions struct {
	// DropSidechain leaves out lines that carry isSidechain true. A reader of the lead's transcript sets it so
	// that a teammate's turn is not read as the lead's; every line of a teammate's own file carries it.
	DropSidechain bool
	// DropBlobs leaves out the lines that carry a copy of earlier messages (type api-request-blob,
	// api-request-shape). The small api-request lines that record a send are always kept.
	DropBlobs bool
	// Tail above 0 reads only the last Tail bytes, from the first whole line. The cut is made before blob
	// lines are dropped, so blob lines take room in it.
	Tail int64
}

// TranscriptLine is one line of a transcript that holds a JSON object.
type TranscriptLine struct {
	N             int // the line's number, from 1, in what was read: the file, or its tail
	Type, Subtype string
	Sidechain     bool
	Fields        map[string]json.RawMessage // every key of the line, as written
	Raw           []byte                     // the line's own bytes, without its line end
}

// APIRequest says whether the line records a send to the model (type api-request, or one of the blob
// kinds), not a turn of the conversation.
func (l TranscriptLine) APIRequest() bool { return strings.HasPrefix(l.Type, "api-request") }

// TranscriptBlock is one object of a line's message.content list.
type TranscriptBlock struct {
	Type, Name, ID, ToolUseID string
	IsError                   bool
	Fields                    map[string]json.RawMessage
}

const (
	transcriptBlobPrefix = "{\"type\":\"api-request-"
	transcriptBlobType   = "api-request-"
)

// TranscriptParse reads transcript bytes. A line that is not one JSON object is left out, counted in skipped,
// and never ends the read; a blank line is neither a line nor counted. Tail is not applied here.
func TranscriptParse(data []byte, opt TranscriptOptions) (lines []TranscriptLine, skipped int) {
	transcriptEachLine(data, func(n int, raw []byte) {
		if opt.DropBlobs && bytes.HasPrefix(raw, []byte(transcriptBlobPrefix)) {
			return
		}
		f, ok := transcriptObject(raw)
		if !ok {
			skipped++
			return
		}
		l := TranscriptLine{N: n, Type: transcriptString(f["type"]), Subtype: transcriptString(f["subtype"]),
			Sidechain: transcriptTrue(f["isSidechain"]), Fields: f, Raw: append([]byte(nil), raw...)}
		if opt.DropSidechain && l.Sidechain || opt.DropBlobs && strings.HasPrefix(l.Type, transcriptBlobType) {
			return
		}
		lines = append(lines, l)
	})
	return lines, skipped
}

// Message is the line's message object, nil when it has none.
func (l TranscriptLine) Message() map[string]json.RawMessage {
	m, _ := transcriptObject(l.Fields["message"])
	return m
}

// MessageID is message.id; the records of one assistant message share it. "" when there is none.
func (l TranscriptLine) MessageID() string { return transcriptString(l.Message()["id"]) }

// Model is message.model, "" when there is none.
func (l TranscriptLine) Model() string { return transcriptString(l.Message()["model"]) }

// Blocks is the message's content list, its objects only. A content that is plain text has none.
func (l TranscriptLine) Blocks() []TranscriptBlock {
	var out []TranscriptBlock
	for _, raw := range transcriptList(l.Message()["content"]) {
		f, ok := transcriptObject(raw)
		if !ok {
			continue
		}
		out = append(out, TranscriptBlock{Type: transcriptString(f["type"]), Name: transcriptString(f["name"]),
			ID: transcriptString(f["id"]), ToolUseID: transcriptString(f["tool_use_id"]),
			IsError: transcriptTrue(f["is_error"]), Fields: f})
	}
	return out
}

// TranscriptDispatch is one tool use that starts a teammate.
type TranscriptDispatch struct {
	ID        string // the tool use id
	Tool      string // "Agent" or "Task"
	Line      int
	MessageID string
}

// TranscriptDispatches are the Agent and Task tool uses on the lines, in file order. An id that several lines
// carry (a copy of the message) is one dispatch. A tool use with no id is left out: nothing can join to it.
func TranscriptDispatches(lines []TranscriptLine) []TranscriptDispatch {
	var out []TranscriptDispatch
	seen := map[string]bool{}
	for _, l := range lines {
		for _, b := range l.Blocks() {
			if b.Type != "tool_use" || b.Name != "Agent" && b.Name != "Task" || b.ID == "" || seen[b.ID] {
				continue
			}
			seen[b.ID] = true
			out = append(out, TranscriptDispatch{ID: b.ID, Tool: b.Name, Line: l.N, MessageID: l.MessageID()})
		}
	}
	return out
}

// transcriptEachLine calls f with every line that is not blank and its number from 1. Blank lines are numbered.
func transcriptEachLine(data []byte, f func(n int, line []byte)) {
	for n := 1; len(data) > 0; n++ {
		line := data
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			data = nil
		}
		if len(bytes.Trim(line, base.SpacesC)) > 0 {
			f(n, line)
		}
	}
}

// transcriptObject reads one JSON object; ok is false for anything else, null included.
func transcriptObject(raw []byte) (map[string]json.RawMessage, bool) {
	if t := bytes.TrimLeft(raw, base.SpacesC); len(t) == 0 || t[0] != '{' {
		return nil, false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil, false
	}
	return m, true
}

// transcriptList is the elements of a JSON list, nil for anything else.
func transcriptList(raw json.RawMessage) []json.RawMessage {
	var l []json.RawMessage
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	return l
}

// transcriptString is a JSON string's text, "" for anything else.
func transcriptString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

func transcriptTrue(raw json.RawMessage) bool { return string(raw) == "true" }

// transcriptPresent: the key was there and its value was not null.
func transcriptPresent(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

// transcriptInt is a JSON number as a whole number; ok is false for anything else.
func transcriptInt(raw json.RawMessage) (int64, bool) {
	if n, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return n, true
	}
	if len(raw) == 0 || raw[0] != '-' && (raw[0] < '0' || raw[0] > '9') {
		return 0, false
	}
	x, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.Abs(x) >= 1<<62 {
		return 0, false
	}
	return int64(x), true
}

// TranscriptEachLine calls f with every line of transcript bytes that is not blank and its number from 1,
// with no parse: a line cut off mid-write, or one that is not a JSON object, is handed over with its bytes
// unchanged. Blank lines are numbered and not handed over; a last line with no line end is. The bytes are
// the line without its newline, and a closing carriage return stays. A reader that must not miss a line
// TranscriptParse leaves out reads through this.
func TranscriptEachLine(data []byte, f func(n int, line []byte)) { transcriptEachLine(data, f) }
