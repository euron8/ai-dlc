package record

import "ai-dlc/internal/base"

// DecReviewUse says what keeps a timed decision from releasing the resolution record of a review series, whatever the
// transcript shows of its timer: it proceeded marked **Unbound:**, or it releases another record already, one that
// oneRecord counts. "" is nothing. The caller has no such record of its own in that count, so one is too many, and
// counts the other resolution records itself. An error is a file that is there and cannot be read.
func DecReviewUse(w base.World, id string) (string, error) {
	entries, err := DecEntriesRead(w, DecPendingPaths(w))
	if err != nil {
		return "", err
	}
	r := &decRun{w: w, id: id, entries: entries}
	named, err := r.recordsNaming()
	if err != nil {
		return "", err
	}
	return decReviewUsed(entries, id, named), nil
}

// DecPicked is an answer the operator picked on a question menu: its time and its words.
type DecPicked struct{ At, Words string }

// DecReviewAnswered lists the captured answers to the decision that came after the act, the earliest first. It reads the
// answers history alone. An error is a history that is there and cannot be read.
func DecReviewAnswered(w base.World, id, act string) ([]DecPicked, error) {
	answers, err := decHistOptional(w, HistoryAnswersPath(w))
	if err != nil || answers == nil {
		return nil, err
	}
	requests, err := decHistOptional(w, HistoryRequestsPath(w))
	if err != nil {
		return nil, err
	}
	h := decHistsOf(requests, answers)
	return decPickedAfter(append(append([]DecHistEntry(nil), h.Answers...), h.AnswersByBytes...), id, act), nil
}
