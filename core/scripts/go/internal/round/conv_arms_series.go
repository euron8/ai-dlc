package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
)

// The arms that read the series as a whole, and the records that resolve it: F a stamped hard block, C a rise
// nobody stamped, E the stall, I the releases counted, J a re-open, M the cap.

func (r *convRun) convVerbName() string {
	switch r.mode {
	case convModeState:
		return ConvergeStateVerb
	case convModeKinds:
		return ConvergeKindsVerb
	}
	return ConvergeVerb
}

// convJudgeSeries judges what every verb judges and fills r.core. It answers a final result when the rule could
// not run, or when nothing can be said about the series and the verb is not the gate; else nil.
func (r *convRun) convJudgeSeries() *base.Result {
	if err := r.convJudgeAll(); err != nil {
		res := convCouldNotRun(r.w, r.mode, "%s: %v", r.convVerbName(), err)
		return &res
	}
	if r.unadjudicable && !r.full() {
		if r.mode == convModeState && r.held != "" {
			res := r.convHeldAnswer()
			return &res
		}
		res := r.convUnadjudicable()
		return &res
	}
	return nil
}

func (r *convRun) convJudgeAll() error {
	c := &r.core
	c.ReleaseTop = -1
	c.ReleaseLast = -1
	c.EarlierStop, c.EarlierReopen, c.EarlierCap = -1, -1, -1
	arms := convArmsJudge(r.passes)
	for _, f := range arms.Findings {
		r.fail(f.Arm, f.File, f.Text)
	}
	r.unadjudicable = r.unadjudicable || arms.Unadjudicable
	r.held = arms.Held
	for _, s := range arms.Unattested {
		r.unjudge("B", convWhyUnattested, s)
	}
	c.ScopeGrew, c.StallPeak, c.StallFrom, c.StallAt = arms.ScopeGrew, arms.StallPeak, arms.StallFrom, arms.StallAt
	c.Diverged, c.DivergedText = arms.Diverged, arms.DivergedText
	for _, judge := range []func() error{r.convHardBlocks, r.convRises, r.convStall, r.convReleases, r.convReopened, r.convCap} {
		if err := judge(); err != nil {
			return err
		}
	}
	r.convCeiling()
	if r.full() {
		// An after-state failure no finding above names is said here, once.
		for _, m := range c.after {
			if !strings.Contains(r.failText, m.Short) {
				r.fail("F", m.Record, m.Why)
			}
		}
	}
	return nil
}

// convTerminal looks for a record that resolves the last pass: a sound one, and a sound CUT_SCOPE or REVERT_REPAIR must
// also have been made. Why a record is refused, or why its change does not count, is said once when its `resolves:` names that pass, whatever
// refuses it. One that resolves another pass says nothing here. A record unusable by its path is a finding of the arm that asks.
func (r *convRun) convTerminal(arm string) error {
	c, last := &r.core, r.convLast()
	recs, err := r.convSiblings(r.passes[last].File)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if convRecordUnusable(rec) != "" {
			r.convUnusable(arm, rec, last)
			continue
		}
		a, err := r.convRecordValid(rec, last)
		if err != nil {
			return err
		}
		if a.OK {
			c.Sound = true
			r.convUndated(rec, a)
			if a.Kind == "CUT_SCOPE" || a.Kind == "REVERT_REPAIR" {
				if why, fix := r.convMade(convRelease{Rec: rec, At: last, A: a}); why != "" {
					pass := convBase(r.passes[last].File)
					note := fmt.Sprintf("%s declares %s for %s, which does not count: %s. Fix: %s.", rec, a.Kind, pass, strings.TrimSuffix(why, "."), convOr(fix, convMadeFix(a.Kind, pass, "", pass)))
					if !c.noted[note] {
						r.convNote(note)
						r.say("NOTE (RESOLUTION): %s", note)
					}
					if c.AfterTerminal == "" {
						c.AfterTerminal = note
					}
					continue
				}
			}
			c.Resolved = true
			return nil
		}
		r.convUndated(rec, a)
		if (a.After || a.Unnamed) && c.AfterTerminal == "" {
			c.AfterTerminal, c.OwesTerminal = a.Why, a.Unnamed
		}
		if a.Unnamed {
			c.after = append(c.after, convAfterMiss{Short: a.Short, Why: a.Why, Record: rec})
		}
		if a.Named && !c.noted[a.Why] {
			r.convNote(a.Why)
			r.say("NOTE (RESOLUTION): %s", a.Why)
		}
	}
	return nil
}

