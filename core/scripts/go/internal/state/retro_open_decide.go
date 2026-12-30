package state

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// Opening the retro: what holds it back, and where the merged pull request ended on the sprint branch.

// retroHold sorts the paths the trunk would write into the ones that hold the retro back. onDisk are the ones
// HEAD does not hold while something stands there; dirty are the ones with a tracked change, less those under
// skip, which are committed first ("" for none).
func retroHold(changed []string, inHead, there, tracked map[string]bool, skip ...string) (onDisk, dirty []string) {
	sorted := append([]string(nil), changed...)
	sort.Strings(sorted)
	for i, p := range sorted {
		switch {
		case i > 0 && p == sorted[i-1]:
		case !inHead[p] && there[p]:
			onDisk = append(onDisk, p)
		case tracked[p] && !retroBelow(p, skip...):
			dirty = append(dirty, p)
		}
	}
	return onDisk, dirty
}

// retroBelow says whether a path opens with one of the places, "" for none.
func retroBelow(p string, places ...string) bool {
	for _, at := range places {
		if at != "" && strings.HasPrefix(p, at) {
			return true
		}
	}
	return false
}

// retroChanged is the places that hold at least one of the paths.
func retroChanged(places, paths []string) (out []string) {
	for _, at := range places {
		for _, p := range paths {
			if retroBelow(p, at) {
				out = append(out, at)
				break
			}
		}
	}
	return out
}

// retroMerged is a merged pull request: its number, its head and the commit it became on the trunk.
type retroMerged struct{ pr, head, merge string }

var retroMergedRe = regexp.MustCompile(`^([0-9]+) ([0-9a-f]{40}) ([0-9a-f]{40})$`)

func retroMergedOf(line string) (retroMerged, bool) {
	m := retroMergedRe.FindStringSubmatch(line)
	if m == nil {
		return retroMerged{}, false
	}
	return retroMerged{m[1], m[2], m[3]}, true
}

type retroRecordState int

const (
	retroRecordNone   retroRecordState = iota // no record, or an empty one
	retroRecordGood                           // one well-formed line
	retroRecordLonger                         // a well-formed first line with more below it
	retroRecordBad
)

// retroRecordRead reads the record of the sprint's merge. A first line with more below it is never used: lines
// were added after the record was made.
func retroRecordRead(text string) (m retroMerged, state retroRecordState, lines int) {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return m, retroRecordNone, 0
	}
	all := strings.Split(text, "\n")
	m, ok := retroMergedOf(all[0])
	switch {
	case !ok:
		return m, retroRecordBad, len(all)
	case len(all) > 1:
		return m, retroRecordLonger, len(all)
	}
	return m, retroRecordGood, 1
}

// retroForkOf is the newest commit of the sprint's own line that the trunk holds; "" for none.
func retroForkOf(chain []string, trunk map[string]bool) string {
	for _, c := range chain {
		if trunk[c] {
			return c
		}
	}
	return ""
}

// retroSameTree finds the newest sprint commit whose content is a trunk commit's. rows are "tree commit",
// newest first.
func retroSameTree(rows, trunkTrees []string) string {
	have := map[string]bool{}
	for _, t := range trunkTrees {
		have[t] = true
	}
	for _, r := range rows {
		if tree, commit, ok := strings.Cut(r, " "); ok && have[tree] {
			return commit
		}
	}
	return ""
}

// retroGhPick finds, in the merged pull requests GitHub lists for the branch, the one that became the fork
// point. others are the rest: none of them may come after it.
func retroGhPick(text, branch, fork string) (pick retroMerged, others []retroMerged, why string) {
	n := 0
	for _, l := range retroLines(text) {
		m, ok := retroMergedOf(l)
		switch {
		case !ok:
			return pick, nil, "gh printed a row that is not: PR number, head sha, merge sha"
		case m.merge == fork:
			pick = m
			n++
		default:
			others = append(others, m)
		}
	}
	switch {
	case n == 0 && len(others) == 0:
		return pick, nil, "gh lists no merged PR from " + branch
	case n != 1:
		return pick, nil, "not exactly one merged PR from " + branch + " has merge commit " + fork
	}
	return pick, others, ""
}

// retroRecordLongerWhy names the rewrite of a record that has lines below its first.
func retroRecordLongerWhy(m retroMerged, lines int, branch, retroBranch, n string) string {
	return fmt.Sprintf("the record has %d lines and its line 1 is a well-formed record; check out %s, delete %s, commit any correction prose (the lines after line 1) as %s, run `%s` to rewrite the record to that one line, and re-run the block",
		lines, branch, retroBranch, retroStateRel(retroImpl, "s"+n, "sprint-pr-merge-correction"+".md"), base.Command(DeployRecordMergeVerb, n, m.pr, m.head, m.merge))
}
