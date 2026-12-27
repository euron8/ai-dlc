package round

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// MergeSprintDispatched says whether any story of a sprint has been dispatched: Values["dispatched"] is yes when a
// lead record of the sprint holds a dispatch line, no when none does. It is asked from the lead checkout.
func MergeSprintDispatched(w base.World, sprint string) base.Result {
	const mode = "--sprint-" + "dispatched"
	if sprint == "" || strings.Trim(sprint, "0123456789") != "" {
		return mergeRecordRefuse(w, 2, "%s: '%s' is not digits", mode, sprint)
	}
	// Told apart from a directory that cannot be listed: only this one means there is no repository here.
	beside, err := record.MergeLeadPath(w, w.Cwd, "s"+sprint+"-x")
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: %s is not in a git repository", mode, w.Cwd)
	}
	paths, err := record.MergeLeadList(w, beside, sprint)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: the lead records cannot be listed (%v)", mode, err)
	}
	var unread error
	for _, p := range paths {
		_, found, err := record.MergeLeadGet(w, p, "dispatch")
		if found {
			return base.Result{Values: map[string]string{"dispatched": "yes"}}
		}
		if err != nil {
			unread = err
		}
	}
	if unread != nil {
		return mergeRecordRefuse(w, 2, "%s: a lead record cannot be read (%v)", mode, unread)
	}
	return base.Result{Values: map[string]string{"dispatched": "no"}}
}
