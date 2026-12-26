package checks

import (
	"fmt"

	"ai-dlc/internal/base"
)

// coverageRouteDist is the route table's path in the distribution.
const coverageRouteDist = "core/skills/ai-dlc/steps/route-fresh-start.md"

// CoverageRoutePath is the route table's path from the root of this World's tree.
func CoverageRoutePath(w base.World) (string, error) {
	rel, ok := base.InLayout(w.Layout, coverageRouteDist)
	if !ok {
		return "", fmt.Errorf("no place for %s in this layout", coverageRouteDist)
	}
	return rel, nil
}

// CoverageOpeningSteps gives the opening planning steps of this tree's route table. A table that is not
// there, cannot be read or yields no step is an error: the answer is never an empty list.
func CoverageOpeningSteps(w base.World) ([]string, error) {
	rel, err := CoverageRoutePath(w)
	if err != nil {
		return nil, err
	}
	st, err := w.FS.Stat(w.Root + "/" + rel)
	if err != nil {
		return nil, fmt.Errorf("the route table %s was not found: %v", rel, err)
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("the route table %s is not a plain file", rel)
	}
	data, err := w.FS.ReadFile(w.Root + "/" + rel)
	if err != nil {
		return nil, fmt.Errorf("the route table %s could not be read: %v", rel, err)
	}
	steps := CoverageOpeningStepsOf(string(data))
	if steps == nil {
		return nil, fmt.Errorf("%s yields no opening planning step; the route table did not parse", rel)
	}
	return steps, nil
}
