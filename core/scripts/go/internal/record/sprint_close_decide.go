package record

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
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
// want is the sprint asked for; hasWant false when none was named. root is the --root of a printed command, "" for none.
// A refusal is line by line: a command, or a line to add, stands alone on its own.
func sprintClosePlan(s *SprintSchema, views []sprintCloseView, want int, hasWant bool, evidence, closedAt, retroDoc, root string) (writes []sprintCloseWrite, refusal []string) {
	if len(views) == 0 {
		return nil, []string{"no status file exists to close. A sprint is rolled before it can be closed (`" + sprintRollFirst(want, hasWant, root) + "`)."}
	}
	var owed, broken, repair []string // broken: the stories whose list cannot be read, each once
	for _, v := range views {
		for _, e := range v.File.Entries {
			switch state, ids, why := sprintDeferred(s, e); {
			case state == sprintDeferMalformed:
				owed = append(owed, fmt.Sprintf("[%s/%s] `deferred_acs` unreadable (%s, line %d)", v.View, e.Key, why, e.Line))
				if !sprintIn(broken, e.Key) {
					broken = append(broken, e.Key)
					repair = append(repair, "  "+sprintListCommand(e.Key, v.File.Sprint, v.File.HasSprint, root))
				}
			case state == sprintDeferOK && len(ids) > 0:
				owed = append(owed, fmt.Sprintf("[%s/%s] deferred_acs %s", v.View, e.Key, strings.Join(ids, ", ")))
			}
		}
	}
	if owed != nil {
		if repair != nil {
			repair = append([]string{"An unreadable `deferred_acs` is replaced whole. <ids> is what the merged QA verdict defers, a comma between two ids, or `none`:"}, repair...)
		}
		return nil, append([]string{fmt.Sprintf(
			"refusing to close: %d stor%s still owe%s an AC to the deploy step's deferred-AC section: %s. An id clears only on a ground in that section's clearing list. No view was written.",
			len(owed), sprintPlural(len(owed), "y", "ies"), sprintPlural(len(owed), "s", ""), strings.Join(owed, "; "))}, repair...)
	}
	for _, v := range views {
		if !v.File.HasSprint {
			n, known := want, hasWant
			for _, o := range views {
				if !known && o.File.HasSprint {
					n, known = o.File.Sprint, true
				}
			}
			return nil, append([]string{fmt.Sprintf("the %s view cannot be closed without its sprint number. No view was written.", v.View)}, sprintNoSprintLine(v.Path, n, known)...)
		}
		if hasWant && v.File.Sprint != want {
			return nil, []string{fmt.Sprintf("%s view %s holds sprint %d, but close was asked for sprint %d. Never guess which one is right. No view was written.", v.View, v.Path, v.File.Sprint, want)}
		}
		done, ok := sprintSetDone(s, v.File.Text)
		if !ok {
			return nil, append([]string{fmt.Sprintf("the %s view has no status to set to done. No view was written.", v.View)}, sprintNoStatusLine(v.Path)...)
		}
		edited := sprintUpsertHousekeeping(done, v.File.Sprint, evidence, closedAt, retroDoc)
		data := sprintRestoreEnds(v.Raw, edited)
		writes = append(writes, sprintCloseWrite{View: v.View, Path: v.Path, Data: data, Changed: data != v.Raw})
	}
	return writes, nil
}

// sprintListCommand is the whole command that writes one list of a story into every view, whatever stands there. root is ""
// for none.
func sprintListCommand(key string, sprint int, hasSprint bool, root string) string {
	line := base.Command(SprintSetVerb, "--story", sprintSetWord(key), "--deferred-acs <ids>")
	if hasSprint {
		line += fmt.Sprintf(" --sprint %d", sprint)
	}
	if root != "" {
		line += " --root " + sprintSetWord(root)
	}
	return line
}

// sprintNoSprintLine says which line a view with no sprint number needs; n is that number when it is known.
func sprintNoSprintLine(path string, n int, known bool) []string {
	add, then := fmt.Sprintf("sprint: %d", n), "Then make the same call again."
	if !known {
		add, then = "sprint: <N>", "<N> is the number of the sprint whose stories that file lists. Then make the same call again."
	}
	return []string{"No `sprint:` line with a number was found at the left margin of " + base.ShownName(path) + ". Write this line there, above `stories:`, over any other `sprint:` line at the margin:", add, then}
}

// sprintNoStatusLine is that for a view with no status: the line is the one roll writes for an open sprint.
func sprintNoStatusLine(path string) []string {
	add := ""
	for _, ln := range strings.Split(sprintEnvelope(0, "", "", ""), "\n") {
		if strings.HasPrefix(ln, "status:") {
			add = ln
		}
	}
	return []string{"No `status:` line with a value was found at the left margin of " + base.ShownName(path) + ". Write this line there, above `stories:`, over any other `status:` line at the margin:", add, "Then make the same call again."}
}

// sprintRollFirst is the roll that has to come before a sprint's status files are there, with the sprint and the root
// that are known.
func sprintRollFirst(sprint int, known bool, root string) string {
	words := []string{"--sprint", "<N>"}
	if known {
		words[1] = strconv.Itoa(sprint)
	}
	if root != "" {
		words = append(words, "--root", sprintSetWord(root))
	}
	return base.Command(SprintRollVerb, words...)
}
