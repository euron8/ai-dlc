package record

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
)

// SprintLockedRel is the file of the requirements that sprint n of a plan delivers, from the tree's root. The split of a plan
// writes it for each later sprint, so before that sprint begins it says that the sprint is planned.
func SprintLockedRel(n int) string {
	return fmt.Sprintf("%s/planning-artifacts/s%d/%s", OutputName, n, "locked-requirements"+".md")
}

// SprintLocked says whether anything stands at that place in a tree.
func SprintLocked(w base.World, tree string, n int) (bool, error) {
	_, err := w.FS.Lstat(tree + "/" + SprintLockedRel(n))
	if err == nil || base.NothingThere(err) {
		return err == nil, nil
	}
	return false, err
}

// SprintPlannedText is the refusal while the sprint after n waits as a planned one. One home: the id and the route to the retro.
func SprintPlannedText(n int) string {
	return fmt.Sprintf("sprint %d is planned and has not begun: %s holds what the split of the plan gives to it. Go on with `%s`, or with --operator-reply and the heading of the operator's message. "+
		"To withdraw what is planned is the operator's decision: put it to the operator and wait. On that decision withdraw it as stories-test-strategy.md, section 2, says",
		n+1, SprintLockedRel(n+1), base.Command("deploy route", "next", strconv.Itoa(n), "<DP id of the checkpoint>"))
}
