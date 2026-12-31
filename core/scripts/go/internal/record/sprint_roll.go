package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// SprintRollVerb freezes the closed sprint and starts the next.
const SprintRollVerb = "sprint roll"

const sprintRollUsage = "--sprint <N> [--name <s>] [--variant <s>] [--intensity <s>] [--keep-freeze <view[,view]>] [--keep-view <view[,view]>] [--root <dir>]"

// sprintRollLook reads what roll decides from: every view that is there and, for a view with a sprint
// number, that sprint's freeze slot. seen lists every path looked at, for the check made before the writes.
func sprintRollLook(w base.World, s *SprintSchema, tree string) (views []sprintRollView, seen []sprintSeen, err error) {
	look := func(p string) (sprintSeen, error) {
		got, err := sprintLook(w, p)
		seen = append(seen, got)
		return got, err
	}
	for _, name := range SprintViews {
		p := SprintViewPath(tree, name)
		got, err := look(p)
		if err != nil {
			return nil, nil, err
		}
		if got.Kind != sprintIsAFile {
			continue
		}
		f, err := sprintParsed(s, got.Data, got.Path)
		if err != nil {
			return nil, nil, err
		}
		v := sprintRollView{View: name, Path: p, Raw: got.Data, Text: f.Text,
			HasSprint: f.HasSprint, Sprint: f.Sprint, HasStatus: f.HasStatus, Status: f.Status, Closes: f.Housekeeping}
		if f.HasSprint {
			slot := tree + "/" + sprintSlotRel(name, f.Sprint)
			v.SlotDir = path.Dir(slot)
			v.DirKind = sprintAbsent
			if _, lerr := w.FS.Lstat(v.SlotDir); lerr == nil {
				v.DirKind = sprintOther
				if st, serr := w.FS.Stat(v.SlotDir); serr == nil && st.IsDir {
					v.DirKind = sprintDirIsDir
				}
			} else if !errors.Is(lerr, fs.ErrNotExist) {
				return nil, nil, sprintBroken("cannot look at %s: %v", base.ShownName(v.SlotDir), lerr)
			}
			if v.DirKind == sprintDirIsDir {
				if v.Slot, err = look(slot); err != nil {
					return nil, nil, err
				}
				if v.Bmad, err = look(tree + "/" + sprintBmadRel(name, f.Sprint)); err != nil {
					return nil, nil, err
				}
				v.SlotIsBmad = v.Slot.Kind == sprintIsAFile && sprintIsBmadCopy(s, v.Slot.Data)
			} else {
				// No directory, or something in its place: both paths read as absent, and are looked at
				// all the same so that a file put there while roll runs is seen before the write.
				if _, err = look(slot); err != nil {
					return nil, nil, err
				}
				if _, err = look(tree + "/" + sprintBmadRel(name, f.Sprint)); err != nil {
					return nil, nil, err
				}
				v.Slot = sprintSeen{Path: slot, Kind: sprintAbsent}
				v.Bmad = sprintSeen{Path: tree + "/" + sprintBmadRel(name, f.Sprint), Kind: sprintAbsent}
			}
			if v.Legacy, err = look(tree + "/" + sprintLegacyRel(name, f.Sprint)); err != nil {
				return nil, nil, err
			}
		}
		views = append(views, v)
	}
	return views, seen, nil
}

