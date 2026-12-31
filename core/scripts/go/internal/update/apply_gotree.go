package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// applyGoDone is what a step on the project's Go tree did. It is valid beside an error.
type applyGoDone struct {
	Paths []string   // the tree's files that are not what they were, those that are gone included, from the project's root
	Rows  []ApplyRow // a refusal, its remedy whole; none when the pull may go on
	Wrote bool       // something was written, renamed or removed, or may have been
}

// applyGoReleases is the releases the project's Go tree may equal, whole: the two it is stamped with and theirs,
// theirs last.
func applyGoReleases(d *Dist, stamp Stamp, theirs string) ([]applyGoRelease, error) {
	tool, err := stamp.Machinery()
	if err != nil {
		return nil, err
	}
	if stamp.Commit.Value == "" {
		return nil, errors.New("the stamp names no commit")
	}
	var all []applyGoRelease
	for _, r := range []struct{ name, ref string }{
		{"the release its update tool is at", tool},
		{"the release its rulebook is at", stamp.Commit.Value},
		{"the incoming release", theirs},
	} {
		want, err := applyGoWant(d, r.ref)
		if err != nil {
			return nil, err
		}
		all = append(all, applyGoRelease{name: r.name + ", " + base.ShownName(r.ref), want: want, put: applyGoPut(d.real, r.ref, applyGoTreeRel)})
	}
	return all, nil
}

func applyGoWant(d *Dist, ref string) (map[string]incomingFile, error) {
	files, err := d.Files(ref)
	return incomingWant(files), err
}

// applyGoRead is every file at one of the three places. A place that is no directory, or that a link leads out of
// the project to, is an error.
func applyGoRead(p Proj, rel string) (have map[string]incomingFile, present bool, err error) {
	for i := range rel {
		if rel[i] != '/' {
			continue
		}
		info, there, err := p.Lstat(rel[:i])
		if err != nil {
			return nil, false, err
		}
		if !there || !info.IsLink {
			continue
		}
		real, err := base.PhysicalPath(p.w.FS, p.root, rel[:i])
		if err != nil {
			return nil, false, err
		}
		if !strings.HasPrefix(real, p.root+"/") {
			return nil, false, fmt.Errorf("%s is a link that leads out of the project", base.ShownName(rel[:i]))
		}
	}
	if _, present, err = p.Lstat(rel); err != nil || !present {
		return nil, false, err
	}
	have, err = incomingHave(p, rel)
	if err != nil {
		return nil, false, fmt.Errorf("%s could not be read: %w", base.ShownName(rel), err)
	}
	return have, true, nil
}

func applyGoFind(p Proj, rel string, releases []applyGoRelease) (applyGoFound, error) {
	have, present, err := applyGoRead(p, rel)
	return applyGoJudge(have, present, releases), err
}

// applyGoPull reads the marker for a pull that is not this one, and whether the live tree is its release's.
func applyGoPull(w base.World, d *Dist, p Proj, theirs string) (applyGoOther, error) {
	m, present, err := applyMarkerRead(w)
	if err != nil || !present {
		return applyGoOther{}, err
	}
	mine, err := d.Commit(theirs)
	if err != nil {
		return applyGoOther{}, err
	}
	other := applyGoOther{base: m.Base, theirs: m.Theirs}
	id, err := d.Commit(m.Theirs)
	if err != nil {
		return other, nil // the clone does not hold it, so the tree cannot be shown to be its; the row still names it
	}
	if id == mine {
		return applyGoOther{}, nil
	}
	want, err := applyGoWant(d, id)
	if err != nil {
		return applyGoOther{}, err
	}
	found, err := applyGoFind(p, applyGoTreeRel, []applyGoRelease{{want: want}})
	other.whole = found.state == applyGoWhole
	return other, err
}

