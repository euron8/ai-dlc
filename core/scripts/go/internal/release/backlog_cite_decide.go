package release

import (
	"regexp"
	"strings"
)

// The evidence-citation grammar: a location `path:N` or `path:N-M` in a line, and the quoted phrase bound
// to it. One reading, for the rule that judges citations and for the rule that compares a release's lines
// with its members'. Everything here takes text and returns data. Letters, digits and separators are
// ASCII; a blank is a space or a tab.

// BacklogCiteLoc matches a location: a path of two or more parts joined by '/', or a bare file name with
// one of the listed endings, then `:N` or `:N-M`. The longest match at the leftmost place is taken.
var BacklogCiteLoc = regexp.MustCompilePOSIX(`([A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+|[A-Za-z0-9_-][A-Za-z0-9_.-]*[.](md|` + "sh" + `|py|tsv|json|yml|yaml|awk)):[0-9]+(-[0-9]+)?`)

// BacklogCiteTail matches the phrase bound to a location, at the start of the text after it: an optional
// closing backtick, spaces only, then a double-quoted phrase of one byte or more.
var BacklogCiteTail = regexp.MustCompilePOSIX("^`?[ ]*\"[^\"]+\"")

// BacklogCiteConsumerPrefixes are the path prefixes of trees that are not in this repository: a path under
// one is not judged.
var BacklogCiteConsumerPrefixes = []string{
	"scripts" + "/ai-dlc/", "scripts" + "/ai-dlc-local/", "." + "claude/", "_bmad" + "-output/",
}

// The answers of BacklogCiteResolve that name no file.
const (
	BacklogCiteConsumer = "@CONS@"   // the path is under a consumer prefix
	BacklogCiteNoFile   = "@NOFILE@" // no tracked file, or more than one, answers to the path
)

// BacklogCite is one citation of a line.
type BacklogCite struct {
	Path     string // as written
	Span     string // `N` or `N-M`, as written
	From, To int    // N and M; To is N when there is no range
	Phrase   string // "" when no phrase is bound
	tail     string // the bound phrase as written, with its backtick, spaces and quotes
}

// backlogCiteNum reads the digits a string opens with as a number; one too long to hold is the largest.
func backlogCiteNum(s string) int {
	n := 0
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		if n > (1<<62)/10 {
			return 1 << 62
		}
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// backlogCiteWalk reads a line's citations and its skeleton.
func backlogCiteWalk(line string) ([]BacklogCite, string) {
	var (
		out []BacklogCite
		sk  strings.Builder
	)
	s := line
	for {
		loc := BacklogCiteLoc.FindStringIndex(s)
		if loc == nil {
			break
		}
		tok := s[loc[0]:loc[1]]
		sk.WriteString(s[:loc[0]])
		s = s[loc[1]:]
		c := BacklogCite{}
		if tl := BacklogCiteTail.FindString(s); tl != "" {
			c.tail = tl
			c.Phrase = tl[strings.IndexByte(tl, '"')+1 : len(tl)-1]
			s = s[len(tl):]
		}
		colon := strings.LastIndexByte(tok, ':')
		c.Path, c.Span = tok[:colon], tok[colon+1:]
		c.From = backlogCiteNum(c.Span)
		c.To = c.From
		mark := "\x01"
		if dash := strings.IndexByte(c.Span, '-'); dash >= 0 {
			c.To = backlogCiteNum(c.Span[dash+1:])
			mark = "\x02"
		}
		sk.WriteString(c.Path + ":" + mark + c.tail)
		out = append(out, c)
	}
	sk.WriteString(s)
	return out, sk.String()
}

// BacklogCiteTokens returns the citations of a line, in order.
func BacklogCiteTokens(line string) []BacklogCite {
	out, _ := backlogCiteWalk(line)
	return out
}

// BacklogCiteSkeleton returns a line with the numbers of each citation replaced by one mark (the byte 1 for
// `N`, the byte 2 for `N-M`): two lines with equal skeletons differ only in those numbers.
func BacklogCiteSkeleton(line string) string {
	_, sk := backlogCiteWalk(line)
	return sk
}

var (
	backlogCiteBlankRe   = regexp.MustCompile(`^[ \t]*$`)
	backlogCiteCloseRe   = regexp.MustCompile(`\*\*(LANDED|PARTIAL) \(v`)
	backlogCiteVerifyRe  = regexp.MustCompile(`^[ \t]*verify:`)
	backlogCiteSpacesRe  = regexp.MustCompile(`[ \t]+`)
	backlogCiteFailure   = "Failure caught:"
	backlogCiteTreeRoots = []string{"core/", "scripts/"}
)

// BacklogCiteEvidence returns the indexes, from 0, of the evidence lines among the lines of ONE entry: a
// line holding a close or partial mark (`**LANDED (v`, `**PARTIAL (v`) or the words `Failure caught:`, and
// a line opening `Outcome measured:` with the rest of its paragraph down to the next blank line. A
// `verify:` line is never one.
func BacklogCiteEvidence(lines []string) []int {
	var out []int
	inOutcome := false
	for i, t := range lines {
		if inOutcome && backlogCiteBlankRe.MatchString(t) {
			inOutcome = false
		}
		e := inOutcome
		if backlogCiteCloseRe.MatchString(t) || strings.Contains(t, backlogCiteFailure) {
			e = true
		}
		if backlogOutcomeRe.MatchString(t) {
			e, inOutcome = true, true
		}
		if e && !backlogCiteVerifyRe.MatchString(t) {
			out = append(out, i)
		}
	}
	return out
}

// BacklogCiteResolve answers which tracked file a cited path names, given the tracked paths: the path
// itself when it is tracked; for a bare file name, the one tracked file of that name under core/ or
// scripts/; BacklogCiteConsumer for a path under a consumer prefix; BacklogCiteNoFile otherwise.
func BacklogCiteResolve(files []string, path string) string {
	byName, n := "", 0
	for _, f := range files {
		if f == path {
			return path
		}
		for _, root := range backlogCiteTreeRoots {
			if strings.HasPrefix(f, root) && f[strings.LastIndexByte(f, '/')+1:] == path {
				byName = f
				n++
			}
		}
	}
	if strings.Contains(path, "/") {
		for _, p := range BacklogCiteConsumerPrefixes {
			if strings.HasPrefix(path, p) {
				return BacklogCiteConsumer
			}
		}
		return BacklogCiteNoFile
	}
	if n == 1 {
		return byName
	}
	return BacklogCiteNoFile
}

// backlogCiteSquash collapses each run of spaces and tabs to one space and takes one space off each end.
func backlogCiteSquash(s string) string {
	s = backlogCiteSpacesRe.ReplaceAllString(s, " ")
	s = strings.TrimPrefix(s, " ")
	return strings.TrimSuffix(s, " ")
}

// BacklogCitePhraseIn says whether the phrase is in the line text, both with their runs of spaces and tabs
// collapsed. An empty phrase is in nothing.
func BacklogCitePhraseIn(line, phrase string) bool {
	p := backlogCiteSquash(phrase)
	return p != "" && strings.Contains(backlogCiteSquash(line), p)
}
