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
	both   []applyFile // those, for holds
	Kept   []string    // files that the release takes away and the project changed, which stay
	Owed   []pullNotIn // settings and a list of skills that the finish left as the release wants them, and that are not so
	Marked []string    // the ones of those that hold the marks of a merge
	Unsaid []string    // files of the release that the update cannot place
	Made   []string    // files made from a template that the release changes
	Copies []applyTakenCopy
}

// applyTakenCopy is a file the project changed at a place where the release has it no more. Changed says that the release
// changed its core file in this update, its text or its mode.
type applyTakenCopy struct {
	Path    string
	Changed bool
}

// applyTell looks at each file that the release changes, by the checks of the finish that need no mark of a pull: what is to be written, to be
// taken away, missing, or in another mode, and the Go tree. It writes nothing. Settings to be merged and skills to be refiled hold nothing: a
// person can have kept them so, and the mark that said it is gone.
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
	if out.Made, err = a.madeChanged(); err != nil {
		return out, err
	}
	marks, err := a.unsettled(append(applyMerges(changed), out.Made...))
	if err != nil {
		return out, err
	}
	for _, m := range marks {
		left(m.Path, m.Why)
	}
	was, err := applyRelease(a.refs.Dist, a.refs.Base)
	if err != nil {
		return out, err
	}
	for _, f := range changed {
		// Every kept copy, before any other answer about its path: the delivery names those that no commit holds.
		if f.Bucket == ClassifyUpstreamDeletedMine || f.Bucket == ClassifyOrphanedMine {
			respelled := false
			if f.Bucket == ClassifyUpstreamDeletedMine { // the release's file under the new spelling of this name is no kept copy
				if respelled, err = a.shippedAs(applyShips(files), f.Project); err != nil {
					return out, err
				}
			}
			if !respelled {
				out.Copies = append(out.Copies, applyTakenCopy{f.Project, f.Theirs.Blob != "" && applyReleaseSide(was, f.Core) != f.Theirs})
			}
		}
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
			if there && f.Theirs.Blob == "" {
				if one, err := a.shippedAs(applyShips(files), f.Project); err != nil {
					return out, err
				} else if !one { // else it is the release's file under the new spelling of this name
					out.Kept = append(out.Kept, f.Project)
				}
			} else if there && bytes.Contains(text, []byte("<<<<<<< ")) && bytes.Contains(text, []byte("\n>>>>>>> ")) {
				out.Marked = append(out.Marked, f.Project)
			} else {
				out.Both = append(out.Both, f.Project)
				out.both = append(out.both, f)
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
	out.Owed = a.owed()
	return out, nil
}

// holds says whether the project's copy of a file that both sides changed has all that the release changed in it: a merge would change nothing.
func (t applyTold) holds(w base.World, r ApplyRequest, rel string) (bool, error) {
	at := slices.IndexFunc(t.both, func(f applyFile) bool { return f.Project == rel })
	if at < 0 {
		return false, nil
	}
	a, err := applyOpen(w, r)
	if err != nil {
		return false, err
	}
	x := t.both[at]
	ours, there, err := a.refs.Proj.Read(rel)
	if err != nil || !there {
		return false, err
	}
	was, _, err := a.refs.Dist.Show(a.refs.Base, x.Core)
	if err != nil {
		return false, err
	}
	theirs, _, err := a.refs.Dist.Show(a.refs.Theirs, x.Core)
	if err != nil {
		return false, err
	}
	if classifyNoText(ours, was, theirs) { // git merges no such file
		return bytes.Equal(ours, theirs), nil
	}
	merged, conflict, err := OvrMergeText(a.refs.Proj, ours, was, theirs, [3]string{})
	if err != nil || !conflict && bytes.Equal(merged, ours) {
		return err == nil, err
	}
	// The release may have changed only what setup's values write over.
	if x.Sited = slices.Contains(ClassifySited(), x.Core); !x.Sited {
		return false, nil
	}
	files, err := applyRelease(a.refs.Dist, a.refs.Base)
	if err != nil {
		return false, err
	}
	x.Base = applyReleaseSide(files, x.Core)
	if x.Ours, err = applyProjectSide(a.refs.Proj, rel); err != nil {
		return false, err
	}
	err = a.mergeFacts(&x)
	return x.Site == applySiteSame, err
}

// owed is what the finish asks of the settings and of the list of skills. What cannot be told is said, and holds nothing either.
func (a *applyPull) owed() (out []pullNotIn) {
	switch is, err := applySettingsOwed(a.refs); {
	case err != nil:
		out = append(out, pullNotIn{settingsPath, "whether the release's settings are all in it could not be told: " + applyOneLine(err.Error())})
	case is:
		out = append(out, pullNotIn{settingsPath, "the release's settings are not all in it. If you did not leave them out on purpose, run `" +
			NextStep(SettingsMergeVerb, "--base", a.refs.Base, "--theirs", a.refs.Theirs) + "` and then " + pullDeliverAgain(pullPair{from: a.refs.Base, theirs: a.refs.Theirs}, a.req.Whole)})
	}
	rel, _ := base.MapToInstalled(applySkillSchema)
	switch skills, err := a.refileOwed(); {
	case err != nil:
		out = append(out, pullNotIn{rel, "whether the project added skills to it could not be told: " + applyOneLine(err.Error())})
	case len(skills) > 0:
		out = append(out, pullNotIn{rel, "skills the project added to this file of the release are not in " + applySkillsRel + ", where they belong: " + strings.Join(skills, " ")})
	}
	return out
}

// madeChanged is the files of the project made from a template that the release changes.
func (a *applyPull) madeChanged() (out []string, err error) {
	var facts applyFacts
	if err := a.templateFacts(&facts); err != nil {
		return nil, err
	}
	changes, err := a.refs.Dist.Changes(a.refs.Base, a.refs.Theirs)
	if err != nil {
		return nil, err
	}
	for _, place := range slices.Sorted(maps.Keys(facts.Made)) {
		if slices.ContainsFunc(changes, func(c DistChange) bool { return c.Path == facts.Made[place] }) {
			out = append(out, place)
		}
	}
	return out, nil
}

// goTreeLeft tells left of a Go tree that is not, whole, the release's.
func (a *applyPull) goTreeLeft(left func(path, why string)) error {
	tree, why, err := a.goTreeOwed()
	if err == nil && tree != "" {
		left(applyGoTreeRel, "it is not, whole, the release's: "+a.goTreeWay(tree, why))
	}
	return err
}

// goTreeWay is goTreeOwed's answer with what a person does where no apply puts the tree in place.
func (a *applyPull) goTreeWay(tree string, why map[string]string) string {
	if len(why) == 0 {
		return tree + ". Look that nothing of yours is in there, and take it away"
	}
	return tree + ". " + applyGoMend(why, applyGoPut(a.refs.Dist.real, a.refs.Theirs, applyGoTreeRel), applyGoTreeRel)
}

// ApplyStanding is each file that the release takes away and that still stands in the project as the engine's own copy, and the Go tree
// where it is not, whole, the release's, and each merged file that holds the marks of a conflict: none rests on the release the project came from.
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
	made, err := a.madeChanged()
	if err != nil {
		return nil, err
	}
	marks, err := a.unsettled(append(applyMerges(changed), made...))
	if err != nil {
		return nil, err
	}
	out = append(out, marks...)
	err = a.goTreeLeft(func(path, why string) { out = append(out, pullNotIn{path, why}) })
	return out, err
}

