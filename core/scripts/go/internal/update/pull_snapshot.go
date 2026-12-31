package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullBmadRel is the record of the BMAD manifest that the last delivered pull was checked with.
const pullBmadRel = "_bmad-output/ai-dlc-update/bmad-manifest-digest"

// pullKept is every record an earlier step of a pull left. Each is read before a step writes anything; one that does not
// parse stops the step.
type pullKept struct {
	Snapshot     pullSnapshot // Theirs "" for none, and so for the others
	Writes       pullWrites
	Delivered    string
	Hard         pullHard
	HasHard      bool
	DroppedFor   string
	Dropped      []pullDropped
	RetakenFor   string
	Retaken      []pullRerecorded
	DecidedFor   string // the theirs the decisions file belongs to
	Restarted    pullRestarted
	HasRestarted bool
}

// closed: no step named for theirs, but an apply, may write the record of what a pull wrote. It is of
// another release that is not delivered, and guards that one's files: also beside a snapshot of theirs, for the shell takes none on an update
// branch. Or it is of theirs, which is delivered while another has begun: what changed since is not of theirs, and the record written again
// would drop the mark of its delivery.
func (k pullKept) closed(theirs string) bool {
	return k.others(theirs) || k.Writes.Theirs == theirs && theirs == k.Delivered && k.Snapshot.Theirs != "" && k.Snapshot.Theirs != theirs
}

// others: the record of what a pull wrote is of another release, which is not delivered.
func (k pullKept) others(theirs string) bool {
	on := k.Writes.Theirs
	return on != "" && on != theirs && on != k.Delivered
}

func pullKeptRead(w base.World, gitDir string) (k pullKept, err error) {
	for _, r := range []struct {
		name  string
		parse func([]byte) error
	}{
		{"dirty-snapshot", func(b []byte) (err error) { k.Snapshot, err = pullSnapshotParse(b); return }},
		{"pull-writes", func(b []byte) (err error) { k.Writes, err = pullWritesParse(b); return }},
		{"pull-writes.delivered", func(b []byte) (err error) { k.Delivered, err = pullOneID(b); return }},
		{"pull-writes.rerecorded", func(b []byte) (err error) { k.RetakenFor, k.Retaken, err = pullRerecordedParse(b); return }},
		{"hard-remedies", func(b []byte) (err error) { k.Hard, err = pullHardParse(b); k.HasHard = true; return }},
		{"hard-remedies.dropped", func(b []byte) (err error) { k.DroppedFor, k.Dropped, err = pullDroppedParse(b); return }},
		{"decisions-theirs", func(b []byte) (err error) { k.DecidedFor, err = pullOneID(b); return }},
		{"report-restarted", func(b []byte) (err error) { k.Restarted, err = pullRestartedParse(b); k.HasRestarted = true; return }},
	} {
		path := pullRunsFile(gitDir, r.name)
		text, there, err := pullReadThere(w, path)
		if err != nil {
			return pullKept{}, err
		}
		if there {
			if err := r.parse(text); err != nil {
				return pullKept{}, fmt.Errorf("%s: %w", base.ShownName(path), err)
			}
		}
	}
	return k, nil
}

// pullAlways is the files a pull always commits, whoever changed them.
func pullAlways(w base.World, gitDir, theirs string) ([]string, error) {
	added, err := SelfupArtifacts(w, gitDir, theirs)
	return pullAlwaysOf(added), err
}

func pullAlwaysOf(added []string) []string {
	return append([]string{ReportRel, KeyDecisionsRel, LedgerFile, StampRel, pullAnswersRel, LedgerArchiveFile, pullBmadRel, KeyRegisterRel}, added...)
}

// pullSnapTaken is what became of the snapshot.
type pullSnapTaken struct {
	Step     pullSnapStep
	OnBranch bool     // the project is on an update branch
	Carried  bool     // the undelivered pull's decisions and answers are this theirs's too
	Rows     []string // NOTE lines to print
	Told     []string // for the error stream
	Gone     []string // the records of the delivered pull, to remove once its decisions are gone too
}

