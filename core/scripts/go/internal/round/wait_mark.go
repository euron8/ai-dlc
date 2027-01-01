package round

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The mark is a writer's own last act on its file, not a wait: it reads no root, creates no state directory,
// registers no wait and charges nothing. It checks the file, then writes it back closed by one sealed marker
// line, and records the bytes it wrote as a program's seal row in each ledger that held a row of the file: the one
// beside it, and the main checkout's when the file stands in another worktree.
//
// Everything that can start a command (git, for a file in another worktree; the replay of a record's
// derivations) happens before the write. The write and the seal row are one section under a mutex that the
// verb's exit function also takes: a program told to stop either finds the section not yet entered, and then
// nothing is written, or waits for it to finish, and then file and row are both there. Nothing in the
// section starts a command, takes a lock or sleeps.
//
// One mark reads more: an unsharded party seat of a files-axis step reads the stories directory its schema declares,
// in the tree the file is in, and leaves the round's cover record beside the seat files. Its listing is made before
// the write and the record is written after the seat file.

// waitMarkRefusal ends a mark that wrote nothing.
type waitMarkRefusal struct {
	exit  int
	cause string
	text  string
}

func waitMarkNo(exit int, cause, format string, a ...any) *waitMarkRefusal {
	return &waitMarkRefusal{exit: exit, cause: cause, text: fmt.Sprintf(format, a...)}
}

// waitMarkJob is one mark while it is being checked.
type waitMarkJob struct {
	w        base.World
	words    waitMarkWords
	verb     string               // the verb's text, as a line names it
	path     string               // the file's absolute path as spelled, no link resolved
	snapshot []byte               // the file as first read
	src      []byte               // the bytes the marker goes under: the snapshot, or its replayed copy
	keep     bool                 // the file's last line is not a marker of this call's token, so it stays
	main     string               // the main checkout, when the file is in another worktree of it; "" for none
	unasked  string               // why no other checkout's ledger could be asked about the file; "" when none had to be
	state    string               // the state directory its row is named under; "" for none
	rowed    bool                 // the file had a seal row, so the written bytes get a program row
	mainRow  *record.ArtifactSeal // the newest row the main checkout's ledger holds of the file; nil for none
	review   bool
	place    seal.ReviewPlace // with review
	part     bool             // a remediator's part
	deadline time.Time
}

func waitMarkRun(w base.World, args []string) base.Result {
	words, why := waitMarkParse(args)
	verb := WaitMarkVerb
	if words.Repair {
		verb = WaitMarkRepairVerb
	}
	j := &waitMarkJob{w: w, words: words, verb: verb, deadline: w.Now().Add(waitMarkDeadlineSeconds * time.Second)}
	if why != "" {
		return j.refused(waitMarkNo(2, waitMarkCauseUsage, "%s", why))
	}

	var mu sync.Mutex
	closing := false
	w.AtExit(func(base.World) {
		mu.Lock()
		closing = true
		mu.Unlock()
	})

	if no := j.check(); no != nil {
		return j.refused(no)
	}
	words = j.words
	out, line := waitMarkWritten(j.src, j.keep, words.Token, words.Fields, words.Tail)
	if _, ok := waitMarked(out, words.Token); !ok {
		return j.refused(waitMarkNo(1, waitMarkCauseFence, "the marker would not be the last line a wait accepts (the body ends inside an unclosed fence, or carries a carriage return). Close the fence first."))
	}
	if waitSealOf(out) != waitSealSealed {
		return j.refused(waitMarkNo(2, waitMarkCauseEnv, "the written seal does not read back as sealed."))
	}
	// The round's cover record is decided before the seat file is written: after it, the file marked here would
	// read as a finished seat of a round already running.
	var cover coverPlan
	if !words.Repair {
		var err error
		if cover, err = coverOfMark(w, j.path, words.Fields); err != nil {
			return j.refused(waitMarkNo(2, waitMarkCauseEnv, "the cover record of the round cannot be prepared: %s. Repair what that names, then mark again.", waitDeliverOneLine(err.Error())))
		}
	}
	if no := j.rehearse(out); no != nil {
		return j.refused(no)
	}
	now, err := w.FS.ReadFile(words.File)
	if err != nil || !bytes.Equal(now, j.snapshot) {
		return j.refused(waitMarkNo(2, waitMarkCauseMoved, "'%s' changed while it was being checked; mark it again once nothing else writes it.", base.ShownName(words.File)))
	}

	mu.Lock()
	defer mu.Unlock()
	if closing {
		return j.refused(waitMarkNo(2, waitMarkCauseStopped, "the program was told to stop before '%s' was written; mark it again.", base.ShownName(words.File)))
	}
	if err := w.FS.WriteFile(words.File, out, 0o644); err != nil {
		return j.refused(waitMarkNo(2, waitMarkCauseFile, "cannot replace %s: %s.", base.ShownName(words.File), waitDeliverOneLine(err.Error())))
	}
	coverErr := cover.put(w)
	if coverErr != nil {
		fmt.Fprintf(w.Stderr, "FAIL: %s: %s was replaced, but the cover record %s was not written (%s), so the round's coverage is not recorded. To go on: delete that cover record if one stands, then mark the seat again.\n", verb, base.ShownName(words.File), base.ShownName(cover.path), waitDeliverOneLine(coverErr.Error()))
	}
	if done, missed, why := j.recordAll(w, out); why != "" {
		if done != "" {
			again := "" // the bytes may have changed since the first row was taken: then no ledger records them
			if now, err := w.FS.ReadFile(words.File); err == nil && bytes.Equal(now, out) {
				again = seal.Sha(out)
			}
			fmt.Fprintf(w.Stderr, "FAIL: %s: %s was replaced and its seal row was recorded in %s, but none was recorded in %s (%s): only the first holds a row of the marked bytes, and a wait that reads the second refuses the file. To go on: %s\n", verb, base.ShownName(words.File), base.ShownName(done), base.ShownName(missed), base.ShownName(why), j.remedy(waitDirName(missed), again))
		} else {
			fmt.Fprintf(w.Stderr, "FAIL: %s: %s was replaced, but no seal row was recorded for it (%s), so its readers refuse the file unless another mark has recorded one. To go on: %s\n", verb, base.ShownName(words.File), base.ShownName(why), j.remedy(j.placed(), ""))
		}
		return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: waitMarkCauseNoRow}}
	}
	if j.rowed || j.mainRow != nil {
		if why, err := j.asked(w); err != nil || why != "" {
			if err != nil {
				why = "whether they take it could not be told: " + waitDeliverOneLine(err.Error())
			}
			fmt.Fprintf(w.Stderr, "FAIL: %s: %s was replaced and its seal row was recorded, but a wait would not take it: %s. To go on: %s\n", verb, base.ShownName(words.File), base.ShownName(why), j.remedy(j.placed(), ""))
			return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: waitMarkCauseNoRow}}
		}
	}
	// The last look: the readers were asked about a seal row, and this file may have none.
	if now, err := w.FS.ReadFile(words.File); err != nil || !bytes.Equal(now, out) {
		why := "it no longer holds the bytes this mark wrote"
		if err != nil {
			why = "it cannot be read again: " + waitDeliverOneLine(err.Error())
		}
		fmt.Fprintf(w.Stderr, "FAIL: %s: %s was replaced by its marked text, and at the end of this call %s, so this mark does not stand. To go on: once nothing else writes the file, mark it again; that mark says what to do where no ledger records its bytes.\n", verb, base.ShownName(words.File), why)
		return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: waitMarkCauseLate}}
	}
	j.warnSpelling()
	if j.unasked != "" {
		j.warn("'%s' is marked, and no other checkout's ledger was asked about it: %s. A wait from another project whose ledger holds a row of this file refuses it.", base.ShownName(words.File), j.unasked)
	}
	if coverErr != nil {
		return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: waitMarkCauseFile}}
	}
	fmt.Fprintf(w.Stdout, "%s %s -- %s\n", WaitWordMarked, base.ShownName(words.File), line)
	return base.Result{Values: map[string]string{WaitValueLine: line}}
}

