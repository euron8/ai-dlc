package hooks

import (
	"errors"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The recover gate. After a compaction it holds the lead to the reads the recovery block names, and then to an
// advisor call before its first dispatch or write. The first phase judges the call as it was sent. The second
// waits for a call whose own transcript line is not there yet, and gives a bare Read of a protected file the
// offset that has the file itself returned.

func init() {
	Attach("recover-gate", evPre, 1, lifeGateFirst)
	Attach("recover-gate", evPre, 2, lifeGateSecond)
}

const (
	lifeGateName   = "ai-dlc-recover-gate"
	lifeGateNetEnv = "RECOVER_GATE_NET"
	lifeIntentDir  = ".read-intent"
)

func lifeGateFirst(w base.World, p Payload) Answer {
	p = lifeGatePayload(p)
	m, there, err := lifeGateMarker(w)
	if err != nil {
		lifeGateSay(w, "the recovery marker cannot be read ("+err.Error()+"), so this call is not held to the recovery's reads")
		return Answer{}
	}
	lifeGateIntent(w, p, m)
	if there {
		return lifeGateReads(w, p, m)
	}
	return lifeGateAdvisor(w, p, false)
}

func lifeGateSecond(w base.World, p Payload) Answer {
	p = lifeGatePayload(p)
	if p.ToolName == "Read" {
		to, _ := lifeGateRewrite(p.ToolName, p.ToolInput, record.ProtectedLoad(w))
		return Answer{Rewrite: to}
	}
	if _, there, err := lifeGateMarker(w); there || err != nil {
		return Answer{}
	}
	return lifeGateAdvisor(w, p, true)
}

func lifeGateSay(w base.World, text string) { io.WriteString(w.Stderr, lifeGateName+": "+text+"\n") }

// lifePlainFile reads a file that is there and is a plain one. Anything else at the path is no such file.
func lifePlainFile(w base.World, path string) (data []byte, there bool, err error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		if base.NothingThere(err) {
			err = nil
		}
		return nil, false, err
	}
	if !st.IsRegular {
		return nil, false, nil
	}
	data, err = w.FS.ReadFile(path)
	if err != nil && base.NothingThere(err) {
		return nil, false, nil
	}
	return data, err == nil, err
}

func lifeIsDir(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsDir
}

func lifeGateMarker(w base.World) (m lifeMarker, there bool, err error) {
	data, there, err := lifePlainFile(w, lifeMarkerPath(w))
	return lifeMarkerParse(lifeNoNul(data)), there, err
}

// lifeGateIntent records that a session asked for a protected file whole, for the handoff-entry check to say
// which lines are still missing if the Read does not deliver them. It decides nothing, and a record that
// cannot be written costs only that line.
func lifeGateIntent(w base.World, p Payload, m lifeMarker) {
	r := lifeGateReadOf(p.ToolName, p.ToolInput)
	if r.Path == "" || r.Ranged || r.Odd || p.SessionID == "" || !lifeIsDir(w, record.OutputDir(w)) {
		return
	}
	set := record.ProtectedLoad(w)
	norm := set.Normalize(r.Path).Norm
	if !set.Protected(r.Path) || lifeMarkerOwns(m, set, norm) && m != (lifeMarker{}) {
		return
	}
	dir := lifeStatePath(w, lifeIntentDir)
	if names, err := w.FS.ReadDir(dir); err == nil {
		for _, n := range names {
			if !strings.HasPrefix(n, lifeIntentPrefix(p.SessionID)) && !lifeIsDir(w, dir+"/"+n) {
				w.FS.Remove(dir + "/" + n)
			}
		}
	}
	lifeIntentArm(w, lifeIntentName(p.SessionID, p.AgentID, norm), norm, false)
}

// lifeIntentArm opens a record that is not open. It only appends, so that ranges other calls add meanwhile stay.
func lifeIntentArm(w base.World, name, norm string, chunk bool) {
	file := lifeStatePath(w, lifeIntentDir) + "/" + name
	if data, there, err := lifePlainFile(w, file); err != nil || there && lifeIntentRead(data).Open {
		return
	}
	if w.FS.Mkdir(lifeStatePath(w, lifeIntentDir), 0o755) == nil {
		w.FS.Append(file, lifeGateIntentText(norm, chunk), 0o644)
	}
}

