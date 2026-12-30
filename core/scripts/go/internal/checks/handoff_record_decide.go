package checks

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const handoffRecordHeading = "Dev Agent Record"

var (
	handoffSectionEnd = regexp.MustCompile(`^##?[ \t]`)
	handoffComment    = regexp.MustCompile(`<!--.*-->`)
	handoffRuleRow    = regexp.MustCompile(`^\|?[ \t:|-]+\|?$`)
	handoffListMark   = regexp.MustCompile(`^([-+*]|[0-9]+\.)[ \t]+`)
	handoffHashes     = regexp.MustCompile(`^#+[ \t]*`)
	handoffValueAt    = regexp.MustCompile(`:|[ \t](—|–|-)[ \t]`)
	handoffDash       = regexp.MustCompile(`^(—|–|-)$`)
	handoffDashLead   = regexp.MustCompile(`^(—|–|-)[ \t]*`)
	handoffNothing    = regexp.MustCompile(`^(n/a|none|see (above|below))\.?$`)
	handoffBraces     = regexp.MustCompile(`^\{\{[^}]*\}\}$`)
	handoffTodo       = regexp.MustCompile(`^(tbd|\[todo\]|todo)\.?$`)
	handoffLabelOnly  = regexp.MustCompile(`^[^:]+:$`)
	handoffToFill     = regexp.MustCompile(`^(to be )?(populated|filled)( in)?( by [a-z ]+)? (during|at) implementation|^to be (populated|filled)( by [a-z ]+)?\.?$`)
)

func handoffDrop(s, chars string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(chars, r) {
			return -1
		}
		return r
	}, s)
}

// handoffSkeleton says whether a line of the section says nothing: blank, a placeholder of the template, a label
// with no value, or a subheading with no value of its own.
func handoffSkeleton(t string) bool {
	t = strings.Trim(t, " \t")
	if t == "" {
		return true
	}
	p := strings.Trim(handoffDrop(handoffLower(t), "*_()"), " \t")
	if handoffToFill.MatchString(p) {
		return true
	}
	t, p = handoffListMark.ReplaceAllString(t, ""), handoffListMark.ReplaceAllString(p, "")
	if strings.HasPrefix(t, "###") {
		h := handoffHashes.ReplaceAllString(t, "")
		at := handoffValueAt.FindStringIndex(h)
		if at == nil {
			return true
		}
		h = h[at[1]:]
		q := strings.Trim(handoffLower(h), " \t")
		return handoffDash.MatchString(q) || handoffNothing.MatchString(handoffDashLead.ReplaceAllString(q, "")) || handoffSkeleton(h)
	}
	return handoffBraces.MatchString(t) || handoffTodo.MatchString(p) || handoffLabelOnly.MatchString(p)
}

// handoffRecord says what is wrong with a story's Dev Agent Record: "absent", "empty", or "" when the section
// holds content. It runs from its level-2 heading to the next heading of level 1 or 2. Comments, the rule and the
// header of a table, a row with nothing after its first cell and a skeleton line are not content; a line in a
// closed fence is, unless it is a skeleton line.
func handoffRecord(lines []string) string {
	var fence handoffFence
	var found, on, comment, lastRow bool
	count, fenced := 0, 0
	for _, l := range lines {
		t := strings.TrimSuffix(l, "\r")
		switch fence.step(l) {
		case handoffOpens:
			continue
		case handoffCloses:
			if on {
				count += fenced
			}
			fenced = 0
			continue
		case handoffInside:
			if on && !handoffSkeleton(t) {
				fenced++
			}
			continue
		}
		if record.StrategyLevel(t, handoffRecordHeading) == 2 {
			found, on, comment, lastRow = true, true, false, false
			continue
		}
		if handoffSectionEnd.MatchString(t) {
			on = false
		}
		if !on {
			continue
		}
		if comment {
			i := strings.LastIndex(t, "-->")
			if i < 0 {
				continue
			}
			comment, t = false, t[i+3:]
		}
		t = handoffComment.ReplaceAllString(t, "")
		if i := strings.Index(t, "<!--"); i >= 0 {
			comment, t = true, t[:i]
		}
		t = strings.Trim(t, " \t")
		if t == "" {
			continue
		}
		if handoffRuleRow.MatchString(t) && strings.Contains(t, "-") {
			if lastRow {
				count--
			}
			lastRow = false
			continue
		}
		if strings.HasPrefix(t, "|") {
			cells := strings.Split(strings.TrimSuffix(t[1:], "|"), "|")
			lastRow = len(cells) < 2
			for _, c := range cells[1:] {
				lastRow = lastRow || handoffDrop(c, " \t*_`") != ""
			}
			if lastRow {
				count++
			}
			continue
		}
		lastRow = false
		if !handoffSkeleton(t) {
			count++
		}
	}
	switch {
	case !found:
		return "absent"
	case count <= 0:
		return "empty"
	}
	return ""
}