func (j *waitMarkJob) refused(no *waitMarkRefusal) base.Result {
	fmt.Fprintf(j.w.Stderr, "FAIL: %s: %s Nothing was written.\n", j.verb, no.text)
	return base.Result{Exit: no.exit, Values: map[string]string{WaitValueRefused: no.cause}}
}

func (j *waitMarkJob) warn(format string, a ...any) {
	fmt.Fprintf(j.w.Stderr, "WARN: %s: %s\n", j.verb, fmt.Sprintf(format, a...))
}

// quiet is the World with what a called check prints kept in out.
func (j *waitMarkJob) quiet(out *bytes.Buffer) base.World {
	w := j.w
	w.Stdout, w.Stderr = out, out
	return w
}

// check runs every check of the mark, in order, and leaves in j what the write needs.
func (j *waitMarkJob) check() *waitMarkRefusal {
	w, m := j.w, &j.words
	info, err := w.FS.Stat(m.File)
	switch {
	case err != nil || !info.IsRegular:
		return waitMarkNo(2, waitMarkCauseFile, "'%s' is not a file that can be read; write the findings first, then mark.", base.ShownName(m.File))
	case info.Size == 0:
		return waitMarkNo(1, waitMarkCauseFile, "'%s' is empty; write the findings first, then mark.", base.ShownName(m.File))
	}
	var ok bool
	if j.path, ok = waitMarkLogical(w.Cwd, m.File); !ok {
		return waitMarkNo(2, waitMarkCauseUsage, "'%s' steps up out of a directory (..); name the file by a path with no such step.", base.ShownName(m.File))
	}
	phys, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, m.File)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseFile, "'%s' cannot be placed: %s.", base.ShownName(m.File), waitDeliverOneLine(err.Error()))
	}
	// The marker this writes into the file is read back by every wait and by the gate, so a path that ends a line
	// is refused and not quoted: a quote would print on one line and still leave the marker unreadable. Every
	// character that ends a line is refused, not only a line feed, and a tab alone ends no line and passes.
	for _, spelled := range []string{m.File, j.path, phys} {
		if waitMarkEndsLine(spelled) {
			return waitMarkNo(2, waitMarkCauseUsage, "the path '%s' holds a line end or another control character, or is not UTF-8; name the file and its directories without one.", base.ShownName(spelled))
		}
	}
	if asked != phys && (waitMarkJudged(j.path) || waitMarkJudged(asked) || waitMarkJudged(phys)) {
		same, err := j.rowAsAsked(asked, phys)
		if err != nil {
			return waitMarkNo(2, waitMarkCauseEnv, "'%s' is stored as %s, and whether its seal row names it as it was given could not be told: %s. Repair what that names, then mark again.", base.ShownName(m.File), base.ShownName(phys), waitDeliverOneLine(err.Error()))
		}
		if !same {
			return waitMarkNo(2, waitMarkCauseUsage, "'%s' is stored as %s, and a mark under any other spelling of that name would leave the file with no seal row under its own; name the file by that path.", base.ShownName(m.File), base.ShownName(phys))
		}
	}
	if m.Repair {
		for _, at := range [][2]string{{j.path, m.File}, {phys, phys}} {
			if key, ok := waitMarkSeatShard(at[0]); ok {
				return waitMarkNo(2, waitMarkCauseUsage, "'%s' is a review's or an adversary's shard, not a repair record: closed as a repair it would be marked with no check of it. A shard closes with a seat's mark; run: %s.",
					base.ShownName(m.File), base.EngineCommand(record.EngineDir(j.w), WaitMarkVerb, waitBeatWord(at[1]), "<step>", "<seat>", key, WaitFindingsField+"<n>"))
			}
		}
	}
	hidden := waitMarkHidden(j.path, phys)
	if state := waitMarkState(j.path); state != "" && !hidden {
		// the file's rows are looked for, and written, under the state directory its spelling names
		at, err := base.PhysicalPath(w.FS, w.Cwd, state)
		hidden = err != nil || at != waitMarkState(phys)
	}
	if hidden {
		return waitMarkNo(2, waitMarkCauseUsage, "'%s' is stored as, or leads through a link to, %s, and its own spelling does not say what that file is or whose it is, so it would be marked with no check of it or no seal row; name the file by that path.", base.ShownName(m.File), base.ShownName(phys))
	}
	serial, isSerial := waitMarkSerialFile(j.path)
	if len(m.Check) > 0 && !(isSerial && serial == WaitGateQA) {
		return waitMarkNo(2, waitMarkCauseUsage, "%s is read only for a serial validation, docs"+"/reviews/s<N>/<story-index>-qa-validation[-p<M>].md, and '%s' is none; mark it without those words.", m.Check[0], base.ShownName(m.File))
	}
	if j.snapshot, err = w.FS.ReadFile(m.File); err != nil || len(j.snapshot) == 0 {
		return waitMarkNo(2, waitMarkCauseFile, "cannot take a snapshot of %s.", base.ShownName(m.File))
	}
	if !waitPlain(j.snapshot) {
		return waitMarkNo(1, waitMarkCauseFile, "'%s' is no text: it holds a NUL byte or bytes that are not UTF-8, and no wait takes a marker in it. Write it as UTF-8 text, then mark.", base.ShownName(m.File))
	}
	j.src = j.snapshot

	gate := ""
	if !m.Repair {
		gate, j.review = waitReviewGate(waitBaseName(waitDirName(j.path)))
	}
	if j.review {
		if no := j.checkReview(gate); no != nil {
			return no
		}
	} else if no := j.checkRow(phys); no != nil {
		return no
	}
	_, marked := waitMarked(j.src, m.Token)
	j.keep = !marked

	if no := j.checkout(phys); no != nil {
		return no
	}
	if no := j.checkMainRow(); no != nil {
		return no
	}
	if m.Repair || j.part {
		if no := j.replay(); no != nil {
			return no
		}
	}
	if m.Repair {
		if no := j.sources(); no != nil {
			return no
		}
	}
	if !m.Repair && !j.review && waitMarkShardFile(j.path) {
		if no := j.checkShard(); no != nil {
			return no
		}
	}
	if !m.Repair && !j.review && isSerial {
		return j.checkSerial(serial, phys)
	}
	return nil
}

