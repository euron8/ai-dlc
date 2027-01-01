package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// What a wait says about the agents that write the paths still out. The beat and the status use the same
// readings and print the same lines.

// waitBeatEyes reads the dispatched agents of one call. One scan serves every question asked of it until it is
// too old (waitLiveScanDue).
type waitBeatEyes struct {
	w      base.World
	rows   []waitDispatchRow
	join   waitLiveJoin
	bounds waitLiveBounds
	poll   int64
	roots  []string // the project root as it is named and as the system places it
	prefix string   // what stands before a relative target

	lead    string  // this session's transcript; "" while it has not been found
	common  *string // the directory the worktrees share, for that search
	scan    waitLiveScan
	at      int64
	scanned bool

	claims  record.InflightTable // the In-Flight rows as this process first saw them
	claimed bool
	claimNo bool // the snapshot could not be read then

	unread []waitUnread    // watched files that cannot be read and are not said yet
	missed map[string]bool // every one of them, by path
}

// miss keeps watched files that cannot be read, to be said once each.
func (e *waitBeatEyes) miss(list ...waitUnread) {
	for _, u := range list {
		if e.missed[u.Path] {
			continue
		}
		if e.missed == nil {
			e.missed = map[string]bool{}
		}
		e.missed[u.Path] = true
		e.unread = append(e.unread, u)
	}
}

// missLines is lines, with the files that were missed and not said yet after them.
func (e *waitBeatEyes) missLines(lines []string) []string {
	for _, u := range e.unread {
		lines = append(lines, fmt.Sprintf("NOTE: %s cannot be read, so nothing is said or decided from it: %s", base.ShownName(u.Path), waitDeliverOneLine(u.Err.Error())))
	}
	e.unread = nil
	return lines
}

func waitBeatLimitsRead(w base.World) (waitBeatLimits, string) {
	return waitBeatLimitsOf(w.Env(waitBeatQuantumEnv), w.Env(waitBeatPollEnv), w.Env(waitBeatMarginEnv), w.Env(steer.MaxBeatsEnv))
}

func waitBeatEyesOf(w base.World, o waitOptions, rows []waitDispatchRow, common *string) *waitBeatEyes {
	l, _ := waitBeatLimitsRead(w)
	b := waitLiveDefaults(l.Quantum)
	b.Idle = waitLiveBoundOr(w.Env(waitBeatIdleEnv), b.Idle)
	b.OpenRequest = waitLiveBoundOr(w.Env(waitBeatOpenRequestEnv), b.OpenRequest)
	b.HungTool = waitLiveBoundOr(w.Env(waitBeatHungToolEnv), b.HungTool)
	e := &waitBeatEyes{w: w, rows: rows, common: common, bounds: b, poll: l.Poll, roots: []string{w.Root},
		join: waitLiveJoin{Whole: len(rows) > 0, Repair: o.CompleteRepair, Paths: len(o.Paths)}}
	real, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		real = w.Root
	}
	if real != w.Root {
		e.roots = append(e.roots, real)
	}
	if cwd, err := base.PhysicalPath(w.FS, w.Cwd, w.Cwd); err == nil {
		e.prefix = waitKeyPrefix(cwd, real)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Agent == "" {
			e.join.Whole = false
		} else if !seen[r.Agent] {
			seen[r.Agent] = true
			e.join.Agents = append(e.join.Agents, r.Agent)
		}
	}
	return e
}

// waitTranscriptUnread is what keeps this session's transcript from being found: a GIT_DIR that is not the project's,
// under which record.TranscriptLocate looks for none, or the directory of the transcripts or a transcript with the
// session's id in it, that is there and cannot be read. ok is false when nothing does.
func waitTranscriptUnread(w base.World) (u waitUnread, ok bool) {
	session := w.Env(waitDispatchSessionEnv)
	if session == "" || waitIndex(session, "/") >= 0 {
		return u, false
	}
	if _, err := base.OwnGitWorld(w, w.Root); err != nil {
		return waitUnread{"this session's transcript", err}, true
	}
	top := record.TranscriptProjectsDir(w)
	names, err := w.FS.ReadDir(top)
	if err != nil {
		return waitUnread{top, err}, !errors.Is(err, fs.ErrNotExist)
	}
	for _, n := range names {
		path := top + "/" + n
		st, err := w.FS.Stat(path)
		if err == nil && !st.IsDir {
			continue
		}
		if err == nil {
			path += "/" + session + ".jsonl"
			st, err = w.FS.Stat(path)
		}
		if err == nil && st.IsRegular {
			_, err = w.FS.ReadTail(path, 0)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return waitUnread{path, err}, true
		}
	}
	return u, false
}

