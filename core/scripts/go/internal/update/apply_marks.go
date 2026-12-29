package update

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// unsettled is each file that this pull had merged and that holds the marks of a conflict: the overrides whose merge left
// some, and more. Nothing else looks: a stamp refuses marks, and they can come back after it.
func (a *applyPull) unsettled(more []string) (out []pullNotIn, err error) {
	rows, err := KeyLedgerRead(a.refs.Proj)
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, r := range rows {
		if r.Family == keyConflictHunk {
			paths[r.Path] = true
		}
	}
	for _, p := range more {
		paths[p] = true
	}
	for _, p := range slices.Sorted(maps.Keys(paths)) {
		info, there, err := a.refs.Proj.Lstat(p)
		if err != nil {
			return nil, err
		}
		if !there || !info.IsRegular {
			continue
		}
		text, _, err := a.refs.Proj.Read(p)
		if err != nil {
			return nil, err
		}
		was, err := a.committed(p)
		if err != nil {
			return nil, err
		}
		if at := applyMarkLines(text, was); len(at) > 0 {
			out = append(out, pullNotIn{p, fmt.Sprintf("line(s) %s hold the marks of a conflict that is not settled. Take one side or join the two, and take the marks out",
				strings.Trim(fmt.Sprint(at), "[]"))})
		}
	}
	return out, nil
}

// committed is the last commit's text of a file, none where it holds none.
func (a *applyPull) committed(rel string) ([]byte, error) {
	if a.noCommit() {
		return nil, nil
	}
	blob, there, err := a.refs.Proj.Head(rel)
	if err != nil || !there {
		return nil, err
	}
	return ovrBlob(a.refs.Proj, blob)
}

// applyMerges is the files among changed that both sides changed, by their place in the project.
func applyMerges(changed []applyFile) (out []string) {
	for _, f := range changed {
		if applyActOf(f.Core, f.Bucket) == applyActMerge {
			out = append(out, f.Project)
		}
	}
	return out
}

// marksLeft is a row for each of those that holds the stamp.
func (a *applyPull) marksLeft(marker applyMarker, again string) (rows []ApplyRow, err error) {
	var more []string
	for _, f := range slices.Concat(marker.Classify.Files, marker.Template.Files, marker.Filled.Files) {
		more = append(more, f.Path)
	}
	left, err := a.unsettled(more)
	for _, l := range left {
		rows = append(rows, applyRowOf(ApplyWorklist, "finish-conflict-marks", l.Path, "%s. %s", l.Why, again))
	}
	return rows, err
}