// The reads.

func lifeGateReads(w base.World, p Payload, m lifeMarker) Answer {
	if p.AgentID != "" || m.StepResolved != "1" || m.SnapshotPath == "" || m.StepFile == "" ||
		lifeForeign(m, p.SessionID) || lifeUpdater(w, p.TranscriptPath) {
		return Answer{}
	}
	near := lifeGateNear(w, p.Cwd)
	snap, err := lifeGateOpen(w, m.SnapshotPath, near)
	step, stepErr := lifeGateOpen(w, m.StepFile, near)
	if err == nil {
		err = stepErr
	}
	if err != nil {
		lifeGateSay(w, "a file the recovery names cannot be read ("+err.Error()+"), so the recovery's reads are no longer asked for")
		lifeGateClear(w)
		return Answer{}
	}
	f := lifeGateFacts{Read: lifeGateReadOf(p.ToolName, p.ToolInput), Snap: snap, Step: step, Handoff: lifeNamesHandoff(m.StepFile)}
	f.Owed, f.OwedNamed = lifeGateRanges(m, step.ID, len(step.Sizes))
	lifeGateSlicePut(w, &f, near)
	lifeGatePlace(w, p, &f, m, near)

	next, _ := lifeGateNext(lifeGateSpans(w, "snap", snap.ID), []lifeSpan{{1, len(snap.Sizes)}})
	f.SnapCovered = next == 0
	// Every way out of a recovery is a write in the state directory. While it may not be written, nothing is
	// held. After any other error the calls stay held: a Read that cannot be credited ends the recovery below.
	stage := "snapshot\n"
	if f.SnapCovered {
		stage = "step\n"
	}
	if err := w.FS.WriteFile(lifeStatePath(w, lifeProgressName), []byte(stage), 0o644); err != nil && lifeGateShut(err) {
		lifeGateSay(w, "the state directory cannot be written ("+err.Error()+"), so this call is not held to the recovery's reads")
		return Answer{}
	}
	satisfied := []byte("step_file=" + lifeOneLine(m.StepFile) + "\n")
	id := lifeGateID(p.ToolUseID)
	if f.On.has(lifeGateStep) && f.Handoff && f.SnapCovered && f.Read.Ranged && id != "" {
		// Before the credit: another chunk that ends the recovery meanwhile must not leave this one unmarked.
		lifeGateMark(w, lifeSatisfiedName+"."+id, satisfied)
	}
	snapLines, stepLines := lifeGateCredits(f)
	for _, c := range []struct {
		role, of string
		lines    lifeSpan
	}{{"snap", snap.ID, snapLines}, {"step", step.ID, stepLines}} {
		role, of, lines := c.role, c.of, c.lines
		if lines == (lifeSpan{}) {
			continue
		}
		name := lifeCreditPrefix + "." + role + "." + strconv.Itoa(w.Pid) + "." + strconv.Itoa(lines.From) + "-" + strconv.Itoa(lines.To)
		if err := w.FS.WriteFile(lifeStatePath(w, name), lifeGateCreditText(lines, of), 0o644); err != nil {
			lifeGateSay(w, "a Read could not be credited ("+err.Error()+"), so the recovery's reads are no longer asked for")
			lifeGateClear(w)
			return Answer{}
		}
	}
	snapSpans, stepSpans := lifeGateSpans(w, "snap", snap.ID), lifeGateSpans(w, "step", step.ID)
	// The call that ends a recovery takes the marker away before the credits, so credits read while the marker
	// still stands are whole.
	if _, there, err := lifeGateMarker(w); !there || err != nil {
		return Answer{}
	}
	v := lifeGateJudge(f, snapSpans, stepSpans)
	if v.Satisfied {
		if !f.Handoff || id == "" {
			lifeGateMark(w, lifeSatisfiedName, satisfied)
		}
		if lifeGateDigestThere(w) {
			lifeGateOwe(w, lifeOwed{Session: p.SessionID})
		}
		lifeGateClear(w)
	}
	a := Answer{Deny: v.Deny}
	if v.Deny != "" {
		// The text is whole when the marker's nonce could not be stored, too.
		text, _ := record.ProvenanceWrap(w, lifeGateName, evPre, v.Context)
		if utf8.RuneCountInString(text) <= p.ContextLeft {
			a.Context = text
		}
	}
	return a
}

