package hooks

import (
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The handoff-entry check, after a Read: it tells a reader which lines of a protected file are still missing,
// records the step the lead is in and closes the gate it walked away from, logs a step the snapshot was not
// moved to, and marks that the lead is inside the handoff procedure.

func init() { Attach("handoff-entry", evPost, 1, lifeEntry) }

const (
	lifeEntryName        = "ai-dlc-handoff-entry"
	lifeEntryPendingName = ".step-entry-pending"
	lifeEntryLogName     = ".step-entry-mismatch.log"
)

func lifeEntry(w base.World, p Payload) Answer {
	if p.ToolName != "Read" {
		return Answer{}
	}
	set := record.ProtectedLoad(w)
	r, ok := lifeEntryReadOf(p.ToolInput, p.ToolResponse, set.WholeRead)
	if !ok {
		return Answer{}
	}
	cwd := p.Cwd
	if cwd == "" {
		cwd = w.Root
	}
	held := r.Path // the file's own name, where it can be told
	if at, err := base.PhysicalPath(w.FS, cwd, r.Path); err == nil {
		held = at
	}
	step := lifeEntryStep(held)
	if step == "" {
		step = lifeEntryStep(r.Path)
	}
	// Emitting text makes the state directory, so it is looked for before that.
	state := lifeIsDir(w, record.OutputDir(w))
	norm := set.Normalize(r.Path).Norm
	hint, note := "", ""
	if r.Bare && set.WholeRead(r.Path) {
		hint = lifeEntryBareText(r.Path)
	} else if state && p.SessionID != "" {
		if p.AgentID == "" && step != "" && !lifeEntryAside(step) && r.hasRange && r.PartOK && r.Part.Start == 1 {
			if m, there, err := lifeGateMarker(w); err == nil && !(there && lifeMarkerOwns(m, set, norm)) {
				lifeIntentArm(w, lifeIntentName(p.SessionID, "", norm), norm, true)
			}
		}
		var done bool
		if hint, done = lifeEntryMerge(w, p, r, norm, held); done {
			r.Whole = true
		}
	}
	if p.AgentID == "" && step != "" {
		note = lifeEntryPosit(w, p, r, step, norm)
		if state && p.SessionID != "" && r.Whole && !lifeEntryAside(step) {
			lifeEntryLog(w, p, step, held)
		}
	}
	if p.AgentID == "" && (lifeNamesHandoff(r.Path) || lifeNamesHandoff(held)) && !lifeEntryAsked(w, p) && state {
		if err := record.HandoffEnter(w); err != nil {
			lifeEntrySay(w, "the handoff in progress could not be marked: "+err.Error())
		}
	}
	return lifeEntryAnswer(w, p, note, hint)
}

func lifeEntrySay(w base.World, text string) { io.WriteString(w.Stderr, lifeEntryName+": "+text+"\n") }

// lifeEntryAnswer gives the texts as one block. What does not fit is left out, the hint first; the gate's
// note then goes to the operator.
func lifeEntryAnswer(w base.World, p Payload, note, hint string) Answer {
	texts := []string{note + "\n" + hint, note, hint}
	if note == "" || hint == "" {
		texts = texts[1:]
	}
	for _, t := range texts {
		if t == "" {
			continue
		}
		// The text is whole when the marker's nonce could not be stored, too.
		text, _ := record.ProvenanceWrap(w, lifeEntryName, evPost, t)
		if utf8.RuneCountInString(text) <= p.ContextLeft {
			a := Answer{Context: text}
			if t == hint {
				a.Message = note
			}
			return a
		}
	}
	return Answer{Message: note}
}

// lifeEntryMerge adds the lines a Read delivered to the file's open record. done says that the record is
// complete with them. Each call only appends its own lines, so that parallel reads lose none.
func lifeEntryMerge(w base.World, p Payload, r lifeEntryRead, norm, at string) (hint string, done bool) {
	file := lifeStatePath(w, lifeIntentDir) + "/" + lifeIntentName(p.SessionID, p.AgentID, norm)
	data, there, err := lifePlainFile(w, file)
	if err != nil || !there || !lifeIntentRead(data).Open || !r.PartOK {
		return "", false
	}
	if r.Part.Lines > 0 {
		if err := w.FS.Append(file, lifeIntentLine(r.Part), 0o644); err != nil {
			lifeEntrySay(w, "the lines of a Read could not be recorded: "+err.Error())
			return "", false
		}
	}
	if data, there, err = lifePlainFile(w, file); err != nil || !there {
		return "", false
	}
	rec := lifeIntentRead(data)
	spans, next, whole := lifeIntentCover(rec, r.Part.Total)
	switch {
	case !rec.Open: // another Read completed the record meanwhile
		w.FS.Remove(file)
		return "", false
	case whole:
		w.FS.Remove(file)
		return "", true
	case rec.Chunk:
		return "", false
	}
	limit := min(r.Part.Total-next+1, lifeReadLines)
	if text, there, err := lifePlainFile(w, at); err == nil && there {
		if sizes := lifeLineSizes(text); next <= len(sizes) {
			_, limit = lifeChunkOf(sizes, next, lifeSpan{})
		}
	}
	return lifeIntentHint(norm, r.Part.Total, spans, next, limit), false
}

// lifeEntryMarks are the marks that may name this call's Read as one the recovery asked for: the call's own,
// then the shared one.
func lifeEntryMarks(p Payload) []string {
	if id := lifeGateID(p.ToolUseID); id != "" {
		return []string{lifeSatisfiedName + "." + id, lifeSatisfiedName}
	}
	return []string{lifeSatisfiedName}
}

// lifeEntryMarked is the step file a mark names, as it was asked for and as its directory holds it.
func lifeEntryMarked(w base.World, stepFile string) []string {
	if at, err := base.PhysicalPath(w.FS, w.Root, stepFile); err == nil && stepFile != "" {
		return []string{stepFile, at}
	}
	return []string{stepFile}
}

// lifeEntryPosit records the lead's step, or closes the gate it left; note says so to the lead.
func lifeEntryPosit(w base.World, p Payload, r lifeEntryRead, step, norm string) (note string) {
	forced := false
	for _, name := range lifeEntryMarks(p) {
		data, there, err := lifePlainFile(w, lifeStatePath(w, name))
		if err != nil || !there || !lifeEntryNames(lifeEntryMarked(w, lifeMarkerParse(lifeNoNul(data)).StepFile), step, lifeEntryStep(r.Path)) {
			continue
		}
		forced = true
		if !lifeNamesHandoff("steps/" + step + ".md") { // that one is taken when the handoff marker is decided
			w.FS.Remove(lifeStatePath(w, name))
		}
		break
	}
	if p.SessionID == "" || !lifeIsDir(w, record.CheckpointDir(w)) {
		return ""
	}
	if forced {
		// The lines the lead reads after a narrowed mandate must not complete into a leave.
		w.FS.Remove(lifeStatePath(w, lifeIntentDir) + "/" + lifeIntentName(p.SessionID, "", norm))
	}
	open, err := record.CheckpointOpenNonce(w)
	var now record.CheckpointStepMark
	if err == nil {
		now, err = record.CheckpointStep(w)
	}
	if err != nil {
		lifeEntrySay(w, "the gate's record cannot be read ("+err.Error()+"), so it stays as it is")
		return ""
	}
	now.Step = string(lifeNoNul([]byte(now.Step)))
	move := lifeEntryGate(step, p.SessionID, forced, r.Whole, open.Nonce, now)
	switch {
	case move.Leave:
		left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: open.Nonce, LeftTo: step, GateStep: now.Step, Session: p.SessionID})
		if err != nil {
			lifeEntrySay(w, "the gate that was left could not be closed and recorded whole: "+err.Error())
		}
		if !left {
			return ""
		}
		note = lifeEntryLeftText(lifeRecoverInLayout(w, "core/scripts/go/"+shcmdEntry), open.Nonce, step)
	case move.Step == "":
		return ""
	default:
		if err := record.CheckpointStepWrite(w, move.Step, p.SessionID); err != nil {
			lifeEntrySay(w, "the lead's step could not be recorded: "+err.Error())
			return ""
		}
	}
	lifeEntryForget(w, p.SessionID, step)
	return note
}

