package hooks

import (
	"errors"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

const lifeGuardCountName = "handoff-guard-state.txt"

// lifeHandoffSaid is what the guard read of a handoff that is asked for.
type lifeHandoffSaid struct {
	Facts  lifeHandoffFacts
	Owed   []string // the steps owed, in the procedure's order
	Unread []string // the steps that could not be read, and why
	By     string   // what says a handoff is asked for, when it is not the operator's words in the transcript
	Dirty  []string // git's status line of each path that is not committed
	Open   []string // each dispatch with no record of its end: its id, name and role
	Push   lifeJob  // the push that runs, or ran, in the background; no ID when there is none
	Record record.PrepushAnswer

	Driver, Marker, Output string // the driver's signal, the entry marker and the output directory, from the root
}

// guard judges the handoff, when one is asked for: every step of it is read, and then one answer given.
func (c *lifeStop) guard(recs []lifeRec, opened bool) {
	s := &c.said
	by, asked := c.handoff(recs, opened)
	if !asked {
		return
	}
	s.Guard = lifeHandoffSaid{By: by, Marker: c.show(record.HandoffEntryMarkerPath(c.w)), Output: c.show(record.OutputDir(c.w))}
	if path, err := record.HandoffDriverPath(c.w, record.HandoffDriverHandoff); err == nil {
		s.Guard.Driver = c.show(path)
	}
	g := &s.Guard
	var until time.Time
	if !c.p.Deadline.IsZero() {
		until = c.p.Deadline.Add(-lifeStopRoom)
	}
	w := lifeWithin(c.w, until)
	g.Facts = lifeHandoffFacts{Transcript: opened, Waiting: s.Facts.Beat, Most: s.Facts.Most}
	f := &g.Facts
	read := func(what string, stage *lifeStage, owed bool, err error) {
		switch {
		case err != nil:
			g.Unread = append(g.Unread, lifeNoteText(what, err))
		case owed:
			*stage = lifeStageOwed
		default:
			*stage = lifeStageDone
		}
	}

	table, _, err := record.InflightRead(w)
	read("the teammates table", &f.Teammates, table.AnyInFlight(), err)
	if opened && err == nil {
		live, err := record.InflightLive(w, c.p.TranscriptPath)
		ids := append(slices.Clone(live.IDs), live.Completed...) // only a stop record ends a dispatch here
		if err == nil && len(ids) == 0 && live.BareAnswer == record.InflightLiveUnknown {
			// Nothing is known to be out: the step is taken as done, and what was not there or was damaged is said.
			why := "a damaged line in the records of teammates"
			if len(live.Missing) > 0 {
				why = "not there: " + strings.Join(live.Missing, ", ")
			}
			c.note(lifeStopField("whether a teammate is live is not known: "+why), nil)
		}
		read("which teammates are live", &f.Table, len(ids) > 0 && table.DataRows() == 0, err)
		if f.Table == lifeStageOwed {
			g.Open = lifeOpenRows(w, ids)
		}
	}
	dirty, readable := state.SessionCommitArm(w)
	if g.Dirty = dirty; readable {
		read("", &f.Commit, len(dirty) > 0, nil)
	} else {
		g.Unread = append(g.Unread, "what is not committed: git did not say")
	}
	met, why := state.SessionPushArm(w)
	if met && why != "" {
		g.Unread = append(g.Unread, lifeStopField("whether the push landed: "+why))
	} else {
		read("", &f.Push, !met, nil)
	}
	if f.Push == lifeStageOwed {
		g.Record = record.PrepushStateFor(w, w.Root, "")
		if !g.Record.Refused() && s.Facts.Paused {
			// The verb that reads a refusal pauses on the commit below a remedy's own, too, and says stop. The flag alone
			// does not say that it ran: anyone can raise it. Nor does what it said before the newest push of HEAD.
			said := lifeVerbSaid(recs, state.SessionHandoffBlockedVerb, lifePushedAt(g.Record.Line))
			if g.Record, err = state.LifeRefusedBelow(w, g.Record, said); err != nil {
				g.Unread = append(g.Unread, lifeNoteText("whether HEAD stands on a commit the push hook refused", err))
			}
		}
		f.Refused = g.Record.Refused()
		g.Push = lifePushNewest(recs, c.now.Unix())
		f.Pushing = g.Push.ID != "" && g.Push.Age <= lifePushFar
	}
	if opened {
		reply, _ := lifeReply(recs)
		read("", &f.Resume, !lifeResumeBlock(reply) || !lifeResumeBlock(lifeLastSaid(recs)), nil)
	} else if s.Shut != "" {
		f.Shut, f.Resume = true, lifeStageOwed // the lead can end this one: it makes the file readable
	}
	fresh, err := c.signal()
	read("the driver's signal", &f.Driver, !fresh, err)
	marker, err := record.HandoffEntered(w)
	read("the entry marker", &f.Marker, marker, err)

	data, err := c.w.FS.ReadFile(lifeStatePath(c.w, lifeGuardCountName))
	if err != nil && !base.NothingThere(err) {
		c.note("the count of the handoff guard's blocks cannot be read and starts again", err)
	}
	f.Run = lifeStopRunNext(lifeStopCountParse(data), c.now.Unix(), c.toolMark(recs, opened), c.p.SessionID)
	s.Facts.Handoff, g.Owed = lifeHandoffStep(*f)
}

// lifeOpenRows names each dispatch as the lead needs it for a row of the table: the spawn ledger's newest row for it.
func lifeOpenRows(w base.World, ids []string) []string {
	spawned, _ := record.SpawnRead(w) // an id with no row is told as such
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		who := "<no ledger row> | <no role>"
		for _, r := range spawned.Rows {
			if r.ToolUseID != id {
				continue
			}
			name, role := r.Name, r.Role
			if name == "" {
				name = "<unnamed>"
			}
			if role == "" {
				role = "<no role>"
			}
			who = name + " | " + role
		}
		out = append(out, lifeStopField(id+" -- "+who))
	}
	return out
}

