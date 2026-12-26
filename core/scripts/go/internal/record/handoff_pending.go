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
	data, there, err := handoffRead(w, HandoffStampPath(w))
	if err != nil || !there {
		return HandoffStamp{}, false
	}
	return HandoffStampParse(data)
}

// handoffRead reads a file that handoffFile finds. there is false, with no error, when nothing is at the path.
func handoffRead(w base.World, p string) (data []byte, there bool, err error) {
	if _, there, err = handoffFile(w, p); err != nil || !there {
		return nil, false, err
	}
	data, err = w.FS.ReadFile(p)
	if base.NothingThere(err) {
		return nil, false, nil
	}
	return data, err == nil, err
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
// HandoffKey constants, "" when none is pending. An input that cannot be read never arms the answer, and err
// then names the first such input: "not pending" beside an error is an answer that is not known. Nothing at an
// input's path is no error.
func HandoffPending(w base.World, session string) (pending bool, key string, err error) {
	var f handoffFacts
	f.Session = session
	seen := func(e error) {
		if err == nil {
			err = e
		}
	}
	var e error
	if _, f.Paused, e = handoffFile(w, HandoffPauseFlagPath(w)); !f.Paused {
		return false, "", e
	}
	_, f.Entered, e = handoffFile(w, HandoffEntryMarkerPath(w))
	seen(e)
	snap := InflightSnapshotPath(w)
	f.Snapshot, f.SnapshotRead, e = handoffRead(w, snap)
	seen(e)
	if f.SnapshotRead {
		st, _, e := handoffFile(w, snap)
		seen(e)
		f.SnapshotTime = st.ModTime
	}
	st, there, e := handoffFile(w, HandoffStampPath(w))
	seen(e)
	if f.StampThere, f.StampTime = there, st.ModTime; there {
		data, read, e := handoffRead(w, HandoffStampPath(w))
		seen(e)
		if read {
			f.Stamp, f.StampOK = HandoffStampParse(data)
		}
	}
	f.Log, f.LogRead, e = handoffRead(w, HandoffLogPath(w))
	seen(e)
	if p, ok := OursPath(w, handoffRoutingDist); ok {
		f.Schema, f.SchemaRead, e = handoffRead(w, p)
		seen(e)
	}
	pending, key = handoffPendingDecide(f)
	return pending, key, err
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
