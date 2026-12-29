package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullDecide adds rows to the decisions file of the project, whole or not at all.
func pullDecide(r *pullRun, add []ApplyDecision) error {
	if len(add) == 0 {
		return nil
	}
	text, _, err := r.Proj.Read(KeyDecisionsRel)
	if err == nil {
		text, err = pullDecisionsAdd(text, add)
	}
	if err == nil {
		err = pullPut(r.Proj, KeyDecisionsRel, text)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", KeyDecisionsRel, err)
	}
	return nil
}

// pullPending ends a step that did its part and now waits.
func pullPending(w base.World, form, outcome string) base.Result {
	fmt.Fprintf(w.Stdout, "PENDING %s %s\n", form, outcome)
	return base.Result{Exit: 1, Values: map[string]string{"outcome": outcome}}
}
