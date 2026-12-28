package update

import "ai-dlc/internal/base"

// The verbs of this unit.
const (
	ClassifyVerb         = "classify"
	ClassifyBlockersVerb = "blockers"
	ClassifyRegisterVerb = "drift register"
	ClassifyDiffVerb     = "differential derivation"
)

// ClassifyOpen resolves both refs and opens the project. Every later answer is about that project, wherever the
// program was started, and every command it prints names the releases by a path that holds from anywhere.
func ClassifyOpen(w base.World, dist, from, theirs, consumer string) (ClassifyRefs, error) {
	return classifyOpen(w, nil, dist, from, theirs, consumer)
}

// classifyOpen is ClassifyOpen for a command that may have a reader of dist open already.
func classifyOpen(w base.World, had *Dist, dist, from, theirs, consumer string) (ClassifyRefs, error) {
	if dist != "" {
		at, err := base.PhysicalPath(w.FS, w.Cwd, dist)
		if err != nil {
			return ClassifyRefs{}, err
		}
		dist = at
	}
	d := distShared(w, had, dist)
	r := ClassifyRefs{Dist: d}
	var err error
	if r.Base, err = d.Commit(from); err != nil {
		return ClassifyRefs{}, err
	}
	if r.Theirs, err = d.Commit(theirs); err != nil {
		return ClassifyRefs{}, err
	}
	if r.Proj, err = ProjOpen(w, consumer); err != nil {
		return ClassifyRefs{}, err
	}
	return r, nil
}
