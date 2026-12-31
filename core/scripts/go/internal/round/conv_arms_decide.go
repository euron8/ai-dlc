package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// The arms that read a pass against the passes before it: A vocabulary, G chronology, B counts against the
// verdict, C divergence in prior scope, E the stall.

// convCounts is a pass's counts as numbers.
type convCounts struct {
	OK                                               bool // every count is a plain number
	Crit, Major, Underived, Repair, Paired, Blocking int64
}

// convCount reads a count that is one plain number. A number written with a leading zero is one only when it
// means the same with and without it.
func convCount(s string) (int64, bool) {
	n, ok := convNumber(s)
	m, okTerm := convTerm(s)
	return n, convDigits(s) && ok && okTerm && n == m
}

// convCountsOf reads the counts of a pass. A pair count that is no number, or above the CRITICALs, is none.
func convCountsOf(p convPass) convCounts {
	var c convCounts
	var ok [4]bool
	c.Crit, ok[0] = convCount(p.Crit)
	c.Major, ok[1] = convCount(p.Major)
	c.Underived, ok[2] = convCount(p.Underived)
	c.Repair, ok[3] = convCount(p.Repair)
	c.OK = ok[0] && ok[1] && ok[2] && ok[3]
	if n, isNum := convCount(p.Paired); isNum && n <= c.Crit {
		c.Paired = n
	}
	c.Blocking = c.Major
	if n, isNum := convNumber(p.Blocking); isNum {
		c.Blocking = n
	}
	return c
}

// convArmFinding is one finding of an arm about a pass file.
type convArmFinding struct{ Arm, File, Text string }

// convArms is what the per-pass arms say about a series.
type convArms struct {
	Findings      []convArmFinding
	Unadjudicable bool
	Held          string   // why a pass is refused that a looser reading could still count, with its fix; "" for none
	Unattested    []string // closings arm B could not judge, each as a sentence
	ScopeGrew     int
	StallPeak     int
	StallFrom     string
	StallAt       string
	Diverged      []bool
	DivergedText  []string
}

func convVerdictKnown(v string) bool {
	return v == convVerdictMet || v == convVerdictNotMet || v == convVerdictDivergent
}

// convVocabulary is what is wrong with a pass's verdict or its counts as words; "" for nothing.
func convVocabulary(p convPass, c convCounts) string {
	const one = "Fix: stamp one of " + convVerdictMet + " " + convVerdictNotMet + " " + convVerdictDivergent + "."
	switch {
	case p.BadLine != "":
		return "the pass's " + p.BadLine + ", so nothing can be read from the pass. Fix: write the line again as plain text."
	case p.Verdict == "":
		return "the pass declares no `verdict:` in its provenance block, so nothing can be read from it. " + one
	case !convVerdictKnown(p.Verdict):
		return "the pass declares the verdict '" + p.RawVerdict + "', which is not one of the three. " + one
	case p.Crit == "" || p.Major == "":
		return fmt.Sprintf("the pass stamps %s and its severity counts cannot be read (findings_critical=%s, findings_major=%s), so its verdict has nothing behind it. Fix: declare both counts.",
			p.Verdict, convOr(p.Crit, "<missing>"), convOr(p.Major, "<missing>"))
	case !c.OK:
		return fmt.Sprintf("the pass declares a count that is no plain number (findings_critical=%s, findings_major=%s, findings_major_underived=%s, findings_major_repair_introduced=%s). Fix: write each count as a number alone, with no leading zero.",
			p.Crit, p.Major, p.Underived, p.Repair)
	}
	return ""
}

// convHeld says, of a pass that is refused, whether a looser reading could still take a verdict and two counts from it.
func convHeld(p convPass) bool {
	return p.BadLine != "" || (convVerdictKnown(p.Verdict) && p.Crit != "" && p.Major != "")
}