// pullSnapshotTake records the project's own changes before a pull's first write. again is the command of the apply it is part of, and deliver the one that delivers it. always is pullAlways's answer; own takes what
// this pull resolved in an override out of the rows, and gives the overrides' record. The snapshot is the last file
// that says "this theirs": a step that fails before it is written is repeated whole by the next try.
func pullSnapshotTake(r *pullRun, k pullKept, theirs, again, deliver string, marked bool, always []string, own func([]pullStatusRow) ([]pullStatusRow, []byte, error)) (pullSnapTaken, error) {
	w, file := r.W, func(name string) string { return pullRunsFile(r.GitDir, name) }
	branch, err := pullBranch(r.Proj)
	if err != nil {
		return pullSnapTaken{}, err
	}
	ran := false
	if k.Snapshot.Theirs == theirs {
		if ran, err = pullApplyRan(w, r.GitDir, k.Snapshot.Run); err != nil {
			return pullSnapTaken{}, err
		}
	}
	t := pullSnapTaken{Step: pullSnapChoose(branch, k.Snapshot.Theirs, k.Delivered, k.Writes.Theirs, theirs, marked, ran), OnBranch: strings.HasPrefix(branch, pullBranchPrefix)}
	if on := k.Writes.Theirs; t.OnBranch && k.others(theirs) && len(k.Writes.Rows) > 0 {
		return t, &pullRefused{What: "apply-pull-unfinished", Exit: 1, Told: fmt.Sprintf(
			"the project is on the branch %s, and the update to %s, whose files are recorded here, is not delivered. Nothing was written. End it (%s), or change to the branch your work goes to, then run %s.",
			base.ShownName(branch), on, pullFinishThat(r.Proj, on), again)}
	}
	stays := t.Step == pullSnapKeep || t.Step == pullSnapRetry
	if stays && !k.others(theirs) {
		return t, nil
	}
	if t.Step == pullSnapAgain {
		t.Rows = append(t.Rows, "NOTE pull-delivered-retry an update to this theirs is committed already; its record of the pull's writes is dropped and a fresh snapshot is taken. If a branch "+pullBranchPrefix+"… still holds that commit and its pull request is not merged, do not go on here: `git stash push -u` puts what this run wrote aside, with your own uncommitted changes; where the project ignores "+applyMarkerRel+", `rm -f -- "+applyMarkerRel+"` too; then check that branch out and run "+deliver+" there. After it, take back from the stash the files that you had changed yourself and the update had not: `git --literal-pathspecs restore --source='stash@{0}' -- <path>`, or `git --literal-pathspecs restore --source='stash@{0}^3' -- <path>` for one that was untracked. Where the update had changed the file too, make your edit again by hand once the pull request is merged, for a deliver refuses while such a file is edited: `git show 'stash@{0}:<path>'` prints the file with both")
	}
	rows, err := pullStatusNow(r.Proj, true)
	if err != nil {
		return t, err
	}
	dirty := map[string]bool{}
	for _, row := range rows {
		dirty[row.Path] = true
	}
	left, err := pullUnfinishedOf(k.Writes, k.Delivered, theirs, dirty, func(p string) (string, error) { return pullHeld(r.Proj, p) })
	if err != nil {
		return t, err
	}
	if len(left) > 0 {
		stop := &pullRefused{What: "apply-pull-unfinished", Exit: 1, Told: fmt.Sprintf(
			"%d file(s) above are still uncommitted at the content the pull to %s wrote: that pull is unfinished. Nothing was written. End it (%s), or discard its writes to those files yourself, then run %s.",
			len(left), k.Writes.Theirs, pullFinishThat(r.Proj, k.Writes.Theirs), again)}
		for _, p := range left {
			stop.Rows = append(stop.Rows, "NOTE pull-writes-unfinished "+base.ShownName(p)+" theirs "+k.Writes.Theirs)
		}
		return t, stop
	}
	if stays {
		return t, nil
	}
	carry := false
	if t.Step == pullSnapFresh && k.Snapshot.Theirs != "" && k.HasHard {
		ok, why, err := pullHardStands(w, r.Proj, r.GitDir, k, always)
		if err != nil {
			return t, err
		}
		// Within one theirs the remedies go on, whatever the project committed between a question and its answer.
		if same := k.Snapshot.Theirs == theirs && k.Hard.Known && k.Hard.Run == k.Snapshot.Run; same {
			ok = true
		}
		if carry = ok && (k.Writes.Theirs == "" || k.Writes.Theirs == k.Delivered); carry {
			rows = pullCarry(rows, k.Snapshot.Rows, k.Hard.Paths)
		} else if why != "" {
			if err := pullHardDrop(w, r.Proj, r.GitDir, k, theirs, why); err != nil {
				return t, err
			}
		}
	}
	rows, overrides, err := own(rows)
	if err != nil {
		return t, err
	}
	ignored, err := pullIgnoredNow(r.Proj)
	if err != nil {
		return t, err
	}
	if err := w.FS.Remove(pullCommitAt(r.GitDir, theirs)); err != nil { // of a commit made for an earlier pull to theirs
		return t, err
	}
	type write struct {
		name string
		text []byte
	}
	writes := []write{
		{"dirty-snapshot.ignored", pullIgnoredFormat(pullIgnored{Theirs: theirs, Run: r.Name, Paths: ignored})},
		{"dirty-snapshot.overrides", overrides},
	}
	// With no record of whose the decisions are, nothing shows that they are this pull's.
	if t.Carried = carry && k.DecidedFor != ""; t.Carried {
		writes = append(writes, write{"decisions-theirs", []byte(theirs + "\n")})
	}
	writes = append(writes, write{"dirty-snapshot", pullSnapshotFormat(pullSnapshot{Theirs: theirs, Run: r.Name, Rows: rows})})
	for _, x := range writes {
		if err := w.FS.WriteFile(file(x.name), x.text, 0o644); err != nil {
			return t, fmt.Errorf("%s could not be written: %w", base.ShownName(file(x.name)), err)
		}
	}
	if carry {
		k.Hard.Run = r.Name
		if err := w.FS.WriteFile(file("hard-remedies"), pullHardFormat(k.Hard), 0o644); err != nil {
			t.Told = append(t.Told, fmt.Sprintf("the hard-remedies record could not be given this snapshot's run; a later change of theirs does not carry its paths: %v", err))
		}
	}
	if t.Step == pullSnapAgain {
		t.Gone = []string{"pull-writes", "pull-writes.delivered"}
		if k.Restarted.Delivered && k.Restarted.Theirs == theirs {
			t.Gone = append([]string{"report-restarted"}, t.Gone...)
		}
	}
	return t, nil
}

