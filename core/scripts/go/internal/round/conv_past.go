package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
)

// A stop that a later pass ran past: what is there already of the record that lifts it.

// convPastSame says whether the pass after idx read the bytes the pass at idx read. It checked no repair then, and no record of
// the pass at idx can name what it read as its after-state.
func (r *convRun) convPastSame(idx int) bool {
	return r.passes[idx].Sha != "" && r.passes[idx].Sha == r.passes[idx+1].Sha
}

// convPastWay is how the stop at idx, which the pass after it ran past, is lifted, and the record that is about: one of the
// ConvWay words, and "" with ConvWayWrite and ConvWayAside.
func (r *convRun) convPastWay(idx int) (way, rec string) {
	next := r.passes[idx+1]
	if r.convPastAlike(idx) {
		return ConvWayAside, ""
	}
	rec, why := r.convBeside(idx)
	if rec != "" && why == "" {
		return ConvWayDeclare, rec
	}
	if next.Resolves != "" && !prov.Unfilled(next.Resolves) {
		named := base.ResolveRecord(r.w, next.Resolves, next.File)
		file, err := r.convRecordRead(named)
		if err == nil && file.There {
			if at := convPassNamed(r.passes, convRecordField(file.Data, "resolves")); at >= 0 && at != idx {
				return ConvWayOther, named
			}
		}
		// One that is not there is asked for by its name only where no other record for the pass is.
		if convNameable(named) && (rec == "" || err != nil || file.There) {
			return ConvWayNamed, named
		}
	}
	if rec == "" {
		return ConvWayWrite, ""
	}
	return ConvWayMend, rec
}

// convNameable says whether a path is one that a resolution record can have.
func convNameable(rec string) bool {
	return convSiblingRecord(convBase(rec)) && convRecordUnusable(rec) == ""
}

// convPastFix is the fix for a stop at idx whose next pass declares no record, where writing one is not what is owed; else "". whose
// says whose declaration is meant.
func (r *convRun) convPastFix(idx int, whose string) string {
	next := r.passes[idx+1].File
	if r.convPastAlike(idx) {
		return fmt.Sprintf("Fix: move %s out of %s/ into a subdirectory. It reviewed the bytes %s had reviewed, so no record can resolve that pass while it stands there.",
			convBase(next), convDir(next), convBase(r.passes[idx].File))
	}
	switch rec, why := r.convBeside(idx); {
	case rec == "":
		return ""
	case why == "":
		return fmt.Sprintf("Fix: declare %s, its record, in which nothing is refused so far, in %s `resolves_divergence:`.", convBase(rec), whose)
	default:
		return fmt.Sprintf("Its record is there and does not stand: %s Then declare it in %s `resolves_divergence:`.", why, whose)
	}
}

// convBeside is the record beside the passes that resolves the pass at idx, and why it does not stand; one that stands comes first. ""
// when there is none. A record that cannot be read is reported by the arm that lists them.
func (r *convRun) convBeside(idx int) (rec, why string) {
	recs, _ := r.convSiblings(r.passes[idx].File)
	for _, one := range recs {
		if convRecordUnusable(one) != "" {
			continue
		}
		file, err := r.convRecordRead(one)
		if err != nil || convPassNamed(r.passes, convRecordField(file.Data, "resolves")) != idx {
			continue
		}
		counted := r.core.Unbounded // the arm that asks about the record counts it
		a, err := r.convRecordValid(one, idx)
		r.core.Unbounded = counted
		switch {
		case err != nil:
		case a.OK:
			return one, ""
		case rec == "":
			rec, why = one, a.Why
		}
	}
	return rec, why
}

// convLifted says whether the pass at idx is a stop that the pass after it lifts by the record it declares.
func (r *convRun) convLifted(idx int) (bool, error) {
	c, p := &r.core, r.passes[idx]
	capped := c.Era.State == ConvEraBound && convCapped(p)
	if p.Verdict != convVerdictDivergent && !c.Diverged[idx] && !capped && !convReopenPair(p, r.passes[idx+1], r.convMadeMatch) {
		return false, nil
	}
	counted := c.Unbounded
	declared, why, err := r.convWalked(idx)
	c.Unbounded = counted
	return declared && why == "", err
}
