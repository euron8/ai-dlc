package update

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// applyTold is what the tree shows of an update that no record vouches for.
type applyTold struct {
	Left   []pullNotIn // files that are not as the update leaves them
	Modes  []pullNotIn // whose mode alone is not the release's
	Both   []string    // files that both sides changed: whether they were merged cannot be told
	Marked []string    // the ones of those that hold the marks of a merge
	Unsaid []string    // files of the release that the update cannot place
	Made   []string    // files made from a template that the release changes
}

// applyTell looks at each file that the release changes, by the checks of the finish that need no mark of a pull: what is to be written, to be
// taken away, missing, or in another mode, and the Go tree. It writes nothing. A list of skills to be refiled and settings to be merged are
// not looked at: the finish that set the stamp did.
func applyTell(w base.World, r ApplyRequest) (out applyTold, err error) {
	a, err := applyOpen(w, r)
	if err != nil {
		return out, err
	}
	files, err := applyRelease(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return out, err
	}
	said := map[string]bool{}
	left := func(path, why string) {
		if !said[path] {
			said[path] = true
			out.Left = append(out.Left, pullNotIn{path, why})
		}
	}
	if err := a.goTreeLeft(left); err != nil {
		return out, err
	}
	missing, err := a.missing(files)
	if err != nil {
		return out, err
	}
	for _, f := range missing { // an apply takes such a file for one that the project gave up, and writes none
		left(f.Project, "the release has this core file and the project does not. "+a.restore(f))
	}
	changed, err := a.finishFiles(files)
	if err != nil {
		return out, err
	}
	still, err := a.standing(files, changed)
	if err != nil {
		return out, err
	}
	for _, s := range still {
		left(s.Path, s.Why)
	}
	for _, f := range changed {
		switch applyActOf(f.Core, f.Bucket) {
		case applyActWrite, applyActTokens:
			if text, there, err := a.refs.Proj.Read(f.Project); err != nil {
				return out, err
			} else if there && projBlobID(text) == f.Theirs.Blob {
				continue // its mode alone, below
			}
			left(f.Project, "it is still as it was before the update, or not in the release's mode ("+f.Bucket+"). "+a.restore(f))
		case applyActUnplaced, applyActUnknown:
			out.Unsaid = append(out.Unsaid, f.Core)
		case applyActMerge:
			if said[f.Project] {
				break
			}
			text, there, err := a.refs.Proj.Read(f.Project)
			if err != nil {
				return out, err
			}
			if there && bytes.Contains(text, []byte("<<<<<<< ")) && bytes.Contains(text, []byte("\n>>>>>>> ")) {
				out.Marked = append(out.Marked, f.Project)
			} else {
				out.Both = append(out.Both, f.Project)
			}
		}
	}
	modes, err := a.modes(files)
	if err != nil {
		return out, err
	}
	for _, f := range modes {
		if !said[f.Project] {
			out.Modes = append(out.Modes, pullNotIn{f.Project, applyModeStep(f)})
		}
	}
	var facts applyFacts
	if err := a.templateFacts(&facts); err != nil {
		return out, err
	}
	changes, err := a.refs.Dist.Changes(a.refs.Base, a.refs.Theirs)
	if err != nil {
		return out, err
	}
	for _, place := range slices.Sorted(maps.Keys(facts.Made)) {
		if slices.ContainsFunc(changes, func(c DistChange) bool { return c.Path == facts.Made[place] }) {
			out.Made = append(out.Made, place)
		}
	}
	return out, nil
}

// goTreeLeft tells left of a Go tree that is not, whole, the release's.
func (a *applyPull) goTreeLeft(left func(path, why string)) error {
	tree, why, err := a.goTreeOwed()
	if err == nil && tree != "" {
		if len(why) > 0 {
			tree += ". " + applyGoMend(why, applyGoPut(a.refs.Dist.real, a.refs.Theirs, applyGoTreeRel), applyGoTreeRel)
		}
		left(applyGoTreeRel, "it is not, whole, the release's: "+tree)
	}
	return err
}

// ApplyStanding is each file that the release takes away and that still stands in the project with no answer that keeps it, and the Go tree
// where it is not, whole, the release's: neither rests on the release the project came from.
func ApplyStanding(w base.World, r ApplyRequest) ([]pullNotIn, error) {
	a, err := applyOpen(w, r)
	if err != nil {
		return nil, err
	}
	files, err := applyRelease(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return nil, err
	}
	changed, err := a.finishFiles(files)
	if err != nil {
		return nil, err
	}
	out, err := a.standing(files, changed)
	if err != nil {
		return nil, err
	}
	err = a.goTreeLeft(func(path, why string) { out = append(out, pullNotIn{path, why}) })
	return out, err
}

// standing goes by the classifier's words: a file that the release gives up and leaves to the project, or a directory in its place, is none.
func (a *applyPull) standing(files map[string]DistFile, changed []applyFile) (out []pullNotIn, err error) {
	var gone []applyMarkerOpen
	for _, f := range changed {
		if applyActOf(f.Core, f.Bucket) != applyActGoTree && (f.Bucket == ClassifyUpstreamDeleted || f.Bucket == ClassifyUpstreamDeletedMine || f.Bucket == ClassifyOrphanedRelocated) {
			gone = append(gone, applyMarkerOpen{Word: applyOpenDeletion, Path: f.Project})
		}
	}
	goes, stays, err := a.answered(files)
	if err != nil {
		return nil, err
	}
	stand, err := a.dropped(gone)
	if err != nil {
		return nil, err
	}
	for _, d := range stand {
		why := "the release takes this file away, and it still stands. "
		if was, told := goes[d.Path]; told {
			d, why = was, "the operator answered that this file goes, and it still stands. "
		} else if stays[d.Path] {
			continue
		}
		if keep, err := a.answers.keeps(d.Ask); err != nil {
			return nil, err
		} else if keep {
			continue
		}
		unsaved, err := a.unsaved(d.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, pullNotIn{d.Path, why + applyAway(d.Path, unsaved) +
			"; or, to keep it, record an answer that opens with `Keep` to the question " + d.Ask.Digest})
	}
	owed, err := a.undeleted(files) // an old copy that the classifier has another word for
	if err != nil {
		return nil, err
	}
	for _, d := range owed {
		if slices.ContainsFunc(out, func(n pullNotIn) bool { return n.Path == d.Path }) {
			continue
		}
		unsaved, err := a.unsaved(d.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, pullNotIn{d.Path, "the operator answered that this file goes, and it still stands. " + applyAway(d.Path, unsaved) +
			"; or, to keep it, record an answer that opens with `Keep` to the question " + d.Ask.Digest})
	}
	return out, nil
}

// applyReleasePlaces is every place in the project where the release changes a core file, the names that one had before among them, and the
// Go tree. Only the two releases are read, so nothing in the project is judged to be the update's.
func applyReleasePlaces(w base.World, r ApplyRequest) (map[string]bool, error) {
	a, err := applyOpen(w, r)
	if err != nil {
		return nil, err
	}
	changes, err := a.refs.Dist.Changes(a.refs.Base, a.refs.Theirs, "core")
	if err != nil {
		return nil, err
	}
	own := map[string]bool{}
	for _, c := range changes {
		if to, ok := base.MapToInstalled(c.Path); ok {
			own[to] = true
		}
	}
	for _, ref := range []string{a.refs.Base, a.refs.Theirs} {
		tree, err := applyGoWant(a.refs.Dist, ref)
		if err != nil {
			return nil, err
		}
		for name := range tree {
			own[applyGoTreeRel+"/"+strings.TrimPrefix(name, "/")] = true
		}
	}
	return own, nil
}
