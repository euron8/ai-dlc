package record

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// MergePlanDir is the directory that holds a sprint's gate-transition plans.
func MergePlanDir(w base.World, sprint string) string {
	return OutputPath(w, "implementation-artifacts/s"+sprint+"/gate-transition")
}

// MergePlanList is every plan file of a sprint, sorted by name. A sprint with no plan directory has none; a
// plan whose kind cannot be told, or whose name reads as two gates, is an error.
func MergePlanList(w base.World, sprint string) ([]MergePlan, error) {
	dir := MergePlanDir(w, sprint)
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []MergePlan
	for _, n := range names {
		p, ok := mergePlanOf(dir, n)
		if !ok {
			continue
		}
		if mergePlanName.MatchString(p.Index) {
			return nil, fmt.Errorf("the plan %s is named for more than one gate", base.ShownName(p.Path))
		}
		st, err := w.FS.Stat(p.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err == nil && st.IsRegular {
			out = append(out, p)
		}
	}
	return out, nil
}
