package base

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// ShownName is a file's name as a program prints it: as it is, unless it holds a control character or a
// character that ends a line, or is not UTF-8; then the whole is quoted as Go quotes a string. A file name may
// hold line ends, and printed raw it would write lines of its own. A name already quoted comes back unchanged.
func ShownName(name string) string {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool {
		return r < 0x20 || r >= 0x7F && r < 0xA0 || r == 0x2028 || r == 0x2029
	}) {
		return strconv.Quote(name)
	}
	return name
}

// ShownLine is a line of a document as a program prints it: as ShownName gives it, but a tab alone changes
// nothing, for it ends no line.
func ShownLine(text string) string {
	if plain := strings.ReplaceAll(text, "\t", " "); ShownName(plain) == plain {
		return text
	}
	return ShownName(text)
}

var lineEnds = strings.NewReplacer("\n", `\n`, "\r", `\r`, "\v", `\v`, "\f", `\f`,
	"\u0085", `\u0085`, "\u2028", `\u2028`, "\u2029", `\u2029`)

// oneLine is a text with every character that ends a line written as its escape, and nothing else changed.
func oneLine(text string) string { return lineEnds.Replace(text) }