// applyGoCheck says whether the project's Go tree is, whole, that of a release it is stamped with or of theirs.
// When it is not, the row is the outcome go-tree-conflict. It writes nothing.
func applyGoCheck(w base.World, d *Dist, p Proj, stamp Stamp, theirs string) (applyGoDone, error) {
	releases, err := applyGoReleases(d, stamp, theirs)
	if err != nil {
		return applyGoDone{}, err
	}
	live, err := applyGoFind(p, applyGoTreeRel, releases)
	if err != nil || live.state == applyGoWhole || live.state == applyGoAbsent && applyGoNone(releases) {
		return applyGoDone{}, err
	}
	other, err := applyGoPull(w, d, p, theirs)
	if err != nil {
		return applyGoDone{}, err
	}
	return applyGoDone{Rows: []ApplyRow{applyGoConflictRow(live, other)}}, nil
}

// applyGoLeft is which of the two siblings stand. While one does, nothing may be finished or delivered.
func applyGoLeft(p Proj) (left []string, err error) {
	for _, rel := range ApplyGoSiblings() {
		_, present, err := p.Lstat(rel)
		if err != nil {
			return nil, err
		}
		if present {
			left = append(left, rel)
		}
	}
	return left, nil
}

// applyGoRepair ends what a stopped exchange left, before anything else of a run. After it, with no error and no
// row, no sibling stands and the live tree is whole; when there was no sibling it has looked at nothing else. It
// can be stopped anywhere and run again.
func applyGoRepair(w base.World, d *Dist, p Proj, stamp Stamp, theirs string) (applyGoDone, error) {
	left, err := applyGoLeft(p)
	if err != nil || len(left) == 0 {
		return applyGoDone{}, err
	}
	releases, err := applyGoReleases(d, stamp, theirs)
	if err != nil {
		return applyGoDone{}, err
	}
	var found [3]applyGoFound
	for i, rel := range []string{applyGoTreeRel, applyGoOld, applyGoNew} {
		if found[i], err = applyGoFind(p, rel, releases); err != nil {
			return applyGoDone{}, err
		}
	}
	live, out, in := found[0], found[1], found[2]
	step := applyGoNext(live.state, out.state, in.state, applyGoNone(releases))
	if step == applyGoRefuse {
		other, err := applyGoPull(w, d, p, theirs)
		if err != nil {
			return applyGoDone{}, err
		}
		return applyGoDone{Rows: []ApplyRow{applyGoRefusalRow(live, out, other)}}, nil
	}
	done := applyGoDone{Wrote: true}
	switch step {
	case applyGoRestore:
		err = applyGoPlace(p, applyGoOld)
	case applyGoForward:
		have, _, readErr := applyGoRead(p, applyGoNew)
		if err = readErr; err == nil {
			err = applyGoPlace(p, applyGoNew)
		}
		if err == nil {
			done.Paths = applyGoMoved(nil, have)
		}
	}
	for _, rel := range ApplyGoSiblings() {
		if err == nil {
			err = applyGoRemove(p, rel)
		}
	}
	return done, err
}

