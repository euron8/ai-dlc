package update

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/state"
)

// The commit of a deliver, what it leaves recorded, and the push and pull request after it.

const pullHookedWhat = "deliver-hook-changed"

func (d *pullDelivery) commitFile() string { return pullCommitAt(d.GitDir, d.pair.theirs) }

// pullCommitAt is a file for each release: the delivery of one does not end the stop of another's commit.
func pullCommitAt(gitDir, theirs string) string {
	return pullRunsFile(gitDir, "deliver-commit."+theirs)
}

// stillHooked stops the step while the branch holds a commit into which a hook of the project put an edit of the operator's.
func (d *pullDelivery) stillHooked() error {
	text, there, err := pullReadThere(d.W, d.commitFile())
	if err != nil {
		return pullUnknown("deliver-records", err)
	}
	if !there {
		return nil
	}
	r, err := pullCommitParse(text)
	if err != nil {
		return pullUnknown("deliver-records", fmt.Errorf("%s: %w", base.ShownName(d.commitFile()), err))
	}
	if r.Theirs != d.pair.theirs {
		return nil // another pull's: nothing it says is of this one's commit
	}
	d.record = r
	if d.hooked, err = pullHookedNow(d.Proj, r); err != nil {
		return pullUnknown("deliver-hook-check", fmt.Errorf("what a commit hook of this project added to the update's commit could not be told (%s): %w", base.ShownName(d.commitFile()), err))
	}
	return d.hookedStop()
}

// pullHookedNow looks for the commit that was made on the record's, and at what is in it now: it may have been amended, rebased,
// or squashed into the one below, so the record's commit need not be in the branch.
func pullHookedNow(p Proj, r pullCommitRecord) (pullHooked, error) {
	out := p.Git([]byte(r.Head+"\n"), "cat-file", "--batch-check=%(objecttype)")
	if out.Err != nil || out.Exit != 0 {
		return pullHooked{}, pullGitFailed("cat-file", out)
	}
	if string(out.Stdout) != "commit\n" {
		return pullHooked{}, nil // the project no longer holds it, so it is not in the branch
	}
	out = p.Git(nil, "rev-list", "--first-parent", "--reverse", "--parents", r.Head+"..HEAD")
	if out.Err != nil || out.Exit != 0 {
		return pullHooked{}, pullGitFailed("rev-list", out)
	}
	wanted, err := pullDiffer(p, r.Head, r.Tree)
	if err != nil {
		return pullHooked{}, err
	}
	// No commit: none was made, or it was taken back. After a rebase others stand before it.
	var found pullHooked
	for _, l := range strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n") {
		ids := strings.Split(l, " ")
		if ids[0] == "" {
			break
		}
		before := r.Head
		if len(ids) > 1 {
			before = ids[1]
		}
		changed, err := pullDiffer(p, before, ids[0])
		if err != nil {
			return pullHooked{}, err
		}
		differ, err := pullDiffer(p, r.Tree, ids[0])
		if err != nil {
			return pullHooked{}, err
		}
		h, whole := pullHookedOf(ids[0], wanted, changed, differ, r.Mine)
		h.Before = before
		if whole || len(h.Paths) > 0 {
			return h, nil
		}
		if found.Commit == "" {
			found = h
		}
	}
	return found, nil
}

// hookedStop is nil when a hook added nothing of the operator's, or the operator named every such file with --whole.
func (d *pullDelivery) hookedStop() error {
	named := pullSet(d.ask.Whole)
	var left []string
	for _, p := range d.hooked.Paths {
		if !named[p] {
			left = append(left, p)
		}
	}
	if len(left) == 0 {
		return nil
	}
	// What the hook changed on disk too is named after the commit is taken back, a file that was taken apart with it.
	h := d.hooked
	for _, r := range d.kept.Writes.Rows {
		if !slices.Contains(h.Paths, r.Path) {
			continue
		}
		held, err := pullHeld(d.Proj, r.Path)
		if err != nil {
			return pullUnknown("deliver-hook-check", err)
		}
		if held != r.Blob {
			h.Others = append(slices.Clip(h.Others), r.Path)
		}
	}
	return &pullRefused{What: pullHookedWhat, Exit: 1, Rows: pullHookedRows(left), Told: pullHookedWords(d.pair, d.ask.Whole, h, left)}
}

