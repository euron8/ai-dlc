package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/round"
)

// carriedKind says what a line of a prior review is to the pass after it.
type carriedKind int

const (
	carriedHeading  carriedKind = iota // a finding written as a `#### ` heading
	carriedLabel                       // a finding written as a bold label opening with its id; not in a held prior
	carriedNote                        // a line of a prior not held to the heading form, before any finding: not carried
	carriedLeadIn                      // prose before the first heading of a container of a held prior: not a finding
	carriedUnparsed                    // a finding of a held prior written some other way: it cannot be carried
	carriedNameless                    // a `#### ` heading with no text a carried: line could name: it cannot be carried
)

// carriedPrior is one thing the priors reader found, in the file's order.
type carriedPrior struct {
	Kind carriedKind
	Sev  string // the container: Critical, Important, or Critical/Important directly under `## Findings`
	Text string // a finding's carry string; of any other kind, the line without its leading blanks
	Key  string // Text as it is compared
	ID   string // of a label: the finding id it opens with
	Line int

	// Of a heading: `-` for no such line, `?` for one that cannot be read or for more than one.
	Class, Files string
	HandOver     bool // the finding is handed to another shard of the same pass
}

// carriedLine is one line of a review, outside its fences.
type carriedLine struct {
	N     int
	Text  string
	Below bool // it stands below a fence that nothing closes, so whether it is an example cannot be told
}

// carriedOutside is a review's lines outside its fences, as package round follows fences in a review.
func carriedOutside(review []byte) (out []carriedLine) {
	for _, l := range carriedAll(review) {
		if !l.Below {
			out = append(out, l)
		}
	}
	return out
}

// carriedAll is those lines and every line below a fence that nothing closes. The readers of a prior take them: a
// finding that is out of sight would go unanswered.
func carriedAll(review []byte) (out []carriedLine) {
	fenced, open := round.MergeReviewFenceLines(review)
	lines := strings.Split(string(review), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		below := open > 0 && i >= open
		if below || i >= len(fenced) || !fenced[i] {
			out = append(out, carriedLine{i + 1, l, below})
		}
	}
	return out
}

// A blank is a space or a tab, a letter is A-Z or a-z, and every other byte is itself.

func carriedBlank(c byte) bool { return c == ' ' || c == '\t' }
func carriedDigit(c byte) bool { return c >= '0' && c <= '9' }
func carriedAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func carriedTrimLeft(s string) string { return strings.TrimLeft(s, " \t") }

func carriedLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// carriedNorm trims blanks and makes every inner run of them one space.
func carriedNorm(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case !carriedBlank(s[i]):
			b = append(b, s[i])
		case len(b) > 0 && b[len(b)-1] != ' ':
			b = append(b, ' ')
		}
	}
	return strings.TrimSuffix(string(b), " ")
}

// carriedKey is a carry string as it is compared: normal blanks, and no `.:;,` or blank at its end.
func carriedKey(s string) string { return strings.TrimRight(carriedNorm(s), ".:;, \t") }

// carriedID is the finding id s opens with (letters, at most one `-`, digits, then no letter or digit); "" for
// none.
func carriedID(s string) string {
	i := 0
	for i < len(s) && carriedAlpha(s[i]) {
		i++
	}
	if i == 0 {
		return ""
	}
	if i < len(s) && s[i] == '-' {
		i++
	}
	from := i
	for i < len(s) && carriedDigit(s[i]) {
		i++
	}
	if i == from || i < len(s) && carriedAlpha(s[i]) {
		return ""
	}
	return s[:i]
}

// carriedUnbullet drops a `-` or `*` bullet from the start of s.
func carriedUnbullet(s string) string {
	if len(s) > 1 && (s[0] == '-' || s[0] == '*') && carriedBlank(s[1]) {
		return carriedTrimLeft(s[1:])
	}
	return s
}

