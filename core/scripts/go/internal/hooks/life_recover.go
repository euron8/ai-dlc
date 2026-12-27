package hooks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

func init() { Attach("recover", evStart, 1, lifeRecoverRow) }

const (
	lifeRecoverPositionEnv = "AI_DLC_RECOVER_POSITION_MAX_BYTES"
	lifeRecoverLimitEnv    = "AI_DLC_HOOK_CONTEXT_LIMIT"
	lifeRecoverSkillDir    = "core/skills/ai-dlc/"
)

// lifeRecoverRow gives the lead the recovery block after a compaction and leaves the marker the recover gate
// arms on. A project with no snapshot, a teammate, an update session and any other start of a session get
// nothing, and nothing is written for them.
func lifeRecoverRow(w base.World, p Payload) Answer {
	if p.Source != "compact" || p.AgentID != "" {
		return Answer{}
	}
	snapshot := record.SnapshotPath(w)
	if st, err := w.FS.Stat(snapshot); base.NothingThere(err) || err == nil && st.IsDir {
		return Answer{}
	}
	if lifeUpdater(w, p.TranscriptPath) {
		return Answer{}
	}
	var notes []string
	note := func(what string, err error) {
		if err != nil {
			notes = append(notes, "AI/DLC recovery: "+what+": "+err.Error())
		}
	}
	note("the context sensor's state from before the compaction could not be removed", w.FS.Remove(record.StatefileSensorPath(w)))
	note("a mark of an earlier recovery could not be removed", lifeRecoverForget(w))

	text, id, err := lifeRecoverRead(w, snapshot)
	note("the snapshot could not be read", err)
	doc := record.SnapshotParse(text)
	f := lifeRecoverFacts{
		Program:        lifeRecoverInLayout(w, "core/scripts/go/"+shcmdEntry),
		Snapshot:       lifeRecoverFromRoot(w, snapshot),
		Digest:         lifeRecoverInLayout(w, lifeRecoverSkillDir+"postcompact-digest.md"),
		Skill:          lifeRecoverInLayout(w, lifeRecoverSkillDir+"SKILL.md"),
		SnapshotUnread: err != nil,
		Position:       lifeRecoverPosition(doc, lifeRecoverNumber(w.Env(lifeRecoverPositionEnv), lifeRecoverPositionMax)),
	}
	step, rangesID, err := lifeRecoverStepOf(w, doc, p.SessionID)
	note("whether a handoff is pending could not be read whole", err)
	f.Step = step
	if f.SnapshotUnread {
		f.Unarmed = "the snapshot could not be read"
	}
	f.Gate, err = lifeRecoverGateOf(w, p.TranscriptPath)
	note("the gate checkpoint", err)
	for _, file := range record.DecPendingPaths(w) {
		name := lifeRecoverFromRoot(w, file)
		entries, err := record.DecEntriesRead(w, []string{file})
		if err != nil {
			f.TimedUnread = append(f.TimedUnread, name)
			continue
		}
		if open := lifeRecoverTimed(entries, w.Now()); len(open) > 0 {
			f.Timed = append(f.Timed, open...)
			f.TimedFiles = append(f.TimedFiles, name)
		}
	}
	sidecar := record.OutputPath(w, lifeSidecarName)
	if st, err := w.FS.Stat(sidecar); err == nil && !st.IsDir {
		f.Sidecar = lifeRecoverFromRoot(w, sidecar)
	}

	head := lifeStartWrap(w, p, lifeRecoverName, "")
	limit := lifeRecoverLimit(w.Env(lifeRecoverLimitEnv))
	room := lifeRecoverRoom(p.ContextLeft, limit)
	block := lifeRecoverFit(f, head, room)
	m := lifeMarker{
		FiredAt: record.StatefileStampTime(w.Now()), InjectedBytes: strconv.Itoa(lifeRecoverLen(block)), ContextLimit: strconv.Itoa(limit),
		Degraded: "no", SnapshotPath: f.Snapshot, StepFile: step.File, StepResolved: "0",
		StepRanges: step.Ranges, StepRangesID: rangesID, SessionID: p.SessionID,
	}
	if lifeRecoverLen(block) >= limit {
		m.Degraded = "yes"
	}
	if step.Resolved && f.Unarmed == "" {
		m.StepResolved = "1"
	}
	if err := w.FS.WriteFile(lifeMarkerPath(w), lifeMarkerRender(m), 0o644); err != nil {
		note("the marker could not be written, so the recover gate is not armed", err)
		// An earlier recovery's marker would hold the lead to that one's Reads.
		note("an earlier recovery's marker could not be removed and may still hold the session", w.FS.Remove(lifeMarkerPath(w)))
		f.Unarmed = "its marker could not be written"
		block = lifeRecoverFit(f, head, room)
	}
	if id != "" {
		note("the short copy of the snapshot could not be written", lifeRecoverSliceWrite(w, text, id))
	}
	if f.Gate.Told != "" {
		_, err := record.CheckpointLeftNote(w, f.Gate.Told)
		note("the gate that was left could not be marked as told", err)
	}
	return Answer{Context: block, Message: strings.Join(notes, "\n")}
}

