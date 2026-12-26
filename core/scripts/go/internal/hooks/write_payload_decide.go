package hooks

import (
	"bytes"
	"encoding/json"
	"strings"
)

// writeField is one field of the call's tool input, as the payload gives it. ok is false when the tool input
// is not a JSON object or has no such field.
func writeField(p Payload, key string) (raw json.RawMessage, ok bool) {
	var m map[string]json.RawMessage
	if len(p.ToolInput) == 0 || json.Unmarshal(p.ToolInput, &m) != nil || m == nil {
		return nil, false
	}
	raw, ok = m[key]
	return raw, ok
}

// writeText is a field as text: a JSON string is its value; nothing, null and false are ""; any other value
// is its JSON text with no space added, so that a field of the wrong kind never reads as a path a string
// would have named.
func writeText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	t := bytes.TrimLeft(raw, " \t\r\n")
	if bytes.HasPrefix(t, []byte("null")) || bytes.HasPrefix(t, []byte("false")) {
		return ""
	}
	var out bytes.Buffer
	if json.Compact(&out, raw) != nil {
		return ""
	}
	return out.String()
}

// writeString is the text of one field of the tool input.
func writeString(p Payload, key string) string {
	raw, _ := writeField(p, key)
	return writeText(raw)
}

// writeShellValue is a value as a shell holds it after capturing a command's output: every NUL byte gone and
// every newline at the end gone. A check that compares a path uses it, so that a path spelled with such bytes
// is judged as the path it would otherwise name.
func writeShellValue(s string) string {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	for len(s) > 0 && s[len(s)-1] == '\n' {
		s = s[:len(s)-1]
	}
	return s
}

// writeFolded is an absolute path as it is written, less empty and "." names, with ".." taken from the name
// before it. It is a SECOND reading beside the one the system gives and only ever adds a refusal: a tool that
// shortens a path before it opens it writes the file this names. Its callers are the artifact-path guard's
// Write arm and the core guard.
func writeFolded(abs string) string {
	var kept []string
	for _, part := range strings.Split(abs, "/") {
		switch part {
		case "", ".":
		case "..":
			if len(kept) > 0 {
				kept = kept[:len(kept)-1]
			}
		default:
			kept = append(kept, part)
		}
	}
	return "/" + strings.Join(kept, "/")
}

// writeUndotted is a target less the "./" names it begins with, when a full path is what is left: a tool that
// drops them writes that file. ok is false for any other target.
func writeUndotted(target string) (full string, ok bool) {
	rest := target
	for strings.HasPrefix(rest, "./") {
		rest = rest[2:]
	}
	return rest, rest != target && strings.HasPrefix(rest, "/")
}
