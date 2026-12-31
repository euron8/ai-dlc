package record

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// The words a caller of the sprint verbs branches on (Result.Values["outcome"]).
const (
	SprintOutcomeOK              = "ok"
	SprintOutcomeViewsDisagree   = "views-disagree"
	SprintOutcomeNoSprintKey     = "no-sprint-key"
	SprintOutcomePass            = "pass"
	SprintOutcomeFindings        = "findings"
	SprintOutcomeComparedNothing = "compared-nothing"
	SprintOutcomeNoStoryFiles    = "no-story-files"
	SprintOutcomeStoryAbsent     = "story-absent"
	SprintOutcomePlanned         = "planned"
	SprintOutcomeNulAtSprint     = "sprint-nul"
)

// sprintViewTop is what the sprint decisions read of one view that is there.
type sprintViewTop struct {
	View, Path string
	HasSprint  bool
	Sprint     int
	Status     string
	NulLine    int // SprintFile.NulLine
}

// sprintDisagreeText is the refusal for views that hold different sprint numbers. One home: the id, the
// number on disk and roll print the same words.
func sprintDisagreeText(sprints map[string]int) string {
	views := make([]string, 0, len(sprints))
	for v := range sprints {
		views = append(views, v)
	}
	sort.Strings(views)
	parts := make([]string, len(views))
	for i, v := range views {
		parts[i] = fmt.Sprintf("%s=%d", v, sprints[v])
	}
	return "the two status files disagree on `sprint:` (" + strings.Join(parts, ", ") + "). Never guess which one is right: put both to the operator and wait."
}

// sprintNoKeyText is the refusal for a view that is there with no sprint key. One home: the id and roll.
func sprintNoKeyText(paths []string) string {
	shown := make([]string, len(paths))
	for i, p := range paths {
		shown[i] = base.ShownName(p)
	}
	verb, where := "exist", "each"
	if len(paths) == 1 {
		verb, where = "exists", "that file"
	}
	return "the current-state record is gone: " + strings.Join(shown, ", ") + " " + verb +
		" with no top-level `sprint:` key. The current sprint is read only from that record (`sprint: <N>` and `status:`), never worked out from the frozen sprints. Restore `sprint: <N>` and `status:` (`done` if sprint <N> closed) in " + where + " before anything resolves."
}

// sprintDisagree reports the sprint numbers when the views that carry one do not all carry the same.
func sprintDisagree(views []sprintViewTop) (map[string]int, bool) {
	sprints := map[string]int{}
	distinct := map[int]bool{}
	for _, v := range views {
		if v.HasSprint {
			sprints[v.View] = v.Sprint
			distinct[v.Sprint] = true
		}
	}
	return sprints, len(distinct) > 1
}

// sprintNulText is the refusal for views whose sprint a NUL byte leaves unread, "" for none. It is one line that names
// every such view and the line: two callers show this text alone.
func sprintNulText(views []sprintViewTop) string {
	var damaged []string
	for _, v := range views {
		if v.NulLine > 0 {
			damaged = append(damaged, fmt.Sprintf("%s at line %d", base.ShownName(v.Path), v.NulLine))
		}
	}
	if damaged == nil {
		return ""
	}
	return "no sprint number is read past a NUL byte in " + strings.Join(damaged, " and in ") + ". Never guess the number."
}

// sprintNextDecide is the sprint a new pipeline uses. views holds the views that are there, primary first.
// A view whose sprint a NUL byte leaves unread: refused, ahead of every other answer, because a number another line
// of it gives is not to be compared. No view at all: 1, a new project. Views that disagree: refused. Any view with no
// sprint key: refused, even beside one that carries it, because reading it as a new project re-stamps a live one from
// 1. Otherwise the primary view decides: a sprint that is done gives the next number, any other status the same number.
func sprintNextDecide(views []sprintViewTop) (n int, outcome, refusal string) {
	if text := sprintNulText(views); text != "" {
		return 0, SprintOutcomeNulAtSprint, text
	}
	if sprints, differ := sprintDisagree(views); differ {
		return 0, SprintOutcomeViewsDisagree, sprintDisagreeText(sprints)
	}
	if len(views) == 0 {
		return 1, SprintOutcomeOK, ""
	}
	var gone []string
	for _, v := range views {
		if !v.HasSprint {
			gone = append(gone, v.Path)
		}
	}
	if gone != nil {
		sort.Strings(gone)
		return 0, SprintOutcomeNoSprintKey, sprintNoKeyText(gone)
	}
	if views[0].Status == "done" {
		return views[0].Sprint + 1, SprintOutcomeOK, ""
	}
	return views[0].Sprint, SprintOutcomeOK, ""
}

// sprintOnDiskDecide is the sprint the views say they hold: the one whose stories are on disk. Not the next
// sprint: on a closed sprint that would be a number with no stories. has is false when no view carries a
// sprint key; views that disagree are refused.
func sprintOnDiskDecide(views []sprintViewTop) (n int, has bool, refusal string) {
	sprints, differ := sprintDisagree(views)
	if differ {
		return 0, false, sprintDisagreeText(sprints)
	}
	for _, v := range views {
		if v.HasSprint {
			return v.Sprint, true, ""
		}
	}
	return 0, false, ""
}
