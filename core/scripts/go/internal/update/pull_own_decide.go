package update

// pullOwnFacts is what was seen of an override that this pull resolved ahead of the snapshot and that is changed now. How is
// the merge that takes the resolution out of the file; Without is what it leaves.
type pullOwnFacts struct {
	Row      OvrRow
	Snap     pullStatusRow
	How      pullMergeHow
	Without  string
	Restored bool // git wrote HEAD's version again after the resolution
}

// pullOwnAsked says that the facts of the merge are needed.
func pullOwnAsked(r OvrRow, s pullStatusRow) bool {
	return s.XY != "??" && r.Head != "-" && r.Resolved != "-" && r.Ours != "?" && s.Work != "-"
}

// pullOwnState says whose the change is. state "" is a file the resolution is not in. work is the operator's side, a blob,
// "" where the snapshot's own row stands.
func pullOwnState(f pullOwnFacts) (state, work string) {
	if !pullOwnAsked(f.Row, f.Snap) {
		if f.Snap.XY != "??" && f.Row.Head != "-" && f.Row.State == OvrRetired && f.Snap.Work == "-" {
			return pullTaken, ""
		}
		return pullLeft, ""
	}
	switch {
	case f.How == pullMergeClean && f.Without == f.Snap.Work:
		return "", ""
	case f.How == pullMergeClean:
		return pullTaken, f.Without
	case f.How == pullMergeConflict && f.Row.State == OvrMerged && !f.Restored:
		return pullTaken, f.Row.Ours
	}
	return pullLeft, ""
}