// lifeEntryForget drops the lead's records of every other step file, so that one left from an earlier step
// never completes later into a leave.
func lifeEntryForget(w base.World, session, step string) {
	dir := lifeStatePath(w, lifeIntentDir)
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return // no record can be completed either
	}
	for _, n := range names {
		if strings.HasPrefix(n, lifeIntentName(session, "", "")) && strings.Contains(n, "steps_") &&
			strings.HasSuffix(n, ".md") && !strings.HasSuffix(n, "steps_"+lifeIntentSafe(step)+".md") {
			w.FS.Remove(dir + "/" + n)
		}
	}
}

// lifeEntryLog writes a line when the lead went on from a step that declares itself while the snapshot names
// another one, and remembers a step that declares itself.
func lifeEntryLog(w base.World, p Payload, step, at string) {
	file := lifeStatePath(w, lifeEntryPendingName)
	data, there, err := lifePlainFile(w, file)
	if err != nil {
		lifeEntrySay(w, "the last step entered cannot be read: "+err.Error())
	}
	if there {
		w.FS.Remove(file)
		if entered, session := lifeEntryPendingOf(data); entered != "" && session == p.SessionID {
			position := lifeEntryPosition(lifePlainFile(w, record.SnapshotPath(w)))
			if position != entered+".md" {
				line := lifeEntryMismatch(record.StatefileStampTime(w.Now()), session, entered, position, step)
				if err := w.FS.Append(lifeStatePath(w, lifeEntryLogName), line, 0o644); err != nil {
					lifeEntrySay(w, "a step the snapshot was not moved to could not be logged: "+err.Error())
				}
			}
		}
	}
	text, there, err := lifePlainFile(w, at)
	if err != nil {
		lifeEntrySay(w, "the step file cannot be read: "+err.Error())
	}
	if there && lifeEntryDeclares(text, step) {
		if err := w.FS.WriteFile(file, lifeEntryPending(step, p.SessionID), 0o644); err != nil {
			lifeEntrySay(w, "the step entered could not be recorded: "+err.Error())
		}
	}
}

// lifeEntryAsked says whether the recovery asked for this Read of the handoff step file, and takes the mark
// that says so. A mark that cannot be read says nothing: a marker too many can be cleared, and one too few
// loses the handoff at the next compaction.
func lifeEntryAsked(w base.World, p Payload) bool {
	for _, name := range lifeEntryMarks(p) {
		data, there, err := lifePlainFile(w, lifeStatePath(w, name))
		if err != nil || !there {
			continue
		}
		w.FS.Remove(lifeStatePath(w, name))
		if slices.ContainsFunc(lifeEntryMarked(w, lifeMarkerParse(lifeNoNul(data)).StepFile), lifeNamesHandoff) {
			return true
		}
		break
	}
	m, there, err := lifeGateMarker(w)
	return err == nil && there && m.StepResolved == "1" && slices.ContainsFunc(lifeEntryMarked(w, m.StepFile), lifeNamesHandoff) &&
		!lifeForeign(m, p.SessionID) && !lifeUpdater(w, p.TranscriptPath)
}
