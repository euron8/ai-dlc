package shard

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// CiteSpan is one citation found in a text.
type CiteSpan struct {
	Path   string // the cited path, as the span rule leaves it
	Span   string // "12" or "12-20"; "" for a path cited with no line
	Line   int    // the line of the text it stands on, from 1
	Ticked bool   // it stood between backticks
}

// The span rule, one copy. A candidate is a backticked run with no blank in it, or, outside backticks, a word
// ending in `:<line>` or `:<line>-<line>`. A candidate is a cited path when, after the strips below, it holds a
// `/` or ends in a dot and one of the listed extensions, and is not text of another kind (a revision and a path,
// a URL, a range, a glob, a placeholder, an option, an absolute or home path).
var (
	citeTickRE = regexp.MustCompile("`[^` \t]+`")
	citeTailRE = regexp.MustCompile(`:[0-9]+(-[0-9]+)?$`)
	citeBareRE = regexp.MustCompile(`:[0-9]+(-[0-9]+)?[.,;)]*$`)
	citeBlanks = regexp.MustCompile(`[ \t]+`)
)

var citeExtensions = func() map[string]bool {
	m := map[string]bool{}
	for _, e := range base.FieldsAwk("py pyi ts tsx js jsx mjs cjs sh bash md json jsonl yml yaml toml ini cfg conf " +
		"txt log sql csv tsv html css scss go rs rb java kt c h cpp hpp sol tf lua xml lock pem env") {
		m[e] = true
	}
	return m
}()

// CiteSpans returns every citation in a text, line by line; on one line the backticked ones first, then the
// bare ones, each group in the order written. Resolving takes the backticked ones; showing takes all.
func CiteSpans(text []byte) []CiteSpan {
	var out []CiteSpan
	for i, line := range citeLines(text) {
		out = citeSpansLine(out, line, i+1)
	}
	return out
}

// citeLines splits a text into its lines; a last line with no newline is a line, and an empty text has none.
func citeLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	lines := strings.Split(string(text), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func citeSpansLine(out []CiteSpan, line string, n int) []CiteSpan {
	var rest strings.Builder
	for {
		loc := citeTickRE.FindStringIndex(line)
		if loc == nil {
			break
		}
		if path, span, ok := citeNorm(line[loc[0]+1 : loc[1]-1]); ok {
			out = append(out, CiteSpan{Path: path, Span: span, Line: n, Ticked: true})
		}
		rest.WriteString(line[:loc[0]])
		rest.WriteByte(' ')
		line = line[loc[1]:]
	}
	rest.WriteString(line)
	for _, word := range citeBlanks.Split(rest.String(), -1) {
		if !citeBareRE.MatchString(word) {
			continue
		}
		if path, span, ok := citeNorm(strings.TrimRight(word, ".,;)")); ok {
			out = append(out, CiteSpan{Path: path, Span: span, Line: n})
		}
	}
	return out
}

// citeNorm strips a candidate down to its path and line span, and says whether it is a cited path at all.
func citeNorm(tok string) (path, span string, ok bool) {
	if i := strings.Index(tok, "::"); i >= 0 {
		tok = tok[:i]
	}
	if loc := citeTailRE.FindStringIndex(tok); loc != nil {
		span = tok[loc[0]+1:]
		tok = tok[:loc[0]]
	}
	tok = strings.TrimRight(tok, ".,;:)")
	tok = strings.TrimPrefix(tok, "./")
	if tok == "" || strings.ContainsAny(tok, "*?<>{}$,^=\"|[]'") {
		return "", "", false
	}
	if strings.ContainsAny(tok[:1], "/~-") || strings.Contains(tok, ":") || strings.Contains(tok, "..") {
		return "", "", false
	}
	if !strings.Contains(tok, "/") && !citeHasExtension(tok) {
		return "", "", false
	}
	if tok == "./" {
		return "", "", false
	}
	return tok, span, true
}

// citeHasExtension: the name ends in a dot and a listed extension.
func citeHasExtension(tok string) bool {
	i := strings.LastIndex(tok, ".")
	return i >= 0 && citeExtensions[tok[i+1:]]
}