// checkReview holds a review shard to its key, to the merge's own check of it and to its seal row.
func (j *waitMarkJob) checkReview(gate string) *waitMarkRefusal {
	w, m := j.w, &j.words
	const restore = "re-dispatch the reviewer for that shard, which rewrites it with Write and marks it again; never amend a review shard through Bash or a lead Write/Edit."
	key, ok := waitReviewKey(waitBaseName(j.path))
	if !ok {
		return waitMarkNo(2, waitMarkCauseUsage, "'%s' is not a review shard name (<ordinal>.md, cross.md or cross-<g>.md).", base.ShownName(m.File))
	}
	if waitIndex(m.Fields, "key=") >= 0 || waitIndex(m.Fields, "sha=") >= 0 {
		return waitMarkNo(2, waitMarkCauseUsage, "a marker field carries key= or sha=; the mark writes both itself (key=%s from the file name). Pass <step> <seat> %s %s<n>.", key, key, WaitFindingsField)
	}
	fields := waitWords(m.Fields)
	if len(fields) != 3 || fields[0] == "" || m.Fields != fields[0]+" "+fields[1]+" "+fields[2] {
		return waitMarkNo(2, waitMarkCauseUsage, "a review shard's marker takes exactly <step> <seat> <shard> %s<n> (got '%s'); <shard> is the file's key, %s.", WaitFindingsField, base.ShownName(m.Fields), key)
	}
	if !waitReviewKeySame(fields[2], key) {
		return waitMarkNo(1, waitMarkCauseKey, "the <shard> field '%s' is not this file's key, %s (the shard's own file name without .md); mark it as <step> <seat> %s %s<n>.", base.ShownName(fields[2]), key, key, WaitFindingsField)
	}
	m.Fields += " key=" + key

	var out bytes.Buffer
	switch r := MergeReviewCheckShard(j.quiet(&out), waitDirName(j.path), gate, m.File, j.snapshot, m.Findings); r.Exit {
	case 0:
	case 1:
		return waitMarkNo(1, waitMarkCauseCheck, "the merge's own check refused the shard; fix every line below, then mark again:\n%s", out.String())
	default:
		return waitMarkNo(2, waitMarkCauseEnv, "the merge's own check of the shard could not run, so the shard is not marked:\n%s", out.String())
	}
	ans, err := seal.ReviewShard(w, m.File, false)
	switch {
	case err != nil:
		return waitMarkNo(2, waitMarkCauseEnv, "%v; repair the environment, then mark again.", base.ShownName(err.Error()))
	case ans.Status != seal.ReviewSound:
		return waitMarkNo(1, waitMarkCauseSeal, "%s; %s", base.ShownName(ans.Text), restore)
	}
	now, err := w.FS.ReadFile(m.File)
	if err != nil || !bytes.Equal(now, j.snapshot) {
		return waitMarkNo(2, waitMarkCauseMoved, "'%s' changed while it was being checked; mark it again once nothing else writes it.", base.ShownName(m.File))
	}
	if ans.Place.State == "" {
		return waitMarkNo(2, waitMarkCauseEnv, "the ledger for '%s' cannot be located.", base.ShownName(m.File))
	}
	j.place, j.rowed = ans.Place, true
	return nil
}

