package steer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// spaceSet is the white space the citation rules collapse: tab, the line ends, space, and the Unicode space
// characters, as the inside of a bracket class.
const spaceSet = `\t\n\x0b\x0c\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// pattern compiles a pattern in which `\s` means spaceSet, inside a bracket class or outside one, and `\S`
// outside a class means every other character.
func pattern(p string) *regexp.Regexp {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case c == '\\' && i+1 < len(p):
			i++
			switch {
			case p[i] == 's' && inClass:
				b.WriteString(spaceSet)
			case p[i] == 's':
				b.WriteString("[" + spaceSet + "]")
			case p[i] == 'S' && !inClass:
				b.WriteString("[^" + spaceSet + "]")
			case p[i] == 'S':
				panic("steer: \\S inside a bracket class: " + p)
			default:
				b.WriteByte('\\')
				b.WriteByte(p[i])
			}
		case c == '[' && !inClass:
			inClass = true
			b.WriteByte(c)
			if i+1 < len(p) && p[i+1] == '^' {
				i++
				b.WriteByte('^')
			}
			if i+1 < len(p) && p[i+1] == ']' {
				i++
				b.WriteByte(']')
			}
		case c == ']' && inClass:
			inClass = false
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return regexp.MustCompile(b.String())
}

var spaceRunRe = pattern(`\s+`)

func isSpace(r rune) bool {
	switch {
	case r == '\t', r == '\n', r == 0x0b, r == 0x0c, r == '\r', r == ' ', r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000, r == 0xfeff:
		return true
	}
	return false
}

func trimSpace(s string) string { return strings.TrimFunc(s, isSpace) }

// jsString is a JSON string's text; ok is false for any other value.
func jsString(raw json.RawMessage) (string, bool) {
	if t := jsonTrim(raw); len(t) == 0 || t[0] != '"' {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

func jsTrue(raw json.RawMessage) bool { return string(jsonTrim(raw)) == "true" }

// jsSet: the value is there and is not null, false, zero or the empty string.
func jsSet(raw json.RawMessage) bool {
	switch t := string(jsonTrim(raw)); t {
	case "", "null", "false", `""`, "0", "-0", "0.0":
		return false
	}
	return true
}

func jsObject(raw json.RawMessage) map[string]json.RawMessage {
	if t := jsonTrim(raw); len(t) == 0 || t[0] != '{' {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func jsList(raw json.RawMessage) ([]json.RawMessage, bool) {
	if t := jsonTrim(raw); len(t) == 0 || t[0] != '[' {
		return nil, false
	}
	var l []json.RawMessage
	if json.Unmarshal(raw, &l) != nil {
		return nil, false
	}
	return l, true
}

// jsText is a value as the text a search reads: a string as it is, nothing as "", anything else as JSON
// without added white space (indent false) or indented by two spaces (indent true).
func jsText(raw json.RawMessage, indent bool) string {
	if s, ok := jsString(raw); ok {
		return s
	}
	if !jsSet(raw) && string(jsonTrim(raw)) != "0" {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if enc.Encode(v) != nil {
		return string(raw)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// block is one element of a record's message content.
type block struct {
	kind, name, id, useID string
	isErr                 bool // is_error is true
	text                  string
	input                 map[string]json.RawMessage // nil when the input is no object
	content               json.RawMessage
}

func (b block) inputString(key string) string {
	s, _ := jsString(b.input[key])
	return s
}

// resultText is a result block's content as the text a search reads.
func (b block) resultText() string { return jsText(b.content, false) }

// rec is one transcript line as the three questions read it.
type rec struct {
	n          int
	kind       string
	meta       bool   // the harness wrote this user-shaped record itself
	stamp      string // the record's timestamp as written
	ms         int64  // the timestamp in milliseconds
	timed      bool   // the timestamp could be read
	entrypoint string
	msgID      string
	stop       string
	plain      string // a content that is one string
	isPlain    bool
	blocks     []block // a content that is a list
	isList     bool
	attach     map[string]json.RawMessage
	before     Marker // the session marker in force before this line
}

// newRec reads a parsed line. zone is the zone a timestamp with none is read in.
func newRec(l record.TranscriptLine, zone *time.Location) rec {
	f := l.Fields
	r := rec{n: l.N, kind: l.Type, meta: jsTrue(f["isMeta"]), attach: jsObject(f["attachment"])}
	r.stamp, _ = jsString(f["timestamp"])
	r.ms, r.timed = ParseTime(r.stamp, zone)
	r.entrypoint, _ = jsString(f["entrypoint"])
	m := jsObject(f["message"])
	if m == nil {
		return r
	}
	r.msgID, _ = jsString(m["id"])
	r.stop, _ = jsString(m["stop_reason"])
	if s, ok := jsString(m["content"]); ok {
		r.plain, r.isPlain = s, true
		return r
	}
	list, ok := jsList(m["content"])
	if !ok {
		return r
	}
	r.isList = true
	for _, raw := range list {
		o := jsObject(raw)
		var b block
		b.kind, _ = jsString(o["type"])
		b.name, _ = jsString(o["name"])
		b.id, _ = jsString(o["id"])
		b.useID, _ = jsString(o["tool_use_id"])
		b.isErr = jsTrue(o["is_error"])
		b.text, _ = jsString(o["text"])
		b.input = jsObject(o["input"])
		b.content = o["content"]
		r.blocks = append(r.blocks, b)
	}
	return r
}

// sidechain: the line is a teammate's record, not the lead's.
func sidechain(l record.TranscriptLine) bool { return jsSet(l.Fields["isSidechain"]) }

// hasResult: the record carries a tool result, so it is no typed message.
func (r rec) hasResult() bool {
	for _, b := range r.blocks {
		if b.kind == "tool_result" {
			return true
		}
	}
	return false
}

// typedText is the record's own text: a plain content, or its text blocks joined by one space.
func (r rec) typedText() string {
	if r.isPlain {
		return r.plain
	}
	parts := make([]string, len(r.blocks))
	for i, b := range r.blocks {
		if b.kind == "text" {
			parts[i] = b.text
		}
	}
	return strings.Join(parts, " ")
}

// jsonTrim is a raw JSON value without the white space JSON allows around it.
func jsonTrim(raw []byte) []byte { return bytes.Trim(raw, " \t\n\r") }

// damagedLine is a line of a transcript that holds no whole JSON object.
type damagedLine struct {
	n   int
	raw []byte
	cut bool // the last line, with no line end: the harness may still be writing it
	// The span of time the line can stand in, in milliseconds, both ends included. With no limit on a side it is the
	// least or the greatest number.
	from, to int64
}

// damagedLines gives the lines of transcript bytes that TranscriptParse left out of lines, its whole answer for them.
// written is when the file was last written.
func damagedLines(data []byte, lines []record.TranscriptLine, written bound, zone *time.Location) []damagedLine {
	var out []damagedLine
	last := bytes.Count(data, []byte("\n")) + 1
	at := 0 // the first of lines that is not above the line in hand
	record.TranscriptEachLine(data, func(n int, raw []byte) {
		if at < len(lines) && lines[at].N == n {
			at++
			return
		}
		d := damagedLine{n: n, raw: append([]byte(nil), raw...), cut: n == last}
		d.from, d.to = damagedSpan(lines[:at], lines[at:], written, zone)
		out = append(out, d)
	})
	return out
}

// damagedSpan is the span between the nearest record above a damaged line and the nearest below it whose time can be read,
// a subagent's too. The records of a file can stand out of order, so the span runs from the smaller time to the larger.
// With no such record below, the line is no later than the file's last write.
func damagedSpan(above, below []record.TranscriptLine, written bound, zone *time.Location) (from, to int64) {
	timeOf := func(l record.TranscriptLine) (b bound) {
		stamp, _ := jsString(l.Fields["timestamp"])
		b.ms, b.set = ParseTime(stamp, zone)
		return b
	}
	var before, after bound
	for i := len(above) - 1; i >= 0 && !before.set; i-- {
		before = timeOf(above[i])
	}
	for i := 0; i < len(below) && !after.set; i++ {
		after = timeOf(below[i])
	}
	if !after.set {
		after = written
	}
	from, to = math.MinInt64, math.MaxInt64
	if before.set {
		from = before.ms
	}
	if after.set {
		to = after.ms
	}
	if before.set && after.set {
		from, to = min(before.ms, after.ms), max(before.ms, after.ms)
	}
	return from, to
}

// leftOutNote says how many damaged lines an answer was taken without; file is the first one's, as it is shown.
func leftOutNote(count, line int, file string) string {
	return fmt.Sprintf("%d damaged line(s) left out, the first is line %d of %s", count, line, file)
}
