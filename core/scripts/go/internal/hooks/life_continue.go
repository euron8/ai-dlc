package hooks

import (
	"errors"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

func init() { Attach("continue", evStop, 1, lifeContinue) }

const (
	lifeStopCountName  = "pipeline-block-state.txt"
	lifeSeriesMarkName = ".adversarial-stop"
	lifeArmedName      = ".handoff-guard-armed"
)

// lifeContinue holds the lead of an active pipeline at the end of its turn unless something excuses the stop.
// It reads everything first, decides once, then writes its records and the one row that says what it answered.
// A record that cannot be written changes no answer: the operator is told.
func lifeContinue(w base.World, p Payload) Answer {
	c := &lifeStop{w: w, p: p, now: w.Now()}
	c.read()
	arm := c.records(c.guarded(lifeStopStep(c.said.Facts)))
	c.notes = append(c.notes, lifeStopNotes(arm, c.said)...)
	c.row(arm)

	var a Answer
	if arm.holds() {
		a.Deny = lifeStopReason(arm, c.said)
	}
	if c.said.Facts.Handoff == lifeHandoffUnjudged {
		c.note("a handoff is asked for, and whether it is finished is not known: "+lifeHandoffUnread(c.said.Guard), nil)
	}
	if arm == lifeArmDefault || arm == lifeArmStalled {
		c.notes = append(c.notes, c.late...)
	}
	if len(c.notes) > 0 {
		a.Message = "AI/DLC: " + strings.Join(c.notes, "\nAI/DLC: ")
	}
	return a
}

// lifeStop is one stop being judged.
type lifeStop struct {
	w     base.World
	p     Payload
	now   time.Time
	said  lifeStopSaid
	mark  string   // the series mark as it stands
	notes []string // lines for the operator
	late  []string // the same, told only when nothing but the default block or its end decided
}

func (c *lifeStop) note(text string, err error) {
	c.notes = append(c.notes, lifeNoteText(text, err))
}

func lifeNoteText(text string, err error) string {
	if err != nil {
		text += ": " + err.Error()
	}
	return lifeStopField(text)
}

// show is a path as it is typed from the root.
func (c *lifeStop) show(path string) string {
	return base.ShownName(strings.TrimPrefix(path, c.w.Root+"/"))
}

func (c *lifeStop) read() {
	w, s := c.w, &c.said
	f := &s.Facts
	s.Now, f.HeldOnce, f.Most = c.now.Unix(), c.p.StopHookActive, lifeStopMostOf(w.Env(lifeStopCapEnv))
	s.PauseFlag, s.LeaseFile = c.show(record.HandoffPauseFlagPath(w)), c.show(record.LeasePath(w))

	recs, data, opened := c.transcript()
	c.state()
	lease, err := record.LeaseRead(w)
	if err != nil {
		c.late = append(c.late, lifeNoteText("the wait lease could not be read and counts as none", err))
	}
	s.Lease, f.Beat = lease, err == nil && lifeStopLease(lease, c.now)

	if c.guard(recs, opened); f.Handoff.ends() {
		return
	}
	if !f.Kind.other() {
		c.series(opened)
	}

	files := record.DecPendingPaths(w)
	s.Pending = c.show(files[0])
	entries, err := record.DecEntriesRead(w, files[:1])
	said := "the timed decisions could not be read, so whether one is due was not judged"
	if err == nil {
		var old []record.DecEntry
		old, err = record.DecEntriesRead(w, files[1:])
		said = "the archive of timed decisions could not be read, so whether one of its entries is due was not judged"
		due := lifeStopDue(slices.Concat(entries, old), c.now)
		for _, e := range due {
			f.Due = append(f.Due, e.OpenID)
		}
		s.Due = lifeDueText(due, c.show)
		f.SeriesPause = len(due) > 0 && f.Paused && c.ownPause()
	}
	if err != nil && !f.Kind.other() {
		c.note(said, err)
	}
	s.Question = opened && lifeQuestionInProse(lifeLastTurn(recs), entries, f.Beat)

	c.origin(recs, opened)
	c.raised(recs, data, opened)
	c.count(recs, opened)
}

// transcript reads the session's transcript once: its lines, and whose session it is.
func (c *lifeStop) transcript() (recs []lifeRec, data []byte, opened bool) {
	err := errors.New("the harness named none")
	if c.p.TranscriptPath != "" {
		data, err = c.w.FS.ReadFile(c.p.TranscriptPath)
	}
	if err != nil {
		c.note("the session's transcript could not be read, so it is taken for a pipeline lead's and nothing in it excuses a stop", err)
		if st, gone := c.w.FS.Stat(c.p.TranscriptPath); c.p.TranscriptPath != "" && gone == nil && st.IsRegular {
			c.said.Shut = lifeStopField(err.Error())
		}
		return nil, nil, false
	}
	c.said.Facts.Kind = lifeStopKindOf(steer.SessionKindOf(data))
	return lifeRecs(data), data, true
}

// state reads the pause flag and the snapshot.
func (c *lifeStop) state() {
	s := &c.said
	var err error
	if s.Facts.Paused, err = record.HandoffPaused(c.w); err != nil {
		s.Facts.Unread = lifeNoteText("the pause flag cannot be read", err)
	}
	path := record.SnapshotPath(c.w)
	st, err := c.w.FS.Stat(path)
	if err != nil {
		if !base.NothingThere(err) && s.Facts.Unread == "" {
			s.Facts.Unread = lifeNoteText("the pipeline snapshot cannot be read", err)
		}
		return
	}
	if s.Facts.Snapshot = !st.IsDir; st.IsDir {
		return
	}
	data, err := c.w.FS.ReadFile(path)
	if err != nil {
		c.late = append(c.late, lifeNoteText("the pipeline snapshot cannot be read, so the reason names no step", err))
		return
	}
	doc := record.SnapshotParse(data)
	pos := record.SnapshotPosition(doc)
	s.Step = pos.StepFile
	s.Gate, _ = record.SnapshotKey(doc, record.SnapshotSectionPosition, "last_gate_passed")
	if words := base.FieldsAwk(s.Step); len(words) > 0 {
		step, ok := record.OursPath(c.w, "core/skills/ai-dlc/steps/"+lifeBase(strings.TrimRight(words[0], "`*,.;:)")))
		if st, err := c.w.FS.Stat(step); ok && err == nil && !st.IsDir {
			s.LongStep = st.Size > lifeReadChunk
		}
	}
}

// series asks for the live review series, and whether its stop was given to the lead before: the mark says so,
// or, with no mark, the text of the pause flag that stop raised.
func (c *lifeStop) series(opened bool) {
	f := &c.said.Facts
	f.Series = lifeSeriesRead(c.w, lifeSeriesAsk(c.w, c.p, record.OutputPath(c.w, "planning-artifacts"), opened))
	data, err := c.w.FS.ReadFile(lifeStatePath(c.w, lifeSeriesMarkName))
	if err != nil && !base.NothingThere(err) {
		c.note("the mark of the last series stop cannot be read", err)
	}
	c.mark = strings.TrimRight(string(data), "\n")
	f.SeriesRaised = c.mark == lifeSeriesMark(f.Series)
	if c.mark == "" && lifeSeriesStops(f.Series) {
		text, up, err := record.HandoffPauseText(c.w)
		first, _, _ := strings.Cut(text, "\n")
		f.SeriesRaised = err == nil && up && first == lifeSeriesPause(f.Series)
	}
	if lifeSeriesUnjudged(f.Series) {
		c.unjudged()
	}
}

// lifeSeriesPause is the pause flag's line for a series stop.
func lifeSeriesPause(s lifeSeries) string {
	return lifeStopField(s.State) + ": " + lifeStopField(lifeBase(s.Pass))
}

// unjudged records that the series state could not be had. It writes nothing when the newest row of that kind
// already holds the same line. It tells the operator when the row is new or could not be written, but not of a
// new row for a declared sprint that has no adversarial pass yet.
func (c *lifeStop) unjudged() {
	s := c.said.Facts.Series
	first, _, _ := strings.Cut(s.Said, "\n")
	name, quiet := base.ShownName(s.Series), false
	if s.Series == "" {
		name = "<none>"
		if quiet = s.Exit == 0 && s.Outcome == round.ConvOutcomeNoSeries; quiet && first == "" {
			first = "the declared sprint has no adversarial pass yet"
		}
	}
	written, err := false, errors.New("too little time was left")
	if c.roomy() {
		written, err = record.OperUnadjAppend(c.w, c.p.SessionID, record.OperUnadjLine(name, s.Outcome, first),
			[]string{"- The stop was not judged on the review series."})
	}
	if err != nil {
		c.note("the review series was not judged ("+s.Outcome+": "+first+"), and that could not be recorded", err)
	} else if written && !quiet { // a sprint with no pass is a row and no more
		c.note("the review series was not judged ("+s.Outcome+": "+first+")", nil)
	}
}

// origin reads what the harness-origin declaration is needed for: a notice in the queue, and which words are
// the operator's. One that is there and cannot be used says of nothing that it runs.
func (c *lifeStop) origin(recs []lifeRec, opened bool) {
	f := &c.said.Facts
	decl, err := record.StatefileOriginRead(c.w)
	unusable := err != nil && !base.NothingThere(err)
	switch {
	case unusable:
		c.late = append(c.late, lifeNoteText("the harness-origin declaration cannot be used, so nothing that runs excuses a stop", err))
	case err != nil:
		c.late = append(c.late, lifeNoteText("the harness-origin declaration is not there, so no notice in the queue excuses a stop", err))
	}
	tag, _ := decl.NotificationTag()
	var mates lifeTeammates
	if stopped, err := record.SpawnStoppedRead(c.w); err != nil {
		c.late = append(c.late, lifeNoteText("the ledger of stopped teammates cannot be read; the transcript alone says who is running", err))
	} else {
		mates.Ended = stopped.DamagedIDs
		for _, r := range stopped.Rows {
			mates.Ended = append(mates.Ended, r.ToolUseID)
		}
	}
	if opened {
		c.bound(&mates)
	}
	f.Job, f.JobLive = lifeJobNewest(recs, tag, mates, c.now.Unix())
	if unusable {
		f.Job, f.JobLive = lifeJob{}, false
	}
}

// bound reads which dispatches are bound to a role, and which of those the records leave possible. When a file
// cannot be read, the transcript alone decides.
func (c *lifeStop) bound(mates *lifeTeammates) {
	spawned, err := record.SpawnRead(c.w)
	mates.Bound = map[string]bool{}
	for _, r := range spawned.Rows {
		if record.LifeBound(r) {
			mates.Bound[r.ToolUseID] = true
		}
	}
	if err == nil && len(mates.Bound) > 0 {
		var set record.InflightLiveSet
		set, err = record.InflightLive(c.w, c.p.TranscriptPath)
		mates.Read, mates.Possible = err == nil, set.IDs
	}
	if err != nil {
		c.late = append(c.late, lifeNoteText("which teammates are live could not be read; the transcript alone says who is running", err))
	}
}

// count reads the run of blocks this stop would continue.
func (c *lifeStop) count(recs []lifeRec, opened bool) {
	data, err := c.w.FS.ReadFile(lifeStatePath(c.w, lifeStopCountName))
	if err != nil && !base.NothingThere(err) {
		c.late = append(c.late, lifeNoteText("the count of blocks in a row cannot be read and starts again", err))
	}
	c.said.Facts.Run = lifeStopRunNext(lifeStopCountParse(data), c.now.Unix(), c.toolMark(recs, opened), c.p.SessionID)
}

func (c *lifeStop) toolMark(recs []lifeRec, opened bool) string {
	if !opened {
		return ""
	}
	return lifeToolMark(recs, c.p.SessionID)
}

// records writes what the answer changes: the series mark and its pause, and the count of blocks. Without the mark
// or the count no later stop would know that this one was held, so a forced turn is let go when it cannot be
// written, and the rung it answers says so.
func (c *lifeStop) records(arm lifeStopArm) lifeStopArm {
	w, f := c.w, c.said.Facts
	mark, count := lifeStatePath(w, lifeSeriesMarkName), lifeStatePath(w, lifeStopCountName)
	kept := func(what, path string, data []byte) bool {
		err := w.FS.WriteFile(path, data, 0o644)
		if err != nil && f.HeldOnce {
			c.said.Unkept = lifeNoteText(what, err)
			return false
		}
		if err != nil {
			c.note(what, err)
		}
		return true
	}
	switch {
	case arm == lifeArmSeries:
		if !kept("the mark of this series stop could not be written", mark, []byte(lifeSeriesMark(f.Series)+"\n")) {
			return lifeArmUnkept
		}
		if f.Series.State == lifeSeriesUnfilled || f.Series.Owes { // a pause would hold the edit that is asked for
			c.said.RaisedNote = "the resolution record's after-state is not filled; no pause raised (Rule 8)"
			if f.Series.Outcome == round.ConvOutcomeUnadjudicable {
				c.said.RaisedNote = "the pass cannot be judged as written; no pause raised (Rule 8)"
			} else if f.Series.Owes {
				c.said.RaisedNote = "a pass that a resolution record rests on names no artifact_sha; no pause raised (Rule 8). " + strings.TrimSuffix(lifeOwesWords(f.Series.Series), ".")
			}
		} else {
			c.said.RaisedNote = c.pause()
		}
	case lifeSeriesClears(f.Series):
		if err := w.FS.Remove(mark); err != nil && !base.NothingThere(err) {
			c.note("the mark of the last series stop could not be removed", err)
		}
	}
	switch arm {
	case lifeArmDefault:
		if !kept("the count of blocks in a row could not be written", count, lifeStopCountRender(f.Run.lifeStopCount)) {
			return lifeArmUnkept
		}
	case lifeArmPaused, lifeArmNoPipeline, lifeArmStalled:
		if err := w.FS.Remove(count); err != nil && !base.NothingThere(err) {
			c.note("the count of blocks in a row could not be removed", err)
		}
	}
	return arm
}

// pause raises the pause flag for a series stop when none is up. It answers "" when it did, else what the
// lead and the row say in its place.
func (c *lifeStop) pause() string {
	up, err := record.HandoffPaused(c.w)
	if err == nil && up {
		return "the pipeline was PAUSED before this stop and that pause was left as it is"
	}
	if err == nil {
		err = record.HandoffPauseRaiseWith(c.w, lifeSeriesPause(c.said.Facts.Series)+"\n")
	}
	if err != nil {
		c.note("the pipeline could not be paused for the series stop", err)
		return "the pause flag could NOT be raised, so nothing but this block holds the pipeline"
	}
	return ""
}

// roomy says whether there is time for a first write to the flow log. A log that is there takes a row at once.
func (c *lifeStop) roomy() bool {
	if c.p.Deadline.IsZero() || c.p.Deadline.Sub(c.w.Now()) >= lifeStopRoom {
		return true
	}
	st, err := c.w.FS.Stat(record.HandoffLogPath(c.w))
	return err == nil && !st.IsDir
}

func (c *lifeStop) row(arm lifeStopArm) {
	text := lifeStopRow(arm, c.said, record.StatefileStampTime(c.now), c.p.SessionID)
	if text == "" {
		return
	}
	if !c.roomy() {
		c.note("too little time was left to start the flow log, so this stop has no row in it", nil)
		return
	}
	if err := record.HandoffLogAppend(c.w, text); err != nil {
		c.note("this stop could not be recorded in the flow log", err)
	}
}