// checkRow reads a part's words from its path and holds a file with a seal row to the bytes that row records.
func (j *waitMarkJob) checkRow(phys string) *waitMarkRefusal {
	w, m := j.w, &j.words
	if step, shard, ok := waitPartWords(j.path); ok {
		if m.Repair {
			return waitMarkNo(2, waitMarkCauseUsage, "'%s' is one remediator's part of the round %s, not a repair record: a record joined from a part closed as a repair is refused. A part closes with a seat's mark; run: %s.",
				base.ShownName(m.File), base.ShownName(waitBaseName(waitDirName(j.path))), base.EngineCommand(record.EngineDir(w), WaitMarkVerb, waitBeatWord(m.File), step, WaitRemediatorSeat, shard, WaitFindingsField+"<n>"))
		}
		j.part = true
		m.Fields = step + " " + WaitRemediatorSeat + " " + shard
	}
	if j.state = waitMarkState(j.path); j.state == "" {
		return nil
	}
	row, ok, err := seal.NewestRow(w, j.state, m.File)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "its seal row could not be read: %v", base.ShownName(err.Error()))
	}
	if !ok {
		return nil
	}
	j.rowed = true
	if have, holds := seal.Holds(row, j.snapshot); !holds {
		return waitMarkNo(1, waitMarkCauseSeal, "'%s' is not the bytes its newest seal row records (%s; on disk %s), so it changed after the last Write or Edit that ledger holds. The mark never seals such bytes: %s", base.ShownName(m.File), row.SHA256, have, j.remedy(j.ownRemedy(phys)))
	}
	return nil
}

// remedy is what to do about a file that a ledger does not record as it stands. root is the checkout that keeps that
// ledger, "" for a file with one ledger: a write is recorded where its session works, and nowhere else. again is
// the hash of the file's bytes where another ledger records them, so that they are written again and nothing is put
// back; it is named, for the file may change before the reader acts.
func (j *waitMarkJob) remedy(root, again string) string {
	same := " with the bytes of sha256 " + again + ", which it has now and another ledger records"
	who, from := "", ""
	if root != "" {
		who = "a session that works in " + base.ShownName(root)
		from = " by " + who
	}
	switch {
	case j.review:
		return "re-dispatch the reviewer for that shard" + from + ", which rewrites it with Write and marks it again; never amend a review shard through Bash or a lead Write/Edit."
	case !j.part && waitMarkShardFile(j.path):
		const lead = "a lead Edit re-seals the bytes but leaves a shard last written by the top-level session, which the merge refuses."
		if again != "" {
			return "have an adversary dispatched" + from + " write the shard again" + same + ", then mark, and merge with a re-run of it (`" + base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>", "--rerun", "<shard>.md@<ISO>") + "`); " + lead
		}
		return "re-dispatch the adversary for that shard" + from + ", then merge with a re-run of it (`" + base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>", "--rerun", "<shard>.md@<ISO>") + "`); " + lead
	case again != "":
		return who + " writes the file again" + same + ", then mark."
	case root != "":
		return who + " restores the file with Edit, then mark."
	}
	return "restore the file with Edit, then mark."
}

// placed is the checkout whose ledger the mark's first row goes to, "" for a file of the main checkout.
func (j *waitMarkJob) placed() string {
	if j.main != "" && j.rowed && !j.review {
		return waitDirName(j.state)
	}
	return j.main
}

// ownRemedy says how to answer a file whose own ledger records other bytes: the checkout to write in, and whether the
// bytes the file has where the main checkout's newest row records them. What cannot be told is left out; the file is refused
// whatever this finds.
func (j *waitMarkJob) ownRemedy(phys string) (root, again string) {
	if no := j.checkout(phys); no != nil || j.main == "" {
		return "", ""
	}
	if row, ok, err := seal.NewestRow(j.w, j.mainState(), j.path); err == nil && ok {
		if have, holds := seal.Holds(row, j.snapshot); holds {
			again = have
		}
	}
	return waitDirName(j.state), again
}

// checkMainRow holds a file of another worktree to the newest row the main checkout's ledger has of it, as checkRow
// does for the ledger beside the file. It stands before any row is written: a mark's row over bytes that were not
// compared would make altered bytes read as sealed. The row is the file's by the file it opens, so the main
// checkout's own file at the same place is another file.
func (j *waitMarkJob) checkMainRow() *waitMarkRefusal {
	if j.main == "" || j.review { // a review shard's own check has read that ledger
		return nil
	}
	row, ok, err := seal.NewestRow(j.w, j.mainState(), j.path)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "its seal row in the main checkout %s could not be read: %v", base.ShownName(j.main), base.ShownName(err.Error()))
	}
	if !ok {
		return nil
	}
	if have, holds := seal.Holds(row, j.snapshot); !holds {
		again := ""
		if j.rowed {
			again = have
		}
		return waitMarkNo(1, waitMarkCauseSeal, "'%s' is not the bytes its newest seal row in the main checkout %s records (%s; on disk %s), so it changed after the last Write or Edit that checkout knows of. The mark never seals such bytes there: %s", base.ShownName(j.words.File), base.ShownName(j.main), row.SHA256, have, j.remedy(j.main, again))
	}
	j.mainRow = &row
	return nil
}

