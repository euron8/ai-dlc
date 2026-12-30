package checks

import (
	"sort"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// How `check spec-join` reads the texts it joins: blanks, identifiers, reasons and list items. Letters and
// digits are the ASCII ones, everywhere.

// specJoinB is one blank as a marker or a field may carry it; specJoinW adds the wide blanks, which stand in
// for a blank nowhere: they are looked for to refuse what would read differently with them.
const (
	specJoinB = `[ \t\n\x0b\x0c\r]`
	specJoinW = `[ \t\n\x0b\x0c\r\x{85}\x{a0}\x{1680}\x{2000}-\x{200b}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`
)

func specJoinIsWide(r rune) bool {
	switch {
	case r == 0x85, r == 0xa0, r == 0x1680, r >= 0x2000 && r <= 0x200b, r == 0x2028, r == 0x2029,
		r == 0x202f, r == 0x205f, r == 0x3000, r == 0xfeff:
		return true
	}
	return false
}

// specJoinPlain is a line with a space for every wide blank.
func specJoinPlain(line string) string {
	return strings.Map(func(r rune) rune {
		if specJoinIsWide(r) {
			return ' '
		}
		return r
	}, line)
}

// specJoinTrimWide trims the wide blanks too.
func specJoinTrimWide(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		return r == ' ' || r >= '\t' && r <= '\r' || specJoinIsWide(r)
	})
}

// specJoinLines is a text's lines; the newline that ends the last one opens no further line.
func specJoinLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// specJoinCut is a line's first n characters.
func specJoinCut(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

func specJoinDigit(b byte) bool { return b >= '0' && b <= '9' }

func specJoinAlnum(b byte) bool {
	return specJoinDigit(b) || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func specJoinHasAlnum(s string) bool {
	for i := 0; i < len(s); i++ {
		if specJoinAlnum(s[i]) {
			return true
		}
	}
	return false
}

// specJoinSign says whether a character outside ASCII is a sign that belongs to no word: blanks, dashes,
// quotes, arrows, the signs of arithmetic, boxes, pictures, wide punctuation. The list is closed.
func specJoinSign(r rune) bool {
	switch {
	case r >= 0xa0 && r <= 0xbf && r != 0xaa && r != 0xb5 && r != 0xba, r == 0xd7, r == 0xf7,
		r >= 0x2000 && r <= 0x2070, r >= 0x2190 && r <= 0x2bff,
		r >= 0x3000 && r <= 0x3004, r >= 0x3008 && r <= 0x3020,
		r >= 0xfe00 && r <= 0xfe0f, r >= 0xff01 && r <= 0xff0f,
		r >= 0x1f300 && r <= 0x1faff:
		return true
	}
	return false
}

// specJoinEdge says whether an identifier may end or begin beside the character r. A character that is
// neither ASCII nor a sign may be a letter: sure is false for it.
func specJoinEdge(r rune, size int) (edge, sure bool) {
	switch {
	case size == 0:
		return true, true
	case r < utf8.RuneSelf:
		return !specJoinAlnum(byte(r)) && r != '_', true
	}
	return true, r != utf8.RuneError && specJoinSign(r)
}

var (
	specJoinCapID = regexp.MustCompile(`^CAP-[0-9]+[a-z]?`)
	specJoinReqID = regexp.MustCompile(`^LR-[A-Za-z0-9]+-[0-9]+[a-z]?`)
)

// specJoinIDs lists the identifiers of one shape standing as words in a text. sure keeps only those with a
// known sign, a blank or an end on both sides; without it one beside a letter outside ASCII is listed too.
// What a text must account for is listed without it, what counts in its favour with it.
func specJoinIDs(id *regexp.Regexp, text string, sure bool) []string {
	var ids []string
	for i := 0; i < len(text); {
		m := id.FindString(text[i:])
		if m == "" {
			i++
			continue
		}
		before, n := utf8.DecodeLastRuneInString(text[:i])
		e1, s1 := specJoinEdge(before, n)
		after, n := utf8.DecodeRuneInString(text[i+len(m):])
		e2, s2 := specJoinEdge(after, n)
		if e1 && e2 && (!sure || s1 && s2) {
			ids = append(ids, m)
			i += len(m)
			continue
		}
		i++
	}
	return ids
}

// specJoinWord is the identifier of one shape that opens a text, read on to the end of its word, "" when none does. A sound
// one is what specJoinIDs lists; one with more letters, digits or `_` against it keeps them, so it is no other's name.
func specJoinWord(id *regexp.Regexp, text string) string {
	n := len(id.FindString(text))
	for n > 0 && n < len(text) && (specJoinAlnum(text[n]) || text[n] == '_') {
		n++
	}
	return text[:n]
}

// SpecJoinReqLead is the locked requirement's id that opens a text, read to the end of its word; "" for none.
func SpecJoinReqLead(text string) string { return specJoinWord(specJoinReqID, text) }

// SpecJoinCapWords is every capability id a text writes, wherever it stands, each read to the end of its word.
func SpecJoinCapWords(text string) (ids []string) {
	for i := 0; i < len(text); i++ {
		if id := specJoinWord(specJoinCapID, text[i:]); id != "" {
			ids = append(ids, id)
			i += len(id) - 1
		}
	}
	return ids
}

// specJoinNames says whether a text names an identifier: it is there with no ASCII letter, digit or hyphen
// against it.
func specJoinNames(text, id string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], id)
		if i < 0 {
			return false
		}
		at, end := from+i, from+i+len(id)
		if (at == 0 || !specJoinIDByte(text[at-1])) && (end == len(text) || !specJoinIDByte(text[end])) {
			return true
		}
		from = at + 1
	}
}

