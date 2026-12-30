package round

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// mergeReviewPattern is Check 1's pattern as the gate step file spells it. It is matched byte by byte, with
// capitals and small letters the same.
type mergeReviewPattern struct {
	Text string
	re   *regexp.Regexp
}

// mergeReviewWide gives every byte a character of its own, so that a pattern counts bytes.
func mergeReviewWide(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			r := make([]rune, len(s))
			for j := 0; j < len(s); j++ {
				r[j] = rune(s[j])
			}
			return string(r)
		}
	}
	return s
}

// mergeReviewPatternOf reads a pattern; ok is false for one that is no pattern.
func mergeReviewPatternOf(text string) (p mergeReviewPattern, ok bool) {
	re, err := regexp.CompilePOSIX(mergeReviewWide(base.LowerASCII(text)))
	if err != nil {
		return p, false
	}
	return mergeReviewPattern{Text: text, re: re}, true
}

// Match says whether a line matches.
func (p mergeReviewPattern) Match(line string) bool {
	return p.re.MatchString(mergeReviewWide(base.LowerASCII(line)))
}

// mergeReviewCheck1 is what Check 1 reads from one file.
type mergeReviewCheck1 struct {
	Count    int      // lines that match the pattern
	Distinct int      // different values those lines read
	First    string   // the value the first one reads; "<none>" when a verdict line has no value
	Values   []string // the different values, in the order first read
	Doubt    string   // why the file must not be read for a verdict; "" when it may be. The counts are given all the same
}

// List is the values with a blank between two.
func (c mergeReviewCheck1) List() string { return strings.Join(c.Values, " ") }

// mergeReviewLookalike writes as ASCII every blank and letter outside it that a reader can take for one of the pattern's.
var mergeReviewLookalike = strings.NewReplacer(
	"\u0085", " ", "\u00a0", " ", "\u1680", " ", "\u180e", " ", "\u2000", " ", "\u2001", " ", "\u2002", " ", "\u2003", " ", "\u2004", " ",
	"\u2005", " ", "\u2006", " ", "\u2007", " ", "\u2008", " ", "\u2009", " ", "\u200a", " ", "\u2028", " ", "\u2029", " ", "\u202f", " ",
	"\u205f", " ", "\u3000", " ", "\u0130", "i", "\u0131", "i", "\u017f", "s", "\u212a", "k")

