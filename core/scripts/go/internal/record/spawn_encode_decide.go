package record

import (
	"strconv"
	"unicode/utf8"
)

// spawnObject writes one compact JSON object, keys in the order they are given, in the bytes jq -c writes:
// other programs find these rows by their text.
type spawnObject struct{ b []byte }

func (o *spawnObject) key(k string) {
	if len(o.b) == 0 {
		o.b = append(o.b, '{')
	} else {
		o.b = append(o.b, ',')
	}
	o.b = append(spawnQuote(o.b, k), ':')
}

func (o *spawnObject) text(k, v string) { o.key(k); o.b = spawnQuote(o.b, v) }

// textOrNull writes null for "".
func (o *spawnObject) textOrNull(k, v string) {
	if v != "" {
		o.text(k, v)
		return
	}
	o.key(k)
	o.b = append(o.b, "null"...)
}

func (o *spawnObject) flag(k string, v bool) { o.key(k); o.b = strconv.AppendBool(o.b, v) }

func (o *spawnObject) number(k string, v int64) { o.key(k); o.b = strconv.AppendInt(o.b, v, 10) }

func (o *spawnObject) numberOrNull(k string, v *int64) {
	if v != nil {
		o.number(k, *v)
		return
	}
	o.key(k)
	o.b = append(o.b, "null"...)
}

// line is the finished row, with its newline.
func (o *spawnObject) line() []byte { return append(o.b, '}', '\n') }

// spawnQuote appends s as a JSON string. A control character is escaped, so no value can end a line.
func spawnQuote(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	b = append(b, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c >= utf8.RuneSelf {
			r, n := utf8.DecodeRuneInString(s[i:])
			b = utf8.AppendRune(b, r) // a byte that is no character becomes the replacement character
			i += n
			continue
		}
		i++
		switch {
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		case c == '\n':
			b = append(b, '\\', 'n')
		case c == '\r':
			b = append(b, '\\', 'r')
		case c == '\t':
			b = append(b, '\\', 't')
		case c == '\b':
			b = append(b, '\\', 'b')
		case c == '\f':
			b = append(b, '\\', 'f')
		case c < ' ' || c == 0x7f:
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
		default:
			b = append(b, c)
		}
	}
	return append(b, '"')
}