// pullDeliveredGone removes the records of a delivered pull that is applied again. It comes after its decisions are gone, and the mark of the
// delivery goes last: while it stands, the next try does all of this again.
func pullDeliveredGone(r *pullRun, took pullSnapTaken) error {
	for _, name := range took.Gone {
		if err := r.W.FS.Remove(pullRunsFile(r.GitDir, name)); err != nil {
			return fmt.Errorf("%s could not be removed: %w", base.ShownName(pullRunsFile(r.GitDir, name)), err)
		}
	}
	return nil
}

// pullStampNames: the stamp can be read and names theirs, whole or by its start.
func pullStampNames(p Proj, theirs string) bool {
	stamp, _, err := StampRead(p)
	return err == nil && stamp.names(theirs)
}

func (s Stamp) names(theirs string) bool {
	at := s.Commit.Value
	return len(at) >= 7 && strings.HasPrefix(theirs, at)
}

// pullHeadStamp is the stamp in the project's commit; without one it names nothing.
func pullHeadStamp(p Proj) (Stamp, error) {
	id, there, err := p.Head(StampRel)
	if err != nil || !there {
		return Stamp{}, err
	}
	out := p.Git(nil, "cat-file", "blob", id)
	if out.Err != nil || out.Exit != 0 {
		return Stamp{}, fmt.Errorf("the stamp in the project's commit could not be read%s", distSaid(out))
	}
	return StampParse(out.Stdout)
}

