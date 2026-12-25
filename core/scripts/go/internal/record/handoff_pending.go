package record

import (
	"errors"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// handoffRoutingDist is the pause-routing declaration, by its path in the distribution.
const handoffRoutingDist = "core/schemas/pause-routing.json"

// HandoffStampRead reads the completion stamp. ok is false when there is none, it cannot be read, or its
// first line does not parse.
func HandoffStampRead(w base.World) (s HandoffStamp, ok bool) {
	p := HandoffStampPath(w)
	st, err := w.FS.Stat(p)
	if err != nil || st.IsDir {
		return HandoffStamp{}, false
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return HandoffStamp{}, false
	}
	return HandoffStampParse(data)
}

// HandoffStampWrite writes the completion stamp: completedAt (the UTC time the caller's check began, never a
// fresh reading of the clock), the session, and every record line the snapshot carries now. The stop guard
// calls it only where it has read every handoff step as done. A reader never sees half a stamp.
func HandoffStampWrite(w base.World, completedAt, session string) error {
	var records []string
	data, err := w.FS.ReadFile(InflightSnapshotPath(w))
	switch {
	case err == nil:
		records = HandoffRecordLines(data)
	case !errors.Is(err, fs.ErrNotExist):
		// a stamp without the record lines of a snapshot that could not be read would leave the finished
		// handoff pending once the snapshot can be read again
		return err
	}
	p := HandoffStampPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(p, HandoffStampCompose(completedAt, session, records), 0o644)
}

// HandoffPending answers whether a handoff is pending for this session, and which key armed it: one of the
// HandoffKey constants, "" when none is pending. Every input that cannot be read counts as absent, so the
// answer for a state that cannot be read is "not pending".
func HandoffPending(w base.World, session string) (pending bool, key string) {
	var f handoffFacts
	f.Session = session
	file := func(p string) bool {
		st, err := w.FS.Stat(p)
		return err == nil && !st.IsDir
	}
	f.Paused = file(HandoffPauseFlagPath(w))
	if !f.Paused {
		return false, ""
	}
	f.Entered = file(HandoffEntryMarkerPath(w))
	snap := InflightSnapshotPath(w)
	if data, err := w.FS.ReadFile(snap); err == nil {
		f.Snapshot, f.SnapshotRead = data, true
		if st, err := w.FS.Stat(snap); err == nil {
			f.SnapshotTime = st.ModTime
		}
	}
	if st, err := w.FS.Stat(HandoffStampPath(w)); err == nil && !st.IsDir {
		f.StampThere, f.StampTime = true, st.ModTime
	}
	f.Stamp, f.StampOK = HandoffStampRead(w)
	if data, err := w.FS.ReadFile(HandoffLogPath(w)); err == nil {
		f.Log, f.LogRead = data, true
	}
	if p, ok := OursPath(w, handoffRoutingDist); ok {
		if data, err := w.FS.ReadFile(p); err == nil {
			f.Schema, f.SchemaRead = data, true
		}
	}
	return handoffPendingDecide(f)
}

// HandoffLogAppend adds one entry to the flow log, in one write. The entry is the caller's text and ends
// with its own newline. A log that is not there yet is created with its legend first; of two callers that
// find no log, one writes the legend and both entries follow it.
func HandoffLogAppend(w base.World, entry string) error {
	return appendWithHeader(w, HandoffLogPath(w), HandoffLogHeader, entry)
}

// HandoffLogSeed creates the flow log with its legend when it is not there, and does nothing when it is.
func HandoffLogSeed(w base.World) error {
	return appendWithHeader(w, HandoffLogPath(w), HandoffLogHeader, "")
}
