package update

import (
	"bytes"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// sectLines cuts text into its lines, each with its line end. The end of the last line opens no other.
func sectLines(text []byte) [][]byte {
	lines := bytes.SplitAfter(text, []byte("\n"))
	if n := len(lines); len(lines[n-1]) == 0 {
		lines = lines[:n-1]
	}
	return lines
}

// sectSeen is a line as the shell's tools read it: up to its end, or up to a NUL in it.
func sectSeen(line string) string {
	if i := strings.IndexAny(line, "\n\x00"); i >= 0 {
		return line[:i]
	}
	return line
}

// sectHeading is a heading line's level, two to six, and its words made comparable; level 0 is any other line.
func sectHeading(line string) (level int, words string) {
	line = sectSeen(line)
	n := len(line) - len(strings.TrimLeft(line, "#"))
	if n < 2 || n > 6 || n == len(line) || !base.IsBlank(line[n]) {
		return 0, ""
	}
	return n, sectNorm(line[n:])
}

// sectNorm is words made comparable as the shell's section reader makes them. It reads bytes, so the Kelvin sign and the
// dotted capital I, which LayerNorm keeps apart from every other letter, are separators to it.
func sectNorm(s string) string { return checks.LayerNorm(sectSigns.Replace(s)) }

var sectSigns = strings.NewReplacer("\u212a", " ", "\u0130", " ")

// SectSpan is the first and last line, counted from 1, of the section under heading; not ok: no such heading. A
// heading matches when its words hold the asked ones, or are held by them and are more than three characters
// long. The section ends before the next heading of its own level or a higher one.
func SectSpan(text []byte, heading string) (first, last int, ok bool) {
	want := sectNorm(sectSeen(heading))
	if want == "" {
		return 0, 0, false
	}
	at := 0
	lines := sectLines(text)
	for i, line := range lines {
		level, words := sectHeading(string(line))
		switch {
		case level == 0:
		case at > 0 && level <= at:
			return first, i, true
		case at == 0 && (strings.Contains(words, want) || len(words) > 3 && strings.Contains(want, words)):
			first, at = i+1, level
		}
	}
	return first, len(lines), at > 0
}

// SectText is that section's bytes.
func SectText(text []byte, heading string) (section []byte, ok bool) {
	first, last, ok := SectSpan(text, heading)
	if !ok {
		return nil, false
	}
	return bytes.Join(sectLines(text)[first-1:last], nil), true
}

// SectLines is text's lines with their list marks, emphasis, spacing, closing dots and capitals taken off, one for
// each line, so a place in the answer is a line of the text. It is for finding one text's sentences in another.
func SectLines(text []byte) []string {
	var out []string
	for _, line := range sectLines(text) {
		out = append(out, sectPlain(strings.TrimSuffix(string(line), "\n")))
	}
	return out
}

func sectPlain(s string) string {
	s = base.TrimSpaceC(s)
	if len(s) > 1 && strings.IndexByte("-*+", s[0]) >= 0 && base.IsSpaceC(s[1]) {
		s = base.TrimLeftSpaceC(s[1:])
	}
	n := 0
	for n < len(s) && base.IsDigitC(s[n]) {
		n++
	}
	if n > 0 && n+1 < len(s) && (s[n] == '.' || s[n] == ')') && base.IsSpaceC(s[n+1]) {
		s = base.TrimLeftSpaceC(s[n+1:])
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '`' || c == '*' || c == '_':
		case !base.IsSpaceC(c):
			b = append(b, c)
		case len(b) == 0 || b[len(b)-1] != ' ':
			b = append(b, ' ')
		}
	}
	return base.LowerText(strings.TrimRight(string(b), "."+base.SpacesC))
}