func (j *waitMarkJob) mainState() string { return j.main + "/" + record.OutputName }

// replay re-runs the derivations of a remediator's file that states they were not replayed, or claims a
// replay, in the segment this call closes.
func (j *waitMarkJob) replay() *waitMarkRefusal {
	w, m := j.w, j.words
	if !waitMarkStatesReplay(j.src) {
		return nil
	}
	provisional := append(seal.Body(j.src, j.keep), waitMarkLine(m.Token, m.Fields, "0", m.Tail)...)
	provisional = append(provisional, '\n')
	seg, err := waitJoin.Segments(provisional, m.Repair)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "'%s' states its derivations were not replayed, or replayed, and the segment this call closes could not be read: %v.", base.ShownName(m.File), base.ShownName(err.Error()))
	}
	if len(seg.NotReplayed) == 0 && !seg.Replayed {
		return nil
	}
	o := derive.Options{Targets: []string{m.File}, Deadline: j.deadline}
	if j.state != "" {
		o.Root = waitDirName(j.state)
	}
	// The part may lie in a second worktree, and the caller's GIT_DIR may rightly be its own checkout's.
	rep := derive.Run(base.GitWorld(w), o)
	check := waitProgram + " " + derive.CheckVerb + " " + waitBeatWord(m.File)
	said := "replayed"
	if len(seg.NotReplayed) > 0 {
		said = "not replayed"
	}
	switch rep.Outcome {
	case derive.OutcomeReproduce:
		if len(seg.NotReplayed) > 0 {
			j.src = waitMarkReplayed(j.src, seg.NotReplayed, rep.Checked)
		}
		return nil
	case derive.OutcomeStale:
		failed := waitMarkFailures(rep, 0, 0)
		if len(seg.NotReplayed) == 0 {
			if failed = waitMarkFailures(rep, seg.First, seg.Last); len(failed) == 0 {
				return nil // every failure is in another writer's segment: the join's to judge
			}
		}
		hint := ""
		if defers, err := j.defers(); err != nil {
			hint = " Whether the join takes a deferral here could not be told: " + waitDeliverOneLine(err.Error()) + "."
		} else if defers {
			hint = " Where a fence names your own section file or the document assembled from it, which reads stale until assembly, write 'derivations: deferred to the join (section/subject shard)' instead."
		}
		if len(seg.NotReplayed) == 0 {
			return waitMarkNo(1, waitMarkCauseReplay, "'%s' states 'derivations: replayed <n>' in the block this call seals (lines %d-%d), and a fence inside it does not reproduce: %s -- fix the stale fence (%s names each), replay again, then mark.%s", base.ShownName(m.File), seg.First, seg.Last, waitMarkJoin(failed), check, hint)
		}
		return waitMarkNo(1, waitMarkCauseReplay, "'%s' states 'derivations: not replayed', and the replay this call ran failed: %s -- fix the stale derivation(s) (%s names each), then mark again.%s", base.ShownName(m.File), waitMarkJoin(failed), check, hint)
	}
	why := rep.Refused
	if why == "" {
		why = fmt.Sprintf("%d derivation(s) did not run to completion", rep.Unrun)
	}
	return waitMarkNo(2, waitMarkCauseNoAnswer, "'%s' states 'derivations: %s', and the replay this call ran gave no verdict (%s) -- run the mark again once the fault is gone, or fix the fence, then mark again.", base.ShownName(m.File), said, base.ShownName(why))
}

// waitMarkFailures lists a report's failed derivations and unreadable blocks. With last above 0 only those
// whose line lies in first..last are listed, and one that names no line is always listed.
func waitMarkFailures(rep derive.Report, first, last int) []string {
	in := func(line int) bool { return last == 0 || line == 0 || (line >= first && line <= last) }
	var out []string
	for _, d := range rep.Derivations {
		switch d.Kind {
		case derive.KindReproduced, derive.KindSuperseded, derive.KindLineShift:
			continue
		}
		if in(d.Line) {
			out = append(out, fmt.Sprintf("%s:%d (%s)", base.ShownName(d.Path), d.Line, d.Kind))
		}
	}
	for _, g := range rep.Grammar {
		if in(g.Line) {
			out = append(out, fmt.Sprintf("%s:%d (%s)", base.ShownName(g.Path), g.Line, base.ShownName(g.Text)))
		}
	}
	return out
}

func waitMarkJoin(lines []string) string {
	out := ""
	for i, l := range lines {
		if i == 3 {
			break
		}
		if i > 0 {
			out += "; "
		}
		out += l
	}
	return out
}

// defers says whether the join lets this file defer a derivation to it: its shard directory holds a section
// manifest or a subject, or, for a part, the round keeps its lanes' copies.
func (j *waitMarkJob) defers() (bool, error) {
	dir := waitDirName(j.path)
	if j.words.Repair {
		const md = ".md"
		name := waitBaseName(j.path)
		if waitHasSuffix(name, md) {
			name = name[:len(name)-len(md)]
		}
		dir += "/shards/" + name
	}
	for _, name := range []string{"/sections/.manifest", "/.subject"} {
		info, err := j.w.FS.Stat(dir + name)
		if err != nil && !base.NothingThere(err) {
			return false, err
		}
		if err == nil && info.IsRegular {
			return true, nil
		}
	}
	if j.words.Repair {
		return false, nil
	}
	return waitJoin.LaneCopiesKept(j.w, dir)
}