// mergeReviewCheck1Value is the value a text opens with, after spaces and `*`: the run of capitals and
// underscores when it ends at the end of the text or before a blank, `.`, `,`, `(`, `)` or `*`; otherwise the
// whole word.
func mergeReviewCheck1Value(s string) string {
	s = strings.TrimLeft(s, " *")
	n := 0
	for n < len(s) && (s[n] >= 'A' && s[n] <= 'Z' || s[n] == '_') {
		n++
	}
	if n > 0 && (n == len(s) || strings.IndexByte(" \t.,()*", s[n]) >= 0) {
		return s[:n]
	}
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

// mergeReviewCheck1Read reads a file the way Check 1 does: at each line the pattern matches, the value after
// the first `:`, else on the next line that is not blank. Each caller applies its own rule on the counts, and takes no
// verdict from a file in doubt: one with a NUL byte, with a verdict read from a line that is not valid UTF-8, or with a line
// that would be a verdict line if a blank or a letter outside ASCII were a plain one.
func mergeReviewCheck1Read(p mergeReviewPattern, data []byte, path string) (mergeReviewCheck1, *mergeReviewRefusal) {
	var c mergeReviewCheck1
	doubt := func(format string, a ...any) {
		if c.Doubt == "" {
			c.Doubt = fmt.Sprintf(format, a...)
		}
	}
	if bytes.IndexByte(data, 0) >= 0 {
		doubt("holds a NUL byte and is not text")
	}
	for i, l := range mergeAdvLines(data) {
		if p.Match(l) {
			c.Count++
		} else if plain := mergeReviewLookalike.Replace(l); plain != l && p.Match(plain) {
			doubt("has at line %d a verdict line but for a character outside ASCII", i+1)
		}
	}
	if c.Count == 0 {
		return c, nil
	}
	lines := mergeReviewLines(data)
	seen := map[string]bool{}
	for i, l := range lines {
		if !p.Match(l) {
			continue
		}
		_, s, colon := strings.Cut(l, ":")
		if !colon {
			for _, next := range lines[i+1:] {
				if strings.Trim(next, " \t") != "" {
					s = next
					break
				}
			}
		}
		if !utf8.ValidString(s) {
			doubt("gives the verdict of line %d in text that is not valid UTF-8", i+1)
		}
		v := mergeReviewCheck1Value(s)
		if v == "" {
			v = "<none>"
		}
		if !seen[v] {
			seen[v] = true
			c.Values = append(c.Values, v)
		}
	}
	c.Distinct = len(c.Values)
	if c.Distinct == 0 {
		return c, mergeReviewCannot("lead", fmt.Sprintf("reading the verdict value of %s returned no value for %d match(es); the value reader is broken, not the file", path, c.Count))
	}
	c.First = c.Values[0]
	return c, nil
}

// mergeReviewVerdictOf is the one verdict a review file carries: at least one line matches, every match reads
// the same value, and the value is one of the gate's.
func mergeReviewVerdictOf(l mergeReviewLifts, data []byte, path string) (verdict string, r *mergeReviewRefusal) {
	c, r := mergeReviewCheck1Read(l.Pattern, data, path)
	if r != nil {
		return "", r
	}
	if c.Doubt != "" {
		return "", mergeReviewRefuse("serial", path+" "+c.Doubt+", so no verdict is read from it")
	}
	if c.Count == 0 {
		return "", mergeReviewRefuse("serial", path+" matches Check 1's verdict pattern 0 time(s), so it carries no verdict to read")
	}
	if c.Distinct != 1 {
		return "", mergeReviewRefuse("serial", fmt.Sprintf("%s matches Check 1's verdict pattern %d time(s) reading %d different values (%s); one review file carries one verdict", path, c.Count, c.Distinct, c.List()))
	}
	if l.Gate.Rank(c.First) == 0 {
		return "", mergeReviewRefuse("serial", fmt.Sprintf("Check 1 reads '%s' from %s, which is not one of %s (%s's ## Verdict set)", c.First, path, l.Gate.RankedText(), l.Gate.RoleName))
	}
	return c.First, nil
}

// MergeVerdictRules is what one gate's verdicts are read by: Check 1's pattern and the gate's verdict set.
type MergeVerdictRules struct{ lifts mergeReviewLifts }

// Read is the one verdict of a review file's bytes, as MergeReadVerdict reads it; refusal says why there is none.
func (m MergeVerdictRules) Read(data []byte, path string) (verdict, refusal string) {
	verdict, r := mergeReviewVerdictOf(m.lifts, data, path)
	if r != nil {
		return "", r.Reason
	}
	return verdict, ""
}

// Passes says whether a verdict passes the gate: it is the best of the gate's set.
func (m MergeVerdictRules) Passes(verdict string) bool { return m.lifts.Gate.Rank(verdict) == 1 }

// mergeReviewKeyedText is one shard's key and bytes.
type mergeReviewKeyedText struct {
	Key  string
	Data []byte
}

// mergeReviewPatternOwners is the owners of a merged file that matches Check 1 more than once: every shard with
// a matching line outside a fence, its completion marker aside; "lead" when there is none.
func mergeReviewPatternOwners(p mergeReviewPattern, shards []mergeReviewKeyedText) string {
	var out []string
	for _, s := range shards {
		var fence mergeReviewFence
		for _, l := range mergeReviewLines(s.Data) {
			if !fence.Skip(l) && !strings.HasPrefix(l, mergeReviewMarkLabel) && p.Match(l) {
				out = append(out, s.Key)
				break
			}
		}
	}
	if len(out) == 0 {
		return "lead"
	}
	return strings.Join(out, " ")
}

// mergeReviewNoFile is the refusal for a path that is no plain file.
func mergeReviewNoFile(path string) *mergeReviewRefusal {
	return mergeReviewRefuse("serial", path+" is not a regular file; name the review file whose verdict is read")
}

// mergeReviewClosedFile is the refusal for a file whose bytes could not be read.
func mergeReviewClosedFile(path string) *mergeReviewRefusal {
	return mergeReviewCannot("serial", path+" cannot be read, so it carries no verdict to read")
}

// mergeReviewVerdictText is the line that answers a read verdict.
func mergeReviewVerdictText(path, verdict string) string {
	return "VERDICT: " + path + " verdict=" + verdict
}