// convUnusable reports, once a run, a record that is unusable by its path when it is one of this series: it names
// the pass at idx, or any pass when idx is -1. One that cannot be read may name any, so it is reported.
func (r *convRun) convUnusable(arm, rec string, idx int) {
	if file, err := r.convRecordRead(rec); err == nil {
		at := convPassNamed(r.passes, convRecordField(file.Data, "resolves"))
		if at < 0 || (idx >= 0 && at != idx) {
			return
		}
	}
	why := rec + ": " + convRecordUnusable(rec)
	if !r.core.noted[why] {
		r.convNote(why)
		r.fail(arm, rec, why)
	}
}

func (r *convRun) convNote(why string) {
	if r.core.noted == nil {
		r.core.noted = map[string]bool{}
	}
	r.core.noted[why] = true
}

// convWalked judges the record the pass after idx declares. declared is false when it declares none; why is ""
// when the record resolves the pass at idx.
func (r *convRun) convWalked(idx int) (declared bool, why string, err error) {
	next := r.passes[idx+1]
	if next.Resolves == "" {
		return false, "", nil
	}
	// The rule for where a record is takes a name it cannot look at for one that is not there.
	if _, _, err := mergeStat(r.w, next.Resolves); err != nil {
		return true, "", fmt.Errorf("the record %s that %s declares cannot be looked at: %w", base.ShownName(next.Resolves), base.ShownName(next.File), err)
	}
	rec := base.ResolveRecord(r.w, next.Resolves, next.File)
	if err := convParentStep(r.w, rec); err != nil {
		r.two = true
		if r.reading == convReadOne {
			return true, "", err
		}
	}
	a, err := r.convRecordValid(rec, idx)
	if err != nil {
		return true, a.Why, err
	}
	r.convUndated(rec, a)
	if !a.OK {
		a.Why = r.convNamesNone(rec, a.Why, idx)
	}
	if a.Unnamed && r.core.AfterWalked == "" {
		r.core.AfterWalked, r.core.OwesWalked = a.Why, true
	}
	return true, a.Why, nil
}

// convUndated says once a run of a record which pass it rests on names no artifact_sha and cannot be dated.
func (r *convRun) convUndated(rec string, a convRecordAnswer) {
	for _, one := range a.Undated {
		note := rec + ": " + one.Why + "."
		if one.Why != "" && !r.core.noted[note] {
			r.convNote(note)
			r.unjudge("F", one.Word, note)
		}
	}
}

// convNamesNone is why a declaration that leads to no file resolves nothing: which record belongs there. One that leads to a file keeps
// why, and so does one whose name a record can have where none for the pass is there. A record that cannot be read is another arm's to
// report, and is not named here.
func (r *convRun) convNamesNone(rec, why string, idx int) string {
	if file, err := r.convRecordRead(rec); err != nil || file.There {
		return why
	}
	said := "still holds the taught placeholder, so it names no record"
	if named := r.passes[idx+1].Resolves; !prov.Unfilled(named) {
		said = "names " + base.ShownName(named) + ", which is not there"
	}
	fix := fmt.Sprintf("write the record for %s, its name ending `-resolution-p%s.md`, and its file name there", convBase(r.passes[idx].File), convOr(r.passes[idx].Num, "0"))
	one, bad := r.convBeside(idx)
	if one != "" {
		fix = fmt.Sprintf("write `resolves_divergence: %s` there, the record for %s", convBase(one), convBase(r.passes[idx].File))
	} else if convNameable(rec) {
		return why
	}
	if bad != "" {
		bad = " That record does not stand: " + bad
	}
	return "its `resolves_divergence:` " + said + ". Fix: " + fix + "." + bad
}