// lifeGateNear says whether a path from the root is also one from where the caller stands.
func lifeGateNear(w base.World, cwd string) bool {
	if cwd == "" {
		return true
	}
	same, err := w.FS.SameFile(cwd, w.Root)
	return err == nil && same
}

func lifeGateSpell(w base.World, path string, near bool) string {
	if near || strings.HasPrefix(path, "/") {
		return path
	}
	return w.Root + "/" + path
}

// lifeGateShut says whether a write failed because the directory may not be written.
func lifeGateShut(err error) bool {
	return errors.Is(err, fs.ErrPermission) || strings.HasSuffix(err.Error(), ": read-only file system")
}

// lifeGateOpen reads one file a recovery names.
func lifeGateOpen(w base.World, path string, near bool) (f lifeGateFile, err error) {
	at := lifeGateSpell(w, path, false)
	if f.ID, err = lifeFileID(w, at); err != nil {
		return f, err
	}
	data, there, err := lifePlainFile(w, at)
	if err == nil && !there {
		err = lifeNoFile(path)
	}
	f.Name, f.Sizes = lifeOneLine(lifeGateSpell(w, path, near)), lifeLineSizes(data)
	return f, err
}

type lifeNoFile string

func (e lifeNoFile) Error() string { return base.ShownName(string(e)) + " is no plain file" }

// lifeGatePlace says which of the recovery's files the call reads. A path counts as one of them only when it is
// written with the same names: one that goes through a link or a ".." is any other file. Two of them that carry
// one name are both read.
func lifeGatePlace(w base.World, p Payload, f *lifeGateFacts, m lifeMarker, near bool) {
	path := f.Read.Path
	if path == "" {
		return
	}
	if !near && !strings.HasPrefix(path, "/") {
		path = p.Cwd + "/" + path
	}
	roots := []string{w.Root}
	if given := w.Env("CLAUDE_PROJECT_DIR"); strings.HasPrefix(given, "/") && lifeGateNear(w, given) {
		roots = append(roots, given)
	}
	asked := lifeGateInside(path, roots)
	if asked == lifeGateInside(m.SnapshotPath, roots) {
		f.On |= lifeGateSnap
	}
	if asked == lifeGateInside(m.StepFile, roots) {
		f.On |= lifeGateStep
	}
	if asked == record.OutputName+"/"+lifeSliceName {
		f.On |= lifeGateSlice
		_, f.Rewritten = lifeGateRewrite(p.ToolName, p.ToolInput, record.ProtectedLoad(w))
	}
	for _, d := range lifeDigestPaths(w) {
		if file, err := lifeGateOpen(w, d, near); err == nil && d == asked {
			f.On, f.Digest = f.On|lifeGateDigest, file
			f.Digest.Name = lifeOneLine(f.Read.Path)
		}
	}
}

// lifeGateSlicePut offers the slice when its id file still names the snapshot as it is and the slice's own size.
func lifeGateSlicePut(w base.World, f *lifeGateFacts, near bool) {
	id, there, err := lifePlainFile(w, lifeStatePath(w, lifeSliceIDName))
	if err != nil || !there {
		return
	}
	slice, there, err := lifePlainFile(w, lifeStatePath(w, lifeSliceName))
	line, _, ended := strings.Cut(string(id), "\n")
	fields := base.FieldsAwk(line)
	if err != nil || !ended || !there || len(fields) != 2 || fields[0] != f.Snap.ID || fields[1] != strconv.Itoa(len(slice)) || len(slice) > lifeReadChunk {
		return
	}
	f.Slice, f.SliceLines = lifeGateSpell(w, record.OutputName+"/"+lifeSliceName, near), len(lifeLineSizes(slice))
}