// settle finishes the index after the recorded commit: an earlier run may have ended between the two, and a commit hook may have added files
// that no run staged. An entry that is no longer the one before the commit was staged by someone since: it is merged or kept, never
// replaced.
func (d *pullDelivery) settle() error {
	fail := func(err error) error { return pullUnknown("deliver-index-reset", err) }
	if d.hooked.Commit == "" {
		return nil
	}
	head, err := pullHeadCommit(d.Proj)
	if err != nil {
		return fail(err)
	}
	var s pullStaged
	if s.old, err = pullTree(d.Proj, d.hooked.Before); err != nil {
		return fail(err)
	}
	if s.paths, err = pullDiffer(d.Proj, d.hooked.Before, d.hooked.Commit); err != nil {
		return fail(err)
	}
	s.apart = pullSet(s.paths)
	notes, err := pullSettleIndex(d.Proj, s, head)
	if err != nil {
		return fail(err)
	}
	d.settled = notes
	return nil
}

// agentNow: the definition is one the program renders, and it is neither what it was when the pull began nor what the index held then.
func (d *pullDelivery) agentNow(was pullStatusRow) (bool, error) {
	id, err := pullHeld(d.Proj, was.Path)
	if err != nil || !pullIsID(id) || id == was.Work || id == was.Index {
		return false, err
	}
	text, _, err := d.Proj.Read(was.Path)
	return err == nil && state.SyncAgentsMarked(text), err
}

