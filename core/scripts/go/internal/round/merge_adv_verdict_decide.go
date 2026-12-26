package round

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// The verdict of a pass, computed again from the summed findings; what the shards declare is advice.
const (
	mergeAdvVerdictMet       = "EXIT_CONDITION_MET"
	mergeAdvVerdictNotMet    = "EXIT_CONDITION_NOT_MET"
	mergeAdvVerdictDivergent = "DIVERGENT_HARD_BLOCK"
)

// mergeAdvVerdictOf is the verdict and the MAJORs that block. ok is false when the counts cannot be
// subtracted.
func mergeAdvVerdictOf(sum *mergeAdvLoopSum, repair int64) (verdict, blocking string, ok bool) {
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	blocking, ok = ConvBlockingMajor(n(sum.Major), n(sum.Underived), n(repair))
	b, isNum := convNumber(blocking)
	switch {
	case !ok || !isNum:
		return "", blocking, false
	case sum.Divergent:
		verdict = mergeAdvVerdictDivergent
	case sum.Critical <= ConvCriticalExitCeiling && b <= ConvMajorExitCeiling:
		verdict = mergeAdvVerdictMet
	default:
		verdict = mergeAdvVerdictNotMet
	}
	return verdict, blocking, true
}

// mergeAdvVerdictOwesConfirming: the pass is inside the ceiling only because its repair-introduced findings
// were taken off, so it closes nothing by itself.
func mergeAdvVerdictOwesConfirming(verdict, measure string, sum *mergeAdvLoopSum, repair int64) (owes, ok bool) {
	if verdict != mergeAdvVerdictMet || measure != mergeAdvRepairWords {
		return false, true
	}
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	return ConvProvisionalCounts(ConvMajorExitCeiling, n(sum.Critical), n(sum.Major), n(sum.Underived), n(repair))
}

// mergeAdvVerdictUnconfirmed is the note of such a pass. pred is the name of the pass before when that one
// reads provisional but is not attested, "" otherwise; status is then what its newest row says.
func mergeAdvVerdictUnconfirmed(sum *mergeAdvLoopSum, repair int64, pred, status string) string {
	why := ""
	if pred != "" {
		why = " (" + pred + " reads provisional, but its newest program:" + mergeAdvOutProgram + " row in the write ledger does not record its bytes: " + status + "; so this pass is not its confirming pass)"
	}
	return fmt.Sprintf("NOTE: %d of the %d MAJOR(s) of this pass were written by the repair before it, and without that discount it is over the ceiling of %d%s: repair these MAJORs, then dispatch one full-width pass, which decides the exit", repair, sum.Major, ConvMajorExitCeiling, why)
}

// mergeAdvVerdictPass is an earlier pass file of the series.
type mergeAdvVerdictPass struct {
	Name   string
	Number int64
}

// mergeAdvVerdictEarlier is the passes before pass, the latest first. ok is false for a name whose number
// cannot be read.
func mergeAdvVerdictEarlier(names []string, artifact string, pass int64) (out []mergeAdvVerdictPass, ok bool) {
	open := artifact + mergeAdvDeriveNeedle
	for _, name := range names {
		if len(name) < len(open) || name[:len(open)] != open || ConvSeriesExcluded(name) {
			continue
		}
		key := ConvOrderKey(name)
		if key == "" {
			continue
		}
		n, isNum := convNumber(key)
		if !isNum {
			return nil, false
		}
		if n < pass {
			out = append(out, mergeAdvVerdictPass{name, n})
		}
	}
	slices.SortFunc(out, func(a, b mergeAdvVerdictPass) int {
		return cmp.Or(cmp.Compare(b.Number, a.Number), cmp.Compare(a.Name, b.Name))
	})
	return out, true
}

// mergeAdvVerdictCriticals is how many CRITICAL findings an earlier pass's shards reported: a pair that pass
// counted once was two. there is false for a pass that declares no count.
func mergeAdvVerdictCriticals(data []byte) (n int64, there, ok bool) {
	text := ConvSeverityCount(data, "CRITICAL")
	if text == "" {
		return 0, false, true
	}
	n, ok = convNumber(text)
	if mergeAdvDeriveHeader(data, "shard_tool_use_ids") != "" {
		if paired := mergeAdvDeriveHeader(data, "findings_critical_paired"); convDigits(paired) {
			more, isNum := convNumber(paired)
			ok = ok && isNum && more <= math.MaxInt64-n
			n += more
		}
	}
	return n, true, ok
}

// mergeAdvVerdictDivergence says which count grew: this pass's criticals in the scope of the pass before are
// more than that pass had. "" for no divergence.
func mergeAdvVerdictDivergence(prior int64, name string, before int64) string {
	if prior <= before {
		return ""
	}
	return fmt.Sprintf("summed findings_critical_prior_scope %d > %s findings_critical %d", prior, name, before)
}

// mergeAdvVerdictShardDeclared is the same line for a divergence a shard declares.
const mergeAdvVerdictShardDeclared = "shard-declared"

// mergeAdvVerdictStored is the repair-introduced counts a pass on disk carries. ok is false when either is no
// number.
func mergeAdvVerdictStored(pass []byte) (introduced, unjoined int, keys []string, ok bool) {
	r, u := mergeAdvDeriveHeader(pass, "findings_major_repair_introduced"), mergeAdvDeriveHeader(pass, "findings_major_unjoined")
	if !convDigits(r) || !convDigits(u) {
		return 0, 0, nil, false
	}
	introduced, err := strconv.Atoi(r)
	unjoined, err2 := strconv.Atoi(u)
	return introduced, unjoined, base.FieldsBlank(mergeAdvDeriveHeader(pass, "repair_introduced_keys")), err == nil && err2 == nil
}

// mergeAdvVerdictStands is the note of a derivation the snapshots are gone for: the counts on disk stand when
// the merge's own row records the file's bytes.
func mergeAdvVerdictStands(out, status string, introduced int, why string) string {
	if status != seal.AttestAttested {
		return "NOTE: " + out + " is not attested (its newest program:" + mergeAdvOutProgram + " row in the write ledger does not record its bytes: " + status + "), so its stored repair-introduced counts do not stand"
	}
	if n := len(why); n > 0 && why[n-1] == ';' {
		why = why[:n-1]
	}
	return fmt.Sprintf("NOTE: %s stands as stored (findings_major_repair_introduced: %d): %s; arm R reports PENDING", out, introduced, why)
}
