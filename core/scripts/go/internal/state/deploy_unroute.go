package state

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// DeployUnrouteVerb takes back a route to the next sprint while nothing of that sprint is written.
const DeployUnrouteVerb = "deploy unroute"

func init() {
	base.Register(base.Verb{Name: DeployUnrouteVerb, Usage: "<N>", Run: DeployUnroute})
}

// DeployUnroute goes back to the sprint branch, deletes the branch the route cut, and gives the snapshot and the status views back to sprint N at its deploy validation, and removes the freezes and
// the audit anchor the route wrote. The sprint stays closed; the next route or the retro closes it again. Of the
// records the snapshot is written first and the anchor goes last, so that a stop leaves a state from which this verb and `deploy route next`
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
	cut, outcome, why, err := deployUnrouteCut(w, n)
	if err != nil {
		return retroCannot(w, DeployUnrouteVerb, err)
	}
	if why != "" {
		return block(1, outcome, why+"; nothing was written")
	}
	x, no := deployUnrouteRead(w, n, block)
	if no != nil {
		return *no
	}
	if cut.here {
		if err := cut.leave(w, cut.tip); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s\n", DeployUnrouteVerb, retroSaid(err))
			return block(2, "branch", cut.to+" is not taken back whole, and no record was changed; run the same command again")
		}
		fmt.Fprintf(w.Stdout, "ROUTE: HEAD is %s, and %s is deleted; it stood at %s\n", base.ShownName(cut.sprint.name), cut.to, cut.tip)
		// The checkout can have changed any of the records.
		if x, no = deployUnrouteRead(w, n, block); no != nil {
			return *no
		}
	}
	views, write, drop := x.views, x.write, x.drop
	for _, p := range views.Kept {
		fmt.Fprintf(w.Stdout, "ROUTE: %s differs from the status view and is left; the next roll will name it\n", base.ShownName(p))
	}
	if !write && len(views.Drop) == 0 && !drop && !cut.here {
		fmt.Fprintf(w.Stdout, "ROUTE: sprint %s stands at its deploy validation, not routed; nothing was written\n", n)
		return retroAnswer(0, "already")
	}
	if write {
		// last_completed_step_file stays: nothing records what stood there before the route.
		fields := []deployField{deploySprintID(n), {deployStepKey, deployStep, deployPosition}}
		if x.branch == cut.to && cut.sprint.name != "" {
			fields = append(fields, deployField{deployBranchKey, cut.sprint.name, deployPosition})
		}
		if r := deploySet(w, fields...); r.Exit != 0 {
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
		rel := retroAnchorsRel()
		if err := retroAnchorWrite(w, rel, x.anchors, true, x.left); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s: %s\n", DeployUnrouteVerb, rel, retroSaid(err))
			return block(2, "anchor", "the entry of sprint "+n+" is still there; run the same command again")
		}
		fmt.Fprintf(w.Stdout, "RECORD: %s: the entry of sprint %s removed\n", rel, n)
	}
	return retroAnswer(0, "unrouted")
}

// deployUnrouted is what the records say of a route that is to be taken back.
type deployUnrouted struct {
	views       record.SprintUnrolled
	write, drop bool   // the snapshot is to be written; the anchors file holds an entry of the route
	anchors     []byte // the anchors file, and what is left of it
	left        string
	branch      string // the branch the snapshot names
}

// deployUnrouteRead reads the records, with no write; no is a refusal.
func deployUnrouteRead(w base.World, n string, block func(int, string, string) base.Result) (x deployUnrouted, no *base.Result) {
	refuse := func(exit int, outcome, why string) *base.Result { r := block(exit, outcome, why); return &r }
	fail := func(err error) *base.Result { r := retroCannot(w, DeployUnrouteVerb, err); return &r }
	snap, _, err := retroReadText(w, record.SnapshotPath(w))
	if err != nil {
		return x, fail(err)
	}
	doc := record.SnapshotParse(snap)
	sprint, _ := record.SnapshotSprintID(doc)
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return x, fail(err)
	}
	rel := retroAnchorsRel()
	anchors, _, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return x, fail(err)
	}
	x.left, x.drop, err = record.RetroAnchorsDrop(string(anchors), schema.Label, n, deployPhased)
	if err != nil {
		return x, refuse(1, "anchor", rel+": "+retroSaid(err)+"; nothing was written")
	}
	tree, err := record.SprintTree(w, "")
	if err != nil {
		return x, fail(err)
	}
	x.views, err = record.SprintUnroll(w, tree, retroAtoi(n))
	var refused *record.SprintError
	if errors.As(err, &refused) && refused.Exit == 1 {
		return x, refuse(1, "sprint", retroSaid(err)+"; nothing was written")
	}
	if err != nil {
		return x, fail(err)
	}
	held := deployAnchorOf(record.CloseAnchorsParse(string(anchors), schema.Label).Entries, n)
	write, why := deployUnrouteDecide(n, sprint, record.SnapshotPosition(doc).StepFile, len(x.views.Back) > 0, held)
	if why != "" {
		return x, refuse(1, "sprint", why+"; nothing was written")
	}
	x.write, x.anchors = write, anchors
	x.branch, _ = record.SnapshotBranch(doc)
	return x, nil
}

