package checks

import (
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// rulefileLine is one line of a rule file. Text and Low hold one byte for each character of Raw, so an index
// into them counts characters of Raw: an ASCII character stands for itself, and any other for the kind it is,
// which lets an ASCII pattern see the word edges, spaces and digits of any script. Low is in lower case.
type rulefileLine struct {
	N         int
	Raw       string
	Text, Low string
}

type rulefileFile struct {
	Path  string
	Lines []rulefileLine
}

const (
	rulefileWord  = 'z' // a letter or number outside ASCII. A pattern with a class of small letters takes it too
	rulefileOther = '\x01'
	rulefileBlank = " \t"
)

var (
	rulefileIsSpace = regexp.MustCompile(`^[\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]$`)
	rulefileIsDigit = regexp.MustCompile(`^\p{Nd}$`)
	rulefileIsWord  = regexp.MustCompile(`^[\p{L}\p{N}]$`)
	rulefileQuoted  = regexp.MustCompile("`[^`]*`|\"[^\"]*\"|'[^']{2,}'")
)

func rulefileParse(path string, data []byte) rulefileFile {
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	f := rulefileFile{Path: path}
	for i, raw := range strings.Split(text, "\n") {
		l := rulefileLine{N: i + 1, Raw: raw}
		l.Text, l.Low = rulefileRead(raw)
		f.Lines = append(f.Lines, l)
	}
	return f
}

func rulefileRead(raw string) (text, low string) {
	var t, l []byte
	for _, r := range raw {
		c, f := byte(rulefileOther), byte(0)
		switch {
		case r == '\v' || r == '\f' || r >= 0x1c && r <= 0x1f:
			c = '\t'
		case r < 0x80:
			c = byte(r)
			if c >= 'A' && c <= 'Z' {
				f = c + 'a' - 'A'
			}
		case rulefileIsSpace.MatchString(string(r)):
			c = '\t'
		case rulefileIsDigit.MatchString(string(r)):
			c = '0'
		case rulefileIsWord.MatchString(string(r)):
			c = rulefileWord
			switch r { // the four letters outside ASCII whose other case is inside it
			case '\u017f':
				f = 's'
			case '\u212a':
				f = 'k'
			case '\u0130', '\u0131':
				f = 'i'
			}
		}
		if f == 0 {
			f = c
		}
		t, l = append(t, c), append(l, f)
	}
	return string(t), string(l)
}

// raw is the part of the line an index pair of Text or Low names.
func (l rulefileLine) raw(at []int) string { return string([]rune(l.Raw)[at[0]:at[1]]) }

func (l rulefileLine) trimmed() string { return strings.Trim(l.Raw, rulefileBlank) }

// rulefileUsed blanks what stands in quotes or backticks: a phrase there is named, not used.
func rulefileUsed(s string) string {
	return rulefileQuoted.ReplaceAllStringFunc(s, func(m string) string { return strings.Repeat(" ", len(m)) })
}

// rulefileProse is the lines that are rule prose: no frontmatter, fenced block, heading or comment line.
func rulefileProse(f rulefileFile) []rulefileLine {
	var out []rulefileLine
	front, fence := f.Lines[0].Raw == "---", false
	for i, l := range f.Lines {
		s := strings.Trim(l.Text, rulefileBlank)
		switch {
		case front:
			front = i == 0 || s != "---"
		case strings.HasPrefix(s, "```"):
			fence = !fence
		case fence || strings.HasPrefix(s, "<!--") || strings.HasPrefix(s, "#"):
		default:
			out = append(out, l)
		}
	}
	return out
}

// `used to` is history when it is the clause's own verb ("the step used to say nothing"), and says what the rule
// asks for today when it is a purpose: after a form of `be`, or after a/an and up to three words whose last one
// names an instrument ("a flag used to select the root"). The two read alike, so the noun decides; a noun that is
// not listed is flagged, never let through.
var (
	rulefileHabit   = regexp.MustCompile(`\bused to\b`)
	rulefileBe      = regexp.MustCompile(`\b(am|is|are|was|were|be|been|being)(\s+(not|never|only|also|then|directly|solely|merely|still|already|explicitly|first|ever|now))*\s*$`)
	rulefileArticle = regexp.MustCompile(`\b(a|an)\b(\s+[^\s.;:!?]+){0,3}\s*$`)
	rulefileTools   = []string{"argument", "file", "flag", "path", "script", "signal", "token", "total", "variable"}
)

// rulefileHistory says whether a line's `used to` tells history. prev is the prose line before it, which a line
// that opens with the words goes on from. Both are Low.
func rulefileHistory(prev, low string) bool {
	used := rulefileUsed(low)
	for _, at := range rulefileHabit.FindAllStringIndex(used, -1) {
		before := used[:at[0]]
		if strings.Trim(low[:at[0]], rulefileBlank) == "" {
			before = rulefileUsed(prev)
		}
		if rulefileBe.MatchString(before) {
			continue
		}
		words := strings.FieldsFunc(before, func(r rune) bool { return r == ' ' || r == '\t' })
		if !rulefileArticle.MatchString(before) || !slices.Contains(rulefileTools, strings.Trim(words[len(words)-1], `*_"'()[],`)) {
			return true
		}
	}
	return false
}
