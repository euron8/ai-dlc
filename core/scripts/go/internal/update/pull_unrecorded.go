package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// An update of which this project's git directory holds no record is delivered on what the tree shows alone: its stamp names the release,
// each file that the release changes is there, and nothing else is changed that the operator has not named.

// unrecorded says that there is none.
func (d *pullDelivery) unrecorded() bool {
	return d.kept.Writes.Theirs != d.pair.theirs && d.kept.Snapshot.Theirs != d.pair.theirs
}

// unproven refuses such an update when the tree does not hold it whole.
func (d *pullDelivery) unproven() error {
	unknown := func(err error) error { return pullUnknown("deliver-unrecorded", err) }
	if !d.unrecorded() {
		return d.stillWhole()
	}
	if !pullStampNames(d.Proj, d.pair.theirs) {
		staged, err := d.staged()
		if err != nil {
			return unknown(err)
		}
		return pullNo("deliver-unrecorded", "%s", pullUnrecordedWords(d.pair, d.ask.Whole, d.recordedAt(), staged))
	}
	was, stamp, err := pullBaseStamp(d.Proj, d.pair.theirs)
	if err != nil {
		return unknown(err)
	}
	dist := d.pair.release(d.W)
	if stamp.Commit.Value == "" {
		d.unsure = append(d.unsure, pullBaseUnsaid(d.pair))
	} else if from, err := dist.Commit(stamp.Commit.Value); err != nil {
		return unknown(fmt.Errorf("the project was at %s before this update, and that release cannot be read: %w", base.ShownName(stamp.Commit.Value), err))
	} else if from != d.pair.from {
		return pullNo("deliver-base-stale", "the project was at %s before this update, and this command names %s as <base>. Nothing was written. Run %s.", from, d.pair.from,
			pullDeliverAgain(pullPair{dist: d.pair.dist, from: from, theirs: d.pair.theirs}, d.ask.Whole))
	}
	told, err := applyTell(d.W, ApplyRequest{Dist: dist, Base: d.pair.from, Theirs: d.pair.theirs, Whole: d.ask.Whole})
	if err != nil {
		return unknown(err)
	}
	if told.Left = append(told.Left, told.Modes...); len(told.Left) > 0 {
		staged, err := d.staged()
		if err != nil {
			return unknown(err)
		}
		return &pullRefused{What: "deliver-not-whole", Exit: 1, Rows: pullLeftRows(told.Left),
			Told: pullNotWholeWords(d.pair, d.ask.Whole, len(told.Left), d.recordedAt(), was, staged)}
	}
	d.unsure = append(append(d.unsure, pullBothRows(told.Both, told.Marked)...), pullOwedRows(told.Owed)...)
	for _, path := range told.Kept {
		d.unsure = append(d.unsure, "NOTE deliver-kept "+base.ShownName(path)+" the release takes this file away and the project had changed it, so it stays: look that you want to keep it")
	}
	for _, core := range told.Unsaid {
		d.unsure = append(d.unsure, pullUnplaced(core))
	}
	d.made = told.Made
	for _, path := range told.Made {
		if as, err := d.asBefore(was, path); err != nil {
			return unknown(err)
		} else if as {
			d.unsure = append(d.unsure, pullTemplateLeft(path))
		}
	}
	return nil
}

