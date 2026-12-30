package state

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// DeployUnrouteVerb takes back a route to the next sprint while nothing of that sprint is written.
const DeployUnrouteVerb = "deploy unroute"

func init() {
	base.Register(base.Verb{Name: DeployUnrouteVerb, Usage: "<N>", Run: DeployUnroute})
}

// DeployUnroute gives the snapshot and the status views back to sprint N at its deploy validation, and removes the freezes and
// the audit anchor the route wrote. The sprint stays closed; the next route or the retro closes it again. The snapshot is
// written first and the anchor goes last, so that a stop leaves a state from which this verb and `deploy route next`
// both go on.
func DeployUnroute(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, DeployUnrouteVerb)
	}
	w, no := retroOwn(w, DeployUnrouteVerb)
	if no != nil {
		return *no
	}
	w.Cwd = w.Root
	n := args[0]
	block := func(exit int, outcome, why string) base.Result {
		fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK %s — %s\n", outcome, why)
		return retroAnswer(exit, outcome)
	}
	snap, _, err := retroReadText(w, record.SnapshotPath(w))
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	doc := record.SnapshotParse(snap)
	sprint, _ := record.SnapshotSprintID(doc)
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	rel := retroAnchorsRel()
	anchors, _, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	left, drop, err := record.RetroAnchorsDrop(string(anchors), schema.Label, n, deployPhased)
	if err != nil {
		return block(1, "anchor", rel+": "+retroSaid(err)+"; nothing was written")
	}
	tree, err := record.SprintTree(w, "")
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	views, err := record.SprintUnroll(w, tree, retroAtoi(n))
	var refused *record.SprintError
	if errors.As(err, &refused) && refused.Exit == 1 {
		return block(1, "sprint", retroSaid(err)+"; nothing was written")
	}
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	held := deployAnchorOf(record.CloseAnchorsParse(string(anchors), schema.Label).Entries, n)
	write, why := deployUnrouteDecide(n, sprint, record.SnapshotPosition(doc).StepFile, len(views.Back) > 0, held)
	if why != "" {
		return block(1, "sprint", why+"; nothing was written")
	}
	for _, p := range views.Kept {
		fmt.Fprintf(w.Stdout, "ROUTE: %s differs from the status view and is left; the next roll will name it\n", base.ShownName(p))
	}
	if !write && len(views.Drop) == 0 && !drop {
		fmt.Fprintf(w.Stdout, "ROUTE: sprint %s stands at its deploy validation, not routed; nothing was written\n", n)
		return retroAnswer(0, "already")
	}
	if write {
		// last_completed_step_file stays: nothing records what stood there before the route.
		if r := deploySet(w, deploySprintID(n), deployField{deployStepKey, deployStep, deployPosition}); r.Exit != 0 {
			retroShow(w, r)
			return block(r.Exit, "refused", "the snapshot was not written, and nothing else was; run the same command again")
		}
		fmt.Fprintf(w.Stdout, "ROUTE: %s is left as it stands: what it held before the route is not recorded\n", deployLastKey)
	}
	if err := views.Put(); err != nil {
		fmt.Fprintf(w.Stderr, "%s: %s\n", DeployUnrouteVerb, retroSaid(err))
		return block(2, "views", "the snapshot stands at sprint "+n+", and a status view or its freeze is still to be done; run the same command again")
	}
	for _, p := range views.Back {
		fmt.Fprintf(w.Stdout, "RECORD: %s: sprint %s, from its freeze\n", base.ShownName(p), n)
	}
	for _, p := range views.Drop {
		fmt.Fprintf(w.Stdout, "RECORD: %s: removed\n", base.ShownName(p))
	}
	if drop {
		if err := retroAnchorWrite(w, rel, anchors, true, left); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s: %s\n", DeployUnrouteVerb, rel, retroSaid(err))
			return block(2, "anchor", "the entry of sprint "+n+" is still there; run the same command again")
		}
		fmt.Fprintf(w.Stdout, "RECORD: %s: the entry of sprint %s removed\n", rel, n)
	}
	return retroAnswer(0, "unrouted")
}
