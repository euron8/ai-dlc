package checks

import (
	"strings"
)

// escPatchMark is the line the history is asked to print before each commit's patch.
const escPatchMark = "@@@"

// escHeadingText is a heading line's text without its closing spaces, tabs and returns; ok is false for a
// line that opens no `## ` or `### ` record.
func escHeadingText(line string) (string, bool) {
	if !strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") {
		return "", false
	}
	return strings.TrimRight(line, " \t\r"), true
}

// escHardField says whether a patch line's text is a status field that opens its line with HARD_BLOCK.
func escHardField(text string) bool {
	for _, lab := range escStatusLabels {
		if rest, is := strings.CutPrefix(text, lab); is {
			return strings.HasPrefix(strings.TrimLeft(rest, " \t"), escHardBlock)
		}
	}
	return false
}

// escCommittedHard reads the escalation file as it stands and every patch of its history, and answers for
// each heading that some commit carried under a HARD_BLOCK status field: true when the heading is held once
// and no patch adds it twice, false when it is doubled. A doubled heading is judged by nobody: which entry
// the old status belonged to cannot be told.
//
// A heading enters a patch with its status below it; the unchanged lines around a change carry the status
// of an entry whose status changed later.
func escCommittedHard(current, history []string) map[string]bool {
	doubled := map[string]bool{}
	held := map[string]int{}
	for _, line := range current {
		if h, ok := escHeadingText(line); ok {
			if held[h]++; held[h] == 2 {
				doubled[h] = true
			}
		}
	}
	hard := map[string]bool{}
	added := map[string]int{}
	heading := ""
	for _, line := range history {
		switch {
		case line == escPatchMark:
			added, heading = map[string]int{}, ""
			continue
		case strings.HasPrefix(line, "@@ "):
			heading = ""
			continue
		case line == "" || !strings.ContainsRune("-+ ", rune(line[0])):
			continue
		}
		if h, ok := escHeadingText(line[1:]); ok {
			heading = h
			if line[0] == '+' {
				if added[h]++; added[h] == 2 {
					doubled[h] = true
				}
			}
			continue
		}
		if heading != "" && escHardField(line[1:]) {
			hard[heading] = true
		}
	}
	out := map[string]bool{}
	for h := range hard {
		out[h] = !doubled[h]
	}
	return out
}

// escDoubled counts the own-call entries of the sprint whose heading a commit carried as a hard block and
// that are held twice: nobody judges them.
func escDoubled(rows []escAutonomousRow, hard map[string]bool) int {
	n := 0
	for _, row := range rows {
		if once, was := hard[strings.TrimRight(row.Header, escBlanksPlain)]; was && !once {
			n++
		}
	}
	return n
}

// escRelabelled is the entries of the sprint the lead marked as its own call that a commit carried as a hard
// block, each heading held once.
func escRelabelled(rows []escAutonomousRow, hard map[string]bool) []escAutonomousRow {
	var out []escAutonomousRow
	for _, row := range rows {
		if hard[strings.TrimRight(row.Header, escBlanksPlain)] {
			out = append(out, row)
		}
	}
	return out
}
