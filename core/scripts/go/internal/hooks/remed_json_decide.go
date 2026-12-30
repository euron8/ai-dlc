package hooks

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"

	regexp "ai-dlc/internal/base/lazyre"
)

// remedOddNumberRE is a bare word that is a number to a lenient JSON reader and none to a strict one.
var remedOddNumberRE = regexp.MustCompile(`^[+-]?([sS]?[nN][aA][nN][0-9]*|[iI][nN][fF]([iI][nN][iI][tT][yY])?|([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?)$`)

// remedDepth is how deep a value may nest and still be read by every reader.
const remedDepth = 250

// remedLenient rewrites JSON text so that a strict reader takes what a lenient one takes: a byte order mark at
// the start, a control byte inside a string, a NUL between values and a number in an odd form. A newest record
// that one reader could read must never count as unreadable here: an unreadable one holds nothing back. An odd
// number becomes text with a blank in it, which no check id has. odd is true when readers disagree on whether the text can
// be read at all: it holds such a control byte or NUL, half of a surrogate pair, or nests past remedDepth.
func remedLenient(data []byte) (out []byte, odd bool) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	depth := 0
	for i := 0; i < len(data); {
		c := data[i]
		switch {
		case c == '"':
			var badString bool
			out, i, badString = remedLenientString(out, data, i)
			odd = odd || badString
		case remedWordByte(c):
			end := i + 1
			for end < len(data) && remedWordByte(data[end]) {
				end++
			}
			word := data[i:end]
			if !json.Valid(word) && remedOddNumberRE.Match(word) {
				out = append(append(append(out, `"(number) `...), word...), '"')
			} else {
				out = append(out, word...)
			}
			i = end
		case c == 0:
			out, odd = append(out, ' '), true
			i++
		default:
			switch c {
			case '[', '{':
				depth++
				odd = odd || depth > remedDepth
			case ']', '}':
				depth--
			}
			out = append(out, c)
			i++
		}
	}
	return out, odd
}

// remedLenientString copies the string that opens at data[i], and says where the text goes on after it.
func remedLenientString(out, data []byte, i int) (_ []byte, next int, odd bool) {
	const hex = "0123456789abcdef"
	high := false // the unit just copied is the first half of a surrogate pair
	out = append(out, '"')
	for i++; i < len(data); {
		c := data[i]
		if c == '\\' {
			n := min(2, len(data)-i)
			low := false
			if n == 2 && data[i+1] == 'u' && i+6 <= len(data) {
				if u, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 32); err == nil {
					n = 6
					low = u >= 0xdc00 && u <= 0xdfff
					if low != high {
						odd = true
					}
					high = u >= 0xd800 && u <= 0xdbff
				}
			}
			if n != 6 && high {
				odd = true
			}
			if n != 6 {
				high = false
			}
			out = append(out, data[i:i+n]...)
			i += n
			continue
		}
		if high {
			odd, high = true, false
		}
		i++
		if c < 0x20 {
			out, odd = append(out, '\\', 'u', '0', '0', hex[c>>4], hex[c&15]), true
			continue
		}
		out = append(out, c)
		if c == '"' {
			break
		}
	}
	return out, i, odd
}

func remedWordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '+' || c == '-' || c == '.'
}

// remedStream is every JSON value of a text, in order. whole is false when something in it is not JSON, and
// then docs holds what stood before that. odd is remedLenient's.
func remedStream(data []byte) (docs []json.RawMessage, whole, odd bool) {
	text, odd := remedLenient(data)
	dec := json.NewDecoder(bytes.NewReader(text))
	for {
		var d json.RawMessage
		err := dec.Decode(&d)
		if err == io.EOF {
			return docs, true, odd
		}
		if err != nil {
			return docs, false, odd
		}
		docs = append(docs, d)
	}
}

// remedObject is a JSON object's members, keys matched exactly as spelled, the last of two with one key.
func remedObject(d json.RawMessage) (map[string]json.RawMessage, bool) {
	if len(d) == 0 || d[0] != '{' {
		return nil, false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(d, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

func remedNull(d json.RawMessage) bool { return len(d) == 0 || string(d) == "null" }

// remedText is a JSON value as one text: a string's own text, any other value as it is written, compact.
func remedText(d json.RawMessage) string {
	var s string
	if len(d) > 0 && d[0] == '"' && json.Unmarshal(d, &s) == nil {
		return s
	}
	if len(d) == 0 {
		return "null"
	}
	var b bytes.Buffer
	if json.Compact(&b, d) != nil {
		return string(d)
	}
	return b.String()
}

// remedRole is the definition a repair is dispatched under.
const remedRole = "remediator"

// remedNamesRemediator says whether any value of a teammate's meta file, read as a lenient reader takes it, gives
// that definition.
func remedNamesRemediator(data []byte) bool {
	docs, _, _ := remedStream(data)
	for _, d := range docs {
		m, _ := remedObject(d)
		role := m["customAgentType"]
		if remedNull(role) || string(role) == "false" {
			role = m["agentType"]
		}
		if remedClean(remedText(role)) == remedRole {
			return true
		}
	}
	return false
}
