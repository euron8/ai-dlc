package base

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// LowerText is s with every letter lowered, whatever its alphabet; a byte that is part of no character is kept.
// It is for comparing lines of prose where a match makes the Go report something: two lines the shell's
// lowering makes equal, under the C locale or a UTF-8 one, are equal here too. A word that is an answer, a name
// or a key is lowered by LowerASCII or FoldEither.
func LowerText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 {
			b.WriteByte(s[i])
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
		i += n
	}
	return b.String()
}