// handoff says whether a handoff is asked for that no completed one has answered, and by what.
func (c *lifeStop) handoff(recs []lifeRec, opened bool) (by string, asked bool) {
	w, s, f := c.w, &c.said, c.said.Facts
	if _, err := record.HandoffRoutingRead(w); err != nil {
		// Without the declared words nothing is a request, on disk or in the transcript.
		c.note("the pause-routing declaration could not be read, so whether a handoff was asked for is not known", err)
		return "", false
	}
	pending, key, err := record.HandoffPending(w, c.p.SessionID)
	if err != nil {
		c.note("whether a handoff is pending could not be read whole", err)
	}
	if pending {
		return "pending handoff seen on disk via " + key + ", not the transcript", true
	}
	armed, err := w.FS.ReadFile(lifeStatePath(w, lifeArmedName))
	if err != nil && !base.NothingThere(err) {
		c.note("whether a handoff was asked for earlier in this session could not be read", err)
	}
	if lifeHandoffArmed(armed, c.p.SessionID, f.Paused) {
		return "armed by an earlier Stop of this session, no key holds now", true
	}
	if !opened {
		if fresh, err := c.signal(); s.Shut == "" && f.Paused && err == nil && fresh {
			return "armed by step 4's driver signal with no transcript", true
		}
		return "", false
	}
	o, err := steer.OriginRead(w)
	if err != nil {
		c.note("which words are the operator's could not be read, so whether a handoff was asked for is not known", err)
		return "", false
	}
	zone := steer.LocalZone(w)
	split, noted := steer.OwnLines(w, "", ""), false
	// An entry of the operator's history that a message quotes asks for nothing: only the lines beside it are read.
	own := func(text string) []string {
		runs, err := operPauseOwnRuns(split, text)
		if err != nil && !noted {
			noted = true
			c.note(operPauseQuoteCounts, err)
		}
		return runs
	}
	runs, stamp := lifeHandoffAsk(recs, func(r lifeRec) []string {
		if runs := own(steer.OperatorCitable(o, r.Line, nil, zone)); len(runs) > 0 {
			return runs
		}
		// Whose words stand beside a tool's result is not known: they count only when they ask for the handoff.
		beside := own(lifeBesideResult(r))
		if _, asks, _ := operPauseAsks(w, beside); asks {
			return beside
		}
		return nil
	})
	_, wants, known := operPauseAsks(w, runs)
	if len(runs) > 0 && !known {
		c.note("the pause-routing declaration could not be read, so whether a handoff was asked for is not known", nil)
	}
	done, ok := record.HandoffStampRead(w)
	return "", wants && !(ok && c.p.SessionID != "" && done.Session == c.p.SessionID && lifeHandoffAnswered(stamp, done.CompletedAt))
}

