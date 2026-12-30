package shard

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// CiteKind says what an item was read from.
type CiteKind int

const (
	CiteKindPath    CiteKind = iota // a cited path, with or without a line span
	CiteKindQuote                   // a `quote: <stem>: <span>` line
	CiteKindFinding                 // the finding asked for, when its heading is not in the file
)

// CiteState says what became of an item.
type CiteState int

const (
	CiteShown          CiteState = iota // printed: a CITE line, then its numbered lines
	CiteUnresolved                      // printed: an UNRESOLVED line with the reason
	CiteNoSpanNotShown                  // a path with no line that names no one file: returned, never printed
)

// CiteLine is one numbered line of a file.
type CiteLine struct {
	N    int
	Text string
}

// CiteItem is one cite and what was found for it.
type CiteItem struct {
	Cite   string // as written: "<path>:<span>", "<path>" or "quote:<stem>"
	Kind   CiteKind
	State  CiteState
	NoSpan bool       // a path cited with no line
	File   string     // the file the lines were read from, as found (a link's own path, never its target); "" unless shown
	Label  string     // what follows CITE
	A, B   int        // the span shown; 0 for none
	Lines  []CiteLine // the span with its context; none for a path with no line
	Reason string     // why it is not shown
}

// CiteShowInput says what to show. Exactly one of FindingsPath and Cites is given.
type CiteShowInput struct {
	FindingsPath string   // a findings file
	Cites        []string // or cites written out, `path:a-b`, several in one string split at commas
	Finding      string   // only the finding whose heading is `### F-n`; with FindingsPath only
	Root         string   // where a cited path is looked for; empty: where the caller stands
	SubjectDir   string   // where a quote's stem file is looked for; empty: Root
	Context      int      // lines shown before and after each span
}

// CiteShowResult is every cite, path cites first, then quotes, each group in the order written. Examined is
// Printed plus Unresolved; a path with no line that names no one file is counted in NoSpanNotShown alone.
type CiteShowResult struct {
	Items                                         []CiteItem
	Examined, Printed, Unresolved, NoSpanNotShown int
}

var (
	citeFindingRE  = regexp.MustCompile(`^F-[0-9]+$`)
	citeHeadingRE  = regexp.MustCompile(`^#{1,3}[[:space:]]`)
	citeStemLineRE = regexp.MustCompile(`^[[:space:]]*(-[[:space:]]+)?quote:[[:space:]]`)
)

// citeShowCheck refuses an input no answer can be made for.
func citeShowCheck(in CiteShowInput) error {
	switch {
	case in.FindingsPath == "" && len(citeShowEntries(in.Cites)) == 0:
		return fmt.Errorf("show-cites: a findings file or a list of cites is needed")
	case in.FindingsPath != "" && len(in.Cites) != 0:
		return fmt.Errorf("show-cites: a list of cites takes no findings file")
	case in.Finding != "" && !citeFindingRE.MatchString(in.Finding):
		return fmt.Errorf("show-cites: a finding is named F-<digits>, not %q", in.Finding)
	case in.Finding != "" && len(in.Cites) != 0:
		return fmt.Errorf("show-cites: a list of cites has no finding %s to select", in.Finding)
	case in.Context < 0:
		return fmt.Errorf("show-cites: the context is a count of lines, not %d", in.Context)
	}
	return nil
}

// citeShowEntries splits cites written out at commas and line ends and drops the blanks round each; an empty
// entry is none.
func citeShowEntries(cites []string) []string {
	var out []string
	for _, group := range cites {
		for _, c := range strings.FieldsFunc(group, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
			if c = base.TrimSpaceC(c); c != "" {
				out = append(out, c)
			}
		}
	}
	return out
}

// citeShowEntrySpans reads one written-out cite, whole, by the rule for a backticked run; one pair of backticks
// round it is taken off. None: the entry is no cited path (a blank or a backtick inside it, a path the rule
// drops), and its caller says so rather than pass it over or read a piece of it.
func citeShowEntrySpans(entry string) []CiteSpan {
	if len(entry) >= 2 && entry[0] == '`' && entry[len(entry)-1] == '`' {
		entry = entry[1 : len(entry)-1]
	}
	if strings.ContainsAny(entry, " \t\v\f`") {
		return nil
	}
	p, span, ok := citeNorm(entry)
	if !ok {
		return nil
	}
	return []CiteSpan{{Path: p, Span: span, Line: 1, Ticked: true}}
}

// citeClean takes the doubled and dot components out of a cited path, so the file an item names is spelled
// one way. dirOnly: the path was written with a closing `/` and names a directory or nothing, never a file.
func citeClean(cited string) (clean string, dirOnly bool) {
	return path.Clean(cited), strings.HasSuffix(cited, "/")
}

// citeSlice returns the lines of one finding: its `### F-n` heading (bold allowed) up to the next heading of
// one to three `#`. No lines: the finding is not in the text.
func citeSlice(lines []string, id string) []string {
	open := regexp.MustCompile(`^###[[:space:]]+\**` + regexp.QuoteMeta(id) + `([^0-9]|$)`)
	var out []string
	on := false
	for _, l := range lines {
		if on && citeHeadingRE.MatchString(l) {
			break
		}
		if !on && open.MatchString(l) {
			on = true
		}
		if on {
			out = append(out, l)
		}
	}
	return out
}

// citeShowSplit separates the quote lines from the rest and reads the rest by the span rule.
func citeShowSplit(lines []string) (spans []CiteSpan, stemLines []string) {
	for i, l := range lines {
		if citeStemLineRE.MatchString(l) {
			stemLines = append(stemLines, l)
			continue
		}
		spans = citeSpansLine(spans, l, i+1)
	}
	return spans, stemLines
}