// commit selects anew, now that the step's own files are written, and commits what belongs to the pull. An error is a *pullRefused.
func (d *pullDelivery) commit() error {
	p := d.Proj
	g, err := d.gather()
	if err != nil {
		return err
	}
	m, notes, err := d.pick(g)
	if err != nil {
		return err
	}
	if !g.Begun {
		fmt.Fprintln(d.W.Stdout, pullNoSnapshotNote)
	}
	d.note(notes...)
	d.note(d.settled...)
	d.note(d.unsure...)
	for _, path := range d.hooked.Paths {
		d.note(pullWholeNote(path))
	}
	if d.kept.DroppedFor == d.pair.theirs {
		for _, r := range d.kept.Dropped {
			d.note(pullDroppedNote(r))
		}
	}
	before, err := d.overrideNotes(g, m)
	if err != nil {
		return pullUnknown("deliver-overrides", err)
	}
	s, err := pullStage(p, d.Dir, g.Selected.Take, m.Entries)
	if err != nil {
		return pullUnknown("deliver-stage", err)
	}
	ships, err := pullShips(d.W, d.pair)
	if err != nil {
		return pullUnknown("deliver-stage", err)
	}
	set, err := pullStageModes(p, &s, ships)
	if err != nil {
		return pullUnknown("deliver-stage", err)
	}
	for _, path := range set {
		d.note(pullModeSetNote(path, ships[path].Mode))
	}
	tree, err := pullTree(p, s.Tree)
	if err != nil {
		return pullUnknown("deliver-stage", err)
	}
	like := applyAlike(maps.Keys(tree))
	if err := errors.Join(d.goneNotes(g, s, like), d.releaseNotes(s, ships, tree, like)); err != nil {
		if cut := (*pullRefused)(nil); errors.As(err, &cut) {
			return cut
		}
		return pullUnknown("deliver-stage", err)
	}
	if d.kept.RetakenFor == d.pair.theirs {
		d.note(pullRetakenNotes(d.kept.Retaken, pullRetakenIn{Same: m.Same, Take: pullPaths(g.Selected.Take), Now: pullPaths(g.Now), Changed: s.Changed, Apart: m.Entries})...)
	}
	message, err := d.message(before)
	if err != nil {
		return pullUnknown("deliver-message", err)
	}
	if len(s.Changed) > 0 {
		if _, err := d.body("No commit was made"); err != nil {
			return err
		}
		rec := pullCommitRecord{Theirs: d.pair.theirs, Head: s.Head, Tree: s.Tree, Mine: pullMine(m.Entries, g.Now, g.Selected.Take)}
		if err := d.W.FS.WriteFile(d.commitFile(), pullCommitFormat(rec), 0o644); err != nil {
			return pullUnknown("deliver-records", err)
		}
	}
	done, failed := pullCommit(p, s, message, pullDeliverAgain(d.pair, d.ask.Whole))
	if len(done.Said) > 0 {
		if err := d.W.FS.WriteFile(d.Dir+"/commit.log", []byte(done.Said), 0o644); err != nil {
			fmt.Fprintf(d.W.Stderr, "pull: what the commit printed could not be kept: %v\n", err)
		}
	}
	if done.Commit == "" && failed != nil {
		if !done.Unsure { // a commit the operator makes by hand is not to be taken for this one
			if err := d.W.FS.Remove(d.commitFile()); err != nil {
				failed = errors.Join(failed, err)
			}
		}
		return pullUnknown("deliver-commit", failed)
	}
	d.note(done.Notes...)
	for _, path := range done.LeftOut {
		d.note("NOTE deliver-left-out " + base.ShownName(path) + ": a commit hook of this project took it out of the update's commit, or left it there as it was before")
	}
	if done.Commit != "" {
		if err := d.stillHooked(); err != nil {
			if failed != nil {
				fmt.Fprintf(d.W.Stderr, "pull: not all that follows the commit was done: %v\n", failed)
			}
			return err
		}
		if failed == nil && len(d.hooked.Paths)+len(d.hooked.Others) > 0 {
			if err := d.settle(); err != nil {
				return err
			}
			for _, path := range d.hooked.Paths {
				d.note(pullWholeNote(path))
			}
		}
	}
	if failed != nil {
		return pullUnknown("deliver-index-reset", fmt.Errorf("the update is committed, and not all that follows the commit was done. Run %s: %w", pullDeliverAgain(d.pair, d.ask.Whole), failed))
	}
	d.delivered()
	return nil
}

// goneNotes tells of each removal in the commit s, whatever let it in, but for one that --whole names, or that a step recorded where the
// steps tell of what they record: not of a state file, nor of an agent definition, nor without a snapshot. A file still on disk is told of in
// any case: an ignored one that was taken out of the index, as the update itself advises. One that a link in its path still finds is told of in any
// case too, as gone: git holds nothing below a link. Where the commit holds that same file under another spelling of the name, as after a
// rename by letter case on a volume that takes the two for one, there is nothing to tell. like gives, for a name, those in the commit's tree
// that a volume may take for the same.
func (d *pullDelivery) goneNotes(g pullGathered, s pullStaged, like func(rel string) iter.Seq[string]) error {
	known := pullSet(d.ask.Whole)
	if d.kept.Writes.Theirs == d.pair.theirs && g.Begun && g.State != nil {
		for _, r := range d.kept.Writes.Rows {
			known[r.Path] = known[r.Path] || r.Blob == "-" && !strings.HasPrefix(r.Path, applyAgentsAt) && !pullUnder(r.Path, g.State)
		}
	}
	if d.unrecorded() { // what the release takes away is told of by no step either
		own, err := d.places()
		if err != nil {
			return err
		}
		for path := range own {
			known[path] = true
		}
	}
	for _, path := range s.Gone {
		info, there, err := d.Proj.Lstat(path)
		if err != nil {
			return err
		}
		below := false
		if there = there && !info.IsDir; there {
			if below, err = pullBelowLink(d.Proj, path); err != nil {
				return err
			}
			there = !below
		}
		switch {
		case there:
			spelled, err := applySpelled(d.W, like(path), path)
			if err != nil {
				return err
			}
			if spelled == "" {
				d.note("NOTE deliver-untracked " + base.ShownName(path) + " was taken out of git's index and is still on disk: the update commits its removal")
			}
		case known[path] && !below:
		default:
			d.note("NOTE deliver-gone " + base.ShownName(path) + " is gone: the update commits its removal")
		}
	}
	return nil
}

