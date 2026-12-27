package hooks

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func lifeMarkerPath(w base.World) string { return record.OutputPath(w, ".recover-fired") }

// lifeFileID is a file's identity for the read credits and the ranges: "<bytes>-<the second it was changed>".
func lifeFileID(w base.World, path string) (string, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(st.Size, 10) + "-" + strconv.FormatInt(st.ModTime.Unix(), 10), nil
}

// lifeUpdater says whether the transcript is an update session's. One that is not named, cannot be read or
// holds no marker is no updater's: the check then stays as it is for a lead.
func lifeUpdater(w base.World, transcript string) bool {
	if transcript == "" {
		return false
	}
	facts, err := steer.SessionKind(w, transcript)
	return err == nil && facts.Marker == steer.MarkerUpdater
}

// lifeStartWrap puts the provenance marker over a SessionStart block. The first of the event's rows to emit
// mints the session's nonce and the next one uses it, so that every block of one start carries one nonce. A row
// knows that it is not the first by the context cap: something was already taken from it.
func lifeStartWrap(w base.World, p Payload, hook, body string) string {
	if p.ContextLeft >= FrameContextCap {
		// The text is whole when the nonce could not be stored, too.
		nonce, _ := record.ProvenanceMint(w)
		return record.ProvenanceMarker(hook, evStart, nonce) + "\n" + body
	}
	text, _ := record.ProvenanceWrap(w, hook, evStart, body)
	return text
}

// The recovery's state files, each in the state directory. recover removes them all when a new recovery
// starts; recover-gate writes them; handoff-entry reads and consumes the satisfied mark.
const (
	lifeSatisfiedName = ".recover-satisfied"
	lifeOwedName      = ".recover-advisor-owed"
	lifeProgressName  = ".recover-gate-progress"
	lifeCreditPrefix  = ".recover-credit" // then ".<role>.<pid>.<n>"
	lifeSliceName     = ".recover-snapshot-slice.md"
	lifeSliceIDName   = ".recover-snapshot-slice.id" // "<the snapshot's lifeFileID> <the slice's bytes>"
)

func lifeStatePath(w base.World, name string) string { return record.OutputPath(w, name) }

// lifeStateNames are the names in the state directory that are name itself or name, a dot and more.
func lifeStateNames(w base.World, name string) ([]string, error) {
	names, err := w.FS.ReadDir(record.OutputDir(w))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if n == name || strings.HasPrefix(n, name+".") {
			out = append(out, n)
		}
	}
	return out, nil
}