// deployUnrouteCut reads what of the next sprint's branch is to be taken back, with no write. here false is a route that has
// none. why is a branch that work of the next sprint stands on, or one that cannot be left.
func deployUnrouteCut(w base.World, n string) (c deployCut, outcome, why string, err error) {
	c = deployCut{n: n, to: deployNextBranch(n)}
	// A project in which no route has cut a branch is asked nothing more of git.
	if c.here, err = deployBranchThere(w, c.to); err != nil {
		return c, "", "", err
	}
	if !c.here {
		c.was, err = retroHeadBranch(w)
		c.sprint.name = c.was
		return c, "", "", err
	}
	if c, err = deployCutRead(w, n); err != nil {
		return c, "", "", err
	}
	const again = ", then run the same command again"
	sprint := base.ShownName(c.sprint.name)
	switch {
	case c.sprint.name == "":
		return c, "branch", "no branch holds the merge record " + deployMergeRel(n) + " and the head it names, so " + c.to + " is not deleted: bring the branch that sprint " + n + " was merged from back" + again, nil
	case c.was == c.to && len(c.rivals) > 0:
		return c, "branch", "more than one branch holds the merge record " + deployMergeRel(n) + " and every commit: " + c.checkout() + again, nil
	case c.was != c.to && c.was != c.sprint.name:
		return c, "branch", "HEAD is " + deployShownBranch(c.was) + ", neither " + sprint + " nor " + c.to + ": check one of them out" + again, nil
	case c.was == c.to && c.open:
		return c, "carry", "a pick is going on on " + c.to + ": " + deployFinish + ". Then run the same command again", nil
	case c.stands == deployOther || c.stands == deployWhole && len(c.extra) > 0:
		return c, "branch", c.other() + "; so sprint " + deployNextSprint(n) + " is not taken back", nil
	case c.stands != deployWhole:
		return c, "carry", "the route is not finished, for " + c.to + " does not hold every commit made on " + sprint + " after the merge: with HEAD on " + sprint + " run `" + base.Command(DeployRouteVerb, "next", n, "<the words given after the sprint>") + "` again as it was given, then the same command again", nil
	}
	if on, err := c.onOrigin(w); err != nil {
		return c, "", "", err
	} else if on {
		return c, "branch", "origin has the branch " + c.to + ", so sprint " + deployNextSprint(n) + " is not taken back", nil
	}
	if begun, err := c.begun(w); err != nil {
		return c, "", "", err
	} else if len(begun) > 0 {
		return c, "sprint", "sprint " + deployNextSprint(n) + " has begun: files of it that are new or changed are " + deployShort(begun), nil
	}
	if c.was != c.to {
		return c, "", "", nil
	}
	tracked, err := retroTracked(w)
	if err != nil {
		return c, "", "", err
	}
	tracked = slices.DeleteFunc(tracked, func(p string) bool { return retroBelow(p, deployPlaces()...) })
	if len(tracked) > 0 {
		return c, "held", "tracked files outside the pipeline's own are changed: " + deployShort(tracked) + "; commit or undo each" + again, nil
	}
	o := c.opening(w)
	if err := o.hold("refs/heads/" + c.sprint.name); err != nil {
		return c, "", "", err
	}
	if len(o.onDisk)+len(o.dirty) > 0 {
		return c, "held", "git cannot carry these files to " + sprint + ", which holds another content of each: " + deployShort(append(o.onDisk, o.dirty...)) + "; undo the change of each or move it aside" + again, nil
	}
	return c, "", "", nil
}

// begun is the files of the next sprint that are new or changed, but its requirements and copies that nobody changed.
func (c deployCut) begun(w base.World) (out []string, err error) {
	next := deployNextSprint(c.n)
	files, err := deployUncommitted(w, next, "--exclude-standard")
	if err != nil {
		return nil, err
	}
	staged, err := retroGitNames(w, append([]string{"diff", "-z", "--cached", "--name-only", "--no-renames", "HEAD", "--"}, deploySlots(next)...)...)
	if err != nil {
		return nil, err
	}
	for _, p := range append(files, staged...) {
		if p == record.SprintLockedRel(retroAtoi(next)) {
			continue
		}
		if from := deployCopiedFrom(c.n, p); from != "" {
			was, there, err := retroRead(w, retroAt(w, from))
			if err != nil {
				return nil, err
			}
			if now, is, err := retroRead(w, retroAt(w, p)); err != nil {
				return nil, err
			} else if there && is && bytes.Equal(was, now) {
				continue
			}
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