// pullGoBlind says what keeps `git add -f` from a file of the Go tree. blind: git is told not to look at one that it tracks. sparse: the
// checkout is a sparse one, and git adds nothing outside it unless it is asked to.
func pullGoBlind(p Proj) (blind, sparse bool, err error) {
	out := p.Git(nil, "--literal-pathspecs", "ls-files", "-v", "-z", "--", applyGoTreeRel)
	if out.Err != nil || out.Exit != 0 {
		return false, false, fmt.Errorf("git could not say which files of %s it does not look at%s", applyGoTreeRel, distSaid(out))
	}
	for _, l := range strings.Split(string(out.Stdout), "\x00") {
		blind = blind || l != "" && (l[0] == 'S' || base.IsLowerC(l[0]))
	}
	out = p.Git(nil, "config", "--type=bool", "--get", "core.sparseCheckout")
	if out.Err != nil || out.Exit > 1 {
		return false, false, fmt.Errorf("git could not say whether the checkout is a sparse one%s", distSaid(out))
	}
	return blind, string(out.Stdout) == "true\n", nil
}

// releaseNotes holds the commit s against the release: a file that is on disk as the release ships it and not in the commit so, one that the
// release takes away, that is gone from disk and that the commit holds, and a mode that is not the update's. A commit that would hold the
// Go tree in part is refused; one that holds none of it is the project's choice, and a note.
// tree is the files of the commit, and like gives, for a name, those of them that a volume may take for the same.
func (d *pullDelivery) releaseNotes(s pullStaged, ships map[string]applySide, tree map[string]pullEntry, like func(rel string) iter.Seq[string]) error {
	none, other, modes := pullAgainstRelease(ships, s.old, tree)
	// Most files that the commit holds otherwise are the project's own versions: they are not on disk as shipped, and git is not asked.
	asShipped := func(files []string) (same []string, err error) {
		for _, path := range files {
			if is, err := pullAsShipped(d.Proj, ships, path); err != nil {
				return nil, err
			} else if is {
				same = append(same, path)
			}
		}
		return same, nil
	}
	var bare []string // those that the commit holds under no other spelling, or so with another text
	var spelt, composed []string
	for _, path := range none {
		if _, there, err := d.Proj.Lstat(path); err != nil {
			return err
		} else if !there {
			continue
		}
		below, err := pullBelowLink(d.Proj, path)
		if err != nil {
			return err
		} else if below { // git holds the link, and nothing below it
			continue
		}
		spelled, err := applySpelled(d.W, like(path), path)
		if err != nil {
			return err
		}
		is, want := tree[spelled], ships[path]
		switch {
		case spelled != "" && base.LowerText(spelled) == base.LowerText(path): // whoever has edited the file
			spelt = append(spelt, path+" (held as "+spelled+")")
		case spelled == "" || is.Blob != want.Blob:
			bare = append(bare, path)
		case is.Mode != "100"+want.Mode:
			composed = append(composed, path+" ("+want.Mode+")")
		} // else a Mac's git holds the file under the composed form of its name
	}
	slices.Sort(spelt)
	slices.Sort(composed)
	if err := errors.Join(d.noteList("deliver.spelled", spelt, d.withAgain(pullSpelledNote)), d.noteList("deliver.composed", composed, d.withAgain(pullComposedNote))); err != nil {
		return err
	}
	none, err := asShipped(bare)
	if err != nil {
		return err
	}
	if other, err = asShipped(other); err != nil {
		return err
	}
	out := none
	if len(other) > 0 {
		// Git says which: it may store a file in another form than the disk has, its line ends or its mode.
		differs, err := pullDiffersFrom(s.git(d.Proj, nil, pullDiffersArgs...))
		if err != nil {
			return err
		}
		out = append(out, slices.DeleteFunc(other, func(path string) bool { return !differs[path] })...)
	}
	cut, extra := pullGoCut(ships, out, s.old, tree)
	if len(extra) > 0 {
		return &pullRefused{What: "deliver-not-whole", Exit: 1, Told: pullGoExtraWords(extra, pullDeliverAgain(d.pair, d.ask.Whole))}
	}
	if len(cut) > 0 {
		blind, sparse, err := pullGoBlind(d.Proj)
		if err != nil {
			return err
		}
		return &pullRefused{What: "deliver-not-whole", Exit: 1, Told: pullGoCutWords(cut, blind, sparse, pullDeliverAgain(d.pair, d.ask.Whole))}
	}
	if err := d.noteList("deliver.lacks", out, d.withAgain(pullLacksNote)); err != nil {
		return err
	}
	before, err := pullShips(d.W, pullPair{dist: d.pair.dist, theirs: d.pair.from, rel: d.pair.rel})
	if err != nil {
		return err
	}
	out = nil
	var links []string
	for path := range before {
		if _, ships := ships[path]; ships || tree[path].Mode == "" {
			continue
		}
		if _, there, err := d.Proj.Lstat(path); err != nil {
			return err
		} else if !there {
			out = append(out, path)
		} else if tree[path].Mode == "120000" && s.Changed[path] { // git reads it, and a check that follows it finds what it names, or nothing
			links = append(links, path)
		}
	}
	slices.Sort(out)
	if err := d.noteList("deliver.keeps", out, d.withAgain(pullKeepsNote)); err != nil {
		return err
	}
	slices.Sort(links)
	for _, path := range links {
		d.note(pullLinkNote(path))
	}
	if err := d.markNotes(s, ships, tree); err != nil {
		return err
	}
	left := map[string]bool{}
	for _, f := range d.modes { // where the commit holds the file so
		is, err := applyProjectSide(d.Proj, f.Path)
		if err != nil {
			return err
		}
		if tree[f.Path].Mode == "100"+is.Mode {
			left[f.Path] = true
			d.note(pullModeLeft(d.pair, d.ask.Whole, f.Path, ships[f.Path].Mode))
		}
	}
	for _, path := range modes {
		// Git may give a new file a mode that the disk does not have (core.fileMode): that is not the operator's.
		is, err := applyProjectSide(d.Proj, path)
		if err != nil {
			return err
		}
		if tree[path].Mode != "100"+is.Mode || left[path] {
			continue
		}
		if s, ok := ships[path]; ok {
			d.note(pullModeLeft(d.pair, d.ask.Whole, path, s.Mode))
		} else {
			d.note(pullModeNote(path))
		}
	}
	return nil
}