// sources holds a party repair record to the join's source grammar, in the segment this call closes.
func (j *waitMarkJob) sources() *waitMarkRefusal {
	m := j.words
	name := waitBaseName(j.path)
	if waitIndex(name, "-party") < 0 {
		return nil
	}
	party, err := waitJoin.PartyName(name)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "whether '%s' is a party record could not be asked: %v.", base.ShownName(m.File), base.ShownName(err.Error()))
	}
	if !party {
		return nil
	}
	head, own := waitMarkSegments(seal.Body(j.src, j.keep))
	ownRows, err := waitJoin.SourceRows(name, own)
	var headRows []waitSourceRow
	if err == nil && len(head) > 0 {
		headRows, err = waitJoin.SourceRows(name, head)
	}
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "the source lines of '%s' could not be scanned: %v.", base.ShownName(m.File), base.ShownName(err.Error()))
	}
	var refused []string
	for _, r := range ownRows {
		switch r.Kind {
		case waitSourceBadForm:
			refused = append(refused, joinTold("REFUSED: "+r.Text))
		case waitSourceNoSource:
			switch {
			case !waitMarkOwnRecord(name):
				fmt.Fprintf(j.w.Stderr, "WARN: the join's source check would refuse: %s -- marked all the same: this name is not a round's own <x>-repair[-p<M>].md record.\n", base.ShownName(r.Text))
			case r.NoHeading && len(head) > 0:
				fmt.Fprintf(j.w.Stderr, "WARN: the join's source check may refuse: %s -- marked all the same: the segment this call closes opens under no heading, so this entry continues the one above the last sealed line, and the two are judged as one.\n", base.ShownName(r.Text))
			default:
				refused = append(refused, joinTold("REFUSED: "+r.Text))
			}
		}
	}
	for _, r := range headRows {
		switch r.Kind {
		case waitSourceNoSource:
			fmt.Fprintf(j.w.Stderr, "WARN: the join will refuse: %s -- an entry above the segment this call closes, in an earlier writer's sealed segment; report it to the lead, do not edit it.\n", base.ShownName(r.Text))
		case waitSourceBadForm:
			fmt.Fprintf(j.w.Stderr, "WARN: the join will refuse: %s -- a line above the segment this call closes, in an earlier writer's sealed segment; report it to the lead, do not edit it.\n", base.ShownName(r.Text))
		}
	}
	if len(refused) == 0 {
		return nil
	}
	text := ""
	for _, l := range refused {
		text += l + "\n"
	}
	return waitMarkNo(1, waitMarkCauseSources, "the join's source check refuses these lines and entries of '%s', in the segment this call closes; fix each with Edit, then run the same mark again:\n%sAn entry that applies a seat finding names it 'source: <seat-file>.md#<finding-id>'. An entry carrying 'closes:' keeps its field lines and takes the 'source:' token of the escalated entry it closes; written as prose it reopens that escalation. Any other entry that applies no seat finding (a plan item such as a sweep) is written as prose under its section heading with no field lines at all: no 'source:', 'disposition:', 'edit:' or 'derivation:' line (a fence may stay).", base.ShownName(m.File), text)
}

// checkShard asks the reader that will consume a shard: the join for a remediator's part, the merge for an
// adversary's shard. It judges the bytes this call is about to write.
func (j *waitMarkJob) checkShard() *waitMarkRefusal {
	m := j.words
	provisional, _ := waitMarkWritten(j.src, j.keep, m.Token, m.Fields, m.Tail)
	const fix = "fix it in your file with Edit, then run the same mark again"
	if j.part {
		res, err := waitJoin.CheckPart(j.w, m.File, provisional)
		switch {
		case err != nil:
			return waitMarkNo(2, waitMarkCauseEnv, "the join's own check of the part gave no verdict (%v), so '%s' is not marked; repair what it names, then mark again.", base.ShownName(err.Error()), base.ShownName(m.File))
		case len(res.Refused) > 0:
			text := ""
			for _, l := range res.Refused {
				text += joinTold(l) + "\n"
			}
			if res.Fault != "" {
				text += "the check did not finish: " + base.ShownName(res.Fault) + "\n"
			}
			return waitMarkNo(1, waitMarkCauseCheck, "the join's own check of the part refused '%s'; %s:\n%s", base.ShownName(m.File), fix, text)
		}
		switch {
		case res.Fault != "":
			return waitMarkNo(2, waitMarkCauseEnv, "the join's own check of the part gave no verdict (%s), so '%s' is not marked; repair what it names, then mark again.", base.ShownName(res.Fault), base.ShownName(m.File))
		case !res.Verdict:
			return waitMarkNo(2, waitMarkCauseEnv, "the join's own check of the part ended without its verdict, so '%s' is not marked.", base.ShownName(m.File))
		}
		for _, l := range append(res.Warnings, res.Notes...) {
			fmt.Fprintln(j.w.Stderr, joinTold(l))
		}
		return nil
	}
	var out bytes.Buffer
	r := MergeAdvCheckShard(j.quiet(&out), m.File, provisional, m.Findings)
	switch {
	case r.Exit == 0 && r.Status == "SKIP":
		fmt.Fprintf(j.w.Stderr, "NOTE: %s: the merge's own check did not check '%s' (%s); the merge checks it.\n", j.verb, base.ShownName(m.File), waitDeliverOneLine(r.Values["skip"]))
	case r.Exit == 0:
		for _, l := range waitMarkLines(out.Bytes()) {
			if waitHasPrefix(l, "WARN:") || waitHasPrefix(l, "NOTE:") {
				fmt.Fprintln(j.w.Stderr, l)
			}
		}
	case r.Exit == 1:
		text := r.Values["refused"]
		if text == "" {
			text = out.String()
		}
		return waitMarkNo(1, waitMarkCauseCheck, "the merge's own check of the shard refused '%s'; %s:\n%s\n", base.ShownName(m.File), fix, text)
	default:
		first := ""
		if lines := waitMarkLines(out.Bytes()); len(lines) > 0 {
			first = lines[0]
		}
		return waitMarkNo(2, waitMarkCauseEnv, "the merge's own check of the shard gave no verdict (%s), so '%s' is not marked; repair what it names, then mark again.", first, base.ShownName(m.File))
	}
	return nil
}

