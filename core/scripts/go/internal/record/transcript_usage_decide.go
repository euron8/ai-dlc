package record

import "encoding/json"

// TranscriptContextTokens is how much context one assistant turn occupied, from the turn's usage object: input
// plus both cache figures. When the turn called the advisor its usage lists iterations and the top level is
// their sum, so the figure is taken from the last iteration of type "message"; a usage with no such iteration
// keeps its top level. Output tokens are never part of it. ok is false when usage is not an object or a figure
// is not a number.
func TranscriptContextTokens(usage json.RawMessage) (tokens int64, ok bool) {
	from, ok := transcriptObject(usage)
	if !ok {
		return 0, false
	}
	for _, raw := range transcriptList(from["iterations"]) {
		if it, isObject := transcriptObject(raw); isObject && transcriptString(it["type"]) == "message" {
			from = it
		}
	}
	for _, key := range []string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
		if !transcriptPresent(from[key]) {
			continue
		}
		n, isNumber := transcriptInt(from[key])
		if !isNumber {
			return 0, false
		}
		tokens += n
	}
	return tokens, true
}

// Usage is the line's message.usage; ok is false when the line is not an assistant turn or carries none.
func (l TranscriptLine) Usage() (usage json.RawMessage, ok bool) {
	if l.Type != "assistant" {
		return nil, false
	}
	usage = l.Message()["usage"]
	return usage, transcriptPresent(usage)
}

// TranscriptUsage is the reading of the newest assistant line that carries usage.
type TranscriptUsage struct {
	Tokens int64
	Model  string
	Line   int
	// Compacted: a compaction came after this line, so the figure is the size before it and not the context
	// the session holds now. A caller that warns on the size says nothing on such a reading.
	Compacted bool
}

// TranscriptUsageNewest reads the newest assistant line that carries usage. ok is false when no line carries
// one, or when the newest one cannot be read; an older line never stands in for it. Lines read without
// DropSidechain can answer with a teammate's turn.
func TranscriptUsageNewest(lines []TranscriptLine) (u TranscriptUsage, ok bool) {
	compacted := false
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if l.Type == "system" && l.Subtype == "compact_boundary" {
			compacted = true
		}
		raw, has := l.Usage()
		if !has {
			continue
		}
		tokens, readable := TranscriptContextTokens(raw)
		if !readable {
			return TranscriptUsage{}, false
		}
		return TranscriptUsage{Tokens: tokens, Model: l.Model(), Line: l.N, Compacted: compacted}, true
	}
	return TranscriptUsage{}, false
}
