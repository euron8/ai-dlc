package checks

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The decisions of `check ac-falsifiability`: a story's acceptance criteria, each a block opening at
// `- **AC<n> (<tags>).**` or `- **AC<n> — <title>.**` and closing at the next such header or the next
// heading. A fenced line is never a header, a heading or body the per-criterion keys are read from; the term
// scan reads the whole block.
//
//	(a) no term of the unbounded-terms list stands in a block, unless the block carries a
//	    `falsifiability_waiver:` line with a value
//	(b) every `prior_evidence:` citation names a file on disk, and a text in it when it names one
//	(c) a `run_not_before:` later than the sprint's planned close needs a `defers_to:` carry-over id
//
// A blank is a space, tab, line feed, vertical tab, form feed or carriage return. A line that reads as a
// header, a heading or a key only when one of the wider blanks outside ASCII counts as a blank is not
// judged: it is reported as in doubt.

// FalsifyVerb is the verb's name after the program.
const FalsifyVerb = "check ac-falsifiability"

const (
	falsifySpace = ` \t\n\x0b\f\r`
	falsifyWide  = falsifySpace + `\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`
)

// falsifyPair is one pattern in its two readings: blanks as listed, and the wider blanks too.
type falsifyPair struct{ plain, wide *regexp.Regexp }

// falsifyPattern builds a pair from a pattern in which `S` stands for the class of blanks.
func falsifyPattern(p string) falsifyPair {
	return falsifyPair{
		regexp.MustCompile(strings.ReplaceAll(p, "S", "["+falsifySpace+"]")),
		regexp.MustCompile(strings.ReplaceAll(p, "S", "["+falsifyWide+"]")),
	}
}

// is says whether a line matches, and whether the two readings part.
func (p falsifyPair) is(line string) (match, doubt bool) {
	a, b := p.plain.MatchString(line), p.wide.MatchString(line)
	return a, a != b
}

var (
	falsifyHeader  = falsifyPattern(`^S*[-*+]S*\*\*(AC[0-9]+[a-z]?)S*(\(|—|-|:)`)
	falsifyHeading = falsifyPattern(`^#{1,6}S`)
	// The lines that say a story presents acceptance criteria, in small letters.
	falsifyTrigger = regexp.MustCompile(strings.ReplaceAll(
		`^#{1,6}S*\**S*acceptanceS+criteria|^S*\*\*acceptanceS+criteria|^acceptance_criteria:S*[1-9]|^S*\*\*(given|when|then)\*\*`,
		"S", "["+falsifyWide+"]"))
)

// FalsifyBlock is one criterion: its id, its first and last line counted from 1, and which of its lines
// are fenced.
type FalsifyBlock struct {
	ID         string
	Start, End int
	Fenced     map[int]bool
}

// FalsifySegment cuts a story's lines into blocks. fenced says which lines stand in a code fence. trigger
// is true when an unfenced line says the story presents acceptance criteria; doubt lists the lines that
// could not be told from a header or a heading.
func FalsifySegment(lines []string, fenced []bool) (blocks []FalsifyBlock, trigger bool, doubt []int) {
	var cur *FalsifyBlock
	shut := func(end int) {
		if cur != nil {
			cur.End = end
			blocks = append(blocks, *cur)
			cur = nil
		}
	}
	for i, line := range lines {
		n := i + 1
		if fenced[i] {
			if cur != nil {
				cur.Fenced[n] = true
			}
			continue
		}
		header, d1 := falsifyHeader.is(line)
		heading, d2 := falsifyHeading.is(line)
		if d1 || d2 {
			doubt = append(doubt, n)
			continue
		}
		if header {
			shut(n - 1)
			cur = &FalsifyBlock{ID: falsifyHeader.plain.FindStringSubmatch(line)[1], Start: n, Fenced: map[int]bool{}}
			continue
		}
		if heading {
			shut(n - 1)
		}
		if falsifyTrigger.MatchString(anchorFold(line)) {
			trigger = true
		}
	}
	shut(len(lines))
	return blocks, trigger, doubt
}

// falsifyTrimLeft drops leading characters of the class.
func falsifyTrimLeft(s string, wide bool) string {
	return strings.TrimLeftFunc(s, func(r rune) bool { return falsifyIsSpace(r, wide) })
}

