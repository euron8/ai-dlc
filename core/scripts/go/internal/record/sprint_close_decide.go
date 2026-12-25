package record

import (
	"fmt"
	"strings"
)

// sprintCloseView is one view that is there, as close reads it.
type sprintCloseView struct {
	View, Path string
	Raw        string
	File       SprintFile
}

// sprintCloseWrite is one view's new bytes; Changed is false when a close with the same inputs was already
// written there.
type sprintCloseWrite struct {
	View, Path string
	Data       string
	Changed    bool
}

// sprintClosePlan decides a close with no write. Every refusal is decided over every view before any view is
// written: an AC still owed in one view must not leave the other view stamped closed.
//   - no view: refused; a sprint is rolled before it is closed;
//   - a story in any view still carries deferred_acs ids, or carries the field in a shape that cannot be read
//     as a list: refused (read as empty, it would close over the deferral);
//   - a view with no sprint key, a view holding a sprint other than the one asked for, a view with no
//     top-level status line: refused.
//
// want is the sprint asked for; hasWant false when none was named.
func sprintClosePlan(s *SprintSchema, views []sprintCloseView, want int, hasWant bool, evidence, closedAt, retroDoc string) (writes []sprintCloseWrite, refusal string) {
	if len(views) == 0 {
		return nil, "no status file exists to close. A sprint is rolled before it can be closed (`ai-dlc sprint roll`)."
	}
	var owed []string
	for _, v := range views {
		for _, e := range v.File.Entries {
			switch state, ids, why := sprintDeferred(s, e); {
			case state == sprintDeferMalformed:
				owed = append(owed, fmt.Sprintf("[%s/%s] `deferred_acs` unreadable (%s, line %d)", v.View, e.Key, why, e.Line))
			case state == sprintDeferOK && len(ids) > 0:
				owed = append(owed, fmt.Sprintf("[%s/%s] deferred_acs %s", v.View, e.Key, strings.Join(ids, ", ")))
			}
		}
	}
	if owed != nil {
		return nil, fmt.Sprintf(
			"refusing to close: %d stor%s still owe%s an AC to the deploy step's deferred-AC section: %s. An id clears only on a ground in that section's clearing list; a malformed value must be rewritten as one inline list. No view was written.",
			len(owed), sprintPlural(len(owed), "y", "ies"), sprintPlural(len(owed), "s", ""), strings.Join(owed, "; "))
	}
	for _, v := range views {
		if !v.File.HasSprint {
			return nil, fmt.Sprintf("%s view %s carries no `sprint:` key: a file with no sprint cannot be closed. No view was written.", v.View, v.Path)
		}
		if hasWant && v.File.Sprint != want {
			return nil, fmt.Sprintf("%s view %s holds sprint %d, but close was asked for sprint %d. Never guess which one is right. No view was written.", v.View, v.Path, v.File.Sprint, want)
		}
		done, ok := sprintSetDone(s, v.File.Text)
		if !ok {
			return nil, fmt.Sprintf("%s view %s has no top-level `status:` line to set to done: refusing to guess where the sprint's own keys begin. No view was written.", v.View, v.Path)
		}
		edited := sprintUpsertHousekeeping(done, v.File.Sprint, evidence, closedAt, retroDoc)
		data := sprintRestoreEnds(v.Raw, edited)
		writes = append(writes, sprintCloseWrite{View: v.View, Path: v.Path, Data: data, Changed: data != v.Raw})
	}
	return writes, ""
}
