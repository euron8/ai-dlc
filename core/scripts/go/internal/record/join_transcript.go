package record

import (
	"bytes"
	"encoding/json"
)

// JoinTranscriptUse is one tool use of an assistant turn: the tool's name and the file it was given.
type JoinTranscriptUse struct {
	Name     string
	FilePath string // input.file_path; "" when the input has none, or one that is not text
}

// JoinTranscriptUses is every tool use on the assistant lines of transcript bytes that carries the id. A tool
// result or prose quoting the id is none. unread counts what names the id and could not be read as a use or
// told from one: a line that is no JSON object, and a use whose input is no object. A caller that needs to know
// there is exactly one takes nothing for proven while unread is above 0.
func JoinTranscriptUses(data []byte, id string) (uses []JoinTranscriptUse, unread int) {
	if id == "" {
		return nil, 0
	}
	transcriptEachLine(data, func(n int, raw []byte) {
		f, ok := transcriptObject(raw)
		if !ok {
			if bytes.Contains(raw, []byte(id)) {
				unread++
			}
			return
		}
		if transcriptString(f["type"]) != "assistant" {
			return
		}
		for _, b := range (TranscriptLine{Fields: f}).Blocks() {
			if b.Type != "tool_use" || b.ID != id {
				continue
			}
			var input map[string]json.RawMessage
			if raw := b.Fields["input"]; transcriptPresent(raw) {
				if input, ok = transcriptObject(raw); !ok {
					unread++
					continue
				}
			}
			uses = append(uses, JoinTranscriptUse{Name: b.Name, FilePath: transcriptString(input["file_path"])})
		}
	})
	return uses, unread
}
