package round

import (
	"ai-dlc/internal/base"
)

// MergeAdvCheckHeader checks one shard's header and findings by the merge's own rules, on the bytes given;
// path is only the name the refusal carries. Exit 0 and nothing printed when they pass; 1 with the refusal
// printed and in Values["refused"]; 2 for an axis that is none, no path, or data nil (the file could not be
// read; an empty file is data that is empty and not nil).
func MergeAdvCheckHeader(w base.World, path string, data []byte, axis string) base.Result {
	if axis != MergeAdvAxisConvergence && axis != MergeAdvAxisElicitation {
		return mergeNo(w, "REFUSED: --axis takes convergence or elicitation (got %s)", axis)
	}
	if path == "" || data == nil {
		return mergeNo(w, "%s", mergeAdvHdrUnreadable(path))
	}
	refusal := mergeAdvHdrZero(data, path)
	if refusal == "" {
		refusal = mergeAdvHdrCheck(mergeAdvHdrParse(data, "stories", ""), data, path, axis)
	}
	if refusal != "" {
		mergeSay(w.Stdout, "REFUSED: %s", refusal)
		return base.Result{Exit: 1, Values: map[string]string{"refused": refusal}}
	}
	return base.Result{}
}
