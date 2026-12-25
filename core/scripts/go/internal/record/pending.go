package record

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
)

// PendingDir holds one marker for each tool call a gate is holding.
func PendingDir(w base.World) string { return OutputPath(w, ".gate-pending") }

// PendingMark says that a gate starts to hold a tool call. The state directory is never created here. When no
// marker could be written the error says why, and the returned hold still answers PendingOverlap.
func PendingMark(w base.World, gate, session, toolUse string) (PendingHold, error) {
	h := PendingHold{Gate: gate, Session: session, ToolUse: toolUse}
	name, err := pendingName(gate, session, toolUse)
	if err != nil {
		return h, err
	}
	info, err := w.FS.Stat(OutputDir(w))
	if err != nil {
		return h, err
	}
	if !info.IsDir {
		return h, fmt.Errorf("gate marker: %s is not a directory", OutputDir(w))
	}
	if err := w.FS.Mkdir(PendingDir(w), 0o755); err != nil {
		return h, err
	}
	file := filepath.Join(PendingDir(w), name)
	if err := w.FS.WriteFile(file, []byte(fmt.Sprintf("%d %d\n", w.Pid, w.Now().Unix())), 0o644); err != nil {
		return h, err
	}
	h.File = file
	return h, nil
}

// PendingOverlap says whether another tool call of the same session is being held now, by any gate. A hold
// with no marker of its own cannot be seen by the others, so it answers yes and its caller waits the longer
// time; so does a marker directory that cannot be read.
func PendingOverlap(w base.World, h PendingHold) bool {
	if h.File == "" {
		return true
	}
	names, err := w.FS.ReadDir(PendingDir(w))
	if err != nil {
		return true
	}
	for _, name := range names {
		if !pendingOther(name, h.Session, h.ToolUse) {
			continue
		}
		data, err := w.FS.ReadFile(filepath.Join(PendingDir(w), name))
		if err != nil {
			continue // cleared since the listing, or not a marker
		}
		pid, epoch, ok := pendingParse(data)
		if !ok {
			continue
		}
		started, alive := w.Alive(pid)
		if pendingLive(epoch, w.Now(), alive, started) {
			return true
		}
	}
	return false
}

// PendingClear takes this call's marker away.
func PendingClear(w base.World, h PendingHold) error {
	if h.File == "" {
		return nil
	}
	return w.FS.Remove(h.File)
}