// convConsistency holds a pass's verdict against its own counts. prev is the pass before it, nil for the first.
// unattested is set instead of a finding when only a missing ledger row stands between the pass and a closing
// it may make.
func convConsistency(p convPass, c convCounts, prev *convPass) (texts []string, unattested string) {
	say := func(format string, a ...any) { texts = append(texts, fmt.Sprintf(format, a...)) }
	// Under a write ledger that is not one JSON object a line a discount may have been set aside; what the pass
	// declares is still held against the whole.
	under, repair := c.Underived, c.Repair
	if p.Unsure {
		for _, d := range []struct {
			said string
			into *int64
		}{{p.SaidUnderived, &under}, {p.SaidRepair, &repair}} {
			if n, ok := convCount(d.said); !ok {
				*d.into = 1<<63 - 1
			} else if n > *d.into {
				*d.into = n
			}
		}
	}
	if under > c.Major {
		say("the pass declares findings_major_underived=%d of %d MAJOR; a part cannot exceed the whole. Fix: write how many of its MAJORs are underived.", under, c.Major)
	}
	if repair > c.Major {
		say("the pass declares findings_major_repair_introduced=%d of %d MAJOR; a part cannot exceed the whole. Fix: merge the pass again from its shards with `%s`.", repair, c.Major, base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>"))
	}
	if p.Verdict == convVerdictMet && (c.Crit > ConvCriticalExitCeiling || c.Blocking > ConvMajorExitCeiling) {
		say("the pass stamps %s over %d CRITICAL and %d blocking MAJOR (%d MAJOR, %d underived, %d repair-introduced); a pass closes at %d CRITICAL and at most %d blocking MAJOR. Fix: stamp %s.",
			convVerdictMet, c.Crit, c.Blocking, c.Major, c.Underived, c.Repair, ConvCriticalExitCeiling, ConvMajorExitCeiling, convVerdictNotMet)
	}
	if p.Verdict == convVerdictMet && p.Merged && p.Measure == convWords && (prev == nil || !prev.Prov) {
		if rests, _ := ConvProvisionalCounts(ConvMajorExitCeiling, p.Crit, p.Major, p.Underived, p.Repair); rests {
			before := "there is no pass before it"
			if prev != nil {
				before = "the pass before it (" + prev.File + ") was not provisional"
			}
			if prev != nil && prev.ProvShape && prev.Att == seal.AttestNone {
				unattested = p.File + " closes on the repair-introduced discount after " + prev.File + ", which reads provisional and has no row of the merge in a readable write ledger"
			} else {
				say("the pass stamps %s with %d MAJOR less %d underived, above the ceiling of %d; only the %d repair-introduced bring it inside, and %s. Fix: stamp %s, repair its MAJORs and dispatch one full-width pass, which may close on the same discount.",
					convVerdictMet, c.Major, c.Underived, ConvMajorExitCeiling, c.Repair, before, convVerdictNotMet)
			}
		}
	}
	if p.Verdict == convVerdictNotMet && !p.Prov && c.Crit <= ConvCriticalExitCeiling && c.Blocking == 0 {
		say("the pass reports %d CRITICAL and 0 blocking MAJOR and stamps %s; nothing is left for another pass to close. Fix: stamp %s, or correct the counts.", c.Crit, convVerdictNotMet, convVerdictMet)
	}
	return texts, unattested
}

// convArmsJudge reads the series in order.
func convArmsJudge(passes []convPass) convArms {
	a := convArms{Diverged: make([]bool, len(passes)), DivergedText: make([]string, len(passes))}
	fail := func(arm, file, text string) { a.Findings = append(a.Findings, convArmFinding{arm, file, text}) }
	var (
		prevCrit, prevMajor         int64
		hasCrit, hasMajor           bool
		critFile                    string
		prevAt, prevAtKey, prevAtIn string
		run                         int
		runFrom                     string
	)
	for i, p := range passes {
		c := convCountsOf(p)
		if text := convVocabulary(p, c); text != "" {
			a.Unadjudicable = true
			fail("A", p.File, text)
			if a.Held == "" && convHeld(p) {
				a.Held = p.File + ": " + text
			}
		} else if p.BadBody != "" {
			fail("A", p.File, "the pass's "+p.BadBody+", below its provenance block, holds bytes that are not UTF-8 text, so its findings cannot all be read. Fix: write the line again as plain text.")
		}
		if p.At != "" {
			key := ConvAtKey(p.At)
			if prevAt != "" && key < prevAtKey {
				fail("G", p.File, fmt.Sprintf("the pass follows %s in the series and was written before it (%s, against %s). Fix: when the later numbers are left over from an abandoned cycle, move them to that cycle's archive; when the time is wrong, correct `invoked_at` to when the pass ran, to the second.", prevAtIn, p.At, prevAt))
			}
			prevAt, prevAtKey, prevAtIn = p.At, key, p.File
		}
		if !c.OK {
			run, runFrom = 0, ""
			continue
		}
		var prev *convPass
		if i > 0 {
			prev = &passes[i-1]
		}
		texts, unattested := convConsistency(p, c, prev)
		for _, t := range texts {
			fail("B", p.File, t)
		}
		if unattested != "" {
			a.Unattested = append(a.Unattested, unattested)
		}

		prior := convPriorScope(p, c.Crit)
		if prior > c.Crit {
			fail("C", p.File, fmt.Sprintf("the pass declares findings_critical_prior_scope=%d of %d CRITICAL; a part cannot exceed the whole. Fix: write how many of its CRITICALs stand in text the pass before it also reviewed.", prior, c.Crit))
		}
		if hasCrit && prior > prevCrit && p.Verdict != convVerdictDivergent {
			a.Diverged[i] = true
			a.DivergedText[i] = fmt.Sprintf("the pass reports %d CRITICAL in scope the pass before it had reviewed, up from %d in %s, and does not stamp %s. Fix: stop, put the divergence to the operator and resolve it on the record before another pass; CRITICALs in scope added since then belong in the count only, with findings_critical_prior_scope naming the rest.", prior, prevCrit, critFile, convVerdictDivergent)
		}
		if hasCrit && c.Crit > prior {
			a.ScopeGrew++
		}

		if c.Crit <= ConvCriticalExitCeiling && c.Blocking > ConvMajorExitCeiling && hasMajor && c.Major >= prevMajor {
			run++
			if runFrom == "" {
				runFrom = p.File
			}
			if run > a.StallPeak {
				a.StallPeak, a.StallFrom, a.StallAt = run, runFrom, p.File
			}
		} else {
			run, runFrom = 0, ""
		}
		// The next pass may not see a pair counted once as one finding, so the pair is added back.
		prevCrit, critFile, hasCrit = convSum(c.Crit, c.Paired), p.File, true
		prevMajor, hasMajor = c.Major, true
	}
	return a
}

// convSum adds two counts, neither below zero; a sum past the largest number is that number.
func convSum(a, b int64) int64 {
	if a > 1<<63-1-b {
		return 1<<63 - 1
	}
	return a + b
}

// convPriorScope is how many of a pass's CRITICALs stand in text the pass before it reviewed: all of them when
// the pass does not say, or when its bytes are not the ones the merge wrote. Under a write ledger that is not one
// JSON object a line, a pass whose bytes differ keeps what it declares when that is the larger number.
func convPriorScope(p convPass, crit int64) int64 {
	d := convOnlyDigits(ConvBlockField(p.Data, "findings_critical_prior_scope"))
	if d == "" || (p.Att == seal.AttestDiffers && !p.Unsure) {
		return crit
	}
	n, ok := convNumber(d)
	if !ok {
		return 1<<63 - 1
	}
	if p.Att == seal.AttestDiffers && n < crit {
		return crit
	}
	return n
}

// convCapped says whether a pass caps its series: numbered 3 or more, not closing it, and not provisional.
func convCapped(p convPass) bool {
	return convDigits(p.Num) && convNumAtLeast(p.Num, 3) && p.Verdict != convVerdictMet && !p.Prov
}

// convReopens lists the passes the next pass re-opened: the pass closed the series and the next one reviewed
// other bytes. A pass with no artifact sha cannot be compared and is not listed.
func convReopens(passes []convPass) []int {
	var out []int
	for i := 0; i+1 < len(passes); i++ {
		if convReopenPair(passes[i], passes[i+1]) {
			out = append(out, i)
		}
	}
	return out
}

// convReopenPair says whether a closed the series and b, the pass after it, reviewed other bytes.
func convReopenPair(a, b convPass) bool {
	return a.Verdict == convVerdictMet && a.Sha != "" && b.Sha != "" && a.Sha != b.Sha
}

// convCeilingHit says whether a series was released too often: more records than the ceiling, the last pass not
// closing it, and the latest release of a kind no bytes can check.
func convCeilingHit(releases int, ceiling, kind, lastVerdict string) bool {
	return convNumGreater(releases, ceiling) && lastVerdict != convVerdictMet && convUnchecked(kind)
}

// convUnchecked says whether a resolution kind is one no bytes can check.
func convUnchecked(kind string) bool { return kind == "CHANGE_APPROACH" || kind == "RESTART_CYCLE" }