// checkSerial holds a serial review or validation to the check its gate reads it by, with the words this mark was
// given. It judges the bytes this call is about to write. No transcript directory is given, so the check writes and
// commits nothing.
func (j *waitMarkJob) checkSerial(gate, phys string) *waitMarkRefusal {
	m := j.words
	provisional, _ := waitMarkWritten(j.src, j.keep, m.Token, m.Fields, m.Tail)
	var out bytes.Buffer
	w := j.quiet(&out)
	w.FS = base.FSOver(waitMarkAhead{FS: j.w.FS, cwd: w.Cwd, data: map[string][]byte{phys: provisional}}, j.w.FS)
	switch r := MergeCheckSerial(w, append([]string{m.File, "--gate", gate}, m.Check...)); r.Exit {
	case 0:
		for _, l := range waitMarkLines(out.Bytes()) {
			if waitHasPrefix(l, "LEGACY") { // a rule the check did not hold the file to
				fmt.Fprintln(j.w.Stderr, l)
			}
		}
		return nil
	case 1:
		text := out.String()
		if gate == WaitGateQA && len(m.Check) == 0 {
			words := []string{"--story", "<story file>", "--range", "<base>", "<go-signal sha>", waitBeatWord(m.File)}
			for _, f := range waitWords(m.Fields) {
				words = append(words, waitBeatWord(f))
			}
			text += "These words go on the mark too, before the file. If the check-serial call that printed SERIAL-OK carried --story with --range or --lead-range, run the mark with the same words:\n  " +
				base.EngineCommand(record.EngineDir(j.w), WaitMarkVerb, append(words, m.Tail)...) +
				"\n<base> is the base gate 1 used and <go-signal sha> the last full sha the lead sent you; your brief's gate-plan: file holds them as base, sha and story-file.\n"
		}
		return waitMarkNo(1, waitMarkCauseCheck, "the serial check refused '%s'; do what the lines below ask, a change of the file with Edit, then run the mark again:\n%s", base.ShownName(m.File), text)
	default:
		return waitMarkNo(2, waitMarkCauseEnv, "the serial check of '%s' gave no verdict, so it is not marked; repair what it names, then mark again:\n%s", base.ShownName(m.File), out.String())
	}
}

// checkout finds the main checkout of a file that stands in another worktree: the lead waits there, and the session
// that wrote the file may keep its rows there. A file outside the state
// directory has no row to compare, and a review shard's own check has asked the main checkout's ledger already.
func (j *waitMarkJob) checkout(phys string) *waitMarkRefusal {
	if waitMarkState(phys) == "" {
		return nil
	}
	fsys := j.w.FS
	for dir := waitDirName(phys); ; dir = waitDirName(dir) {
		info, err := fsys.Lstat(dir + "/.git")
		if err == nil && info.IsDir {
			return nil // the file is in the main checkout itself
		}
		if err == nil || !base.NothingThere(err) {
			break
		}
		if dir == "" {
			return nil // no repository holds the file, so it stands in no worktree
		}
	}
	at, err := seal.ReviewLocate(j.w, phys)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "the main checkout whose ledger may hold rows of '%s' could not be told: %s. Repair what that names, then mark again.", base.ShownName(j.words.File), waitDeliverOneLine(err.Error()))
	}
	top, project := waitDirName(at.State), waitDirName(waitMarkState(phys))
	_, err = fsys.Stat(top + "/.git")
	if base.NothingThere(err) || project != at.Top && !waitHasPrefix(project, at.Top+"/") {
		j.unasked = "its main checkout could not be found (a bare repository, a submodule, or a git directory kept elsewhere)"
		return nil
	}
	state := top + project[len(at.Top):] + "/" + record.OutputName // the project may be a directory of the repository
	if err == nil {
		if _, err = fsys.Stat(state); base.NothingThere(err) {
			j.unasked = "there is no state directory " + base.ShownName(state) + ", where its main checkout would keep one"
			return nil
		}
	}
	if err != nil {
		return waitMarkNo(2, waitMarkCauseEnv, "the main checkout's state directory %s cannot be looked at: %s. Repair that, then mark again.", base.ShownName(state), waitDeliverOneLine(err.Error()))
	}
	j.main = waitDirName(state)
	return nil
}

// asked puts the file to its readers as w shows it: a wait under this call's own root, and one under the main
// checkout. It answers why the first that refuses it does, "" when none does.
func (j *waitMarkJob) asked(w base.World) (string, error) {
	why, err := waitDeliverAdmission(w, j.words.File)
	if err != nil || why != "" || j.main == "" {
		return why, err
	}
	w.Root = j.main
	if why, err = waitDeliverAdmission(w, j.path); why != "" {
		why = "from the main checkout " + base.ShownName(j.main) + ", " + why
	}
	return why, err
}

// record appends the seal row of the bytes this call writes.
func (j *waitMarkJob) record(w base.World, out []byte) (seal.Recorded, error) {
	if j.review {
		return seal.RecordReview(w, j.place.State, seal.ProgramWait, seal.Sha(out), j.place)
	}
	return seal.Record(w, j.state, seal.ProgramWait, seal.Sha(out), j.words.File)
}