func falsifyIsSpace(r rune, wide bool) bool {
	switch r {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	if !wide {
		return false
	}
	switch {
	case r == 0x85, r == 0xa0, r == 0x1680, r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}

// FalsifyKey reads a `<key>: value` line: the key after leading blanks, the value after the blanks that
// follow the colon. doubt is true when the wider blanks would change either.
func FalsifyKey(line, key string) (value string, has, doubt bool) {
	read := func(wide bool) (string, bool) {
		rest, ok := strings.CutPrefix(falsifyTrimLeft(line, wide), key+":")
		if !ok {
			return "", false
		}
		return falsifyTrimLeft(rest, wide), true
	}
	v, has := read(false)
	wv, whas := read(true)
	return v, has, has != whas || v != wv
}

// FalsifyClean is a key's value without a trailing ` # comment`, the blanks around it and one layer of
// quotes.
func FalsifyClean(v string) string {
	for i := 0; i+1 < len(v); i++ {
		if falsifyIsSpace(rune(v[i]), false) && v[i+1] == '#' {
			v = v[:i]
			break
		}
	}
	v = strings.TrimFunc(v, func(r rune) bool { return falsifyIsSpace(r, false) })
	if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '"' || v[0] == '\'' || v[0] == '`') {
		v = v[1 : len(v)-1]
	}
	return v
}

func falsifyDigit(c byte) bool { return c >= '0' && c <= '9' }

func falsifyAlnum(c byte) bool {
	return falsifyDigit(c) || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

// FalsifyCarryOverOK says whether s is a carry-over id: `CO-S`, a sprint in digits, `-`, and a descriptor
// of letters, digits, `.`, `_` and `-` in which a letter or digit opens it or follows a `-`.
func FalsifyCarryOverOK(s string) bool {
	rest, ok := strings.CutPrefix(s, "CO-S")
	if !ok {
		return false
	}
	n, desc, ok := strings.Cut(rest, "-")
	if !ok || n == "" {
		return false
	}
	for i := 0; i < len(n); i++ {
		if !falsifyDigit(n[i]) {
			return false
		}
	}
	opened := false
	for i := 0; i < len(desc); i++ {
		c := desc[i]
		if !falsifyAlnum(c) && c != '.' && c != '_' && c != '-' {
			return false
		}
		if falsifyAlnum(c) && (i == 0 || desc[i-1] == '-') {
			opened = true
		}
	}
	return opened
}

// The sentinels the term list stands between, each on a line of its own.
const (
	falsifyTermsOpen = "<!-- AC_UNBOUNDED_TERMS v1 -->"
	falsifyTermsEnd  = "<!-- AC_UNBOUNDED_TERMS_END -->"
)

// FalsifyTerms reads the term list out of the step file's text: the lines strictly between the one line
// holding the opening sentinel and the next line holding the closing one, cut at commas, each term without
// the blanks around it, sorted, each once. problem says why there is no list: the sentinels are not there
// exactly once in that order, the list is empty, or a term holds a character that is no letter, digit,
// space, `-`, `_` or apostrophe.
func FalsifyTerms(text string) (terms []string, problem string) {
	lines := strings.Split(text, "\n")
	open, end := -1, -1
	for i, l := range lines {
		switch {
		case strings.Contains(l, falsifyTermsOpen):
			if open >= 0 {
				return nil, "the opening sentinel stands on more than one line"
			}
			open = i
		case strings.Contains(l, falsifyTermsEnd):
			if open < 0 || end >= 0 {
				return nil, "the closing sentinel stands before the opening one, or on more than one line"
			}
			end = i
		}
	}
	if open < 0 || end < 0 {
		return nil, "the sentinels are not both there"
	}
	seen := map[string]bool{}
	for _, l := range lines[open+1 : end] {
		for _, t := range strings.Split(l, ",") {
			t = strings.TrimFunc(t, anchorIsBlank)
			if t == "" || seen[t] {
				continue
			}
			for i := 0; i < len(t); i++ {
				if c := t[i]; !falsifyAlnum(c) && c != ' ' && c != '-' && c != '_' && c != '\'' {
					return nil, "the term '" + t + "' holds a character that is no letter, digit, space, '-', '_' or apostrophe"
				}
			}
			seen[t] = true
			terms = append(terms, t)
		}
	}
	if terms == nil {
		return nil, "the list parsed to ZERO terms"
	}
	sort.Strings(terms)
	return terms, ""
}

// falsifyWord says whether a byte is part of a word: a letter, a digit or `_`.
func falsifyWord(c byte) bool { return falsifyAlnum(c) || c == '_' }

// falsifyHolds says whether a line, already in small letters, holds the term with no word character
// directly before or after it.
func falsifyHolds(line, term string) bool {
	for from := 0; ; {
		i := strings.Index(line[from:], term)
		if i < 0 {
			return false
		}
		at := from + i
		after := at + len(term)
		if (at == 0 || !falsifyWord(line[at-1])) && (after == len(line) || !falsifyWord(line[after])) {
			return true
		}
		from = at + 1
	}
}

// FalsifyTermLine finds the first line of a block that holds a term as words of their own, whatever the
// case of its letters; "" and false for none.
func FalsifyTermLine(body []string, term string) (string, bool) {
	t := base.LowerASCII(term)
	for _, l := range body {
		if falsifyHolds(base.LowerASCII(l), t) || falsifyHolds(anchorFold(l), t) {
			return l, true
		}
	}
	return "", false
}

// falsifyExcerpt is the first 100 characters of a line.
func falsifyExcerpt(s string) string {
	n := 0
	for i := range s {
		if n == 100 {
			return s[:i]
		}
		n++
	}
	return s
}

// falsifyNul reports the first line holding a NUL byte, from 1; 0 for none.
func falsifyNul(text string) int {
	i := strings.IndexByte(text, 0)
	if i < 0 {
		return 0
	}
	return strings.Count(text[:i], "\n") + 1
}

// falsifyViewText says why the bytes of a sprint-status file are not text that lines are read from, nil when they are.
func falsifyViewText(raw []byte) error {
	if !utf8.Valid(raw) {
		return errors.New("it is not UTF-8 text")
	}
	if n := falsifyNul(string(raw)); n != 0 {
		return fmt.Errorf("it holds a NUL byte at line %d", n)
	}
	return nil
}

// FalsifySprintDoubt says whether the sprint that package record read out of a sprint-status file, "" for none, may not
// be the one its bytes name. The bytes are read twice, a line ending at a line feed alone: with the blanks outside ASCII
// counted as blanks and without. The two must agree to the letter, and record's must be their number. So a number written
// with more digits than the adoption floor reads is in doubt when record's, without its leading zeros, has fewer.
func FalsifySprintDoubt(raw, sprint string) bool {
	plain := falsifySprint(raw, false)
	return plain != falsifySprint(raw, true) || (plain == "") != (sprint == "") ||
		strings.TrimLeft(plain, "0") != strings.TrimLeft(sprint, "0") || record.AdoptFileNumber(plain) != record.AdoptFileNumber(sprint)
}

// falsifySprint is the digits of the first line `sprint: <digits>` at column 0, a `# comment` allowed after it; "" for none.
func falsifySprint(text string, wide bool) string {
	for _, l := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(l, "sprint:")
		if !ok {
			continue
		}
		rest = falsifyTrimLeft(rest, wide)
		n := 0
		for n < len(rest) && falsifyDigit(rest[n]) {
			n++
		}
		tail := falsifyTrimLeft(rest[n:], wide)
		if n > 0 && (tail == "" || tail[0] == '#') {
			return rest[:n]
		}
	}
	return ""
}

// FalsifyPlannedClose is the planned close of a sprint-status file, to be judged: value, as package record read it from
// text (raw with every line ending folded to a line feed), when the first `planned_close:` line of raw at column 0
// holds that value and nothing else, plain or in one pair of quotes, a ` # comment` allowed after it. Where that line
// holds more (a quote nothing closes, text after the closing quote) the answer is the line's, for the caller to refuse;
// "" when it holds nothing. twoWays is true, and there is no answer, when the first such line of raw, cut at line feeds
// alone, is not the first such line of text that holds anything, and either record reads a value or that line of raw
// holds something: the file then names one time to one reader and another to the next. So too when what would be
// answered is a time that record does not read: white space that only one of the two readers takes off stood between.
func FalsifyPlannedClose(raw, text, value string) (planned string, twoWays bool) {
	rest, read := falsifyCloseLine(raw, false), falsifyCloseLine(text, true)
	if rest != read && (value != "" || rest != "") {
		return "", true
	}
	for _, q := range []string{"", `"`, "'"} {
		after, ok := strings.CutPrefix(rest, q+value+q)
		if ok && (after == "" || strings.HasPrefix(falsifyTrimLeft(after, false), "#") && after[0] != '#') {
			return value, false
		}
	}
	if rest != value && record.SprintTimeOK(rest) {
		return "", true
	}
	return rest, false
}

// falsifyCloseLine is what follows `planned_close:` on the first such line of text, cut at line feeds, the white
// space at both ends taken off; with held, the first such line that then holds anything. "" for no such line.
func falsifyCloseLine(text string, held bool) string {
	for _, l := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(l, "planned_close:")
		if !ok {
			continue
		}
		rest = strings.TrimFunc(rest, func(r rune) bool { return falsifyIsSpace(r, false) })
		if rest != "" || !held {
			return rest
		}
	}
	return ""
}

// FalsifyWindow is one criterion's run window.
type FalsifyWindow struct {
	Story, AC, NotBefore string
	Deferred             bool
}

// FalsifyEarliest is the latest run_not_before among the windows that are not deferred; "none" for none.
func FalsifyEarliest(windows []FalsifyWindow) string {
	latest := ""
	for _, w := range windows {
		if !w.Deferred && w.NotBefore > latest {
			latest = w.NotBefore
		}
	}
	if latest == "" {
		return "none"
	}
	return latest
}

// FalsifyHolds says whether a line of the file holds the text. A line that is not UTF-8 text holds nothing.
func FalsifyHolds(data []byte, text string) bool {
	for _, l := range bytes.Split(data, []byte("\n")) {
		if bytes.Contains(l, []byte(text)) && utf8.Valid(l) {
			return true
		}
	}
	return false
}