// markNotes tells of the marks of a conflict that the commit would bring in. The files that the update merged are asked before, and hold the
// delivery. Git is asked for the text of before only where a file has such lines.
func (d *pullDelivery) markNotes(s pullStaged, ships map[string]applySide, tree map[string]pullEntry) error {
	for _, path := range slices.Sorted(maps.Keys(s.Changed)) {
		is := tree[path]
		if !is.plain() || is.Blob == ships[path].Blob {
			continue
		}
		var text []byte
		var err error
		if s.apart[path] { // the disk has the operator's part too
			text, err = ovrBlob(d.Proj, is.Blob)
		} else {
			text, _, err = d.Proj.Read(path)
		}
		if err != nil {
			return err
		}
		if len(applyMarkLines(text, nil)) == 0 {
			continue
		}
		var was []byte
		if s.old[path].plain() {
			if was, err = ovrBlob(d.Proj, s.old[path].Blob); err != nil {
				return err
			}
		}
		if at := applyMarkLines(text, was); len(at) > 0 {
			d.note(pullMarksNote(path, at))
		}
	}
	return nil
}

// noteList makes one note of the files, if there are any, and leaves the whole list in the run.
func (d *pullDelivery) noteList(name string, files []string, note func([]string, string) string) error {
	if len(files) == 0 {
		return nil
	}
	var b strings.Builder
	for _, path := range files {
		b.WriteString(pullPathOut(path) + "\n")
	}
	if err := d.W.FS.WriteFile(d.Dir+"/"+name, []byte(b.String()), 0o644); err != nil {
		return err
	}
	d.note(note(files, "ai-dlc-pull/"+d.Name+"/"+name+" under the git dir"))
	return nil
}