// stillWhole asks, of an update with records, what the finish asked: a finish that said no, a `pull record` or an abort may come before
// the delivery. What was not there before the update is told against the release the project came from, and where that is not certain
// only what the release takes away and the Go tree are looked at. Outside that tree a mode that is not the release's holds nothing, and a note prints its chmod.
func (d *pullDelivery) stillWhole() error {
	unknown := func(err error) error { return pullUnknown("deliver-not-whole", err) }
	if !pullStampNames(d.Proj, d.pair.theirs) {
		staged, err := d.staged()
		if err != nil {
			return unknown(err)
		}
		return pullNo("deliver-taken-back", "%s", pullTakenBackWords(d.pair, d.ask.Whole, staged))
	}
	req := ApplyRequest{Dist: d.pair.release(d.W), Base: d.pair.from, Theirs: d.pair.theirs, Whole: d.ask.Whole}
	var left []pullNotIn
	was, stamp, err := pullBaseStamp(d.Proj, d.pair.theirs)
	if err != nil {
		return unknown(err)
	}
	from := ""
	if stamp.Commit.Value != "" {
		if from, err = req.Dist.Commit(stamp.Commit.Value); err != nil {
			return unknown(err)
		}
	}
	if from == d.pair.from {
		var told applyTold
		told, err = applyTell(d.W, req)
		left = told.Left
		d.copies = told.Copies
		d.modes = told.Modes
		d.unsure = append(d.unsure, pullOwedRows(told.Owed)...)
		for _, path := range told.Both {
			as, no := d.asBefore(was, path)
			if err = errors.Join(err, no); as {
				as, no = told.holds(d.W, req, path)
				err, as = errors.Join(err, no), !as && no == nil
			}
			if as {
				d.unsure = append(d.unsure, pullAsBeforeNote(path))
			}
		}
	} else {
		d.unsure = append(d.unsure, pullBaseUnsure(d.pair, from))
		left, err = ApplyStanding(d.W, req)
	}
	if err != nil {
		return unknown(err)
	}
	if len(left) > 0 {
		return &pullRefused{What: "deliver-not-whole", Exit: 1, Rows: pullLeftRows(left),
			Told: fmt.Sprintf("%d file(s) above are not as the update leaves them, so it is not whole. Nothing was written. Do what each line says, then run %s.", len(left), pullDeliverAgain(d.pair, d.ask.Whole))}
	}
	return nil
}

// asBefore: the project's commit of before the update holds the file, and it is the same now.
func (d *pullDelivery) asBefore(was, path string) (bool, error) {
	if was == "" {
		return false, nil
	}
	held := d.Proj.Git(nil, "ls-tree", "--full-tree", was, "--", path)
	if held.Err != nil || held.Exit != 0 {
		return false, pullGitFailed("ls-tree", held)
	}
	if len(held.Stdout) == 0 {
		return false, nil
	}
	out := d.Proj.Git(nil, "--literal-pathspecs", "diff", "--quiet", "--no-ext-diff", "--no-textconv", was, "--", path)
	if out.Err != nil || out.Exit > 1 {
		return false, pullGitFailed("diff", out)
	}
	return out.Exit == 0, nil
}

// pullOpen is the operation of git that is in progress in the project: "" is none. A rebase by patches and a
// git am share a directory, so the mark of the second comes first. The sequencer alone is a series of which the user has just committed one by hand.
func pullOpen(w base.World, gitDir string) (what string, err error) {
	for _, in := range []struct{ file, what string }{{"rebase-merge", "rebase"}, {"rebase-apply/applying", "git am"}, {"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"}, {"sequencer", pullSeries}} {
		if _, err := w.FS.Lstat(gitDir + "/" + in.file); err == nil {
			return in.what, nil
		} else if !base.NothingThere(err) {
			return "", err
		}
	}
	return "", nil
}

// midway refuses in the middle of an operation of git. Whose a staged file is, it does not judge: an abort takes each.
func (d *pullDelivery) midway() error {
	what, err := pullOpen(d.W, d.GitDir)
	if err != nil {
		return pullUnknown("deliver-midway", err)
	}
	if what == "" {
		return nil
	}
	rows, err := pullStatusNow(d.Proj, false)
	if err != nil {
		return pullUnknown("deliver-midway", err)
	}
	return pullNo("deliver-midway", "%s", pullMidwayWords(d.pair, d.ask.Whole, what, pullAnyStaged(rows)))
}

// places is every place in the project where the release changes something.
func (d *pullDelivery) places() (map[string]bool, error) {
	return applyReleasePlaces(d.W, ApplyRequest{Dist: d.pair.release(d.W), Base: d.pair.from, Theirs: d.pair.theirs})
}

