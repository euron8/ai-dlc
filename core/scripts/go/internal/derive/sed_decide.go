package derive

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// sed's writing verbs live inside the script argument, where no option-word check reaches them: the `w` and
// `W` commands and the `w` flag of s///, and GNU's `e` command and flag, which run a shell. A `w` writes
// only in COMMAND position; inside a regex, a replacement or a file name it is text. So this consumes sed's
// grammar (addresses, delimiters, bracket expressions) and fails closed: a construct it cannot parse is
// refused, never guessed at. The script is read as bytes; every character of the grammar is ASCII.

// sedAt is the byte at the 1-based position i, 0 past either end.
func sedAt(s string, i int) byte {
	if i < 1 || i > len(s) {
		return 0
	}
	return s[i-1]
}

func sedDigit(b byte) bool { return b >= '0' && b <= '9' }

// sedBracket consumes a bracket expression opening at i; it returns the position after its `]`, 0 when it
// never closes.
func sedBracket(s string, i int) int {
	i++
	if sedAt(s, i) == '^' {
		i++
	}
	if sedAt(s, i) == ']' {
		i++
	}
	for i <= len(s) {
		ch, k := sedAt(s, i), sedAt(s, i+1)
		if ch == '[' && (k == ':' || k == '.' || k == '=') {
			j := -1
			if i+1 < len(s) {
				j = strings.Index(s[i+1:], string([]byte{k, ']'}))
			}
			if j < 0 {
				return 0
			}
			i = i + 2 + j + 2
			continue
		}
		if ch == ']' {
			return i + 1
		}
		i++
	}
	return 0
}

// sedRegex consumes a regex up to its closing delimiter; a bracket expression may hold the delimiter.
func sedRegex(s string, i int, delim byte) int {
	for i <= len(s) {
		ch := sedAt(s, i)
		if ch == '\\' {
			i += 2
			continue
		}
		if ch == '[' {
			if i = sedBracket(s, i); i == 0 {
				return 0
			}
			continue
		}
		if ch == delim {
			return i + 1
		}
		i++
	}
	return 0
}

// sedFlat consumes text up to its closing delimiter, with no bracket expressions (a replacement, a y list).
func sedFlat(s string, i int, delim byte) int {
	for i <= len(s) {
		ch := sedAt(s, i)
		if ch == '\\' {
			i += 2
			continue
		}
		if ch == delim {
			return i + 1
		}
		i++
	}
	return 0
}

func sedBlanks(s string, i int) int {
	for sedAt(s, i) == ' ' || sedAt(s, i) == '\t' {
		i++
	}
	return i
}