// recordAll appends that row to each ledger that held one of the file, the one beside the file first. why is "" when
// every one took it; else missed is the state directory whose ledger did not, and done the one that already had.
func (j *waitMarkJob) recordAll(w base.World, out []byte) (done, missed, why string) {
	took := func(rec seal.Recorded, err error) string {
		switch {
		case err != nil:
			return waitDeliverOneLine(err.Error())
		case rec.Status == seal.RecordMoved:
			return "its bytes changed again before its seal row was written"
		case rec.Status != seal.RecordAppended:
			return rec.Reason
		}
		return ""
	}
	if j.rowed {
		at := j.state
		if j.review {
			at = j.place.State
		}
		if why := took(j.record(w, out)); why != "" {
			return "", at, why
		}
		done = at
	}
	if j.mainRow != nil {
		if why := took(seal.RecordFor(w, j.mainState(), seal.ProgramWait, seal.Sha(out), j.path, *j.mainRow)); why != "" {
			return done, j.mainState(), why
		}
	}
	return "", "", ""
}

// rehearse does the write and the row in memory alone and puts the outcome to the readers, so that a mark they would
// refuse is refused with nothing written.
func (j *waitMarkJob) rehearse(out []byte) *waitMarkRefusal {
	w, name := j.w, base.ShownName(j.words.File)
	at, err := base.PhysicalPath(w.FS, w.Cwd, j.words.File)
	if err != nil {
		return waitMarkNo(2, waitMarkCauseFile, "'%s' cannot be placed: %s.", name, waitDeliverOneLine(err.Error()))
	}
	w.FS = base.FSOver(waitMarkAhead{FS: j.w.FS, cwd: w.Cwd, data: map[string][]byte{at: out}}, j.w.FS)
	if _, missed, why := j.recordAll(w, out); why != "" {
		return waitMarkNo(2, waitMarkCauseEnv, "no seal row can be recorded for '%s' in %s: %s. Repair what that names, then mark again.", name, base.ShownName(missed), waitDeliverOneLine(why))
	}
	switch why, err := j.asked(w); {
	case err != nil:
		return waitMarkNo(2, waitMarkCauseEnv, "whether a wait would take '%s' once it is marked could not be told: %s. Repair what that names, then mark again.", name, waitDeliverOneLine(err.Error()))
	case why != "":
		return waitMarkNo(2, waitMarkCauseSeal, "a wait would refuse '%s' once it is marked: %s. A seal row this mark does not replace names the file. Where that row spells the name another way (letter case, or the form of an accented letter), write the file again with Write or Edit under the path it is stored by, in a session of the checkout whose ledger holds that row, then mark that path. Where it is in the ledger of another checkout, the file cannot be marked while that row is its newest there.", name, base.ShownName(why))
	}
	return nil
}

// waitMarkAhead keeps what is written in memory and reads it back from there; nothing it is given reaches the disk.
// Mkdir is asked for the directory of a ledger that has rows, so it is there.
type waitMarkAhead struct {
	base.FS
	cwd  string
	data map[string][]byte // by the path the system opens
}

var errWaitMarkAhead = errors.New("a rehearsed mark changes nothing on disk")

func (f waitMarkAhead) ReadFile(path string) ([]byte, error) {
	if at, err := base.PhysicalPath(f.FS, f.cwd, path); err == nil {
		if data, ok := f.data[at]; ok {
			return append([]byte(nil), data...), nil
		}
	}
	return f.FS.ReadFile(path)
}

func (f waitMarkAhead) Append(path string, data []byte, _ uint32) error {
	at, err := base.PhysicalPath(f.FS, f.cwd, path)
	if err != nil {
		return err
	}
	old, err := f.ReadFile(path)
	if err != nil {
		return err
	}
	f.data[at] = append(old, data...)
	return nil
}

func (f waitMarkAhead) WriteFile(string, []byte, uint32) error { return errWaitMarkAhead }
func (f waitMarkAhead) Remove(string) error                    { return errWaitMarkAhead }
func (f waitMarkAhead) Mkdir(string, uint32) error             { return nil }
func (f waitMarkAhead) Rename(string, string) error            { return errWaitMarkAhead }

// rowAsAsked says whether a file whose names are not all the stored ones has its row under them all the same: the
// session works in the project by another letter case of its path, and wrote the file so. Only the directories
// above the state directory may differ, and the row must name the project by them: one that names it otherwise would go
// on refusing the file under its other name.
func (j *waitMarkJob) rowAsAsked(asked, phys string) (bool, error) {
	as, at := waitMarkState(asked), waitMarkState(phys)
	if as == "" || at == "" || waitBaseName(as) != waitBaseName(at) || asked[len(as):] != phys[len(at):] {
		return false, nil
	}
	state := waitMarkState(j.path)
	if state == "" {
		return false, nil
	}
	row, _, err := seal.NewestRow(j.w, state, j.words.File)
	return err == nil && row.Root == waitDirName(as), err
}

// warnSpelling names the path a wait must be given, where the marked file is refused by the path this session's own
// project root or working directory spells, or by its stored path: a row from before the mark still stands under that name.
func (j *waitMarkJob) warnSpelling() {
	w := j.w
	phys, err := base.PhysicalPath(w.FS, w.Cwd, j.words.File)
	if err != nil {
		return
	}
	names := []string{phys}
	for _, dir := range []string{w.Cwd, w.Root} {
		if at, err := base.PhysicalPath(w.FS, w.Cwd, dir); err == nil && waitHasPrefix(phys, at+"/") {
			names = append(names, dir+phys[len(at):])
		}
	}
	for _, name := range names {
		if name == j.path {
			continue
		}
		if why := waitDeliverMarkerRefusal(w, name); why != "" {
			j.warn("'%s' is marked, but by '%s' its marker is refused (%s); give a wait the path it was marked by.", base.ShownName(j.words.File), base.ShownName(name), why)
			return
		}
	}
}
