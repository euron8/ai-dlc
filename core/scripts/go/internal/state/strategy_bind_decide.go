package state

import (
	"strings"

	"ai-dlc/internal/base"
)

// strategyUnbound is why a story's table is not written: no section to write it in, or two, or a table that
// holds what somebody filled in or what this reader cannot place.
func strategyUnbound(path string, tab strategyTable) (bad []base.Finding) {
	switch len(tab.Heads) {
	case 0:
		return []base.Finding{strategyRefusal(path, 0, "no `## Strategy Test IDs` heading, so there is no place for its table")}
	case 1:
	default:
		return []base.Finding{strategyRefusal(path, tab.Heads[1], "%d `## Strategy Test IDs` headings; a story carries exactly one", len(tab.Heads))}
	}
	for _, r := range tab.Rows {
		switch {
		case r.Aligned:
			return []base.Finding{strategyRefusal(path, r.Line, "the rule under the table's header carries colons; write it as `|---|---|---|---|`")}
		case r.Indented:
			return []base.Finding{strategyRefusal(path, r.Line, "a table row that does not begin at the start of its line")}
		case r.filled():
			return []base.Finding{strategyRefusal(path, r.Line, "the table has a filled Kind or Resolves to cell; a table somebody filled in is never overwritten")}
		}
	}
	return nil
}

// strategyBound is a story's text with its section rewritten: the heading, a blank line, and, where the first
// table line stood, or at the section's end when it had none, the era line and the table. The section's other
// table lines, its old era line and its blank lines go; its fenced lines and its prose stay, in their order. A
// blank line stands before the heading that ends the section. No byte outside the section changes, the line
// end missing from a last line there included.
func strategyBound(data []byte, t strategyText, table string) []byte {
	var out []string
	on, done := false, false
	emit := func() {
		if !done {
			out = append(out, base.EraToken, "")
			out = append(out, strings.Split(strings.TrimSuffix(table, "\n"), "\n")...)
		}
		done = true
	}
	for i, l := range t.Lines {
		if t.live(i) {
			if strategyTableHead.MatchString(l) {
				out, on = append(out, l, ""), true
				continue
			}
			if on && strings.HasPrefix(l, "## ") {
				emit()
				out, on = append(out, ""), false
			}
			if on && l == base.EraToken || on && base.TrimSpaceC(l) == "" {
				continue
			}
			if on && strings.HasPrefix(l, "|") {
				emit()
				continue
			}
		}
		out = append(out, l)
	}
	if on {
		emit()
	}
	text := strings.Join(out, "\n")
	if on || strings.HasSuffix(string(data), "\n") {
		text += "\n"
	}
	return []byte(text)
}