// transcript is this session's transcript, looked for until it is found.
func (e *waitBeatEyes) transcript() string {
	if e.lead == "" {
		if path, err := record.TranscriptLocateAgain(e.w, e.w.Env(waitDispatchSessionEnv), e.common); err == nil {
			e.lead = path
		} else if u, ok := waitTranscriptUnread(e.w); ok {
			e.miss(u)
		}
	}
	return e.lead
}

// look is the reading of every dispatched agent: the last one while it is young enough, a new one when fresh
// asks for it. Without an agent it reads nothing.
func (e *waitBeatEyes) look(now int64, fresh bool) waitLiveScan {
	if len(e.join.Agents) == 0 {
		return waitLiveScan{SiblingRunning: true}
	}
	if fresh || !e.scanned || waitLiveScanDue(e.at, now, e.poll) {
		e.scan, e.at, e.scanned = waitLiveScanRead(e.w, e.transcript(), e.join, now, e.bounds), now, true
		e.miss(e.scan.Unread...)
	}
	return e.scan
}

// dispatch is the reading of the one joined agent in a scan.
func (e *waitBeatEyes) dispatch(s waitLiveScan, now int64) waitLiveDispatch {
	return waitLiveDispatchIn(s, e.join, now, e.bounds)
}

// closed says whether a target holds a line that opens as a serial repair's marker. One that cannot be read may
// hold it, so that no agent is said to have left it open.
func (e *waitBeatEyes) closed(target string) bool {
	data, _, _, err := waitWatched(e.w, target)
	if err != nil {
		e.miss(waitUnread{target, err})
		return true
	}
	return waitLiveRepairLine(data)
}

// ended is the targets of out that an agent's end is reported for: all of them when it failed, and when it
// finished those whose record is still open.
func (e *waitBeatEyes) ended(s waitLiveScan, a waitLiveAgent, out []string) []string {
	if a.End == waitLiveEndFailed {
		return out
	}
	var open []string
	if waitLiveFinished(a, false, s.SiblingRunning) {
		for _, t := range out {
			if waitLiveFinished(a, e.closed(t), s.SiblingRunning) {
				open = append(open, t)
			}
		}
	}
	return open
}

// row is the ledger row of an agent's dispatch; nil when it has none.
func (e *waitBeatEyes) row(agent string) *record.SpawnRow {
	for _, r := range e.rows {
		if r.Agent == agent && r.Row != nil {
			return r.Row
		}
	}
	return nil
}

// waitBeatRows reads the In-Flight table; one with no rows when there is no snapshot.
func waitBeatRows(w base.World) (record.InflightTable, error) {
	data, _, there, err := waitWatched(w, record.SnapshotPath(w))
	if err != nil || !there {
		return record.InflightTable{}, err
	}
	return record.InflightParse(data), nil
}

// claimsOnce reads the In-Flight rows the first time it is asked, which is before this process changes one.
func (e *waitBeatEyes) claimsOnce() record.InflightTable {
	if !e.claimed {
		claims, err := waitBeatRows(e.w)
		if e.claims, e.claimed = claims, true; err != nil {
			e.claimNo = true
			e.miss(waitUnread{record.SnapshotPath(e.w), err})
		}
	}
	return e.claims
}