// standing goes by the classifier's words. A file that the project changed is none, for an update keeps it; so is one that this update kept, by its decisions, and a directory in its place.
func (a *applyPull) standing(files map[string]DistFile, changed []applyFile) (out []pullNotIn, err error) {
	var gone []applyMarkerOpen
	for _, f := range changed {
		if applyActOf(f.Core, f.Bucket) != applyActGoTree && (f.Bucket == ClassifyUpstreamDeleted || f.Bucket == ClassifyOrphanedRelocated) {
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
	record, _, err := a.refs.Proj.Read(KeyDecisionsRel)
	if err != nil {
		return nil, err
	}
	left := applyKeptDigests(record)
	for _, d := range stand {
		why := "the release takes this file away, and it still stands. "
		if was, told := goes[d.Path]; told {
			d, why = was, "the operator answered that this file goes, and it still stands. "
		} else if stays[d.Path] != "" {
			continue
		}
		if keep, err := a.answers.keeps(d.Ask); err != nil {
			return nil, err
		} else if keep {
			continue
		}
		if digest, err := a.keptDigest(applyDropFamily, d.Path); err != nil {
			return nil, err
		} else if left[digest] {
			continue
		}
		unsaved, err := a.unsaved(d.Path)
		if err != nil {
			return nil, err
		}
		out = append(out, pullNotIn{d.Path, why + applyAway(d.Path, unsaved)})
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