// withAgain is a note that ends in the deliver this run is, ready for noteList.
func (d *pullDelivery) withAgain(note func([]string, string, string) string) func([]string, string) string {
	return func(files []string, list string) string {
		return note(files, list, pullDeliverAgain(d.pair, d.ask.Whole))
	}
}

// overrideNotes makes the notes on overrides and on the files the operator was asked about, and gives how many overrides that were
// resolved before the first apply are in the update.
func (d *pullDelivery) overrideNotes(g pullGathered, m pullMerged) (int, error) {
	if !g.Begun {
		return 0, nil
	}
	snap := d.kept.Snapshot
	said, err := pullOverrideNotes(d.Proj, pullOverrideNotesIn{Base: d.pair.from, Theirs: d.pair.theirs, Snapshot: snap, Overrides: g.Overrides,
		NewOverrides: g.Selected.NewOverrides, Merged: m.Entries, Now: g.Now, Take: g.Selected.Take, Whole: d.ask.Whole})
	if err != nil {
		return 0, err
	}
	if len(said.Join) > 0 {
		rows := append(append([]pullOverride(nil), g.Overrides.Side...), said.Join...)
		path := pullRunsFile(d.GitDir, "dirty-snapshot.overrides")
		if err := d.W.FS.WriteFile(path, pullOverridesFormat(pullOverridesRecord{Theirs: snap.Theirs, Run: snap.Run, Rows: rows}), 0o644); err != nil {
			return 0, fmt.Errorf("%s could not be written: %w", base.ShownName(path), err)
		}
	}
	d.note(said.Notes...)
	asks, err := KeyLedgerRead(d.Proj)
	if err != nil {
		return 0, err
	}
	d.note(pullAskedNotes(asks, m.Same, said.Noted)...)
	return said.Before, nil
}

func (d *pullDelivery) message(before int) ([]byte, error) {
	from, _, err := pullRunsSnapshot(d.W, d.GitDir)
	if err != nil {
		return nil, err
	}
	rows, err := pullRunLines(d.W, d.GitDir, from.Run)
	if err != nil {
		return nil, err
	}
	notes, err := pullNoteLines(d.W, d.GitDir)
	if err != nil {
		return nil, err
	}
	decisions, _, err := d.Proj.Read(KeyDecisionsRel)
	if err != nil {
		return nil, err
	}
	return pullDeliverMessage(d.subject, rows, decisions, before, append(notes, d.notes...))
}

// delivered records that the pull's writes are committed. A record that cannot be written stops nothing: the commit stands.
func (d *pullDelivery) delivered() {
	w, theirs := d.W, d.pair.theirs
	tell := func(name, effect string, err error) {
		if err != nil {
			fmt.Fprintf(w.Stderr, "pull: %s could not be changed; %s: %v\n", base.ShownName(pullRunsFile(d.GitDir, name)), effect, err)
		}
	}
	tell("pull-writes.delivered", "the next pull may read this delivered pull as unfinished", w.FS.WriteFile(pullRunsFile(d.GitDir, "pull-writes.delivered"), []byte(theirs+"\n"), 0o644))
	tell("hard-remedies", "the next pull may judge this one's remedies again", w.FS.Remove(pullRunsFile(d.GitDir, "hard-remedies")))
	if len(d.hooked.Paths) == 0 {
		tell("deliver-commit."+theirs, "a later pull asks again what a hook added to this commit", w.FS.Remove(d.commitFile()))
	}
	if r := d.kept.Restarted; d.kept.HasRestarted && r.Theirs == theirs && !r.Delivered {
		r.Delivered = true
		text, err := pullRestartedFormat(r)
		if err == nil {
			err = w.FS.WriteFile(pullRunsFile(d.GitDir, "report-restarted"), text, 0o644)
		}
		tell("report-restarted", "a later pull to the same theirs may tell of its reports again", err)
	}
}