// applyGoSwap puts theirs' Go tree in the place of the project's. The new tree is written whole beside the old one
// and read back; then two renames; then the old one is removed. No file of the live tree is ever written. Between
// the two renames no tree is in place, and applyGoRepair ends a run that was stopped there. It does nothing when
// theirs has no Go tree or the project already has theirs. IncomingSafe is asked, and applyGoRepair run, before it.
func applyGoSwap(w base.World, d *Dist, p Proj, stamp Stamp, theirs string) (applyGoDone, error) {
	want, err := applyGoWant(d, theirs)
	if err != nil || len(want) == 0 {
		return applyGoDone{}, err
	}
	if done, err := applyGoCheck(w, d, p, stamp, theirs); err != nil || len(done.Rows) > 0 {
		return done, err
	}
	left, err := applyGoLeft(p)
	if err != nil {
		return applyGoDone{}, err
	}
	if len(left) > 0 {
		return applyGoDone{}, fmt.Errorf("%s was left by a run that was stopped: run this again", strings.Join(left, " and "))
	}
	have, present, err := applyGoRead(p, applyGoTreeRel)
	if err != nil {
		return applyGoDone{}, err
	}
	moved := applyGoMoved(have, want)
	if len(moved) == 0 {
		return applyGoDone{}, nil
	}
	done := applyGoDone{Wrote: true}
	if err := applyGoLay(w, d, p, theirs, want); err != nil {
		return done, errors.Join(err, applyGoRemove(p, applyGoNew))
	}
	if present {
		if err := p.w.FS.Rename(p.root+"/"+applyGoTreeRel, p.root+"/"+applyGoOld); err != nil {
			return done, errors.Join(err, applyGoRemove(p, applyGoNew))
		}
	}
	if err := p.w.FS.Rename(p.root+"/"+applyGoNew, p.root+"/"+applyGoTreeRel); err != nil {
		if !present {
			return done, errors.Join(err, applyGoRemove(p, applyGoNew))
		}
		if back := p.w.FS.Rename(p.root+"/"+applyGoOld, p.root+"/"+applyGoTreeRel); back != nil {
			return done, errors.Join(fmt.Errorf("no Go tree is in place: the project's is whole in %s, the incoming one in %s. Rename %s to %s and run this again",
				applyGoOld, applyGoNew, applyGoOld, applyGoTreeRel), err, back)
		}
		return done, errors.Join(err, applyGoRemove(p, applyGoNew))
	}
	done.Paths = moved
	if !present {
		return done, nil
	}
	// What was edited while the new tree was being written is in the old one now, and nowhere else.
	was, _, err := applyGoRead(p, applyGoOld)
	if err != nil {
		return done, err
	}
	if names, why := incomingDiff(was, have); len(names) > 0 {
		done.Rows = []ApplyRow{applyGoRefusalRow(applyGoFound{state: applyGoWhole}, applyGoFound{state: applyGoChanged, names: names, why: why}, applyGoOther{})}
		return done, nil
	}
	return done, applyGoRemove(p, applyGoOld)
}

// applyGoLay writes theirs' Go tree beside the live one and reads it back.
func applyGoLay(w base.World, d *Dist, p Proj, theirs string, want map[string]incomingFile) error {
	files, err := d.Files(theirs)
	if err != nil {
		return err
	}
	if err := incomingWrite(w, d, p.root+"/"+applyGoNew, files); err != nil {
		return err
	}
	have, _, err := applyGoRead(p, applyGoNew)
	if err != nil {
		return err
	}
	if names, why := incomingDiff(have, want); len(names) > 0 {
		return errors.New("the incoming Go tree does not read back as the release has it: " + applyGoLines(applyGoNew, applyGoFound{names: names, why: why}))
	}
	return applyGoFresh(p, applyGoNew)
}

// applyGoFresh gives a tree that is about to be moved in a directory time of now, by making a directory in it and
// taking it away. The launcher builds again only when something of the source is newer than the program it has: one
// that was built from the live tree while this one was being written would otherwise answer for it from then on.
func applyGoFresh(p Proj, rel string) error {
	at := p.root + "/" + rel + "/.moving"
	if err := p.w.FS.Mkdir(at, 0o755); err != nil {
		return err
	}
	return p.w.FS.Remove(at)
}

// applyGoPlace moves a whole sibling to where no live tree stands.
func applyGoPlace(p Proj, rel string) error {
	if err := applyGoFresh(p, rel); err != nil {
		return err
	}
	return p.w.FS.Rename(p.root+"/"+rel, p.root+"/"+applyGoTreeRel)
}

// applyGoRemove takes a sibling away, file by file. It follows no link.
func applyGoRemove(p Proj, rel string) error {
	info, present, err := p.Lstat(rel)
	if err != nil || !present {
		return err
	}
	at := p.root + "/" + rel
	if info.IsDir && !info.IsLink {
		names, err := p.w.FS.ReadDir(at)
		if err != nil {
			return err
		}
		for _, n := range names {
			if err := applyGoRemove(p, rel+"/"+n); err != nil {
				return err
			}
		}
	}
	return p.w.FS.Remove(at)
}

// applyGoMoved is every file of the tree that is not the same before and after, from the project's root.
func applyGoMoved(before, after map[string]incomingFile) (paths []string) {
	names, _ := incomingDiff(before, after)
	for _, n := range names {
		paths = append(paths, applyGoTreeRel+"/"+n)
	}
	return paths
}
