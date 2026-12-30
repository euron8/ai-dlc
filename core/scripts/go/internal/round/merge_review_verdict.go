package round

import (
	"errors"

	"ai-dlc/internal/base"
)

// MergeReadVerdict reads the verdict of one review file, serial or merged, the way Check 1 reads it, and holds
// it to the gate's verdict set. gate is code-review or qa. It applies no other rule and writes nothing.
//
// Exit 0: Values["verdict"], and the line `VERDICT: <path> verdict=<v>`. Exit 1: the file carries no verdict,
// two different ones or one the gate does not have. Exit 2: the file or a rule it is read by could not be read.
func MergeReadVerdict(w base.World, path, gate string) base.Result {
	refused := func(r *mergeReviewRefusal) base.Result {
		mergeSay(w.Stdout, "%s", r.Line())
		return base.Result{Exit: r.Exit, Values: map[string]string{"owners": r.Owner}}
	}
	irregular := mergeReviewNoFile(path)
	if path == "" {
		return refused(irregular)
	}
	physical, err := mergePhysical(w, path)
	is := false
	if err == nil {
		is, err = mergeAdvPlaceIsFile(w, physical)
	}
	if err != nil && !mergePathGone(err) {
		return refused(mergeReviewClosedFile(path))
	}
	if !is {
		return refused(irregular)
	}
	l, r := mergeReviewLoadVerdict(w, gate, "serial")
	if r != nil {
		return refused(r)
	}
	data, err := w.FS.ReadFile(physical)
	if err != nil {
		return refused(mergeReviewClosedFile(path))
	}
	verdict, r := mergeReviewVerdictOf(l, data, path)
	if r != nil {
		return refused(r)
	}
	mergeSay(w.Stdout, "%s", mergeReviewVerdictText(path, verdict))
	return base.Result{Values: map[string]string{"verdict": verdict}}
}

// MergeVerdictRulesOf reads the rules of a gate, code-review or qa, for a caller that reads several files. An error
// is of a rule that is not there or could not be read.
func MergeVerdictRulesOf(w base.World, gate string) (MergeVerdictRules, error) {
	l, r := mergeReviewLoadVerdict(w, gate, "lead")
	if r != nil {
		return MergeVerdictRules{}, errors.New(r.Reason)
	}
	return MergeVerdictRules{l}, nil
}
