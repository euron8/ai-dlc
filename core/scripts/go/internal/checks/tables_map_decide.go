package checks

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// tablesTongue is one reading of letters and blanks. Two are asked, plain ASCII and one that also takes the
// letters of tablesWide and the no-break space, and the answer that refuses stands.
type tablesTongue struct {
	lower   func(string) string
	level   *regexp.Regexp // a heading, asked of the line as it is
	heading *regexp.Regexp // the map's heading, asked of the small letters
	pattern [3]*regexp.Regexp
}

var (
	tablesTongues = []tablesTongue{tablesTongueOf(carriedLower, ""), tablesTongueOf(tablesWide, `\x{A0}`)}

	tablesSlugs = [3]string{"reviewer-asserts-without-rerun", "ancestor-check-fabrication", "rubber-stamp-without-repl"}

	tablesDisposed = regexp.MustCompile(`(^|[^a-z0-9_])(clear|revised|n/a|n-a)([^a-z0-9_]|$)|not[- ]matched`)
	tablesNotAppl  = regexp.MustCompile(`(^|[^a-z0-9_])(n/a|n-a)([^a-z0-9_]|$)|not[- ]applicable`)
)

func tablesTongueOf(lower func(string) string, more string) tablesTongue {
	space := `[\t\n\v\f\r ` + more + `]`
	t := tablesTongue{
		lower:   lower,
		level:   regexp.MustCompile(`^#+` + space),
		heading: regexp.MustCompile(`^#+` + space + `*self-discrimination map`),
	}
	for k := range t.pattern {
		t.pattern[k] = regexp.MustCompile(fmt.Sprintf(`pattern%s*%d([^a-z0-9_]|$)`, space, k+1))
	}
	return t
}

// tablesMapLine is what table 19m reads off one line of a review.
type tablesMapLine struct {
	level    int // of the heading, 0 for none or one inside a fence
	names    [3]bool
	named    bool // one of names
	disposed bool
	notAppl  bool
}

// tablesMap judges the Self-Discrimination Map of a review: refused when the review is not text.
//
// The map's scope is the reviewer's own heading outside a code fence, down to the next heading of the same or a
// higher level. Each of Patterns 1, 2 and 3 is named, and disposed of on a line from one of its mentions down to
// the line before the next mention of any pattern. One complete section passes, and so does a review complete as
// a whole. No heading: SKIP no-map-heading. No section naming a pattern and each saying not applicable: SKIP
// map-not-applicable.
//
// Fences are followed as package round follows them in a review. Where the answer would be SKIP and a map heading
// stands below a fence that nothing closes, it is FAIL.
func tablesMap(name string, data []byte) (v tablesVerdict, refused string) {
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return v, name + " is not a UTF-8 text file"
	}
	lines, fenced, open := tablesText(data)
	rank := map[string]int{"SKIP": 1, "PASS": 2, "FAIL": 3}
	for _, t := range tablesTongues {
		if got := tablesMapIn(t, name, lines, fenced, open); rank[got.Word] > rank[v.Word] {
			v = got
		}
	}
	return v, ""
}

func tablesMapIn(t tablesTongue, name string, lines []string, fenced []bool, open int) tablesVerdict {
	read, maps, held := tablesMapRead(t, lines, fenced)
	v := tablesVerdict{Examined: 1}
	unclosed := open > 0 && held > open
	hidden := func() tablesVerdict {
		v.Word, v.Evidence = "FAIL", fmt.Sprintf("%s:%d", name, open)
		v.Message = fmt.Sprintf("a fence opened at line %d is never closed, and the Self-Discrimination Map heading at line %d stands in it", open, held)
		return v
	}
	if len(maps) == 0 && unclosed {
		return hidden()
	}
	if len(maps) == 0 {
		v.Word, v.Reason, v.Message = "SKIP", "no-map-heading", "no Self-Discrimination Map heading in "+name
		return v
	}
	pass := func(at int, where string) tablesVerdict {
		v.Word = "PASS"
		v.Message = fmt.Sprintf("Self-Discrimination Map at line %d: Patterns 1-3 named and disposed of (%s)", at+1, where)
		return v
	}
	noneApply := true
	for i, from := range maps {
		to := from + 1
		for to < len(read) && (read[to].level == 0 || read[to].level > read[from].level) {
			to++
		}
		section := read[from:to]
		lack, named := tablesMapJudge(section)
		if lack == "" {
			return pass(from, fmt.Sprintf("section %d of %d", i+1, len(maps)))
		}
		says := false
		for _, l := range section {
			says = says || l.notAppl
		}
		noneApply = noneApply && named == 0 && says
	}
	lack, _ := tablesMapJudge(read)
	if lack == "" {
		return pass(maps[0], "whole review")
	}
	if noneApply && unclosed {
		return hidden()
	}
	if noneApply {
		v.Word, v.Reason = "SKIP", "map-not-applicable"
		v.Message = "every Self-Discrimination Map section names no pattern and says not applicable"
		return v
	}
	v.Word, v.Evidence = "FAIL", fmt.Sprintf("%s:%d", name, maps[0]+1)
	v.Message = "Self-Discrimination Map present, Patterns 1-3 incomplete in every map section and in the whole review: " +
		lack + " (each of Patterns 1, 2 and 3 must be named with CLEAR, REVISED, N/A or not matched)"
	return v
}

// tablesMapRead reads the lines; maps holds the index of every map heading outside a fence, held is the line, from 1,
// of the last one inside a fence, 0 for none.
func tablesMapRead(t tablesTongue, lines []string, fenced []bool) (read []tablesMapLine, maps []int, held int) {
	for i, line := range lines {
		var (
			l     tablesMapLine
			small = t.lower(line)
		)
		if fenced[i] {
			if t.heading.MatchString(small) {
				held = i + 1
			}
		} else {
			hashes := len(line) - len(strings.TrimLeft(line, "#"))
			if t.level.MatchString(line) {
				l.level = hashes
			}
			if t.heading.MatchString(small) {
				l.level = hashes
				maps = append(maps, i)
			}
		}
		for k := range l.names {
			l.names[k] = strings.Contains(small, tablesSlugs[k]) || t.pattern[k].MatchString(small)
			l.named = l.named || l.names[k]
		}
		l.disposed = tablesDisposed.MatchString(small)
		l.notAppl = tablesNotAppl.MatchString(small)
		read = append(read, l)
	}
	return read, maps, held
}

// tablesMapJudge is what a run of lines lacks, "" for nothing, and how many patterns it names.
func tablesMapJudge(read []tablesMapLine) (lack string, named int) {
	var missing, open []string
	for k := 0; k < 3; k++ {
		has, ok := false, false
		for i := range read {
			if !read[i].names[k] {
				continue
			}
			has = true
			for j := i; j < len(read) && (j == i || !read[j].named) && !ok; j++ {
				ok = read[j].disposed
			}
		}
		switch n := fmt.Sprint(k + 1); {
		case !has:
			missing = append(missing, n)
		case !ok:
			open = append(open, n)
		}
	}
	named = 3 - len(missing)
	switch {
	case len(missing) > 0:
		return "missing=" + strings.Join(missing, ","), named
	case len(open) > 0:
		return "undispositioned=" + strings.Join(open, ","), named
	}
	return "", named
}