// lifeRecoverForget removes what an earlier recovery left. The marker is not among it: this recovery writes
// its own.
func lifeRecoverForget(w base.World) error {
	var failed error
	remove := func(name string) {
		if err := w.FS.Remove(lifeStatePath(w, name)); err != nil && failed == nil {
			failed = err
		}
	}
	remove(lifeSliceName)
	remove(lifeSliceIDName)
	for _, name := range []string{lifeSatisfiedName, lifeOwedName, lifeProgressName, lifeCreditPrefix} {
		names, err := lifeStateNames(w, name)
		if err != nil {
			failed = err
			names = []string{name}
		}
		for _, n := range names {
			remove(n)
		}
	}
	return failed
}

// lifeRecoverRead reads a plain file and its identity. id is "" when the file changed while it was read.
func lifeRecoverRead(w base.World, path string) (data []byte, id string, err error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if !st.IsRegular {
		return nil, "", fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	before, err := lifeFileID(w, path)
	if err != nil {
		return nil, "", err
	}
	if data, err = w.FS.ReadFile(path); err != nil {
		return nil, "", err
	}
	if after, err := lifeFileID(w, path); err != nil || after != before || !strings.HasPrefix(after, strconv.Itoa(len(data))+"-") {
		return data, "", nil
	}
	return data, before, nil
}

// lifeRecoverInLayout is a file of ours as it is named from the project's root.
func lifeRecoverInLayout(w base.World, dist string) string {
	p, _ := base.InLayout(w.Layout, dist)
	return p
}

func lifeRecoverFromRoot(w base.World, path string) string {
	return strings.TrimPrefix(path, w.Root+"/")
}

func lifeRecoverAbs(w base.World, path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return w.Root + "/" + path
}

// lifeRecoverRanges is the line ranges of one sub-step, given as the snapshot writes it, whole. A test puts its own
// in its place.
var lifeRecoverRanges = func(subStep string, stepFile []byte) (string, error) {
	return state.SessionResumeRanges(subStep, stepFile, false)
}

// lifeRecoverStepOf is the step file the second mandate names, and its identity when ranges of it are named. err is
// for the operator: whether a handoff is pending could not be read whole.
func lifeRecoverStepOf(w base.World, d record.SnapshotDoc, session string) (s lifeRecoverStep, rangesID string, err error) {
	const steps = lifeRecoverSkillDir + "steps/"
	installed, _ := base.MapToInstalled(steps)
	dirs := []string{installed, steps}

	at := record.SnapshotPosition(d)
	s.Ambiguous, s.Names = at.Ambiguous, at.Names
	var body []byte
	var id string
	try := func(path string) bool {
		data, fileID, err := lifeRecoverRead(w, lifeRecoverAbs(w, path))
		if err != nil {
			return false
		}
		s.File, s.Resolved, body, id = path, true, data, fileID
		return true
	}
	if name := lifeRecoverStepValue(at); lifeRecoverUsable(name) {
		s.File = name
		if strings.Contains(name, "/") {
			try(name)
		} else {
			_ = try(dirs[0]+name) || try(dirs[1]+name) || try(name)
		}
	}
	// Between a request for a handoff and its end the snapshot still names the step that was interrupted.
	pending, _, err := record.HandoffPending(w, session)
	if pending {
		_ = try(dirs[0]+"handoff.md") || try(dirs[1]+"handoff.md")
	}
	if !s.Resolved || s.Ambiguous || !at.FromBullet || at.NotText || id == "" {
		return s, "", err
	}
	if sub := lifeRecoverSubStep(d, s.File); sub != "" {
		ranges, err := lifeRecoverRanges(sub, body)
		if ranges = strings.TrimSuffix(ranges, "\n"); err == nil && lifeRecoverRangesOK(ranges) {
			_, section, _ := strings.Cut(sub, "#")
			s.Ranges, s.Section, rangesID = ranges, section, id
		}
	}
	return s, rangesID, err
}

// lifeRecoverGateOf is the gate the compaction met: live, or left by the lead. One that this session's
// transcript shows as left is closed here. err is for the operator.
func lifeRecoverGateOf(w base.World, transcript string) (lifeRecoverGate, error) {
	open, err := record.CheckpointOpenNonce(w)
	if err != nil {
		return lifeRecoverGate{Unread: err.Error()}, err
	}
	if !open.Present {
		left, err := record.CheckpointLeft(w)
		if err != nil {
			return lifeRecoverGate{Unread: err.Error()}, err
		}
		if !left.Present || left.Noted || left.Nonce == "" && left.LeftTo == "" {
			return lifeRecoverGate{}, nil
		}
		if !lifeRecoverNonceRE.MatchString(left.Nonce) {
			return lifeRecoverGate{Told: left.Nonce, Unread: "a gate was left and its record names no gate that can be read"}, nil
		}
		if left.LeftTo == "" {
			return lifeRecoverGate{Told: left.Nonce, Unread: "gate " + left.Nonce + " was left and closed, so do not resume it; its record does not name the step it was left for"}, nil
		}
		return lifeRecoverGate{Told: left.Nonce, Nonce: left.Nonce, LeftTo: lifeRecoverCut(lifeRecoverPlain(left.LeftTo), 80)}, nil
	}
	if !lifeRecoverNonceRE.MatchString(open.Nonce) {
		return lifeRecoverGate{Unread: "a gate is marked open and the marker names no gate that can be read"}, nil
	}
	live := lifeRecoverGate{Nonce: open.Nonce}
	if transcript == "" {
		return live, nil
	}
	lines, _, err := record.TranscriptRead(w, transcript, record.TranscriptOptions{DropSidechain: true, DropBlobs: true})
	if err != nil {
		return live, fmt.Errorf("the transcript could not be read, so the open gate is taken as live: %w", err)
	}
	to, isLeft := lifeRecoverLeft(lifeRecoverEvents(lines))
	if !isLeft || !lifeRecoverBound(open.Nonce, to.OpenedAt) {
		return live, nil
	}
	closed, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: open.Nonce, LeftTo: to.To, GateStep: to.GateStep})
	if closed {
		live.LeftTo, live.Told = lifeRecoverCut(to.To, 80), open.Nonce
	}
	return live, err
}

// lifeRecoverSliceWrite writes the snapshot's short copy and then its identity, or leaves neither.
func lifeRecoverSliceWrite(w base.World, snapshot []byte, id string) error {
	slice := lifeRecoverSlice(snapshot)
	if slice == "" {
		return nil
	}
	err := w.FS.WriteFile(lifeStatePath(w, lifeSliceName), []byte(slice), 0o644)
	if err == nil {
		err = w.FS.WriteFile(lifeStatePath(w, lifeSliceIDName), []byte(id+" "+strconv.Itoa(len(slice))+"\n"), 0o644)
	}
	if err != nil {
		_ = w.FS.Remove(lifeStatePath(w, lifeSliceName))
		_ = w.FS.Remove(lifeStatePath(w, lifeSliceIDName))
	}
	return err
}
