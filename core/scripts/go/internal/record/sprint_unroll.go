package record

import (
	"bytes"

	"ai-dlc/internal/base"
)

// SprintUnrolled is what it takes to give the status views of a tree back to a closed sprint.
type SprintUnrolled struct {
	Back []string     // the views to be written, each with the bytes of its freeze
	Drop []string     // the freezes to be removed
	Kept []string     // freezes that differ from a view that is back already: they stay
	Put  func() error // writes the views and removes the freezes, one view after the other
}

// SprintUnroll reads, with no write, what it takes to give the status views of a tree back to sprint n after a roll to
// the sprint after it. A view is written while its freeze still stands, and the freeze is removed when the view reads back as
// the same bytes: a close of the sprint after that changes the view, and a freeze of its older bytes would stop the next roll.
//
// A view is given back only while it holds, byte for byte, what roll wrote there: anything else is work of the next
// sprint. A refusal is a *SprintError with Exit 1.
func SprintUnroll(w base.World, tree string, n int) (u SprintUnrolled, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return u, err
	}
	var seen []sprintSeen
	look := func(p string) (sprintSeen, error) {
		got, err := sprintLook(w, p)
		seen = append(seen, got)
		return got, err
	}
	type step struct {
		view, path, freeze string
		data               []byte
		write              bool
	}
	var steps []step
	there := false
	for _, view := range SprintViews {
		got, err := look(SprintViewPath(tree, view))
		if err != nil {
			return u, err
		}
		if got.Kind != sprintIsAFile {
			continue
		}
		there = true
		f, err := sprintParsed(s, got.Data, got.Path)
		if err != nil {
			return u, err
		}
		back := f.HasSprint && f.Sprint == n
		switch {
		case back && f.Status != "done":
			return u, sprintRefused("", "%s holds sprint %d with status '%s': it is not closed, so it was not rolled", base.ShownName(got.Path), n, f.Status)
		case back:
		case !f.HasSprint || f.Sprint != n+1:
			return u, sprintRefused("", "%s holds neither sprint %d nor sprint %d", base.ShownName(got.Path), n, n+1)
		case string(got.Data) != sprintEnvelope(n+1, "", "", ""):
			return u, sprintRefused("", "sprint %d has begun: %s no longer holds only what the roll wrote there", n+1, base.ShownName(got.Path))
		}
		freeze, err := look(tree + "/" + sprintSlotRel(view, n))
		if err != nil {
			return u, err
		}
		// A planner's own file in the slot is no freeze, and roll reads the old spelling then.
		if freeze.Kind != sprintIsAFile || sprintIsBmadCopy(s, freeze.Data) {
			if freeze, err = look(tree + "/" + sprintLegacyRel(view, n)); err != nil {
				return u, err
			}
		}
		if back {
			switch {
			case freeze.Kind != sprintIsAFile:
			case bytes.Equal(freeze.Data, got.Data):
				steps = append(steps, step{view: view, path: got.Path, freeze: freeze.Path, data: got.Data})
				u.Drop = append(u.Drop, freeze.Path)
			default:
				u.Kept = append(u.Kept, freeze.Path)
			}
			continue
		}
		if freeze.Kind != sprintIsAFile {
			return u, sprintRefused("", "%s has no freeze of sprint %d to be given back from", base.ShownName(got.Path), n)
		}
		if f, err = sprintParsed(s, freeze.Data, freeze.Path); err != nil {
			return u, err
		}
		if !f.HasSprint || f.Sprint != n || f.Status != "done" {
			return u, sprintRefused("", "%s is no freeze of a closed sprint %d", base.ShownName(freeze.Path), n)
		}
		steps = append(steps, step{view, got.Path, freeze.Path, freeze.Data, true})
		u.Back, u.Drop = append(u.Back, got.Path), append(u.Drop, freeze.Path)
	}
	if !there {
		return u, sprintRefused("", "no status view is there")
	}
	if linked := sprintAliased(w, sprintSeenPaths(seen)); linked != "" && len(steps) > 0 {
		return u, sprintRefused("", "%s", linked)
	}
	u.Put = func() error {
		if err := sprintUnchanged(w, seen); err != nil {
			return err
		}
		for _, st := range steps {
			if err := sprintStill(w, seen, st.path); err != nil {
				return err
			}
			if st.write {
				if err := sprintWrite(w, st.path, st.data, st.view+" unroll"); err != nil {
					return err
				}
			}
			live, err := sprintLook(w, st.path)
			if err != nil {
				return err
			}
			if err := sprintStill(w, seen, st.freeze); err != nil {
				return err
			}
			if live.Kind != sprintIsAFile || !bytes.Equal(live.Data, st.data) {
				return sprintBroken("%s changed while this ran; its freeze %s was not removed. Re-run.", base.ShownName(st.path), base.ShownName(st.freeze))
			}
			if err := w.FS.Remove(st.freeze); err != nil {
				return sprintBroken("cannot remove %s: %v", base.ShownName(st.freeze), err)
			}
		}
		return nil
	}
	return u, nil
}