// agentLines reports the agents that finished with a record still open, then the ones that failed. early is
// the agents this beat ended early for.
func (e *waitBeatEyes) agentLines(s waitLiveScan, out []string, early map[string]bool) []string {
	var lines []string
	held := false
	for _, a := range s.Agents {
		if a.End != waitLiveEndCompleted {
			continue
		}
		for _, t := range e.ended(s, a, out) {
			held = held || early[a.ID]
			lines = append(lines, waitLiveFinishedLines(record.EngineDir(e.w), a, t, waitBeatSeatBriefed(e.row(a.ID), t, e.prefix, e.roots))...)
		}
	}
	for _, a := range s.Agents {
		if a.End != waitLiveEndFailed || len(out) == 0 {
			continue
		}
		held = held || early[a.ID]
		_, _, claim, _ := e.claimsOnce().RowOf(a.ID)
		if e.claimNo {
			claim = "not known, the snapshot cannot be read"
		}
		lines = append(lines, waitLiveFailedLines(a, waitBeatNoTicks(claim), out, e.bounds)...)
	}
	if held {
		lines = append(lines, "  This beat ended early on that report: it is not charged, and neither is the time it had waited.")
	}
	return e.missLines(lines)
}

// finishedOpen says whether agentLines reports an agent that finished.
func (e *waitBeatEyes) finishedOpen(s waitLiveScan, out []string) bool {
	for _, a := range s.Agents {
		if a.End == waitLiveEndCompleted && len(e.ended(s, a, out)) > 0 {
			return true
		}
	}
	return false
}

// seatLines reports the seat of every review shard still out.
func (e *waitBeatEyes) seatLines(out []string, now int64) []string {
	seats, unread, ok := waitLiveSeatsRead(e.w, e.transcript(), out, now, e.bounds)
	e.miss(unread...)
	if !ok {
		return []string{waitLiveSeatsUnavailable()}
	}
	var lines []string
	for _, s := range seats {
		lines = append(lines, waitLiveSeatLines(s, e.bounds)...)
	}
	return e.missLines(lines)
}

// sessionLines says whether the joined agents, or without them the whole session, show any life.
func (e *waitBeatEyes) sessionLines(s waitLiveScan, now int64) []string {
	var scope []string
	if e.join.Whole {
		scope = e.join.Agents
	}
	r := waitLiveSessionRead(e.w, e.transcript(), scope, waitLiveHushed(s.Agents), now, e.bounds)
	e.miss(r.Unread...)
	var lines []string
	for _, st := range r.Stalled {
		lines = append(lines, waitLiveStalledLines(st, e.bounds)...)
	}
	if waitLiveIdle(r, e.bounds) {
		return append(lines, waitLiveIdleLines(r)...)
	}
	return e.missLines(append(lines, waitLiveLivenessLines(r)...))
}

// waitBeatFlip marks the In-Flight row of the dispatch that delivered target as delivered-reachable. Only the
// row of a joined agent that is in flight and names this path is written. A write that is refused is said in
// one line and changes nothing else.
func waitBeatFlip(e *waitBeatEyes, target string) {
	if len(e.join.Agents) == 0 {
		return
	}
	e.claimsOnce()
	place := waitBeatPlace(e.w.Root, e.prefix, target)
	for _, agent := range e.join.Agents {
		rows, err := waitBeatRows(e.w)
		if err != nil {
			fmt.Fprintf(e.w.Stderr, "WARN: %s: %s cannot be read, so no In-Flight row was set to delivered-reachable for %s: %v\n", WaitVerb, base.ShownName(record.SnapshotPath(e.w)), base.ShownName(target), err)
			return
		}
		if !waitBeatRowNames(rows, agent, e.w.Root, place) {
			continue
		}
		var said bytes.Buffer
		quiet := e.w
		quiet.Stdout, quiet.Stderr = &said, &said
		args := []string{"--row-status", agent, "delivered-reachable"}
		r := record.SnapshotUpdate(quiet, args)
		if r.Exit != 0 {
			fmt.Fprintf(e.w.Stderr, "WARN: %s: the In-Flight row of %s was not set to delivered-reachable: %s Run: %s\n", WaitVerb, agent,
				waitDeliverOneLine(said.String()), WaitCommand(record.SnapshotUpdateVerb, args...))
		} else if says := r.Values[record.SnapshotUnrecordedKey]; says != "" {
			fmt.Fprintf(e.w.Stderr, "NOTE: %s: %s now stands as delivered-reachable in the snapshot; its write left this undone: %s\n", WaitVerb, agent, waitDeliverOneLine(says))
		}
	}
}
