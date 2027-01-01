package checks

import (
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// adjudTemplate is a read root or an exclusion with its sprint in, cut into the names of its path. tree: it
// ended in "/**", and every file below the path is meant.
type adjudTemplate struct {
	parts []string
	tree  bool
	slash bool // it ends in a slash, and names no file and leaves none out
	dot   bool // it ends in "/.": no file is opened by it, and as an exclusion it is the path before it
}

// adjudFill reads a template: a path from the project root, whose one token is {sprint} and whose one "**" is a
// last "/**".
func adjudFill(text, sprint string) (adjudTemplate, error) {
	rest := strings.ReplaceAll(text, "{sprint}", "")
	if text == "" || base.ShownName(text) != text || strings.HasPrefix(text, "/") || slices.Contains(strings.Split(text, "/"), "..") || strings.ContainsAny(rest, "{}") {
		return adjudTemplate{}, checksErrorf("CARRY-BAD-TEMPLATE: %q must be a path from the project root, with no .. and no token but {sprint}", text)
	}
	head, tree := strings.CutSuffix(text, "/**")
	if strings.Contains(head, "**") {
		return adjudTemplate{}, checksErrorf("CARRY-BAD-TEMPLATE: %q uses ** other than as a last /**", text)
	}
	head = strings.ReplaceAll(head, "{sprint}", sprint)
	if base.ShownName(head) != head {
		return adjudTemplate{}, checksErrorf("CARRY-BAD-TEMPLATE: %q with the sprint in it is %q, which does not print on one line", text, head)
	}
	return adjudTemplate{adjudParts(head), tree, !tree && strings.HasSuffix(head, "/"), !tree && strings.HasSuffix(head, "/.")}, nil
}

// adjudParts is the names of a path, empty ones and "." left out.
func adjudParts(path string) []string {
	return slices.DeleteFunc(strings.Split(path, "/"), func(p string) bool { return p == "" || p == "." })
}

// adjudClimbed is the names of a whole path with each ".." taking the name before it away, by the text alone.
func adjudClimbed(path string) (out []string) {
	for _, p := range adjudParts(path) {
		if p != ".." {
			out = append(out, p)
		} else if len(out) > 0 {
			out = out[:len(out)-1]
		}
	}
	return out
}

func adjudMagic(name string) bool { return strings.ContainsAny(name, "*?[") }

// adjudMatch matches one name of a path with a pattern of *, ? and [...]. A pattern whose first character is no
// dot never matches a name that begins with one.
func adjudMatch(pattern, name string) bool {
	if strings.HasPrefix(name, ".") && !strings.HasPrefix(pattern, ".") {
		return false
	}
	return adjudMatchRunes([]rune(pattern), []rune(name))
}

func adjudMatchRunes(p, n []rune) bool {
	if len(p) == 0 {
		return len(n) == 0
	}
	if p[0] == '*' {
		for i := 0; i <= len(n); i++ {
			if adjudMatchRunes(p[1:], n[i:]) {
				return true
			}
		}
		return false
	}
	if len(n) == 0 {
		return false
	}
	if p[0] == '[' {
		if in, rest, ok := adjudClass(p[1:], n[0]); ok {
			return in && adjudMatchRunes(rest, n[1:])
		}
	}
	return (p[0] == '?' || p[0] == n[0]) && adjudMatchRunes(p[1:], n[1:])
}

// adjudClass reads a bracket class after its "["; ok is false when it is never closed, and "[" is then itself.
func adjudClass(p []rune, r rune) (in bool, rest []rune, ok bool) {
	not := len(p) > 0 && p[0] == '!'
	if not {
		p = p[1:]
	}
	for i := 0; i < len(p); i++ {
		if p[i] == ']' && i > 0 {
			return in != not, p[i+1:], true
		}
		if i+2 < len(p) && p[i+1] == '-' && p[i+2] != ']' {
			in = in || p[i] <= r && r <= p[i+2]
			i += 2
			continue
		}
		in = in || p[i] == r
	}
	return false, nil, false
}

// adjudExcludes says whether a template names a path, by the path alone and not by what the disk holds.
func adjudExcludes(t adjudTemplate, path []string) bool {
	switch {
	case t.slash:
		return false
	case t.tree:
		return len(path) > len(t.parts) && slices.Equal(path[:len(t.parts)], t.parts)
	case len(path) != len(t.parts):
		return false
	}
	for i, p := range t.parts {
		if !adjudExcludeMatch(p, path[i]) {
			return false
		}
	}
	return true
}

// adjudExcludeMatch matches one name of an exclusion with a pattern of *, ? and [...], and requires BOTH
// readings: the matcher's own, and the sentinel reading in which a byte that is no character becomes a rune
// no pattern can hold. So a member spelled with U+FFFD matches only U+FFFD itself and never a name that
// holds the raw byte in its place, a positive class holding U+FFFD matches no single stray byte, and the
// exclusion never matches more than the matcher did: a negated class takes a stray byte only where the
// matcher took it, and ? and * take it as they always did. For a name of valid UTF-8 the two readings agree,
// and the answer is the matcher's.
func adjudExcludeMatch(pattern, name string) bool {
	return adjudMatch(pattern, name) && adjudMatchRunes([]rune(pattern), adjudExcludeRunes(name))
}

// adjudExcludeRunes is a name with every byte that is no character as a sentinel rune no pattern can hold. A
// real U+FFFD is a character, and is kept as itself.
func adjudExcludeRunes(name string) []rune {
	out := make([]rune, 0, len(name))
	for i := 0; i < len(name); {
		r, size := utf8.DecodeRuneInString(name[i:])
		if r == utf8.RuneError && size == 1 {
			out = append(out, -1)
		} else {
			out = append(out, r)
		}
		i += size
	}
	return out
}

// adjudWords is every word of a command that may name a file it reads: its words as a shell cuts them, its
// words cut at blanks alone, those outside ASCII left in and cut at too, and what stands between the marks of
// redirections, lists and assignments in any of them. It names too much rather than too little: a file more makes
// a subject move, a file less hides that it did.
func adjudWords(command string) []string {
	blank := func(r rune) bool { return strings.ContainsRune(" \t\r\n", r) }
	words := append(adjudShellWords(command), strings.FieldsFunc(command, blank)...)
	words = append(words, strings.FieldsFunc(command, adjudBlank)...)
	for _, w := range slices.Clone(words) {
		words = append(words, strings.FieldsFunc(w, func(r rune) bool { return strings.ContainsRune("<>|;&()`$\"'=", r) })...)
	}
	slices.Sort(words)
	return slices.Compact(words)
}

// adjudShellWords cuts a command at blanks outside quotes and takes the quotes away; nil when a quote is open.
// The bytes of a name are kept as they are: every comparison here is ASCII, and no byte of a multi-byte
// character is below 0x80, so a quoted name that holds a blank and a raw byte is one word, and a real U+FFFD
// keeps its spelling.
func adjudShellWords(s string) []string {
	var (
		out   []string
		word  strings.Builder
		in    bool
		quote byte
		esc   bool
	)
	for i := 0; i < len(s); i++ {
		r := s[i]
		switch {
		case esc:
			if quote == '"' && r != '"' && r != '\\' {
				word.WriteByte('\\')
			}
			word.WriteByte(r)
			esc = false
		case r == '\\' && quote != '\'':
			esc, in = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteByte(r)
			}
		case r == '"' || r == '\'':
			quote, in = r, true
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			if in {
				out = append(out, word.String())
			}
			word.Reset()
			in = false
		default:
			word.WriteByte(r)
			in = true
		}
	}
	if quote != 0 || esc {
		return nil
	}
	if in {
		out = append(out, word.String())
	}
	return out
}
