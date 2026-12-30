package round

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// QAMet says whether the newest gate-2 verdict of a story records one acceptance criterion as met.
type QAMet struct {
	Why    string   // why it does not, "" when it does
	NoPlan bool     // no gate-2 plan of the tree names the story: the tree cannot say
	Rel    string   // the verdict file, from the root of the tree
	Line   int      // the first row that reads PASS for the criterion
	Read   []QARead // every file the answer rests on
}

// QARead is one file as it was read.
type QARead struct {
	Path string
	Data []byte
}

var (
	acLabelForm  = regexp.MustCompile(`ac[- ]?([0-9]+)([a-z0-9._-]*)`)
	acListOpens  = regexp.MustCompile(`(?:^|[^a-z0-9])(acs?)(?::? *|-)([0-9]+)([a-z0-9._]*)`)
	acItemOpens  = regexp.MustCompile(`^[ \t]*(?:[-*+>][ \t]+|\|[ \t]*)()([0-9]+)([a-z0-9._]*)`)
	acListGoesOn = regexp.MustCompile(`^( *(?:,|/|&) *(?:and +)?| +and +|( *(?:-|\x{2013}|\x{2014}) *| +(?:to|through) +))(ac[- ]?)?([0-9]+)([a-z0-9._]*)`)
	acSpokenOf   = regexp.MustCompile(`(^|[^a-z0-9])acs?([^a-z]|$)|criteri`)
	qaMetHeading = regexp.MustCompile(`^ {0,3}(#+)([ \t]|$)`)
	// What opens a list without being a heading: a line that ends in a colon, one that is a bold label and no more, and
	// one with a line of "=" or "-" under it. The first row of a table opens one too.
	qaMetIntro = regexp.MustCompile(`:[ \t*_]*$|^[ \t]*([-*+>][ \t]+)?(\*\*|__)[^*]+(\*\*|__)[ \t.]*$`)
	qaMetUnder = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
)

// acLabel is one criterion's id: its number, and what follows it, as the "b" of AC5b.
type acLabel struct{ Number, Rest string }

// acLabels is every AC<number> of a text in small letters, also as AC-<number> and AC <number>.
func acLabels(text string) (out []acLabel) {
	for at := 0; ; {
		m := acLabelForm.FindStringSubmatchIndex(text[at:])
		if m == nil {
			return out
		}
		if from := at + m[0]; from == 0 || !base.IsAlnumC(text[from-1]) {
			rest := text[at+m[4] : at+m[5]]
			if next := acLabelForm.FindStringIndex(rest); next != nil {
				rest = rest[:next[0]] // the next id, as in AC5-AC7
			}
			out = append(out, acLabel{text[at+m[2] : at+m[3]], strings.Trim(rest, "._-")})
		}
		at += m[3]
	}
}

// acListed says whether a list of ids names want by a number alone or in a range. A list stands behind the word AC or ACs,
// and, with item, at the start of an item or in the first cell of a row. A number anywhere else is none, as the 5 of "within 5s".
func acListed(text string, item bool, want acLabel) bool {
	text = strings.NewReplacer("**", "", "`", "").Replace(text)
	number, err := strconv.Atoi(want.Number)
	list := func(form *regexp.Regexp, from int) (end int, found bool) {
		m := form.FindStringSubmatchIndex(text[from:])
		if m == nil {
			return -1, false
		}
		many, last := text[from+m[2]:from+m[3]] == "acs", acLabel{text[from+m[4] : from+m[5]], strings.Trim(text[from+m[6]:from+m[7]], "._")}
		end = from + m[7]
		found = last.same(want)
		for {
			n := acListGoesOn.FindStringSubmatch(text[end:])
			// A dash with a blank beside it goes on with prose, but for one between two written ids or behind ACs.
			if n == nil || n[3] == "" && !many && strings.ContainsAny(n[2], "-\u2013\u2014") && strings.Contains(n[2], " ") {
				return end, found
			}
			next := acLabel{n[4], strings.Trim(n[5], "._")}
			found = found || next.same(want)
			if n[2] != "" {
				low, bad := strconv.Atoi(last.Number)
				high, worse := strconv.Atoi(next.Number)
				found = found || errors.Join(err, bad, worse) == nil && low <= number && number <= high
			}
			last, end = next, end+len(n[0])
		}
	}
	if item {
		if _, found := list(acItemOpens, 0); found {
			return true
		}
	}
	for at := 0; at >= 0; {
		var found bool
		if at, found = list(acListOpens, at); found {
			return true
		}
	}
	return false
}