func (r *convRun) convClaims(idx int, why string) string {
	return fmt.Sprintf("the pass claims to resolve %s and does not: %s", convBase(r.passes[idx].File), why)
}

// convWriteRecord is the fix for a pass that followed a stop and declares no record.
func (r *convRun) convWriteRecord(idx int) string {
	if fix := r.convPastFix(idx, "this pass's"); fix != "" {
		return fix
	}
	p := r.passes[idx]
	return fmt.Sprintf("Fix: write the resolution record the adjudication authorized in %s, its name ending `-resolution-p%s.md`, with `resolves: %s` and one of %s, and declare it in this pass's `resolves_divergence:`.",
		convDir(r.passes[idx+1].File), convOr(p.Num, "0"), convBase(p.File), strings.Join(convKinds, " "))
}

func (r *convRun) convHardBlocks() error {
	c := &r.core
	for i, p := range r.passes {
		if p.Verdict != convVerdictDivergent {
			continue
		}
		if i == r.convLast() {
			if err := r.convTerminal("F"); err != nil {
				return err
			}
			continue
		}
		next := r.passes[i+1].File
		declared, why, err := r.convWalked(i)
		switch {
		case err != nil:
			return err
		case !declared:
			r.fail("F", next, fmt.Sprintf("%s stamps %s and this pass ran after it without declaring `resolves_divergence:`; after a hard block only a verification pass on a resolved artifact may run. %s", convBase(p.File), convVerdictDivergent, r.convWriteRecord(i)))
			c.EarlierStop = convFirst(c.EarlierStop, i)
		case why != "":
			r.fail("F", next, r.convClaims(i, why))
			c.EarlierStop = convFirst(c.EarlierStop, i)
		}
	}
	return nil
}

