package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// sprintGroundStory says whether an id is no acceptance criterion of a story. why is the reason when that is not
// proved: the criteria do not read, or the section names the id in some form, or what it is a case of: AC5b beside AC5, and
// AC5 beside AC5b. line is the section's.
func sprintGroundStory(path string, data []byte, id string) (line int, why string, err error) {
	text, at, bad := strategyRead(data)
	if bad != "" {
		return 0, "", fmt.Errorf("%s, line %d: %s", base.ShownName(path), at, bad)
	}
	if text.Open > 0 {
		return 0, fmt.Sprintf("%s: %s", base.ShownName(path), strategyOpenText(text.Open)), nil
	}
	s := strategyStory{Path: path, Text: text}
	var in []bool
	s.ACs, s.Sections, in = strategySection(text)
	if no := strategyUnderived(s); len(no) > 0 {
		return 0, fmt.Sprintf("%s, line %d: %s", base.ShownName(path), no[0].Line, no[0].Text), nil
	}
	for i, l := range text.Lines {
		if in[i] && round.NamesAC(l, id) {
			return 0, fmt.Sprintf("%s names %s, or a case of it, in its Acceptance Criteria section, at line %d", base.ShownName(path), id, i+1), nil
		}
	}
	return s.Sections[0], "", nil
}

// sprintGroundSay is the answer of the two grounds: none is why the id may be a criterion of the story, "" when it
// is none; met is read only then.
func sprintGroundSay(a record.SprintSetGroundAsk, line int, none string, met round.QAMet) (g record.SprintSetGround) {
	from, ground := a.File, "it is no acceptance criterion of the story"
	switch {
	case none == "":
	case met.Why == "":
		from, line, ground = met.Rel, met.Line, "the latest QA verdict of the story records it as met"
	default:
		g.Refusal = []string{
			fmt.Sprintf("%s is not proved to be listed in error, on either ground.", a.ID),
			"It may be a criterion of the story: " + none + ".",
			"The latest QA verdict does not record it as met: " + met.Why + ".",
		}
		if met.NoPlan {
			g.Refusal = append(g.Refusal, "The plans stand in the tree the lead ran gate 2 from. Make the call there after the story is merged, or name that tree with --root.")
		}
		return g
	}
	g.Lines = []string{
		fmt.Sprintf("  %s was listed in error: %s (%s, line %d)", a.ID, ground, base.ShownName(from), line),
		"  the line for the gate log:",
		fmt.Sprintf("not-deferred: %s %s %s", a.Key, a.ID, from),
	}
	return g
}