// signal says whether the driver was signalled for a handoff since the snapshot was last written.
func (c *lifeStop) signal() (fresh bool, err error) {
	path, err := record.HandoffDriverPath(c.w, record.HandoffDriverHandoff)
	if err != nil {
		return false, err
	}
	sig, err := c.w.FS.Stat(path)
	if base.NothingThere(err) || err == nil && !sig.IsRegular {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	snap, err := c.w.FS.Stat(record.SnapshotPath(c.w))
	if base.NothingThere(err) || err == nil && !snap.IsRegular {
		return true, nil
	}
	return snap.ModTime.Unix() <= sig.ModTime.Unix(), err
}

// guarded writes what the guard's answer changes: the record that this session's handoff is being guarded, the
// completion stamp and the count of its blocks. A forced turn whose count cannot be written is let go.
func (c *lifeStop) guarded(arm lifeStopArm) lifeStopArm {
	w, s := c.w, &c.said
	a := s.Facts.Handoff
	armed, count := lifeStatePath(w, lifeArmedName), lifeStatePath(w, lifeGuardCountName)
	remove := func(what, path string) {
		if err := w.FS.Remove(path); err != nil && !base.NothingThere(err) {
			c.note(what, err)
		}
	}
	stamp, disarm, reset := lifeHandoffAfter(a)
	if a == lifeHandoffNone {
		// The record of another session, or of a handoff given up when the pause was lifted, has nothing left to arm.
		if data, err := w.FS.ReadFile(armed); err == nil && s.Facts.Unread == "" && !lifeHandoffArmed(data, c.p.SessionID, s.Facts.Paused) {
			remove("the record of an earlier handoff could not be removed", armed)
		}
		return arm
	}
	if !disarm && c.p.SessionID != "" {
		if err := w.FS.WriteFile(armed, []byte(lifeStopField(c.p.SessionID)+"\n"), 0o644); err != nil {
			c.note("that a handoff was asked for could not be recorded for the next stop", err)
		}
	}
	if stamp {
		if err := record.HandoffStampWrite(w, record.StatefileStampTime(c.now), c.p.SessionID); err != nil {
			c.note("the handoff is complete, and that could not be recorded", err)
		}
	}
	if disarm {
		remove("the record of the handoff could not be removed", armed)
	}
	if reset {
		remove("the count of the handoff guard's blocks could not be removed", count)
	}
	if arm != lifeArmHandoff {
		return arm
	}
	const what = "the count of the handoff guard's blocks could not be written"
	if err := w.FS.WriteFile(count, lifeStopCountRender(s.Guard.Facts.Run.lifeStopCount), 0o644); err != nil {
		if s.Facts.HeldOnce {
			s.Unkept = lifeNoteText(what, err)
			return lifeArmUnkept
		}
		c.note(what, err)
	}
	return arm
}

// raised judges a pause that stands and that the lead raised itself. data is the transcript's bytes.
func (c *lifeStop) raised(recs []lifeRec, data []byte, opened bool) {
	f := &c.said.Facts
	if !f.Paused || !opened {
		return
	}
	var harness []string
	if decl, err := record.StatefileOriginRead(c.w); err == nil {
		tag, _ := decl.NotificationTag()
		for _, p := range decl.Prefixes {
			if p != tag && !slices.Contains(decl.CopyScanExempt, p) {
				harness = append(harness, p)
			}
		}
	}
	var latest record.OperLogRow
	log, err := c.w.FS.ReadFile(record.HandoffLogPath(c.w))
	if base.NothingThere(err) {
		err = nil
	} else if err == nil {
		found := false
		if latest, found = record.OperLogNewest(log, record.OperKindPause); found && !latest.TimeOK {
			err = errors.New("the newest " + record.OperKindPause + " row of the flow log has no time that can be read")
		}
	}
	facts := lifeRaisedFacts{HeldOnce: f.HeldOnce, Waiting: f.Beat, JobLive: f.JobLive, ResumeRead: f.Handoff == lifeHandoffDone, Kind: f.Kind,
		Turn: lifeLastTurn(recs), Work: lifeLastWork(recs, harness), Notified: map[string]bool{},
		PauseName: lifeBase(record.HandoffPauseFlagPath(c.w)), LatestPause: latest.Time, LatestKnown: err == nil}
	for _, id := range record.LifeNamedUses(data) {
		facts.Notified[id] = true
	}
	if f.Raised = lifeRaisedStep(facts); err != nil {
		c.said.PauseUnread = lifeStopField(err.Error())
	}
}

// ownPause says whether the pause that stands is the one a series stop raised, with no pause of the operator's since.
func (c *lifeStop) ownPause() bool {
	text, up, err := record.HandoffPauseText(c.w)
	if err != nil || !up {
		return false
	}
	first, _, _ := strings.Cut(text, "\n")
	if word, pass, ok := strings.Cut(first, ": "); !ok || pass == "" || !lifeSeriesKnown(word) {
		return false
	}
	log, err := c.w.FS.ReadFile(record.HandoffLogPath(c.w))
	if err != nil {
		if !base.NothingThere(err) {
			c.note("the flow log cannot be read, so whose pause it is was not judged", err)
		}
		return false
	}
	return lifePauseIsStop(log)
}
