package record

import "unicode/utf8"

// Text helpers for the rules at close. Each helper names the separators it holds: the wide set, or space
// and tab alone. Nothing here takes a library's wider notion.

// CloseTextValid reports whether data is UTF-8 throughout.
func CloseTextValid(data []byte) bool { return utf8.Valid(data) }

// CloseTextIsSpace is the wide separator set: tab, newline, vertical tab, form feed, carriage return, the
// four information separators, space, next line, no-break space, and the space separators beyond them.
// It is the one predicate of this package for that set.
func CloseTextIsSpace(r rune) bool { return sprintIsSpace(r) }

// CloseTextLStrip drops the wide separators from the start of s.
func CloseTextLStrip(s string) string {
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if !CloseTextIsSpace(r) {
			break
		}
		s = s[n:]
	}
	return s
}

// CloseTextRStrip drops the wide separators from the end of s.
func CloseTextRStrip(s string) string {
	for len(s) > 0 {
		r, n := utf8.DecodeLastRuneInString(s)
		if !CloseTextIsSpace(r) {
			break
		}
		s = s[:len(s)-n]
	}
	return s
}

// CloseTextStrip drops the wide separators from both ends of s.
func CloseTextStrip(s string) string { return CloseTextRStrip(CloseTextLStrip(s)) }

// closeTextLineEnd reports whether r ends a line for CloseTextSplitLines.
func closeTextLineEnd(r rune) bool {
	switch r {
	case '\n', '\r', 0x0b, 0x0c, 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// CloseTextSplitLines splits s at every line boundary of the wide set: newline, carriage return (with a
// following newline as one), vertical tab, form feed, the file, group and record separators, next line,
// and the line and paragraph separators. The terminators are dropped; a text that ends with one yields no
// empty last line; an empty text yields no line.
func CloseTextSplitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !closeTextLineEnd(r) {
			i += n
			continue
		}
		out = append(out, s[start:i])
		i += n
		if r == '\r' && i < len(s) && s[i] == '\n' {
			i++
		}
		start = i
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// CloseTextUniversal turns every carriage return with a newline after it, and every lone carriage return,
// into one newline.
func CloseTextUniversal(s string) string {
	if !closeTextHas(s, '\r') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\r' {
			out = append(out, s[i])
			continue
		}
		out = append(out, '\n')
		if i+1 < len(s) && s[i+1] == '\n' {
			i++
		}
	}
	return string(out)
}

func closeTextHas(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}

// CloseTextAllDigits reports whether s is one or more of the ten ASCII digits and nothing else.
func CloseTextAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// CloseTextLines splits s on newline alone, bytes kept as they are; a final line with no newline is a
// line, and a text that ends in a newline yields no empty last line.
func CloseTextLines(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// CloseTextSpaceClass and CloseTextWordClass are the inside of a bracket in a pattern: every character
// CloseTextIsSpace holds, and a letter, a number or an underscore. One spelling of each for the close rules.
const (
	CloseTextSpaceClass = `\t-\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`
	CloseTextWordClass  = `\p{L}\p{N}_`
)
