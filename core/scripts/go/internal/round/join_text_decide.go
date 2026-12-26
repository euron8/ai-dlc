package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// Byte-level text helpers of the join that the base package has none of.

// joinLines splits text into its lines. A final line end closes the last line; text with no byte has no line.
func joinLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	var out []string
	start := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			out = append(out, string(data[start:i]))
			start = i + 1
		}
	}
	if start < len(data) {
		out = append(out, string(data[start:]))
	}
	return out
}

// joinAllBlank: every byte is a blank (an empty string too).
func joinAllBlank(s string) bool { return strings.Trim(s, base.Blanks) == "" }

// joinStrip removes every byte of set from s.
func joinStrip(s, set string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		drop := false
		for j := 0; j < len(set); j++ {
			if s[i] == set[j] {
				drop = true
				break
			}
		}
		if !drop {
			b = append(b, s[i])
		}
	}
	return string(b)
}

// joinBase is the text after the last slash.
func joinBase(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

// joinAfterColon is the text after the first colon; the whole text when it has none.
func joinAfterColon(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[i+1:]
		}
	}
	return s
}

// joinFile is one file's name and bytes, as a decision takes it: Name is what a finding prints (a part's or a
// record's base name unless the function says otherwise), Path is where it was read from.
type joinFile struct {
	Name string
	Path string
	Data []byte
}

// joinTold is a line of Stderr as printed: the word it opens with bare, and the rest as a file name is, so that a
// name in it writes no line of its own. A tab in text a refusal quotes ends no line and is printed as it is.
func joinTold(line string) string {
	word, rest := "", line
	for _, w := range []string{"REFUSED: ", "ERROR: ", "NOTE: ", "WARN: "} {
		if r, ok := strings.CutPrefix(line, w); ok {
			word, rest = w, r
			break
		}
	}
	if plain := strings.ReplaceAll(rest, "\t", " "); base.ShownName(plain) == plain {
		return line
	}
	return word + base.ShownName(rest)
}

// joinOddPart is the refusal of a part whose name no line can hold.
func joinOddPart(path string) string {
	return "the part " + path + " has a name no line can hold; write it under the name its assignment gives"
}

// joinOdd says whether a path is one no line can hold as it is. A plan and a record name their files in lines that
// are read again, so a round with such a path is refused and none is quoted there.
func joinOdd(path string) bool { return base.ShownName(path) != path }
