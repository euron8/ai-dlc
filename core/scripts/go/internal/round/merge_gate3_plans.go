package round

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeGate3PlansRead reads every plan of a sprint, before anything is written, committed, started or printed. A
// plan that is there and cannot be read is a refusal, whichever story, gate and pass it is of; so is one that
// holds a zero byte. A sprint with no plan directory has no plan.
func mergeGate3PlansRead(w base.World, sprint string) *mergeReviewRefusal {
	if st, err := w.FS.Stat(record.MergePlanDir(w, sprint)); errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir {
		return nil
	}
	plans, err := record.MergePlanList(w, sprint)
	if err != nil {
		return mergeReviewCannot("lead", fmt.Sprintf("the gate-transition plans of sprint %s cannot be read: %v", sprint, err))
	}
	for _, p := range plans {
		if _, err := mergeFreezePlanText(w, p); err != nil {
			return mergeReviewCannot("lead", err.Error())
		}
	}
	return nil
}

// mergeGate3Ready is mergeGate3PlansRead for the sprint of a review file that mergeGate3PersistStart acts on. Any
// other file has no plan to read.
func mergeGate3Ready(w base.World, reviewFile string) *mergeReviewRefusal {
	sprint, name, ok := mergeGate3Slot(reviewFile)
	if !ok {
		return nil
	}
	if _, ok = mergeGate3Story(name); !ok {
		return nil
	}
	return mergeGate3PlansRead(w, sprint)
}
