package state

import "strings"

// LookSection is one heading's section: its line through the line before the next heading of the same or a
// higher level. Lines count from 1; End is the last one.
type LookSection struct {
	Line, End, Level int
	Heading          string
}

// LookSections is every section of a text, in order. A line inside a code fence is no heading; a fence closes on
// a run of its own character at least as long as the one that opened it.
func LookSections(lines []string) []LookSection {
	var (
		out  []LookSection
		char byte
		size int
	)
	for i, l := range lines {
		c, n, rest := lookFenceRun(l)
		if size > 0 {
			if c == char && n >= size && strings.Trim(rest, " \t\r") == "" {
				size = 0
			}
			continue
		}
		if n >= 3 && !(c == '`' && strings.Contains(rest, "`")) {
			char, size = c, n
			continue
		}
		level := 0
		for level < len(l) && l[level] == '#' {
			level++
		}
		if level < 1 || level > 6 || level == len(l) || l[level] != ' ' && l[level] != '\t' {
			continue
		}
		for j := range out {
			if out[j].End == 0 && out[j].Level >= level {
				out[j].End = i
			}
		}
		out = append(out, LookSection{Line: i + 1, Level: level, Heading: l})
	}
	for j := range out {
		if out[j].End == 0 {
			out[j].End = len(lines)
		}
	}
	return out
}

// lookFenceRun is the run of backticks or tildes a line opens with, and what follows it.
func lookFenceRun(line string) (c byte, n int, rest string) {
	body := strings.TrimLeft(line, " \t")
	if body == "" || body[0] != '`' && body[0] != '~' {
		return 0, 0, ""
	}
	rest = strings.TrimLeft(body, body[:1])
	return body[0], len(body) - len(rest), rest
}

// lookEnclosing is the innermost section a line stands in. The lines above the first heading are a section with
// no heading and level 0.
func lookEnclosing(sections []LookSection, line, lines int) LookSection {
	at := LookSection{Line: 1, End: lines}
	if len(sections) > 0 {
		at.End = sections[0].Line - 1
	}
	for _, s := range sections {
		if s.Line <= line && line <= s.End {
			at = s
		}
	}
	return at
}
