package prov

import (
	"strings"
	"unicode/utf8"
)

// The stories on a project's disk were stamped by a program that read files as text: every line end became
// a newline before anything matched, and "whitespace" meant the set below, which is wider than Go's. The
// body hash covers that text, so these three functions are the one place the rule lives. Every match in
// this package that says "whitespace" uses isSpace; none uses a pattern's own class.

// isSpace reports whether r is whitespace in that set: the ASCII controls 9-13 and 28-31, the space, and
// the Unicode separators.
func isSpace(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0d, r >= 0x1c && r <= 0x20:
		return true
	case r == 0x85, r == 0xa0, r == 0x1680:
		return true
	case r >= 0x2000 && r <= 0x200a:
		return true
	case r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// spaceClass is the same set as a character class for a pattern.
const spaceClass = `[\x{9}-\x{d}\x{1c}-\x{20}\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]`

func trim(s string) string      { return strings.TrimFunc(s, isSpace) }
func trimRight(s string) string { return strings.TrimRightFunc(s, isSpace) }

// startsWithSpace reports whether the first character of s is whitespace.
func startsWithSpace(s string) bool {
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return isSpace(r)
}

// Text turns a file's bytes into the text every reader here works on: a carriage return with or without
// its newline becomes one newline. ok is false when the bytes are not UTF-8.
func Text(raw []byte) (text string, ok bool) {
	if !utf8.Valid(raw) {
		return "", false
	}
	return newlines(string(raw)), true
}

func newlines(s string) string {
	if !strings.Contains(s, "\r") {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// isLineEnd reports whether r ends a line where a text is cut into lines: more than the newline.
func isLineEnd(r rune) bool {
	switch r {
	case '\n', '\r', 0x0b, 0x0c, 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// lines cuts a text into its lines, without their ends. A text that ends in a line end has no empty last
// line; an empty text has no line.
func lines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !isLineEnd(r) {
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

// cutComment removes a trailing comment from a value: a "#" with whitespace before it, and everything
// after. With atStart, a "#" that opens the value is a comment too. The result is not trimmed.
func cutComment(val string, atStart bool) string {
	prevSpace := atStart
	wsFrom := 0 // where the whitespace run before the current character began
	inRun := false
	for i, r := range val {
		if r == '#' && prevSpace {
			if inRun {
				return val[:wsFrom]
			}
			return val[:i]
		}
		if isSpace(r) {
			if !inRun {
				wsFrom, inRun = i, true
			}
			prevSpace = true
		} else {
			inRun, prevSpace = false, false
		}
	}
	return val
}

// lineOf is the 1-based line an offset of a text is on, counting newlines only.
func lineOf(text string, off int) int {
	if off > len(text) {
		off = len(text)
	}
	return 1 + strings.Count(text[:off], "\n")
}