// carriedIsBullet says whether t opens with a bullet or a list number and a blank.
func carriedIsBullet(t string) bool {
	i := 0
	for i < len(t) && carriedDigit(t[i]) {
		i++
	}
	marks := ".)"
	if i == 0 {
		marks = "-*+"
	}
	return i+1 < len(t) && strings.IndexByte(marks, t[i]) >= 0 && carriedBlank(t[i+1])
}

// carriedIsNone says whether t says that a container is empty.
func carriedIsNone(t string) bool {
	rest, ok := strings.CutPrefix(strings.TrimLeft(carriedUnbullet(carriedLower(t)), "*_("), "none")
	return ok && (rest == "" || !carriedAlpha(rest[0]))
}

// carriedBold reads the bold span a line opens with at column 0, after at most one bullet. label is the span
// when it opens with a finding id; wrapped says that such a span does not close on this line.
func carriedBold(line string) (label, id string, wrapped bool) {
	b, ok := strings.CutPrefix(carriedUnbullet(line), "**")
	if !ok {
		return "", "", false
	}
	span, _, closed := strings.Cut(b, "**")
	span = carriedNorm(span)
	if id = carriedID(span); id == "" {
		return "", "", false
	}
	if !closed {
		return "", "", true
	}
	return span, id, false
}

// carriedField reads the value of a `Class:` or `Files:` line; `?` when it is empty or holds one of bad.
func carriedField(rest, bad string) string {
	v := strings.TrimRight(carriedTrimLeft(rest), " \t\r")
	if v == "" || strings.ContainsAny(v, bad) {
		return "?"
	}
	return v
}

// carriedIsFindings says whether a line opens a `## Findings...` section.
func carriedIsFindings(line string) bool {
	rest, two := strings.CutPrefix(line, "## ")
	return two && strings.HasPrefix(carriedLower(carriedNorm(rest)), "findings")
}

// carriedContainer is the container a `### ` heading opens, Critical or Important; "" for any other.
func carriedContainer(line string) string {
	h := strings.TrimLeft(carriedLower(carriedNorm(line[len("### "):])), "*")
	switch {
	case strings.HasPrefix(h, "critical"):
		return "Critical"
	case strings.HasPrefix(h, "important"):
		return "Important"
	}
	return ""
}

