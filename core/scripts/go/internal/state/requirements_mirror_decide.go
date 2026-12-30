package state

import (
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// The locked bullets of one sprint, `- LR-S<N>-<m>` at the start of a line, in the slot and in the PRD. One
// plan says what differs; `requirements precheck` prints it and `requirements mirror-lr` applies it, so the
// two cannot disagree.

// requirementsMirrorChange is one slot bullet the PRD does not hold as the slot writes it.
type requirementsMirrorChange struct {
	ID       string
	Text     string // the slot's whole line
	SlotLine int
	PRDLine  int // the PRD's line for a bullet that differs; 0 for one that is absent
}

// requirementsMirrorPlan is what has to change in the PRD.
type requirementsMirrorPlan struct {
	Sprinted bool // the PRD holds a bullet of this sprint
	Anchored bool // the PRD holds a bullet the slot has too, so a missing one has a place
	Changes  []requirementsMirrorChange
	Clashes  []requirementsMirrorClash // in the slot
	Twice    []requirementsMirrorClash // in the PRD, of the ids the slot holds
	after    map[int][]string          // PRD line -> the slot lines that go after it; 0 is before the first line
}

// requirementsMirrorClash is an id one document writes twice with different text.
type requirementsMirrorClash struct {
	ID          string
	First, Line int
}

// requirementsMirrorID says which locked bullet of a sprint a line is; "" for any other line. The number is
// read to its last digit, so LR-S9-12 is never LR-S9-1.
func requirementsMirrorID(pattern *regexp.Regexp, line string) string {
	return strings.TrimPrefix(pattern.FindString(line), "- ")
}

// requirementsMirrorPattern is the start of a locked bullet of a sprint, given as its digits.
func requirementsMirrorPattern(sprint string) *regexp.Regexp {
	return regexp.MustCompile(`^- LR-S` + sprint + `-[0-9]+`)
}

// requirementsMirrorUnread is the first line of a document that keeps its bullets from being read, and why: a line
// that is not valid UTF-8, or a bullet of the sprint with a character outside ASCII directly after its id. 0 is none.
func requirementsMirrorUnread(sprint string, lines []string) (line int, why string) {
	pat := requirementsMirrorPattern(sprint)
	for i, l := range lines {
		if !utf8.ValidString(l) {
			return i + 1, "is not valid UTF-8"
		}
		if end := len(pat.FindString(l)); end > 0 && end < len(l) && l[end] >= utf8.RuneSelf {
			return i + 1, "has a character outside ASCII directly after the id " + requirementsMirrorID(pat, l)
		}
	}
	return 0, ""
}

// requirementsMirrorCompare plans the PRD's change. An id of the slot that the PRD writes twice with different
// text is in Twice: which of the two lines is the sprint's bullet is then unknown, and nothing is planned on it.
func requirementsMirrorCompare(sprint string, slot, prd []string) requirementsMirrorPlan {
	pat := requirementsMirrorPattern(sprint)
	plan := requirementsMirrorPlan{after: map[int][]string{}}
	first, exact, other := map[string]int{}, map[string]int{}, map[string]int{}
	for i, l := range prd {
		if id := requirementsMirrorID(pat, l); id != "" {
			plan.Sprinted = true
			if first[id] == 0 {
				first[id] = i + 1
			} else if other[id] == 0 && prd[first[id]-1] != l {
				other[id] = i + 1
			}
			if exact[l] == 0 {
				exact[l] = i + 1
			}
		}
	}
	type want struct {
		requirementsMirrorChange
		at int // where the PRD has it; 0 nowhere
	}
	var wants []want
	seen := map[string]int{}
	anchor := 0
	for i, l := range slot {
		id := requirementsMirrorID(pat, l)
		if id == "" {
			continue
		}
		if at := seen[id]; at != 0 {
			if slot[at-1] != l {
				plan.Clashes = append(plan.Clashes, requirementsMirrorClash{ID: id, First: at, Line: i + 1})
			}
			continue
		}
		seen[id] = i + 1
		if other[id] != 0 {
			plan.Twice = append(plan.Twice, requirementsMirrorClash{ID: id, First: first[id], Line: other[id]})
		}
		x := want{requirementsMirrorChange{ID: id, Text: l, SlotLine: i + 1}, exact[l]}
		differs := x.at == 0 && first[id] != 0
		if differs {
			x.at, x.PRDLine = first[id], first[id]
		}
		if differs || x.at == 0 {
			plan.Changes = append(plan.Changes, x.requirementsMirrorChange)
		}
		if anchor == 0 {
			anchor = x.at
		}
		wants = append(wants, x)
	}
	plan.Anchored = anchor != 0
	at := anchor - 1 // a bullet missing before the first one present goes in front of that one
	for _, x := range wants {
		if x.at != 0 {
			at = x.at
		} else if plan.Anchored {
			plan.after[at] = append(plan.after[at], x.Text)
		}
	}
	return plan
}

// requirementsMirrorApply is the PRD's text with the plan applied: every other line, their order and the
// presence of a last newline are kept.
func requirementsMirrorApply(prd string, plan requirementsMirrorPlan) string {
	lines := requirementsPrecheckLines(prd)
	replace := map[int]string{}
	for _, c := range plan.Changes {
		if c.PRDLine != 0 {
			replace[c.PRDLine] = c.Text
		}
	}
	out := append([]string(nil), plan.after[0]...)
	for i, l := range lines {
		if text, ok := replace[i+1]; ok {
			l = text
		}
		out = append(out, l)
		out = append(out, plan.after[i+1]...)
	}
	text := strings.Join(out, "\n")
	if strings.HasSuffix(prd, "\n") {
		text += "\n"
	}
	return text
}

// The words requirements mirror-lr prints.
const (
	requirementsMirrorDone = "MIRRORED"
	requirementsMirrorSame = "UNCHANGED"
)

// requirementsMirrorReport is what the verb prints: the bullets put in, then the bullets replaced.
func requirementsMirrorReport(changes []requirementsMirrorChange) string {
	var added, replaced string
	for _, c := range changes {
		if c.PRDLine == 0 {
			added += requirementsMirrorDone + " " + c.ID + "\n"
		} else {
			replaced += requirementsMirrorDone + " " + c.ID + "\n"
		}
	}
	if added+replaced == "" {
		return requirementsMirrorSame + "\n"
	}
	return added + replaced
}
