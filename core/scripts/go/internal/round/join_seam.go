package round

import "errors"

// joinRepairField gives the convergence rule's test of one repair field: whether any line of a repair record
// carries the label. The rule is unit D2's ConvRepairField. It is not in this package yet, so the question has no
// answer: a join, and the check of a part, stop on the error and pass nothing. Once it is here the one line is
//
//	var joinRepairField = func() (joinHasField, error) { return ConvRepairField, nil }
var joinRepairField = joinRepairFieldNone

// joinHasField says whether any line of text carries the label.
type joinHasField = func(label string, text []byte) bool

func joinRepairFieldNone() (joinHasField, error) {
	return nil, errors.New("the repair-field reading of the convergence rule (unit D2, ConvRepairField) is not built; no part can be passed without it")
}
