package base

import (
	"errors"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// Text as the shell programs match it. The Go library is wider than they are: its case folding reaches
// letters outside ASCII (U+017F folds to s, U+212A to k), and its space helpers take CR, VT, FF, U+0085,
// U+00A0 and every other Unicode space as a separator. A unit that judges text it did not write itself uses
// these, and the module test TestNoUnitMatchesWide fails on the library calls outside this package.

// Blanks is the shell's blank set, [[:blank:]] under the C locale: space and tab.
const Blanks = " \t"

// SpacesC is [[:space:]] under the C locale: space, tab, newline, vertical tab, form feed, carriage return.
const SpacesC = " \t\n\v\f\r"

// LowerASCII lowers the bytes A-Z and leaves every other byte as it is, so an offset into the answer is an
// offset into s.
func LowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if IsUpperC(s[i]) {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if IsUpperC(b[j]) {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// UpperASCII raises the bytes a-z and leaves every other byte as it is.
func UpperASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if IsLowerC(s[i]) {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if IsLowerC(b[j]) {
					b[j] -= 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// EqualFoldASCII says whether a and b are the same bytes once A-Z is lowered in both.
func EqualFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if IsUpperC(x) {
			x += 'a' - 'A'
		}
		if IsUpperC(y) {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// The POSIX classes under the C locale, one byte at a time. A byte above 0x7F is in none of them.

// IsBlank is [[:blank:]]: space and tab.
func IsBlank(c byte) bool { return c == ' ' || c == '\t' }

// IsSpaceC is [[:space:]].
func IsSpaceC(c byte) bool { return c == ' ' || (c >= '\t' && c <= '\r') }

// IsUpperC is [[:upper:]].
func IsUpperC(c byte) bool { return c >= 'A' && c <= 'Z' }

// IsLowerC is [[:lower:]].
func IsLowerC(c byte) bool { return c >= 'a' && c <= 'z' }

// IsAlphaC is [[:alpha:]].
func IsAlphaC(c byte) bool { return IsUpperC(c) || IsLowerC(c) }

// IsDigitC is [[:digit:]].
func IsDigitC(c byte) bool { return c >= '0' && c <= '9' }

// IsAlnumC is [[:alnum:]].
func IsAlnumC(c byte) bool { return IsAlphaC(c) || IsDigitC(c) }

// IsXDigitC is [[:xdigit:]].
func IsXDigitC(c byte) bool {
	return IsDigitC(c) || (c >= 'A' && c <= 'F') || (c >= 'a' && c <= 'f')
}

// IsCntrlC is [[:cntrl:]].
func IsCntrlC(c byte) bool { return c < 0x20 || c == 0x7F }

// IsPrintC is [[:print:]].
func IsPrintC(c byte) bool { return c >= 0x20 && c < 0x7F }

// IsGraphC is [[:graph:]].
func IsGraphC(c byte) bool { return c > 0x20 && c < 0x7F }

// IsPunctC is [[:punct:]].
func IsPunctC(c byte) bool { return IsGraphC(c) && !IsAlnumC(c) }

// IsSpaceEither says whether r is space to the shell's [[:space:]] under the C locale or under a UTF-8 one:
// the six bytes of SpacesC, and U+00A0, U+1680, U+2000 to U+200A, U+2028, U+2029, U+202F, U+205F, U+3000.
// U+0085 is space under neither. A unit uses it where a shell program that sets no locale refuses on a
// space, so that the Go refuses whichever locale the caller had.
func IsSpaceEither(r rune) bool {
	switch {
	case r < 0x80:
		return IsSpaceC(byte(r))
	case r == 0xA0, r == 0x1680, r >= 0x2000 && r <= 0x200A, r == 0x2028, r == 0x2029, r == 0x202F, r == 0x205F, r == 0x3000:
		return true
	}
	return false
}

// SpaceEitherClass is IsSpaceEither as a character class for a pattern: a unit puts it where the shell
// program has [[:space:]] and a match makes the Go refuse, hold or block.
const SpaceEitherClass = `[\t\n\v\f\r \x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}]`

// FoldEither lower-cases s as LowerASCII does and, as a UTF-8 locale also does, turns U+0130 into i and
// U+212A into k: the letters of a word that is read in either locale.
func FoldEither(s string) string {
	return strings.NewReplacer("\u0130", "i", "\u212a", "k").Replace(LowerASCII(s))
}

// TrimBlank drops spaces and tabs from both ends.
func TrimBlank(s string) string { return strings.Trim(s, Blanks) }

// TrimSpaceC drops the bytes of SpacesC from both ends, and no other.
func TrimSpaceC(s string) string { return strings.Trim(s, SpacesC) }

// TrimLeftSpaceC drops the bytes of SpacesC from the front.
func TrimLeftSpaceC(s string) string { return strings.TrimLeft(s, SpacesC) }

// TrimRightSpaceC drops the bytes of SpacesC from the end.
func TrimRightSpaceC(s string) string { return strings.TrimRight(s, SpacesC) }

// FieldsAwk splits s as awk's default field split and the shell's own word split with the default IFS do: on
// runs of space, tab and newline, with none at either end. A carriage return, a vertical tab, a form feed and
// every byte above 0x7F stay inside a field.
func FieldsAwk(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}

// FieldsBlank splits s on runs of space and tab, with none at either end.
func FieldsBlank(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' })
}

// ErrFoldRefused is FoldASCII's answer to a pattern it will not rewrite.
var ErrFoldRefused = errors.New("the pattern holds a form the ASCII case rewrite does not read")

// FoldASCII rewrites a pattern so that the letters A-Z and a-z match in either case and nothing else folds.
// The language has no such flag: its case-insensitive flag also lets s match U+017F and k match U+212A, in a
// set as well as alone. Outside a set a letter becomes a set of its two cases; inside a set the other case of
// every letter and of every part of a range that covers letters is added to that same set, so a negated set
// keeps its meaning; the named sets upper and lower gain each other. Escapes, property classes, group names
// and counts are left as written. A pattern that quotes with \Q, or that sets flags in a group that names
// the case flag, is refused, and so are a pattern that does not compile, an escape that opens with a digit, a
// named set that is negated, a set that holds both a dash of its own and a letter, and a range with an end
// this cannot read.
func FoldASCII(expr string) (string, error) {
	if _, err := regexp.Compile(expr); err != nil {
		return "", ErrFoldRefused
	}
	var b strings.Builder
	i := 0
	for i < len(expr) {
		c := expr[i]
		switch {
		case c == '\\':
			n, err := foldEscape(expr[i:])
			if err != nil {
				return "", err
			}
			if r, _, _, xerr := foldSetItem(expr[i:]); expr[i+1] == 'x' && xerr == nil && r < 0x80 && IsAlphaC(byte(r)) {
				b.WriteByte('[')
				b.WriteByte(byte(r) &^ 0x20)
				b.WriteByte(byte(r) | 0x20)
				b.WriteByte(']')
			} else {
				b.WriteString(expr[i : i+n])
			}
			i += n
		case c == '(' && strings.HasPrefix(expr[i:], "(?"):
			n, err := foldGroupOpen(expr[i:])
			if err != nil {
				return "", err
			}
			b.WriteString(expr[i : i+n])
			i += n
		case c == '[':
			out, n, err := foldSet(expr[i:])
			if err != nil {
				return "", err
			}
			b.WriteString(out)
			i += n
		case IsAlphaC(c):
			b.WriteByte('[')
			b.WriteByte(c &^ 0x20)
			b.WriteByte(c | 0x20)
			b.WriteByte(']')
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), nil
}

// foldEscape returns how many bytes the escape at the head of s takes.
func foldEscape(s string) (int, error) {
	if len(s) < 2 {
		return len(s), nil
	}
	switch s[1] {
	case 'Q', 'E', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return 0, ErrFoldRefused
	case 'p', 'P', 'x':
		if len(s) > 2 && s[2] == '{' {
			end := strings.IndexByte(s, '}')
			if end < 0 {
				return 0, ErrFoldRefused
			}
			return end + 1, nil
		}
		if s[1] == 'x' {
			if len(s) < 4 {
				return 0, ErrFoldRefused
			}
			return 4, nil
		}
		if len(s) < 3 {
			return 0, ErrFoldRefused
		}
		return 3, nil
	}
	_, n := utf8.DecodeRuneInString(s[1:])
	return 1 + n, nil
}

// foldGroupOpen returns how many bytes the opening of the group at the head of s takes, s beginning "(?".
func foldGroupOpen(s string) (int, error) {
	rest := s[2:]
	if strings.HasPrefix(rest, "P<") || strings.HasPrefix(rest, "<") {
		end := strings.IndexByte(s, '>')
		if end < 0 {
			return 0, ErrFoldRefused
		}
		return end + 1, nil
	}
	for j := 0; j < len(rest); j++ {
		switch c := rest[j]; {
		case c == ':' || c == ')':
			return 2 + j + 1, nil
		case c == 'i':
			return 0, ErrFoldRefused
		case IsAlphaC(c) || c == '-':
		default:
			return 0, ErrFoldRefused
		}
	}
	return 0, ErrFoldRefused
}

// foldSet rewrites the set at the head of s, which begins "[", and returns it with the bytes it took.
func foldSet(s string) (string, int, error) {
	var b, add strings.Builder
	b.WriteByte('[')
	i := 1
	if i < len(s) && s[i] == '^' {
		b.WriteByte('^')
		i++
	}
	first, dash := true, false
	for {
		if i >= len(s) {
			return "", 0, ErrFoldRefused
		}
		if s[i] == ']' && !first {
			break
		}
		first = false
		if strings.HasPrefix(s[i:], "[:") {
			end := strings.Index(s[i+2:], ":]") // the name starts after the colon, so "[:]" is no class
			if end < 0 {
				return "", 0, ErrFoldRefused
			}
			name := s[i : i+2+end+2]
			if strings.HasPrefix(name, "[:^") {
				return "", 0, ErrFoldRefused
			}
			b.WriteString(name)
			switch name {
			case "[:upper:]":
				add.WriteString("[:lower:]")
			case "[:lower:]":
				add.WriteString("[:upper:]")
			}
			i += len(name)
			continue
		}
		lo, n, class, err := foldSetItem(s[i:])
		if err != nil {
			return "", 0, err
		}
		b.WriteString(s[i : i+n])
		i += n
		if class {
			continue
		}
		hi := lo
		if i+1 < len(s) && s[i] == '-' && s[i+1] != ']' {
			var m int
			hi, m, class, err = foldSetItem(s[i+1:])
			if err != nil || class {
				return "", 0, ErrFoldRefused
			}
			b.WriteString(s[i : i+1+m])
			i += 1 + m
		}
		foldSpan(&add, lo, hi, 'A', 'Z', 'a'-'A')
		foldSpan(&add, lo, hi, 'a', 'z', 'A'-'a')
		dash = dash || lo == 0x2D || hi == 0x2D
	}
	// What is added goes last. Beside a dash of the set that could make a range of it, so that set is refused.
	body := b.String()
	if dash && add.Len() > 0 {
		return "", 0, ErrFoldRefused
	}
	return body + add.String() + "]", i + 1, nil
}

// foldSpan adds, for the part of lo-hi that lies in from-to, the same part moved by shift.
func foldSpan(add *strings.Builder, lo, hi, from, to rune, shift rune) {
	if lo < from {
		lo = from
	}
	if hi > to {
		hi = to
	}
	if lo > hi {
		return
	}
	add.WriteRune(lo + shift)
	if hi > lo {
		add.WriteByte('-')
		add.WriteRune(hi + shift)
	}
}

// foldSetItem reads one member of a set at the head of s: the character it stands for and the bytes it
// takes. class is true for an escape that stands for a set of its own (\d, \w, \s, a property class), which
// folds nothing and can end no range.
func foldSetItem(s string) (r rune, n int, class bool, err error) {
	if s[0] != '\\' {
		r, n = utf8.DecodeRuneInString(s)
		return r, n, false, nil
	}
	if len(s) < 2 {
		return 0, 0, false, ErrFoldRefused
	}
	n, err = foldEscape(s)
	if err != nil {
		return 0, 0, false, err
	}
	switch c := s[1]; {
	case c == 'p' || c == 'P' || c == 'd' || c == 'D' || c == 'w' || c == 'W' || c == 's' || c == 'S':
		return 0, n, true, nil
	case c == 'x':
		hex := s[2:n]
		hex = strings.TrimSuffix(strings.TrimPrefix(hex, "{"), "}")
		v := rune(0)
		if hex == "" || len(hex) > 6 {
			return 0, 0, false, ErrFoldRefused
		}
		for k := 0; k < len(hex); k++ {
			h := hex[k]
			switch {
			case IsDigitC(h):
				v = v<<4 | rune(h-'0')
			case h >= 'a' && h <= 'f':
				v = v<<4 | rune(h-'a'+10)
			case h >= 'A' && h <= 'F':
				v = v<<4 | rune(h-'A'+10)
			default:
				return 0, 0, false, ErrFoldRefused
			}
		}
		return v, n, false, nil
	case c == 'a':
		return '\a', n, false, nil
	case c == 'f':
		return '\f', n, false, nil
	case c == 'n':
		return '\n', n, false, nil
	case c == 'r':
		return '\r', n, false, nil
	case c == 't':
		return '\t', n, false, nil
	case c == 'v':
		return '\v', n, false, nil
	case IsAlnumC(c):
		return 0, 0, false, ErrFoldRefused
	}
	r, _ = utf8.DecodeRuneInString(s[1:])
	return r, n, false, nil
}

// RangeLoose says whether a range of a shell pattern's set runs between anything but two digits or two
// letters. How such a range is filled turns on the locale: a pattern that protects takes every printable
// byte for it, and one that releases takes none.
func RangeLoose(lo, hi byte) bool {
	return !(IsDigitC(lo) && IsDigitC(hi)) && !(IsAlphaC(lo) && IsAlphaC(hi))
}

// RangeEither says whether a range of a shell pattern's set holds c: all on every reading of it, some on at
// least one. A range between two digits has one reading, and RangeLoose tells of the rest. One between two
// letters has three: by byte value, by the alphabet with each small letter just before its capital, and by
// the alphabet with no regard to case. A pattern that protects goes by some, one that releases by all.
func RangeEither(lo, hi, c byte) (all, some bool) {
	in := lo <= c && c <= hi
	if RangeLoose(lo, hi) {
		return false, in || IsPrintC(c)
	}
	if IsDigitC(lo) {
		return in, in
	}
	if !IsAlphaC(c) {
		return false, in
	}
	const caseBit = 'a' - 'A'
	small := func(b byte) byte { return b | caseBit }
	place := func(b byte) int {
		n := 2 * int(small(b))
		if IsUpperC(b) {
			n++
		}
		return n
	}
	other := c ^ caseBit
	all = in && place(lo) <= place(c) && place(c) <= place(hi)
	some = in || lo <= other && other <= hi || small(lo) <= small(c) && small(c) <= small(hi)
	return all, some
}