func (r *convRun) convRises() error {
	c := &r.core
	for i, p := range r.passes {
		if !c.Diverged[i] {
			continue
		}
		text := c.DivergedText[i]
		if i < r.convLast() {
			declared, why, err := r.convWalked(i)
			if err != nil {
				return err
			}
			if declared && why == "" {
				continue
			}
			if declared {
				r.fail("F", r.passes[i+1].File, r.convClaims(i, why))
			} else if fix := r.convPastFix(i, convBase(r.passes[i+1].File)+"'s"); fix != "" {
				text += " " + convBase(r.passes[i+1].File) + " ran after it. " + fix
			}
			c.EarlierStop = convFirst(c.EarlierStop, i)
		}
		r.fail("C", p.File, text)
		c.DivergedLive = true
		if i == r.convLast() {
			if err := r.convTerminal("C"); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *convRun) convStall() error {
	c, last := &r.core, r.passes[r.convLast()]
	if last.Verdict == convVerdictMet || c.StallPeak < ConvStallThreshold {
		return nil
	}
	c.StallLive = true
	if !c.Resolved {
		if err := r.convTerminal("E"); err != nil {
			return err
		}
	}
	if !c.Resolved {
		r.fail("E", c.StallAt, fmt.Sprintf("the series held a blocking MAJOR count above %d at %d CRITICAL across %d consecutive passes, from %s through %s; it neither converges nor diverges, and another pass is not the remedy. Fix: check the disputed claim mechanically, cut it, or put it to the operator, then resolve the stall on the record and run one verification pass.",
			ConvMajorExitCeiling, ConvCriticalExitCeiling, c.StallPeak+1, c.StallFrom, c.StallAt))
	}
	return nil
}

func (r *convRun) convReleases() error {
	c := &r.core
	recs, err := r.convSiblings(r.passes[0].File)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if convRecordUnusable(rec) != "" {
			r.convUnusable("I", rec, -1)
		}
	}
	for _, rec := range convReleaseList(recs) {
		file, err := r.convRecordRead(rec)
		if err != nil {
			return err
		}
		at := convPassNamed(r.passes, convRecordField(file.Data, "resolves"))
		if at < 0 {
			continue
		}
		a, err := r.convRecordValid(rec, at)
		if err != nil {
			return err
		}
		if !a.OK && !a.After && !a.Odd {
			continue
		}
		c.Releases++
		if at > c.ReleaseLast {
			c.ReleaseLast = at
		}
		c.counted = append(c.counted, convRelease{rec, at, a})
	}
	return r.convReleaseNext()
}

// convReleaseNext asks what the pass after the newest release owes, for convCeiling, which can hand on no error: only where that release
// decides the ceiling and waits on what the pass read.
func (r *convRun) convReleaseNext() (err error) {
	c, newest := &r.core, convNewest(r.core.counted)
	if !slices.ContainsFunc(newest, r.convUncompared) {
		return nil
	}
	if ceiling, ok := convReleaseCeiling(r.w); ok && convCeilingOver(c.Releases, ceiling, r.passes[r.convLast()].Verdict) {
		c.next, err = r.convShaAsk(newest[0].At + 1)
	}
	return err
}

// convUncompared says whether a release waits on the artifact_sha of the pass after it, which names none.
func (r *convRun) convUncompared(one convRelease) bool {
	return !one.A.After && !one.A.Odd && !convUnchecked(one.A.Kind) && one.At < r.convLast() && r.passes[one.At+1].Sha == ""
}

// convCeiling judges the newest release. It comes last: what the other arms found of the last pass's record says whether its after-state
// is theirs to report.
func (r *convRun) convCeiling() {
	c, newest := &r.core, convNewest(r.core.counted)
	if len(newest) == 0 {
		return
	}
	one, why, fix := newest[0], "", ""
	ceiling, ok := convReleaseCeiling(r.w)
	over := ok && convCeilingOver(c.Releases, ceiling, r.passes[r.convLast()].Verdict)
	if over {
		why, fix = r.convMade(one)
		for _, other := range newest[1:] {
			if why == "" {
				break
			}
			if still, _ := r.convMade(other); still == "" {
				one, why = other, ""
			}
		}
	}
	c.ReleaseTop, c.ReleaseRec = one.At, one.Rec
	if over && why == "" && r.convUncompared(one) {
		// Neither line moves an answer: a pass invoked before the release that asks for the field is correct older data.
		said := fmt.Sprintf("%s, the release for %s that decides the ceiling, was not compared with what %s reviewed: ",
			one.Rec, convBase(r.passes[one.At].File), convBase(r.passes[one.At+1].File))
		switch {
		case c.next.Word == convWhyLegacy:
			r.say("NOTE (RESOLUTION): %s", said+"that pass names no `artifact_sha`, and none is owed for it.")
		case c.next.Why != "":
			r.unjudge("I", c.next.Word, said+c.next.Why+".")
		}
	}
	switch kind := one.A.Kind; {
	case !over:
	case convUnchecked(kind):
		c.CeilingLive = true
		r.fail("I", one.Rec, fmt.Sprintf("this series was released %d times, over the ceiling of %s, and the latest release, for %s, declares %s, which no bytes can check. Fix: resolve it again as CUT_SCOPE, where the bytes fall or `scope_delta:` quotes %d or more removed bytes, or as REVERT_REPAIR, back to bytes an earlier pass reviewed.",
			c.Releases, ceiling, convBase(r.passes[c.ReleaseTop].File), kind, convCutSpanFloor))
	case why != "":
		c.CeilingLive = true
		if one.A.Unnamed {
			c.OwesCeiling = one.A.Why
		} else if r.convUncompared(one) {
			c.OwesCeiling = one.Rec + ": " + why + ". Fix: " + fix + "."
		}
		pass, next := convBase(r.passes[one.At].File), ""
		if one.At < r.convLast() {
			next = convBase(r.passes[one.At+1].File)
		}
		r.fail("I", one.Rec, fmt.Sprintf("this series was released %d times, over the ceiling of %s, and the latest release, %s for %s, declares %s, which does not count: %s. Fix: %s.",
			c.Releases, ceiling, convBase(one.Rec), pass, kind, strings.TrimSuffix(why, "."), convOr(fix, convMadeFix(kind, pass, next, convBase(r.passes[r.convLast()].File)))))
	}
}

func (r *convRun) convReopened() error {
	for _, i := range convReopens(r.passes, r.convMadeMatch) {
		closed, next := r.passes[i], r.passes[i+1]
		declared, why, err := r.convWalked(i)
		if err != nil {
			return err
		}
		if declared && why == "" {
			continue
		}
		r.core.EarlierReopen = convFirst(r.core.EarlierReopen, i)
		if declared {
			r.fail("J", next.File, fmt.Sprintf("the pass re-opens %s, which closed the series, on a record that does not stand: %s", convBase(closed.File), why))
			continue
		}
		fix := r.convPastFix(i, "this pass's")
		if fix == "" {
			fix = fmt.Sprintf("Fix: write a record with `resolution: REOPEN_AFTER_MET` and `resolves: %s` naming what moved, and declare it in this pass's `resolves_divergence:`.", convBase(closed.File))
		}
		r.fail("J", next.File, fmt.Sprintf("%s closed the series on %s and this pass ran after it on other bytes, %s, reporting %s CRITICAL and %s MAJOR; an artifact that moves after its series closed is a re-open. %s",
			convBase(closed.File), closed.Sha, next.Sha, convOr(next.Crit, "0"), convOr(next.Major, "0"), fix))
	}
	return nil
}

func (r *convRun) convCap() error {
	c, last := &r.core, r.convLast()
	for _, p := range r.passes {
		c.CapAny = c.CapAny || convCapped(p)
	}
	if !c.CapAny {
		return nil
	}
	era, err := r.convEraAsk()
	if err != nil && !convBlind(r.w) {
		return err
	}
	c.Era = era
	if c.Era.State == ConvEraLegacy {
		r.unjudge("M", convWhyLegacy, fmt.Sprintf("the series opened (%s) before the installed rulebook's cap was committed (%s), or that commit cannot be dated; no pass of it is capped", convOr(r.passes[0].At, "<none>"), convOr(c.Era.Stamp, "<none>")))
	}
	if c.Era.State != ConvEraBound {
		return nil
	}
	for i := 0; i < last; i++ {
		p, next := r.passes[i], r.passes[i+1].File
		if !convCapped(p) || p.Verdict == convVerdictDivergent || c.Diverged[i] {
			continue
		}
		declared, why, err := r.convWalked(i)
		switch {
		case err != nil:
			return err
		case !declared:
			r.fail("M", next, fmt.Sprintf("%s is pass %s and stamps %s, which caps the series, and this pass ran after it without declaring `resolves_divergence:`. %s", convBase(p.File), p.Num, convOr(p.Verdict, "<none>"), r.convWriteRecord(i)))
			c.EarlierCap = convFirst(c.EarlierCap, i)
		case why != "":
			r.fail("M", next, r.convClaims(i, why))
			c.EarlierCap = convFirst(c.EarlierCap, i)
		}
	}
	if convCapped(r.passes[last]) && r.passes[last].Verdict != convVerdictDivergent {
		c.CapLive = true
		if !c.Resolved {
			return r.convTerminal("M")
		}
	}
	return nil
}
