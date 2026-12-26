package checks

import "strings"

// ScopeField reads a field of the routing record out of a snapshot's text: on the first line that holds
// `<name>`, blanks, `:`, blanks and a value, with every `**`, `__` and backtick of the line dropped first,
// the value is the run of non-blank characters after the colon, without the `.`, `,`, `;` and `:` that
// close it. Where that run holds `<name>:` again, the value is what follows the last one. "" when no line
// holds the field. The field is not tied to a section or to the line's start. A blank is a space, tab, line
// feed, vertical tab, form feed or carriage return.
func ScopeField(text, name string) string {
	v, _ := scopeField(text, name, false)
	return v
}

// ScopeFieldDoubt says whether the field would read otherwise if the wider blanks outside ASCII counted as
// blanks: such a record is not read.
func ScopeFieldDoubt(text, name string) bool {
	plain, a := scopeField(text, name, false)
	wide, b := scopeField(text, name, true)
	return a != b || plain != wide
}

func scopeField(text, name string, wide bool) (string, bool) {
	space := func(r rune) bool { return falsifyIsSpace(r, wide) }
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		line = scopeUnmarked(line)
		for from := 0; ; {
			i := strings.Index(line[from:], name)
			if i < 0 {
				break
			}
			at := from + i
			from = at + 1
			rest, ok := strings.CutPrefix(strings.TrimLeftFunc(line[at+len(name):], space), ":")
			if !ok {
				continue
			}
			rest = strings.TrimLeftFunc(rest, space)
			end := strings.IndexFunc(rest, space)
			if end < 0 {
				end = len(rest)
			}
			if end == 0 {
				continue
			}
			value := rest[:end]
			if k := strings.LastIndex(value, name+":"); k >= 0 {
				value = value[k+len(name)+1:]
			}
			return strings.TrimRight(value, ".,;:"), true
		}
	}
	return "", false
}