// citeStemParse reads a quote line: the stem before the first ": " and the quoted span after it.
func citeStemParse(line string) (stem, span, body string, ok bool) {
	body = line[strings.Index(line, "quote:")+len("quote:"):]
	body = strings.TrimLeft(body, " \t\n\v\f\r")
	i := strings.Index(body, ": ")
	if i <= 0 || body[i+2:] == "" {
		return "", "", body, false
	}
	return body[:i], body[i+2:], body, true
}

// citeTree is what one walk of a directory found: every regular file under it, by its path from it, sorted;
// and every directory that could not be read.
type citeTree struct {
	Files  []string
	Unread []string
}

// citePick finds the one file of the tree whose path ends in the cited components. why is "" for one file.
func citePick(t citeTree, cited string) (rel, why string) {
	var hits []string
	for _, f := range t.Files {
		if f == cited || strings.HasSuffix(f, "/"+cited) {
			hits = append(hits, f)
		}
	}
	switch {
	case len(hits) >= 2:
		return "", fmt.Sprintf("ambiguous (%d files end in it)", len(hits))
	case len(t.Unread) > 0:
		return "", citeUnreadWhy(t)
	case len(hits) == 0:
		return "", "absent"
	}
	return hits[0], ""
}

// citePickStem finds the one file of the tree named <stem>.md, the stem taken as text.
func citePickStem(t citeTree, stem, under string) (rel, why string) {
	name := stem + ".md"
	var hits []string
	if !strings.Contains(stem, "/") {
		for _, f := range t.Files {
			if f[strings.LastIndex(f, "/")+1:] == name {
				hits = append(hits, f)
			}
		}
	}
	switch {
	case len(hits) >= 2:
		return "", fmt.Sprintf("ambiguous stem (%d files named %s under %s)", len(hits), name, under)
	case len(t.Unread) > 0 && !strings.Contains(stem, "/"):
		return "", citeUnreadWhy(t)
	case len(hits) == 0:
		return "", fmt.Sprintf("no stem file %s under %s", name, under)
	}
	return hits[0], ""
}

func citeUnreadWhy(t citeTree) string {
	if len(t.Unread) == 1 {
		return fmt.Sprintf("cannot tell (directory %s cannot be read)", t.Unread[0])
	}
	return fmt.Sprintf("cannot tell (directory %s and %d more cannot be read)", t.Unread[0], len(t.Unread)-1)
}

// citeSpanBounds reads "12" or "12-20". ok is false for a number that is no int.
func citeSpanBounds(span string) (a, b int, ok bool) {
	first, last := span, span
	if i := strings.Index(span, "-"); i >= 0 {
		first, last = span[:i], span[i+1:]
	}
	a, errA := strconv.Atoi(first)
	b, errB := strconv.Atoi(last)
	return a, b, errA == nil && errB == nil
}

// citeSpanIn says whether lines a to b are all lines of a file of total lines.
func citeSpanIn(a, b, total int) bool { return a >= 1 && a <= b && b <= total }

// citeNumbered returns lines a to b with the context before and after, clipped to the file.
func citeNumbered(lines []string, a, b, context int) []CiteLine {
	lo, hi := a-context, b+context
	if lo < 1 {
		lo = 1
	}
	if hi > len(lines) || hi < b {
		hi = len(lines)
	}
	out := make([]CiteLine, 0, hi-lo+1)
	for n := lo; n <= hi; n++ {
		out = append(out, CiteLine{N: n, Text: lines[n-1]})
	}
	return out
}

// citeOccurs counts a quoted span in a file, every occurrence on every line, one that overlaps the one before
// it included, and names the first line it is on.
func citeOccurs(lines []string, span string) (count, first int) {
	if span == "" {
		return 0, 0
	}
	for i, l := range lines {
		k := 0
		for at := 0; ; k++ {
			j := strings.Index(l[at:], span)
			if j < 0 {
				break
			}
			at += j + 1
		}
		if k > 0 && first == 0 {
			first = i + 1
		}
		count += k
	}
	return count, first
}

// citeResult counts the items.
func citeResult(items []CiteItem) CiteShowResult {
	r := CiteShowResult{Items: items}
	for _, it := range items {
		switch it.State {
		case CiteShown:
			r.Examined++
			r.Printed++
		case CiteUnresolved:
			r.Examined++
			r.Unresolved++
		case CiteNoSpanNotShown:
			r.NoSpanNotShown++
		}
	}
	return r
}

// CiteShowText prints a result: `CITE <label>` and the numbered lines for each item shown, `UNRESOLVED <cite>
// <reason>` for each that could not be, nothing for a path with no line that names no one file, and the last
// line with the four counts as the result carries them.
func CiteShowText(r CiteShowResult) []byte {
	var b strings.Builder
	for _, it := range r.Items {
		switch it.State {
		case CiteShown:
			fmt.Fprintf(&b, "CITE %s\n", base.ShownName(it.Label))
			for _, l := range it.Lines {
				fmt.Fprintf(&b, "%d: %s\n", l.N, l.Text)
			}
		case CiteUnresolved:
			fmt.Fprintf(&b, "UNRESOLVED %s %s\n", base.ShownName(it.Cite), base.ShownName(it.Reason))
		}
	}
	fmt.Fprintf(&b, "show-cites: %d examined, %d printed, %d unresolved, %d no-span not shown\n",
		r.Examined, r.Printed, r.Unresolved, r.NoSpanNotShown)
	return []byte(b.String())
}
