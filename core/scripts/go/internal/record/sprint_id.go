package record

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
)

// SprintIDVerb prints the sprint a new pipeline uses.
const SprintIDVerb = "sprint id"

func sprintTops(views []sprintViewFile) []sprintViewTop {
	out := make([]sprintViewTop, len(views))
	for i, v := range views {
		out[i] = sprintViewTop{View: v.View, Path: v.Path, HasSprint: v.File.HasSprint, Sprint: v.File.Sprint, Status: v.File.Status}
	}
	return out
}

// SprintNext is the sprint a new pipeline uses in a tree; see sprintNextDecide. A refusal is a *SprintError
// with Exit 1 and the outcome word.
func SprintNext(w base.World, tree string) (int, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return 0, err
	}
	views, err := sprintViewsOf(w, s, tree)
	if err != nil {
		return 0, err
	}
	n, outcome, refusal := sprintNextDecide(sprintTops(views))
	if refusal != "" {
		return 0, sprintRefused(outcome, "%s", refusal)
	}
	return n, nil
}

// SprintOnDisk is the sprint a tree's views say they hold; has is false when no view carries a sprint key.
func SprintOnDisk(w base.World, tree string) (n int, has bool, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return 0, false, err
	}
	return sprintOnDisk(w, s, tree)
}

func sprintOnDisk(w base.World, s *SprintSchema, tree string) (int, bool, error) {
	views, err := sprintViewsOf(w, s, tree)
	if err != nil {
		return 0, false, err
	}
	n, has, refusal := sprintOnDiskDecide(sprintTops(views))
	if refusal != "" {
		return 0, false, sprintRefused(SprintOutcomeViewsDisagree, "%s", refusal)
	}
	return n, has, nil
}

// SprintID is the verb: the number alone on standard output; on a refusal nothing there, the reason on
// standard error and exit 1.
func SprintID(w base.World, args []string) base.Result {
	vals, ok := sprintArgs(args, map[string]bool{"--root": true})
	if !ok {
		return base.Usage(w, SprintIDVerb)
	}
	tree, err := SprintTree(w, vals["--root"])
	n := 0
	if err == nil {
		n, err = SprintNext(w, tree)
	}
	if err != nil {
		return sprintResult(w, SprintIDVerb, err)
	}
	fmt.Fprintln(w.Stdout, n)
	return base.Result{Values: map[string]string{"sprint": strconv.Itoa(n), "outcome": SprintOutcomeOK}}
}

func init() {
	base.Register(base.Verb{Name: SprintIDVerb, Usage: "[--root <dir>]", Run: SprintID})
}
