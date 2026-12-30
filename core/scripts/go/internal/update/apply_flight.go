package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// applyFlight is what stands in the project before an apply.
type applyFlight struct {
	stamp   Stamp
	marker  applyMarker
	same    bool   // the marker is of this pull
	arrived string // the stamp names the commit that is pulled: what to say of it
	stopped bool   // with an error: the marker is of the pull that the stamp names, whose finish did not reach its end
}

// flight reads the stamp and the marker, and refuses two pulls with nothing written. One starts at another release than
// the stamp names: what it leaves out would never be told. The other comes over the unfinished pull of another
// release: which files that pull wrote and which the project had so before is not known, and what it wrote would be
// taken for the project's own change.
func (a *applyPull) flight() (f applyFlight, err error) {
	stamp, present, err := StampRead(a.refs.Proj)
	if err == nil && !present {
		err = fmt.Errorf("the project has no %s, so which release it holds is not known", StampRel)
	}
	if err != nil {
		return f, err
	}
	f.stamp = stamp
	at, err := a.stamped(stamp)
	if err != nil {
		return f, err
	}
	m, present, err := applyMarkerRead(a.w)
	if err != nil {
		return f, err
	}
	if at == a.refs.Theirs {
		f.arrived = fmt.Sprintf("the project is stamped with %s, the release this pull goes to, so there is nothing to apply. Nothing was written.\n", base.ShownName(stamp.Commit.Value))
		if present {
			f.arrived += fmt.Sprintf("%s still stands: run %s\n", applyMarkerRel, applyForms{Base: m.began(a.refs.Dist, at, stamp.Commit.Value), Theirs: m.Theirs}.next(applyNextFinish)+applyCarriedHint)
		}
		return f, nil
	}
	held, err := a.trees(at)
	if err != nil {
		return f, err
	}
	theirs, err := a.trees(a.refs.Theirs)
	if err != nil {
		return f, err
	}
	is, err := a.trees(a.refs.Base)
	if err != nil {
		return f, err
	}
	if is != held {
		return f, fmt.Errorf("this pull starts at %s, and the project is stamped with %s. Nothing was written. Run %s", base.ShownName(a.req.Base), base.ShownName(stamp.Commit.Value), applyForms{Base: stamp.Commit.Value, Theirs: a.req.Theirs, Carried: a.req.Carried}.next(applyNextApply))
	}
	if !present {
		return f, nil
	}
	f.marker = m
	giveUp := fmt.Sprintf("To give that pull up instead, put every file it wrote back as it was before it, remove %s, then run this again", applyMarkerRel)
	if _, err := a.refs.Dist.Commit(m.Theirs); err != nil {
		return f, fmt.Errorf("the marker of the pull in flight, %s, names the release %s, and this clone does not give it: fetch it into %s, then run this again. %s: %w", applyMarkerRel, base.ShownName(m.Theirs), base.ShownName(a.refs.Dist.Dir()), giveUp, err)
	}
	wrote, err := a.trees(m.Theirs)
	if err != nil {
		return f, err
	}
	if wrote == held { // its finish stamped, and was stopped before it took the mark away: whether the tree was whole is not known
		if _, err := a.refs.Dist.Commit(m.Base); err != nil {
			f.stopped = true
			return f, a.baseGone(m, err)
		}
		from, err := a.trees(m.Base)
		if err != nil || from == held {
			return f, err
		}
		f.stopped = true
		return f, fmt.Errorf("the pull to %s was stamped, and its mark %s still stands, so whether all of it was written is not known. Nothing was written. Run %s, then run this again",
			base.ShownName(m.Theirs), applyMarkerRel, applyForms{Base: m.Base, Theirs: m.Theirs}.next(applyNextFinish)+applyCarriedHint)
	}
	if wrote == theirs { // from another base, or one that cannot be read, its merges are recorded afresh
		from, err := a.trees(m.Base)
		f.same = err == nil && from == is
		return f, nil
	}
	that := applyForms{Base: stamp.Commit.Value, Theirs: m.Theirs}
	return f, fmt.Errorf("the pull to %s is not finished: %s stands, and the project is stamped with %s. Nothing was written. Finish that pull first: run %s, do what it hands back, run %s, then run this again. %s",
		base.ShownName(m.Theirs), applyMarkerRel, base.ShownName(stamp.Commit.Value), that.next(applyNextApply)+applyCarriedHint, that.next(applyNextFinish)+applyCarriedHint, giveUp)
}

// began is the base of the pull that the mark is of, for the finish of a project whose stamp names theirs already. A mark of another
// pull, or one whose base this clone does not give, tells none: then it is or.
func (m applyMarker) began(d *Dist, theirs, or string) string {
	if to, err := d.Commit(m.Theirs); err != nil || to != theirs {
		return or
	}
	if _, err := d.Commit(m.Base); err != nil {
		return or
	}
	return m.Base
}

// trees names everything of a release that a pull writes or hands back: its core files and its templates.
func (a *applyPull) trees(ref string) (string, error) {
	core, err := a.coreTree(ref)
	if err != nil {
		return "", err
	}
	templates, _, err := a.refs.Dist.Blob(ref, "templates")
	return core + " " + templates, err
}