// pullBodyLimit is the most bytes a pull request's body may have.
const pullBodyLimit = 60000

// body renders the pull request's body, with the notes there are so far, into a file of the run. An error is a *pullRefused that says how the
// delivery stands. It is asked before the commit, and again after it, for the commit can bring notes.
func (d *pullDelivery) body(stands string) (file string, err error) {
	list := d.Dir + "/deliver-notes"
	notes, more := pullFewNotes(d.notes, list)
	if more {
		err = d.W.FS.WriteFile(list, []byte(strings.Join(d.notes, "\n")+"\n"), 0o644)
	}
	var body []byte
	if err == nil {
		body, err = d.calls.Body(d.W, notes...)
	}
	again := pullDeliverAgain(d.pair, d.ask.Whole)
	if full := (*pullBodyFull)(nil); errors.As(err, &full) {
		return "", pullNo("deliver-pr-body-oversize", "%v %s. Then run %s.", full, stands, again)
	}
	file = d.Dir + "/pr-body.md"
	if err == nil {
		err = d.W.FS.WriteFile(file, body, 0o644)
	}
	if err != nil {
		return "", pullUnknown("deliver-pr-body", fmt.Errorf("the body of the pull request could not be made. %s. Run %s: %w", stands, again, err))
	}
	if len(body) > pullBodyLimit {
		return "", pullNo("deliver-pr-body-oversize", "the body of the pull request is %d bytes after bounding, over %d. %s. Shorten the long rows of %s (or the report's region), then run %s.",
			len(body), pullBodyLimit, stands, KeyDecisionsRel, again)
	}
	return file, nil
}

