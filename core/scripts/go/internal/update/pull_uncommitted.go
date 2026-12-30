package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// PullUncommitted is `pull uncommitted`: whether a change of branch may be made here. It may not in the middle of an operation of git, nor
// where this checkout holds an update that no commit holds, which the change would take along. Neither is exit 0 and says nothing. It
// writes nothing.
func PullUncommitted(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return pullUsage(w, PullUncommittedVerb, "")
	}
	p, gitDir, err := pullProject(w)
	if err != nil {
		return pullRefuse(w, "uncommitted", 2, err)
	}
	// Asked first: no way on of an update is taken in the middle of an operation.
	what, err := pullOpen(w, gitDir)
	if err != nil {
		return pullRefuse(w, "uncommitted-midway", 2, fmt.Errorf("whether an operation of git is open in this checkout could not be read, so nothing was written: %w", err))
	}
	if what != "" {
		state, way := pullOpenState(what)
		return pullRefuse(w, "uncommitted-midway", 1, fmt.Errorf("a %s is %s in this checkout, so no branch is changed here. Nothing was written. How it ends is for whoever began it to decide. %s", what, state, way))
	}
	theirs, held, err := pullUncommittedOf(w, p, gitDir)
	if err != nil {
		return pullRefuse(w, "uncommitted", 2, err)
	}
	if !held {
		return base.Result{Values: map[string]string{"outcome": "none"}}
	}
	return pullRefuse(w, "uncommitted", 1, fmt.Errorf("the update to %s stands in this checkout and is not committed: a change of branch would take its files along. Nothing was written. End it (%s), or give it up",
		base.ShownName(theirs), pullFinishThat(p, theirs)))
}

// pullUncommittedOf: an apply that is not finished leaves its marker, also where an earlier engine kept no record of what it wrote. A finish
// takes the marker away, and then the record says it, until the delivery.
func pullUncommittedOf(w base.World, p Proj, gitDir string) (theirs string, held bool, err error) {
	m, there, err := applyMarkerRead(w)
	if err != nil || there {
		return m.Theirs, there, err
	}
	k, err := pullKeptRead(w, gitDir)
	if err != nil {
		return "", false, err
	}
	rows, err := pullStatusNow(p, false)
	if err != nil {
		return "", false, err
	}
	dirty := map[string]bool{}
	for _, row := range rows {
		dirty[row.Path] = true
	}
	left, err := pullUnfinishedOf(k.Writes, k.Delivered, "", dirty, func(rel string) (string, error) { return pullHeld(p, rel) })
	return k.Writes.Theirs, len(left) > 0, err
}
