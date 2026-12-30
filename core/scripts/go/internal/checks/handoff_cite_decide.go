package checks

import (
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// handoffRowCite is a file a `test` row of the strategy table cites in its `Resolves to` cell.
type handoffRowCite struct{ ID, Case, Token string }

var (
	handoffCellRule  = regexp.MustCompile(`^:?-+:?$`)
	handoffPathOnly  = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	handoffHasExt    = regexp.MustCompile(`[^.]\.[A-Za-z0-9_]+$`)
	handoffLineRange = regexp.MustCompile(`:[0-9]+(-[0-9]+)?$`)
	handoffExt       = regexp.MustCompile(`[^.]\.[^.]+$`)
)

// handoffCandidate is the path a word of the cell names, without its quotes, brackets, node and line; "" for none.
func handoffCandidate(word string) string {
	word = handoffDrop(word, `'"`)
	if strings.Contains(word, "...") {
		return ""
	}
	word, _, _ = strings.Cut(strings.TrimLeft(word, "(<["), "::")
	word = handoffLineRange.ReplaceAllString(strings.TrimRight(word, ".,;:)>]"), "")
	if !handoffPathOnly.MatchString(word) || !handoffHasExt.MatchString(handoffBase(word)) {
		return ""
	}
	return word
}

func handoffWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(handoffBlanks, r) })
}

// handoffCells is a table line's cells as written; ok is false for a line that is no table line.
func handoffCells(line string) (cells []string, ok bool) {
	body, ok := strings.CutPrefix(strings.TrimLeft(line, handoffBlanks), "|")
	if !ok {
		return nil, false
	}
	return strings.Split(strings.TrimSuffix(strings.TrimRight(body, handoffBlanks), "|"), "|"), true
}

func handoffCell(c string) string {
	return strings.Trim(strings.ReplaceAll(c, "`", ""), handoffBlanks)
}

// handoffRowCites lists the files the `test` rows cite: the leading word of the cell when it stands outside
// backticks, and every word inside them. A row belongs to the last rule above it in the section, whatever text
// stands between, and is read when the line heading that rule names `Strategy id` first and `Resolves to`.
// unclosed is the line opening a fence that is never closed: no row after it is read.
func handoffRowCites(lines []string) (cites []handoffRowCite, unclosed string) {
	fenced, open := round.MergeReviewFenceLines([]byte(strings.Join(lines, "\n")))
	var (
		on, ours bool
		head     []string // the last line of a table that is no rule
	)
	for i, line := range lines {
		if i < len(fenced) && fenced[i] {
			continue
		}
		if record.StrategyLevel(line, record.StrategyHeading) == 2 {
			on = true
			continue
		}
		if !on {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		raw, ok := handoffCells(line)
		if !ok {
			continue
		}
		cells := make([]string, len(raw))
		for k, c := range raw {
			cells[k] = handoffCell(c)
		}
		// A line with no cell at all, `|` or `||`, is a rule too.
		if len(raw) == 1 && raw[0] == "" || !slices.ContainsFunc(cells, func(c string) bool { return !handoffCellRule.MatchString(c) }) {
			ours = len(head) > 0 && head[0] == "Strategy id" && slices.Contains(head, "Resolves to")
			continue
		}
		if handoffCellRule.MatchString(cells[0]) {
			continue
		}
		head = cells
		if !ours || len(cells) < 4 || cells[2] != "test" {
			continue
		}
		var words []string
		for k, span := range strings.Split(strings.Join(raw[3:], "|"), "`") {
			if w := handoffWords(span); k%2 == 1 {
				words = append(words, w...)
			} else if k == 0 && len(w) > 0 {
				words = append(words, w[0])
			}
		}
		done := map[string]bool{}
		for _, w := range words {
			if t := handoffCandidate(w); t != "" && !done[t] {
				done[t] = true
				cites = append(cites, handoffRowCite{handoffOr(cells[0]), handoffOr(cells[1]), t})
			}
		}
	}
	if open > 0 {
		unclosed = lines[open-1]
	}
	return cites, unclosed
}

func handoffOr(cell string) string {
	if cell == "" {
		return "-"
	}
	return cell
}

// handoffCiteLost says why a cited path (from the top level) leads to no tracked file; "" when it does, or when it
// is a bare name no tracked file shares the ending of, which is not a file's name.
func handoffCiteLost(p, at string, names []string) string {
	if strings.Contains(p, "/") {
		if slices.Contains(names, p) {
			return ""
		}
		return p + " is not tracked at " + at
	}
	dot := func(s string) string {
		if m := handoffExt.FindString(s); m != "" {
			return m[strings.Index(m, ".")+1:]
		}
		return ""
	}
	ext, known := dot(p), false
	for _, n := range names {
		b := handoffBase(n)
		if b == p {
			return ""
		}
		known = known || dot(b) == ext
	}
	if ext == "" || !known {
		return ""
	}
	return "no path tracked at " + at + " has that basename"
}