// same says whether two ids are one criterion, or one is a case of the other: AC5 and AC5b, and not AC5 and AC50, nor
// AC5a and AC5b.
func (a acLabel) same(b acLabel) bool {
	if len(a.Rest) > len(b.Rest) {
		a, b = b, a
	}
	rest, ok := strings.CutPrefix(b.Rest, a.Rest)
	digit := func(c byte) bool { return c >= '0' && c <= '9' }
	return ok && a.Number == b.Number && (rest == "" || a.Rest == "" || !digit(a.Rest[len(a.Rest)-1]) || !digit(rest[0]))
}

// NamesAC says whether a text names a criterion, the one it is a case of, or a case of it, in any letter case. An id
// with no AC<number> in it is looked for as it stands, with no letter or digit beside it. It is for a reader that
// refuses on a match.
func NamesAC(text, id string) bool {
	text, id = base.LowerASCII(text), base.LowerASCII(id)
	want, ok := acWanted(id)
	if !ok {
		for at := 0; id != "" && at+len(id) <= len(text); at++ {
			if text[at:at+len(id)] == id && (at == 0 || !base.IsAlnumC(text[at-1])) && (at+len(id) == len(text) || !base.IsAlnumC(text[at+len(id)])) {
				return true
			}
		}
		return false
	}
	for _, l := range acLabels(text) {
		if l.same(want) {
			return true
		}
	}
	return false
}

// acWanted is the criterion that an id in small letters names, false for an id with no AC<number>.
func acWanted(id string) (acLabel, bool) {
	own := acLabels(id)
	if len(own) == 0 {
		return acLabel{}, false
	}
	return own[len(own)-1], true
}

// qaMetUnix is a file with "\r\n" line ends as one with "\n": no pattern here meets the "\r".
func qaMetUnix(data []byte) []byte {
	return bytes.TrimSuffix(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\r"))
}

// qaMetText holds a verdict file to the criterion: every row that names it reads PASS, one row has it for its id, and
// no line sets it down as deferred. line is the first such row's.
func qaMetText(data []byte, id string) (line int, why string) {
	fenced, open := MergeReviewFenceLines(data)
	if open > 0 {
		return 0, fmt.Sprintf("a fence opened at line %d is never closed, so what follows is not read", open)
	}
	// The level of the heading that holds "defer", 0 outside one; what opens a list otherwise is one level below them
	// all. items says whether a number that begins an item is an id there.
	level, items := 0, false
	want, numbered := acWanted(base.LowerASCII(id))
	lines := mergeReviewLines(data)
	for i, l := range lines {
		if fenced[i] {
			continue
		}
		low := base.LowerASCII(l)
		says, acs := strings.Contains(low, "defer"), acSpokenOf.MatchString(low)
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		if m := qaMetHeading.FindStringSubmatch(l); m != nil {
			if depth := len(m[1]); level == 0 || depth <= level {
				if level, items = 0, false; says {
					level, items = depth, acs
				}
			}
		} else if says && level == 0 && (qaMetIntro.MatchString(l) || qaMetUnder.MatchString(next) ||
			mergeReviewRowRE.MatchString(l) && strings.Contains(next, "-") && mergeReviewRuleRE.MatchString(next)) {
			level, items = 7, acs
		}
		if (says || level > 0) && (NamesAC(l, id) || numbered && acListed(low, items, want)) {
			return 0, fmt.Sprintf("line %d names %s, or a case of it, where it speaks of a deferral", i+1, id)
		}
	}
	for _, r := range mergeReviewRows(data) {
		if !NamesAC(r.IDCell, id) {
			continue
		}
		switch {
		case r.Odd:
			return 0, fmt.Sprintf("the row at line %d has another number of cells than its table's first row, so its result cannot be told", r.Line)
		case !base.EqualFoldASCII(r.Result, "pass"):
			return 0, fmt.Sprintf("the row at line %d reads %q and not PASS", r.Line, r.Result)
		case line == 0 && base.EqualFoldASCII(r.AC, id):
			line = r.Line
		}
	}
	if line == 0 {
		return 0, "no row of its per-AC table has " + id
	}
	return line, ""
}

// qaMetPass is the pass a gate-2 verdict file's name gives for a story index, 0 for a name of another index. The
// index is compared with "." read as "-", the two ways one is written.
func qaMetPass(name, idx string) (int, error) {
	one := func(s string) string { return strings.ReplaceAll(s, ".", "-") }
	if got := mergeRecordFileIndex(name); got == "" || one(got) != one(idx) {
		return 0, nil
	}
	stem := strings.TrimSuffix(name, ".md")
	digits := stem[strings.LastIndex(stem, "-qa-validation")+len("-qa-validation"):]
	if digits == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(digits, "-p"))
	if err != nil {
		return 0, fmt.Errorf("the pass of %s is too large to read", base.ShownName(name))
	}
	return n, nil
}
