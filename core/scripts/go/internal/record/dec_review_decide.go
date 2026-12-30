package record

import (
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The release of a review series' resolution record: DecReleaseReview <kind> <pass file>.
const DecReleaseReview = "RESOLUTION"

var (
	decReviewKindRe = regexp.MustCompile(`^[A-Z]+(_[A-Z]+)+$`)
	decReviewPassRe = regexp.MustCompile(`^[^[:cntrl:]]+-adversarial-p[0-9]+\.md$`)
)

// decBindReview is what the block of a review stop must carry: the kind on its (Recommended) line, and the pass's file
// name anywhere in its message. Whether the kind is one, and may be used, is the series' own rule to say.
func decBindReview(targets []string) (b decBound) {
	const takes = DecReleaseReview + " takes <KIND> <pass file>: the kind the block's (Recommended) line opens with, and the pass being resolved, <artifact>-adversarial-p<M>.md"
	if len(targets) != 2 || !decReviewKindRe.MatchString(targets[0]) {
		return decBound{Usage: takes}
	}
	pass := targets[1][strings.LastIndexByte(targets[1], '/')+1:]
	if !decReviewPassRe.MatchString(pass) {
		return decBound{Usage: takes}
	}
	return decBound{Lits: []string{targets[0]}, Plain: pass}
}

// decReviewUsed is DecReviewUse's answer: named is the records that name the decision.
func decReviewUsed(entries []DecEntry, id string, named []string) string {
	for _, e := range entries {
		if e.ID == id && e.Unbound != "" {
			return "it proceeded with --release NONE, and its entry is marked **Unbound:**, so it releases no record"
		}
	}
	if len(named) > 0 {
		return "it releases another record already (" + strings.Join(named, "; ") + "), and one decision releases one record"
	}
	return ""
}

// decPickedAfter is the answers that name the decision and came after the act, the earliest first. Times are compared to
// the second.
func decPickedAfter(answers []DecHistEntry, id, act string) []DecPicked {
	var out []DecPicked
	for _, e := range answers {
		at := decCut(decFirstWord(e.Heading), 19)
		if at > decCut(act, 19) && decAnswers(e, id, true) {
			out = append(out, DecPicked{At: at + "Z", Words: strings.Join(decOwn(e), "\n")})
		}
	}
	slices.SortStableFunc(out, func(a, b DecPicked) int { return strings.Compare(a.At, b.At) })
	return out
}