// staged says whether a file of the release is staged. A new apply takes what is staged for the operator's own, and its delivery leaves it out.
func (d *pullDelivery) staged() (bool, error) {
	rows, err := pullStatusNow(d.Proj, false)
	if err != nil {
		return false, err
	}
	own, err := d.places()
	return slices.ContainsFunc(rows, func(r pullStatusRow) bool { return own[r.Path] && r.XY[0] != ' ' && r.XY[0] != '?' }), err
}

// foreign refuses such an update while a file is changed that the release does not name and the operator has not named either.
func (d *pullDelivery) foreign(g pullGathered) error {
	if !d.unrecorded() {
		return nil
	}
	ships, err := pullShips(d.W, d.pair)
	if err != nil {
		return pullUnknown("deliver-unrecorded", err)
	}
	own, err := d.places()
	if err != nil {
		return pullUnknown("deliver-unrecorded", err)
	}
	for _, p := range d.ask.Whole {
		own[p] = true
	}
	var paths []string
	for _, r := range g.Selected.Take {
		if own[r.Path] || g.Named.Strong[r.Path] {
			continue
		}
		same, err := pullAsShipped(d.Proj, ships, r.Path)
		if err != nil {
			return pullUnknown("deliver-unrecorded", err)
		}
		if !same {
			paths = append(paths, r.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	return &pullRefused{What: "deliver-not-the-releases", Exit: 1, Rows: pullForeignRows(paths, d.made), Told: pullForeignWords(d.pair, d.ask.Whole, paths, d.recordedAt())}
}

// recordedAt looks for another worktree of this project whose records are of this update. What could not be read is said, not passed over.
func (d *pullDelivery) recordedAt() (o pullOther) {
	out := d.Proj.Git(nil, "worktree", "list", "--porcelain")
	if out.Err != nil || out.Exit != 0 {
		o.Unread = append(o.Unread, pullGitFailed("worktree list", out).Error())
		return o
	}
	for _, line := range strings.Split(string(out.Stdout), "\n") {
		at, is := strings.CutPrefix(line, "worktree ")
		if !is {
			continue
		}
		if _, err := d.W.FS.Lstat(at); base.NothingThere(err) {
			continue // it was deleted, and git still lists it
		}
		own := d.Proj.Git(nil, "-C", at, "rev-parse", "--absolute-git-dir")
		dir := strings.TrimSuffix(string(own.Stdout), "\n")
		if own.Err != nil || own.Exit != 0 {
			o.Unread = append(o.Unread, base.ShownName(at)+": "+pullGitFailed("rev-parse", own).Error())
			continue
		}
		if dir == d.GitDir {
			continue
		}
		k, err := pullKeptRead(d.W, dir)
		if err != nil {
			o.Unread = append(o.Unread, base.ShownName(at)+": "+err.Error())
			continue
		}
		if k.Writes.Theirs != d.pair.theirs {
			continue
		}
		o.At, o.Ready = at, d.deliverable(at)
		if o.Ready {
			return o
		}
	}
	return o
}

// deliverable: the worktree is on a branch of an update, its stamp names the release, and no mark of a pull stands there.
func (d *pullDelivery) deliverable(at string) bool {
	branch := d.Proj.Git(nil, "-C", at, "symbolic-ref", "-q", "--short", "HEAD")
	if branch.Err != nil || branch.Exit != 0 || !strings.HasPrefix(string(branch.Stdout), pullBranchPrefix) {
		return false
	}
	text, there, err := pullReadThere(d.W, at+"/"+StampRel)
	if err != nil || !there {
		return false
	}
	stamp, err := StampParse(text)
	if err != nil || !stamp.names(d.pair.theirs) {
		return false
	}
	w := d.W
	w.Root = at
	flying, err := record.StatefileApplying(w)
	return err == nil && !flying
}