// sedScriptVerb reads one script. "" means no writing or running verb; a text opening with ? names a
// construct the grammar cannot parse; any other text names the verb found.
func sedScriptVerb(s string) string {
	i, n := 1, len(s)
	for i <= n {
		ch := sedAt(s, i)
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == ';' {
			i++
			continue
		}
		if ch == '#' {
			j := strings.IndexByte(s[i-1:], '\n')
			if j < 0 {
				return ""
			}
			i = i + j + 1
			continue
		}
		// the addresses
		for {
			ch = sedAt(s, i)
			switch {
			case sedDigit(ch):
				for i <= n && sedDigit(sedAt(s, i)) {
					i++
				}
				if sedAt(s, i) == '~' {
					i++
					for i <= n && sedDigit(sedAt(s, i)) {
						i++
					}
				}
			case ch == '$':
				i++
			case ch == '+' || ch == '~':
				i++
				for sedDigit(sedAt(s, i)) {
					i++
				}
			case ch == '/':
				if i = sedRegex(s, i+1, '/'); i == 0 {
					return "?an unterminated address regex"
				}
				for sedAt(s, i) == 'I' || sedAt(s, i) == 'M' {
					i++
				}
			case ch == '\\':
				delim := sedAt(s, i+1)
				if delim == 0 {
					return "?an unterminated address regex"
				}
				if i = sedRegex(s, i+2, delim); i == 0 {
					return "?an unterminated address regex"
				}
				for sedAt(s, i) == 'I' || sedAt(s, i) == 'M' {
					i++
				}
			default:
				goto command
			}
			i = sedBlanks(s, i)
			if sedAt(s, i) == ',' {
				i = sedBlanks(s, i+1)
				continue
			}
			break
		}
	command:
		for sedAt(s, i) == '!' {
			i = sedBlanks(s, i+1)
		}
		i = sedBlanks(s, i)
		c := sedAt(s, i)
		switch {
		case c == 0:
			return ""
		case c == 'w':
			return "sed script command `w`, which WRITES the named file"
		case c == 'W':
			return "sed script command `W`, which WRITES the named file"
		case c == 'e':
			return "sed script command `e`, which RUNS a shell command (GNU)"
		case c == 's':
			i++
			delim := sedAt(s, i)
			if delim == 0 {
				return "?an s/// with no delimiter"
			}
			if i = sedRegex(s, i+1, delim); i == 0 {
				return "?an unterminated s/// pattern"
			}
			if i = sedFlat(s, i, delim); i == 0 {
				return "?an unterminated s/// replacement"
			}
			for i <= n {
				flag := sedAt(s, i)
				if flag == 'w' {
					return "the `w` FLAG on an s/// command, which WRITES the named file"
				}
				if flag == 'e' {
					return "the `e` FLAG on an s/// command, which RUNS the replacement (GNU)"
				}
				if sedDigit(flag) || strings.IndexByte("gpiImM", flag) >= 0 {
					i++
					continue
				}
				break
			}
		case c == 'y':
			i++
			delim := sedAt(s, i)
			if delim == 0 {
				return "?a y/// with no delimiter"
			}
			if i = sedFlat(s, i+1, delim); i == 0 {
				return "?an unterminated y/// source"
			}
			if i = sedFlat(s, i, delim); i == 0 {
				return "?an unterminated y/// target"
			}
		case c == 'a' || c == 'i' || c == 'c':
			i++
			for i <= n {
				if sedAt(s, i) == '\\' {
					i += 2
					continue
				}
				if sedAt(s, i) == '\n' {
					break
				}
				i++
			}
		case c == 'r' || c == 'R':
			j := strings.IndexByte(s[i-1:], '\n')
			if j < 0 {
				return ""
			}
			i = i + j + 1
		case c == 'b' || c == 't' || c == 'T' || c == ':':
			i++
			for i <= n && sedAt(s, i) != ';' && sedAt(s, i) != '\n' && sedAt(s, i) != '}' {
				i++
			}
		case c == 'q' || c == 'Q' || c == 'l' || c == 'L':
			i++
			for i <= n && (sedDigit(sedAt(s, i)) || sedAt(s, i) == ' ' || sedAt(s, i) == '\t') {
				i++
			}
		case c == '{' || c == '}':
			i++
		case strings.IndexByte("pPdDgGhHnNxzF=v", c) >= 0:
			i++
		default:
			return "?the sed command `" + string([]byte{c}) + "`, which this grammar does not model"
		}
	}
	return ""
}

// sedScriptsRefusal is the first refusal among a sed call's scripts, "" for none.
func sedScriptsRefusal(scripts []string) string {
	for _, s := range scripts {
		v := sedScriptVerb(s)
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "?") {
			return "a construct this checker cannot parse -- " + v[1:]
		}
		return v
	}
	return ""
}

// awk takes a program as its first operand. `system`, with or without a parenthesis, runs a shell; a gawk
// indirect call reaches a function by a name held in a variable; @include and @load read a source file or a
// shared library.
var (
	awkSystem    = regexp.MustCompile(`system[[:space:]]*\(|(^|[^A-Za-z_])system([^A-Za-z0-9_]|$)`)
	awkIndirect  = regexp.MustCompile(`@[\s\v\p{Z}\x{0085}]*[A-Za-z_][A-Za-z_0-9]*(::[A-Za-z_][A-Za-z_0-9]*)?[\s\v\p{Z}\x{0085}]*\(`)
	awkDirective = regexp.MustCompile(`@[\s\v\p{Z}\x{0085}]*(include|load|namespace)([^A-Za-z0-9_]|$)`)
)

// awkProgramRefusal is why an awk program is refused, "" when it is admitted.
func awkProgramRefusal(prog string) string {
	switch {
	case awkSystem.MatchString(prog):
		return "awk system()"
	case awkIndirect.MatchString(prog):
		return "awk @name() indirect call"
	case awkDirective.MatchString(prog):
		return "awk @include/@load/@namespace directive"
	}
	return ""
}