// carriedPriors reads what a review leaves to the pass after it. It is the one reader: the pair check, the list
// and the classes all take their findings, and their order, from here. held says that the review is held to the
// heading form.
//
// A finding is a `#### ` heading inside a `## Findings...` section, directly under it or under a `### ` heading
// that opens with Critical or Important in any letter case.
func carriedPriors(review []byte, held bool) (out []carriedPrior) {
	var (
		findings bool   // inside `## Findings...`
		top      bool   // and before its first `### `
		sev      string // the container; "" outside one
		seen     bool   // the container has had a heading
		labelled bool   // the container has had a label
		open     = -1   // the heading whose body is being read
		classes  int    // its Class: lines
		files    int    // its Files: lines
	)
	field := func(n *int, at *string, rest, bad string) {
		if *n++; *n > 1 {
			*at = "?"
			return
		}
		*at = carriedField(rest, bad)
	}
	for _, l := range carriedOutside(review) {
		switch line := l.Text; {
		case strings.HasPrefix(line, "# "), strings.HasPrefix(line, "## "):
			findings = carriedIsFindings(line)
			top, sev, open = findings, "", -1
			continue
		case strings.HasPrefix(line, "### "):
			top, sev, open, seen, labelled = false, carriedContainer(line), -1, false, false
			continue
		case strings.HasPrefix(line, "#### "):
			open = -1
			if !top && (!findings || sev == "") {
				continue
			}
			p := carriedHeadingOf(l, sev)
			p.Class, p.Files = "-", "-"
			open, seen, classes, files = len(out), true, 0, 0
			out = append(out, p)
			continue
		}
		if open >= 0 {
			p := &out[open]
			if rest, ok := strings.CutPrefix(l.Text, "Class:"); ok {
				field(&classes, &p.Class, rest, " \t")
			} else if rest, ok := strings.CutPrefix(l.Text, "Files:"); ok {
				field(&files, &p.Files, rest, "\t")
			} else if strings.HasPrefix(l.Text, "handover:") {
				p.HandOver = true
			}
			continue
		}
		t := carriedTrimLeft(l.Text)
		if !findings || sev == "" || seen || t == "" || carriedIsNone(t) {
			continue
		}
		p := carriedPrior{Sev: sev, Text: t, Line: l.N}
		label, id, wrapped := carriedBold(l.Text)
		switch {
		case held && (carriedIsBullet(t) || label != "" || wrapped):
			p.Kind = carriedUnparsed
		case held:
			p.Kind = carriedLeadIn
		case label != "":
			p.Kind, p.Text, p.Key, p.ID = carriedLabel, label, carriedKey(label), id
			labelled = true
		case labelled:
			continue // the body of the label above it
		default:
			p.Kind = carriedNote
		}
		out = append(out, p)
	}

	// Each line below a fence that nothing closes may stand or may be an example. So each is read as if any of those
	// above it were an example: it can add a finding or put one in doubt, and it never ends a section, clears a
	// finding or hands one over.
	for _, l := range carriedAll(review) {
		if !l.Below {
			continue
		}
		t := carriedTrimLeft(l.Text)
		label, id, wrapped := carriedBold(l.Text)
		p := carriedPrior{Sev: sev, Text: t, Line: l.N}
		switch line := l.Text; {
		case strings.HasPrefix(line, "## "):
			if carriedIsFindings(line) {
				findings, top = true, true
			}
			continue
		case strings.HasPrefix(line, "### "):
			if s := carriedContainer(line); s != "" {
				sev, seen, labelled = s, false, false
			}
			continue
		case strings.HasPrefix(line, "#### "):
			if !top && (!findings || sev == "") {
				continue
			}
			p = carriedHeadingOf(l, sev)
			if p.Kind == carriedNameless { // named by its line, so that the next pass can answer it
				p.Kind, p.Text = carriedHeading, fmt.Sprintf("finding without a name at line %d", l.N)
				p.Key = carriedKey(p.Text)
			}
		case open >= 0 && strings.HasPrefix(line, "Class:"):
			out[open].Class = "?"
			continue
		case open >= 0 && strings.HasPrefix(line, "Files:"):
			out[open].Files = "?"
			continue
		case !findings || sev == "" || seen || t == "" || carriedIsNone(t):
			continue
		case held && (carriedIsBullet(t) || label != "" || wrapped):
			p.Key = carriedKey(t)
		case held:
			continue // prose
		case label != "":
			p.Kind, p.Text, p.Key, p.ID = carriedLabel, label, carriedKey(label), id
		case labelled:
			continue
		default:
			p.Kind = carriedNote
		}
		p.Class, p.Files = "?", "?"
		out = append(out, p)
	}
	return out
}

// carriedHeadingOf is the finding of a `#### ` heading in the container sev.
func carriedHeadingOf(l carriedLine, sev string) carriedPrior {
	p := carriedPrior{Sev: sev, Text: carriedNorm(l.Text[len("#### "):]), Line: l.N}
	if p.Key = carriedKey(p.Text); p.Key == "" {
		p.Kind, p.Text = carriedNameless, l.Text
	}
	if sev == "" {
		p.Sev = "Critical/Important"
	}
	return p
}

// carriedMarked says whether a review carries a column-0 `reviewed-sha:` line, below a fence that nothing closes too.
func carriedMarked(review []byte) bool {
	for _, l := range carriedAll(review) {
		if strings.HasPrefix(l.Text, carriedShaField) {
			return true
		}
	}
	return false
}

// carriedOneID counts, for each finding id, the labels that carry it. A line that is not carried and gives the id
// alone in its second tab-separated cell counts too: it may be another finding of that id.
func carriedOneID(priors []carriedPrior) map[string]int {
	n := map[string]int{}
	for _, p := range priors {
		if p.Kind == carriedLabel {
			n[p.ID]++
		} else if cells := strings.Split(p.Text, "\t"); p.Kind == carriedNote && len(cells) > 1 {
			n[cells[1]]++
		}
	}
	return n
}
