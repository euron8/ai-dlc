package round

import "strings"

// Which lines of a file stand in a code fence, as the two finding readers see them. Both functions follow fences
// with mergeReviewFence, the rule of the review reader. MergeAdvFindings holds the same rule in a loop of its own;
// the tests hold MergeAdvFenceLines to it.
//
// The two answers can part on a provenance block, its marker lines included, and after it: the adversarial reader takes
// the block out before it looks for a fence, so none of its lines is fenced and none opens or closes a fence, and
// the review reader knows no block. They part on a last line that opens with a NUL and has no newline too: it is a
// line to the adversarial reader and none to the review reader.
//
// Both functions return one entry per line the reader sees, true for a fence line and for a line inside a fence,
// and the line, from 1, that opened the fence still open at the end of the data, 0 for none. Such a fence holds
// every line after it, but for the lines of a block in the adversarial answer.

// MergeAdvFenceLines is the reading of MergeAdvFindings. False on a line of a provenance block does not say that the
// line counts: the reader takes only keys from a block, never a heading or a finding, and a block that is never
// closed runs to the end of the data. A caller that looks for headings leaves the block's lines out itself.
func MergeAdvFenceLines(data []byte) (fenced []bool, open int) {
	var (
		fence   mergeReviewFence
		inBlock bool
	)
	for i, line := range mergeAdvLines(data) {
		in := false
		switch {
		case strings.Contains(line, mergeAdvBlockOpen):
			inBlock = true
		case strings.Contains(line, mergeAdvBlockClose):
			inBlock = false
		case !inBlock:
			in, open = mergeFenceNext(&fence, line, i+1, open)
		}
		fenced = append(fenced, in)
	}
	return fenced, open
}

// MergeReviewFenceLines is the reading of the review shards. It knows no provenance block.
func MergeReviewFenceLines(data []byte) (fenced []bool, open int) {
	var fence mergeReviewFence
	for i, line := range mergeReviewLines(data) {
		var in bool
		in, open = mergeFenceNext(&fence, line, i+1, open)
		fenced = append(fenced, in)
	}
	return fenced, open
}

// mergeFenceNext takes line nr: whether it is fenced, and the line that opened the fence open after it.
func mergeFenceNext(fence *mergeReviewFence, line string, nr, open int) (bool, int) {
	was := fence.open
	in := fence.Skip(line)
	switch {
	case !fence.open:
		open = 0
	case !was:
		open = nr
	}
	return in, open
}