// pullFinishThat is the commands that end the pull to theirs: its finish, unless the stamp names it already and no mark stands, and its
// deliver, on its own branch. Its base is in the record of its report; without that record no whole command can be printed. What cannot be
// read leaves the finish in: it says itself what it finds.
func pullFinishThat(p Proj, theirs string) string {
	to := ""
	if branch, err := pullBranch(p); err == nil && !strings.HasPrefix(branch, pullBranchPrefix) {
		to = "on the " + pullBranchPrefix + "* branch it was made on: "
	}
	verbs := []string{PullFinishVerb, PullDeliverVerb}
	if flying, err := record.StatefileApplying(p.w); err == nil && !flying && pullStampNames(p, theirs) {
		verbs = verbs[1:]
	}
	rec, found, err := ReportRecordRead(p.w)
	if err != nil || !found || rec.TheirsCommit != theirs || !pullIsID(rec.BaseCommit) {
		for i, verb := range verbs {
			verbs[i] = applyRun(verb)
		}
		return to + strings.Join(verbs, " and then ") + ", with its base and its theirs after it; this project holds no record of its base" + pullBaseShown(p, theirs)
	}
	for i, verb := range verbs {
		if verbs[i] = applyRun(verb, rec.BaseCommit, theirs); verb == PullFinishVerb {
			verbs[i] += applyCarriedHint
		}
	}
	return to + strings.Join(verbs, ", then ")
}

// pullBaseShown is where the project's own commits name the base of the pull to theirs: the stamp before the commit that wrote theirs,
// or the one of now, when that is not committed. "" when no commit holds a stamp.
func pullBaseShown(p Proj, theirs string) string {
	at, _, err := pullBaseStamp(p, theirs)
	if err != nil || at == "" {
		return ""
	}
	return " (the `commit` line of `git show " + at + ":" + StampRel + "` names it)"
}

// pullBaseStamp is that stamp and the commit it stands in, "" for none.
func pullBaseStamp(p Proj, theirs string) (at string, stamp Stamp, err error) {
	head, err := pullHeadStamp(p)
	if err != nil || head.Commit.Value == "" {
		return "", Stamp{}, err
	}
	if !head.names(theirs) {
		return "HEAD", head, nil
	}
	out := p.Git(nil, "log", "-1", "--format=%H", "--no-ext-diff", "--no-textconv", "-G^commit:", "--", StampRel) // a self-update changes the stamp and not that line
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !pullIsID(id) {
		return "", Stamp{}, pullGitFailed("log", out)
	}
	own := p.Git(nil, "cat-file", "commit", id)
	if own.Err != nil || own.Exit != 0 {
		return "", Stamp{}, pullGitFailed("cat-file", own)
	}
	if head, _, _ := strings.Cut(string(own.Stdout), "\n\n"); !strings.Contains(head, "\nparent ") {
		return "", Stamp{}, nil // the project's first commit
	}
	at = id + "^"
	held := p.Git(nil, "ls-tree", at, "--", StampRel)
	if held.Err != nil || held.Exit != 0 {
		return "", Stamp{}, fmt.Errorf("the project's commit before this update cannot be read. In a shallow clone `git fetch --unshallow` brings it: %w", pullGitFailed("ls-tree", held))
	}
	if len(held.Stdout) == 0 {
		return "", Stamp{}, nil
	}
	was := p.Git(nil, "show", at+":"+StampRel)
	if was.Err != nil || was.Exit != 0 {
		return "", Stamp{}, pullGitFailed("show", was)
	}
	if stamp, err = StampParse(was.Stdout); err != nil || stamp.Commit.Value == "" {
		return "", Stamp{}, err
	}
	return at, stamp, nil
}

// pullBranch is the branch the project is on, "" for none.
func pullBranch(p Proj) (string, error) {
	out := p.Git(nil, "symbolic-ref", "-q", "HEAD")
	if out.Err == nil && out.Exit == 1 {
		return "", nil
	}
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("the project's branch could not be read%s", distSaid(out))
	}
	return strings.TrimPrefix(strings.TrimSuffix(string(out.Stdout), "\n"), "refs/heads/"), nil
}

// pullHeadID is the project's commit, "" for none.
func pullHeadID(p Proj) (string, error) {
	out := p.Git(nil, "rev-parse", "-q", "--verify", "HEAD")
	if out.Err == nil && out.Exit == 1 {
		return "", nil
	}
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !pullIsID(id) {
		return "", fmt.Errorf("the project's commit could not be read%s", distSaid(out))
	}
	return id, nil
}