func specJoinIDByte(b byte) bool { return specJoinAlnum(b) || b == '-' }

func specJoinUnique(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func specJoinSorted(ids []string) []string {
	out := specJoinUnique(ids)
	sort.Strings(out)
	return out
}

// specJoinCapSorted orders capability ids by number, then by suffix, each spelling once.
func specJoinCapSorted(ids []string) []string {
	out := specJoinUnique(ids)
	split := func(id string) (num, suffix string) {
		s := strings.TrimPrefix(id, "CAP-")
		n := 0
		for n < len(s) && specJoinDigit(s[n]) {
			n++
		}
		return strings.TrimLeft(s[:n], "0"), s[n:]
	}
	sort.Slice(out, func(i, j int) bool {
		a, as := split(out[i])
		b, bs := split(out[j])
		switch {
		case len(a) != len(b):
			return len(a) < len(b)
		case a != b:
			return a < b
		case as != bs:
			return as < bs
		}
		return out[i] < out[j]
	})
	return out
}

// specJoinNoReason holds the words that stand where a reason was still to be written.
var specJoinNoReason = map[string]bool{
	"todo": true, "tbd": true, "tba": true, "fixme": true, "xxx": true, "n/a": true, "na": true, "none": true,
	"pending": true, "?": true, "reason": true, "why": true, "rationale": true, "explanation": true,
	"justification": true, "reasons": true,
}

// SpecJoinIsReason says whether a text is a reason somebody wrote: two letters or digits together, and not,
// once emphasis, code marks and brackets round the whole are taken off, a placeholder.
func SpecJoinIsReason(text string) bool {
	r := specJoinTrimWide(text)
	for len(r) >= 2 {
		first, last := r[0], r[len(r)-1]
		if (first == '`' || first == '*' || first == '_') && first == last {
			r = specJoinTrimWide(strings.Trim(r, "`*_"))
			continue
		}
		if first == '(' && last == ')' || first == '[' && last == ']' || first == '{' && last == '}' {
			r = specJoinTrimWide(r[1 : len(r)-1])
			continue
		}
		break
	}
	if r == "" || r[0] == '<' && r[len(r)-1] == '>' {
		return false
	}
	low := []byte(r)
	for i, b := range low {
		if b >= 'A' && b <= 'Z' {
			low[i] = b + 'a' - 'A'
		}
	}
	if specJoinNoReason[string(low)] {
		return false
	}
	for i := 1; i < len(r); i++ {
		if specJoinAlnum(r[i-1]) && specJoinAlnum(r[i]) {
			return true
		}
	}
	return false
}

// specJoinContainer is what starts a block of its own: a list marker, a quotation, a table row.
const specJoinContainer = `(?:[-*+>|]|[0-9]+[.)])`

var (
	specJoinFence      = regexp.MustCompile("^" + specJoinB + "*(?:```|~~~)")
	specJoinStart      = regexp.MustCompile(`^` + specJoinB + `*` + specJoinContainer + specJoinB)
	specJoinOnlyMarks  = regexp.MustCompile(`^(?:` + specJoinB + `|` + specJoinContainer + `|#+)*$`)
	specJoinBlankLine  = regexp.MustCompile(`^` + specJoinB + `*$`)
	specJoinBareCap    = regexp.MustCompile(`^CAP-[0-9]+[a-z]?$`)
	specJoinOpensCap   = regexp.MustCompile(`^CAP-[0-9]`)
	specJoinWrittenCap = regexp.MustCompile(`CAP-[0-9][A-Za-z0-9_-]*`)
)

// specJoinDoubt says whether a line has one of the shapes only when a wide blank in it is taken for a blank.
// Such a line is neither read as the shape nor passed over.
func specJoinDoubt(line string, shapes ...*regexp.Regexp) bool {
	plain := specJoinPlain(line)
	if plain == line {
		return false
	}
	for _, s := range shapes {
		if s.MatchString(plain) && !s.MatchString(line) {
			return true
		}
	}
	return false
}