// SprintRoll is the verb. Two phases: every view is read and every refusal decided with no write; then the
// writes, each read back. The writes are not one step: a failure there leaves the earlier ones in place, and
// a re-run completes them.
func SprintRoll(w base.World, args []string) base.Result {
	vals, ok := sprintArgs(args, map[string]bool{"--sprint": true, "--name": true, "--variant": true, "--intensity": true, sprintKeepFreeze: true, sprintKeepView: true, "--root": true})
	target, err := sprintNumber(vals["--sprint"])
	if !ok || err != nil || target < 0 || !sprintDigits.MatchString(vals["--sprint"]) {
		return base.Usage(w, SprintRollVerb)
	}
	for _, f := range []string{"--variant", "--intensity"} {
		if strings.ContainsAny(vals[f], "\r\n") {
			return base.Usage(w, SprintRollVerb)
		}
	}
	if strings.ContainsAny(vals["--name"], "\r\n") {
		return base.Usage(w, SprintRollVerb)
	}
	keep, ok := sprintRollKeep(vals)
	if !ok {
		return base.Usage(w, SprintRollVerb)
	}
	s, err := SprintLoadSchema(w)
	if err != nil {
		return sprintResult(w, SprintRollVerb, err)
	}
	tree, err := SprintTree(w, vals["--root"])
	if err != nil {
		return sprintResult(w, SprintRollVerb, err)
	}
	ask := sprintRollAsk{Sprint: target, Name: vals["--name"], Variant: vals["--variant"], Intensity: vals["--intensity"], Keep: keep}
	if _, given := vals["--root"]; given || tree != w.Root {
		ask.Root = tree
	}
	envelope := []byte(sprintEnvelope(target, vals["--name"], vals["--variant"], vals["--intensity"]))

	views, seen, err := sprintRollLook(w, s, tree)
	if err != nil {
		return sprintResult(w, SprintRollVerb, err)
	}
	// This file has no other creator. With no view there, seed the primary one only: seeding both would make
	// the second copy the two-view drift is made of.
	linked := sprintAliased(w, sprintSeenPaths(seen))
	if len(views) == 0 && len(keep) == 0 {
		// Creation writes too: it does not seed one file under both views' names.
		if linked != "" {
			fmt.Fprintf(w.Stderr, "sprint roll: refused: %s\n", base.ShownName(linked))
			return base.Result{Exit: 1}
		}
		primary := SprintViewPath(tree, SprintImplementation)
		if err := sprintUnchanged(w, seen); err != nil {
			return sprintResult(w, SprintRollVerb, err)
		}
		if err := sprintWrite(w, primary, envelope, "create"); err != nil {
			return sprintResult(w, SprintRollVerb, err)
		}
		fmt.Fprintf(w.Stdout, "sprint roll: created %s at sprint %d\n", base.ShownName(primary), target)
		return base.Result{}
	}
	steps, refusals := sprintRollPlan(s, ask, views)
	// A link between two of the paths just looked at: what was read through it is not what a plan can be made
	// from, so with anything to write or to refuse the link is the refusal. A tree already rolled stays a no-op.
	if linked != "" && (refusals != nil || len(steps) > 0) {
		fmt.Fprintf(w.Stderr, "sprint roll: refused: %s\n", base.ShownName(linked))
		return base.Result{Exit: 1}
	}
	if refusals != nil {
		fmt.Fprintf(w.Stderr, "sprint roll: refused, NOTHING was written (%d refusal%s):\n", len(refusals), sprintPlural(len(refusals), "", "s"))
		for _, r := range refusals {
			fmt.Fprintf(w.Stderr, "  - %s\n", base.ShownName(r[0]))
			for _, ln := range r[1:] {
				fmt.Fprintf(w.Stderr, "%s\n", base.ShownName(ln))
			}
		}
		return base.Result{Exit: 1}
	}
	if len(steps) == 0 {
		fmt.Fprintf(w.Stdout, "sprint roll: already at sprint %d (no-op)\n", target)
		return base.Result{}
	}
	if err := sprintUnchanged(w, seen); err != nil {
		return sprintResult(w, SprintRollVerb, err)
	}
	var moved []string
	failed := func(err error) base.Result {
		res := sprintResult(w, SprintRollVerb, err)
		if len(moved) > 0 {
			fmt.Fprintf(w.Stderr, "sprint roll: the earlier writes are in place (%s); re-run to complete the roll.\n", base.ShownName(strings.Join(moved, "; ")))
		}
		return res
	}
	still := func(paths ...string) error {
		for _, p := range paths {
			if err := sprintStill(w, seen, p); err != nil {
				return err
			}
		}
		return nil
	}
	// Every view's freeze first, then the views: a failed freeze leaves its view at the closed sprint, so a
	// re-run completes it. Each file is looked at once more just before its own write, move or removal.
	for _, st := range steps {
		switch {
		case st.MoveFrom != "":
			if err := still(st.MoveFrom, st.MoveTo); err != nil {
				return failed(err)
			}
			if err := w.FS.Rename(st.MoveFrom, st.MoveTo); err != nil {
				return failed(sprintBroken("%s: moving the planner's file %s to %s failed: %v", st.View, base.ShownName(st.MoveFrom), base.ShownName(st.MoveTo), err))
			}
			moved = append(moved, st.MoveFrom+" -> "+st.MoveTo)
		case st.Remove != "":
			if err := still(st.Remove, st.RemoveLike); err != nil {
				return failed(err)
			}
			if err := w.FS.Remove(st.Remove); err != nil {
				return failed(sprintBroken("%s: removing the planner's file %s failed: %v", st.View, base.ShownName(st.Remove), err))
			}
			moved = append(moved, st.Remove+" (removed; identical to "+st.RemoveLike+")")
		}
		if st.FreezeTo != "" {
			// The view too: the freeze is its bytes as decided.
			if err := still(st.Path); err != nil {
				return failed(err)
			}
			if st.FreezeTo != st.MoveFrom && st.FreezeTo != st.Remove { // that one was just looked at, and is gone
				if err := still(st.FreezeTo); err != nil {
					return failed(err)
				}
			}
			if err := sprintWrite(w, st.FreezeTo, st.Freeze, st.View+" freeze"); err != nil {
				return failed(err)
			}
			if st.Replaces {
				moved = append(moved, st.FreezeTo+" (the freeze that differed is replaced)")
			} else {
				moved = append(moved, st.FreezeTo)
			}
		}
	}
	for _, st := range steps {
		if err := still(st.Path); err != nil {
			return failed(err)
		}
		if err := sprintWrite(w, st.Path, envelope, st.View+" roll-forward"); err != nil {
			return failed(err)
		}
		moved = append(moved, st.Path)
	}
	fmt.Fprintf(w.Stdout, "sprint roll: rolled forward to sprint %d\n", target)
	for _, m := range moved {
		fmt.Fprintf(w.Stdout, "  %s\n", base.ShownName(m))
	}
	return base.Result{}
}

func init() {
	base.Register(base.Verb{Name: SprintRollVerb, Usage: sprintRollUsage, Run: SprintRoll})
}