// lifeDigestPaths are the places of the digest, from the root, in either layout.
func lifeDigestPaths(w base.World) []string {
	return []string{".claude/skills/ai-dlc/" + lifeDigestName, "core/skills/ai-dlc/" + lifeDigestName}
}

func lifeGateDigestThere(w base.World) bool {
	for _, d := range lifeDigestPaths(w) {
		if _, there, err := lifePlainFile(w, w.Root+"/"+d); there && err == nil {
			return true
		}
	}
	return false
}

// lifeGateSpans are the credited lines of one role. A credit that went away since the listing, or cannot be
// read, credits nothing.
func lifeGateSpans(w base.World, role, id string) (out []lifeSpan) {
	names, err := lifeStateNames(w, lifeCreditPrefix+"."+role)
	if err != nil {
		lifeGateSay(w, "the recovery's credits cannot be listed ("+err.Error()+"), so none counts")
	}
	for _, n := range names {
		if data, there, err := lifePlainFile(w, lifeStatePath(w, n)); err == nil && there {
			if s, ok := lifeGateCreditOf(data, id); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// lifeGateMark writes a mark for the handoff-entry check. A mark that is not whole on disk is none: that check
// then takes the read for the lead's own.
func lifeGateMark(w base.World, name string, text []byte) {
	if err := w.FS.WriteFile(lifeStatePath(w, name), text, 0o644); err != nil {
		w.FS.Remove(lifeStatePath(w, name))
		lifeGateSay(w, "the mark of a read the recovery asked for could not be written ("+err.Error()+")")
	}
}

// lifeGateClear ends the recovery's reads: the marker first, and the credits after it.
func lifeGateClear(w base.World) {
	names := []string{lifeProgressName}
	credits, err := lifeStateNames(w, lifeCreditPrefix)
	if merr := w.FS.Remove(lifeMarkerPath(w)); merr != nil {
		err = merr
	}
	begun, _ := lifeStateNames(w, "."+lifeCreditPrefix) // credits whose writer was ended before it was done
	for _, n := range append(append(names, credits...), begun...) {
		if rerr := w.FS.Remove(lifeStatePath(w, n)); rerr != nil && err == nil {
			err = rerr
		}
	}
	if err != nil {
		lifeGateSay(w, "the recovery's state could not be cleared: "+err.Error())
	}
}

// The advisor stage.

func lifeGateOwe(w base.World, o lifeOwed) {
	if err := w.FS.WriteFile(lifeStatePath(w, lifeOwedName), lifeOwedRender(o), 0o644); err != nil {
		lifeGateSay(w, "the advisor stage's state could not be written: "+err.Error())
	}
}

// lifeGateOwed reads the stage's state. A file that is there and cannot be read is the state with no count: the
// stage stands, and the advisor call ends it.
func lifeGateOwed(w base.World) (o lifeOwed, there bool) {
	path := lifeStatePath(w, lifeOwedName)
	if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
		return o, false
	}
	data, err := w.FS.ReadFile(path)
	if base.NothingThere(err) {
		return o, false
	}
	return lifeOwedParse(lifeNoNul(data)), true
}

func lifeGateOver(w base.World) Answer {
	if err := w.FS.Remove(lifeStatePath(w, lifeOwedName)); err != nil {
		lifeGateSay(w, "the advisor stage's state could not be removed: "+err.Error())
	}
	return Answer{}
}

// lifeGateAdvisor judges a call against the advisor stage. Without wait, a call whose own transcript line is
// not there yet is left for the second phase.
func lifeGateAdvisor(w base.World, p Payload, wait bool) Answer {
	owed, there := lifeGateOwed(w)
	if !there {
		return Answer{}
	}
	command, _ := shcmdCommand(p)
	if p.AgentID != "" || !lifeGateHolds(p.ToolName, command) {
		return Answer{}
	}
	if owed.Session != "" && p.SessionID != "" && owed.Session != p.SessionID {
		return lifeGateOver(w)
	}
	if p.TranscriptPath == "" {
		return Answer{}
	}
	var scan lifeGateScan
	at := shcmdAdvCase{File: p.TranscriptPath, Ask: shcmdAdvAsk{ID: p.ToolUseID}}
	look := func() error {
		data, there, err := lifePlainFile(w, p.TranscriptPath)
		if err == nil && !there {
			err = lifeNoFile(p.TranscriptPath)
		}
		if err != nil {
			return err
		}
		lines, _ := record.TranscriptParse(data, record.TranscriptOptions{DropBlobs: true})
		scan = lifeGateScanOf(lines, p.ToolUseID)
		at.Read = int64(strings.LastIndexByte(string(data), '\n') + 1)
		return nil
	}
	if err := look(); err != nil {
		if !wait { // the first phase says it for both
			lifeGateSay(w, "the transcript cannot be read ("+err.Error()+"), so touchpoint R is not enforced on this call")
		}
		return Answer{}
	}
	seconds, overlap := 0, false
	if scan.duty().owed() && !scan.Seen {
		if p.ToolUseID == "" || !wait {
			return Answer{} // a call with no id can never be seen
		}
		seconds, overlap = lifeGateHold(w, p, func() bool {
			if shcmdAdvLanded(w, &at) {
				look() // on an error the last reading stands
			}
			return scan.Seen || !scan.duty().owed()
		})
	}
	switch duty := scan.duty(); {
	case duty.over():
		return lifeGateOver(w)
	case !duty.owed():
		return Answer{}
	}
	// The other calls of the message may have written the state while this one waited.
	if owed, there = lifeGateOwed(w); !there {
		return Answer{}
	}
	move := lifeGateAfter(owed, scan.Seen, scan.Message)
	if !scan.Seen {
		lifeGateSay(w, lifeGateExpiredText(seconds, overlap, move.Second, p.TranscriptPath))
	}
	if move.Drop {
		return lifeGateOver(w)
	}
	if move.Write {
		lifeGateOwe(w, move.Owed) // a call is refused at this count whether or not it could be kept
	}
	if !move.Deny {
		return Answer{}
	}
	if scan.duty() == lifeDutyDigest {
		file, err := lifeGateOpen(w, scan.Path, true)
		if err != nil {
			file.Sizes = nil // the transcript's count bounds the chunk
		}
		return Answer{Deny: lifeGateDigestText(scan, file.Sizes, p.ToolName, move.Owed.Denies)}
	}
	return Answer{Deny: lifeGateAdvisorText(scan, p.ToolName, move.Owed.Denies)}
}

// lifeGateHold waits until settled answers true or the wait's bound is reached. The mark that other gates see
// stands only while it waits.
func lifeGateHold(w base.World, p Payload, settled func() bool) (seconds int, overlap bool) {
	state := lifeGateWaitFrom(w.Now(), p.Deadline, w.Env(lifeGateNetEnv))
	var hold record.PendingHold
	marked, other := false, false
	defer func() {
		if marked {
			record.PendingClear(w, hold)
		}
	}()
	for {
		var sleep, bound time.Duration
		var ended bool
		if state, sleep, bound, ended = state.next(other, w.Now()); ended {
			return int(bound / time.Second), state.Overlap
		}
		if !marked {
			hold, _ = record.PendingMark(w, "recover", p.SessionID, p.ToolUseID) // with no marker the overlap answers yes
			marked = true
		}
		w.Sleep(sleep)
		other = !state.Overlap && record.PendingOverlap(w, hold)
		if settled() {
			return 0, state.Overlap
		}
	}
}

// lifeGateID is a tool use id as it stands in a file name.
func lifeGateID(id string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x80 && (base.IsAlnumC(byte(r)) || r == '_' || r == '-') {
			return r
		}
		return -1
	}, id)
}