// publish renders the body, pushes, and edits or opens the pull request. The commit is made: every stop here says so, and
// deliver run again comes back to this point.
func (d *pullDelivery) publish() base.Result {
	w := d.W
	again := pullDeliverAgain(d.pair, d.ask.Whole)
	bodyFile, err := d.body("The update is committed and not pushed, and the command named here goes on from the commit")
	if err != nil {
		return d.stop(err, "committed")
	}
	if !d.remote {
		return d.stop(pullNo("deliver-no-remote", "the update is committed, and the project has no remote named origin to push it to. Add it and run %s", again), "committed")
	}

	if d.open.Number == "" && len(d.merged) > 0 {
		head, err := pullHeadCommit(d.Proj)
		if err != nil {
			return d.stop(pullUnknown("deliver-push", err), "")
		}
		if url := d.merged[head]; url != "" { // a squash leaves no trace in the branch it went into
			return d.stop(pullNo("deliver-no-commit", "the pull request %s of this branch is merged, and this branch holds no commit after it, so there is nothing to deliver. Nothing was pushed, and no pull request was opened.", base.ShownName(url)), "")
		}
	}
	if d.open.Number == "" && d.cut != "" {
		if out := d.Proj.Git(nil, "rev-list", "-1", "HEAD", "^refs/heads/"+d.cut, "--"); out.Err == nil && out.Exit == 0 && len(out.Stdout) == 0 {
			return d.stop(pullNo("deliver-no-commit", "%s holds every commit of this branch already, so there is nothing to deliver. Nothing was pushed, and no pull request was opened. If only your copy of %s holds them, that branch is what to push.", base.ShownName(d.cut), base.ShownName(d.cut)), "")
		}
	}

	// The project's own pre-push hook runs, however long it takes.
	log := d.Dir + "/push.log"
	ref := "refs/heads/" + d.branch
	push := d.Proj.Run(base.Cmd{Argv: []string{"git", "push", "-u", "origin", ref + ":" + ref}, OutputFile: log})
	switch {
	case push.Err != nil:
		return d.stop(pullUnknown("deliver-push", fmt.Errorf("the update is committed, and the push did not run. Run %s: %w", pullDeliverAgain(d.pair, d.ask.Whole), shownErr(push.Err))), "")
	case push.Exit != 0:
		fmt.Fprintf(d.W.Stderr, "pull: git push ended with %d; what it and the hook said is in %s\n", push.Exit, base.ShownName(log))
		return d.pending("DECIDE push-red "+base.ShownName(log), "push-red")
	}

	if d.open.Number != "" {
		if _, ok := d.ghSays("pr", "edit", d.open.Number, "--body-file", bodyFile); !ok {
			return d.pending("DECIDE pr-failed "+base.ShownName(d.Dir+"/pr.err"), "pr-failed")
		}
		return d.done(d.open.URL, "updated")
	}
	if d.cut == "" {
		return d.pending(fmt.Sprintf("ASK base-confirm %s - No reflog line names the branch this one was cut from: which branch should the pull request merge into? Then: `gh pr create --base <that branch> --head %s --title %s --body-file %s` (premise: %s/logs/HEAD:1)",
			base.ShownName(d.branch), nextQuote(d.branch), nextQuote(d.subject), nextQuote(bodyFile), base.ShownName(d.GitDir)), "base-confirm")
	}
	url, ok := d.ghSays("pr", "create", "--base", d.cut, "--head", d.branch, "--title", d.subject, "--body-file", bodyFile)
	if !ok {
		return d.pending("DECIDE pr-failed "+base.ShownName(d.Dir+"/pr.err"), "pr-failed")
	}
	if at := strings.LastIndexByte(url, '\n'); at >= 0 {
		url = url[at+1:]
	}
	if !pullPlainWord(url) {
		fmt.Fprintf(w.Stderr, "pull: gh opened a pull request and printed no address: %q\n", url)
		return d.pending("DECIDE pr-failed "+base.ShownName(d.Dir+"/pr.err"), "pr-failed")
	}
	return d.done(url, "opened")
}

// ghSays runs gh and keeps what it wrote on its error stream in the run's pr.err.
func (d *pullDelivery) ghSays(args ...string) (said string, ok bool) {
	out := d.gh(args...)
	told := out.Stderr
	if out.Err != nil {
		told = append(told, (out.Err.Error() + "\n")...)
	}
	if err := d.W.FS.WriteFile(d.Dir+"/pr.err", told, 0o644); err != nil {
		fmt.Fprintf(d.W.Stderr, "pull: what gh printed could not be kept (%v): %s\n", err, base.ShownName(base.TrimSpaceC(string(told))))
	}
	return strings.TrimRight(string(out.Stdout), "\r\n"), out.Err == nil && out.Exit == 0
}

// pending ends a step whose commit is made and that waits for the session or the operator.
func (d *pullDelivery) pending(line, outcome string) base.Result {
	fmt.Fprintln(d.W.Stdout, line)
	return pullPending(d.W, "deliver", outcome)
}

func (d *pullDelivery) done(url, how string) base.Result {
	if len(d.hooked.Paths) > 0 { // its edits are in the pull request now, as the operator asked
		if err := d.W.FS.Remove(d.commitFile()); err != nil {
			fmt.Fprintf(d.W.Stderr, "pull: %s could not be removed; a later pull may stop on it: %v\n", base.ShownName(d.commitFile()), err)
		}
	}
	fmt.Fprintf(d.W.Stdout, "DECIDE pr %s %s\n", base.ShownName(url), how)
	return base.Result{Values: map[string]string{"outcome": "delivered"}}
}
