package update

import "ai-dlc/internal/base"

// ClassifyBlockers gathers the rows that stop the pull. After a write the installed core is asked whether it is
// theirs, while the layers are still judged on the change the pull made.
func ClassifyBlockers(w base.World, r ClassifyRefs, in ClassifyBlockersInput) ClassifyAnswer[ClassifyBlocker] {
	if in.Layers == nil {
		a := ClassifyLayers(w, r)
		in.Layers = &a
	}
	after := r
	if in.AfterWrite {
		after.Base = r.Theirs
	}
	if in.Core == nil {
		a := ClassifyCoreDrift(w, after, nil)
		in.Core = &a
	}
	a := classifyBlockersOf(*in.Layers, *in.Core, in.AfterWrite, r.Base == r.Theirs)
	for i := range a.Refusals {
		asked := r
		if a.Refusals[i].Detector == "core-drift" { // the pull's base would call what the pull wrote an edit
			asked = after
		}
		a.Refusals[i].Next = classifyNext(a.Refusals[i].Detector, asked)
	}
	return a
}
