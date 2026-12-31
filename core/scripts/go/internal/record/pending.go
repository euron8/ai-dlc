package record

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"

	"ai-dlc/internal/base"
)

// PendingDir holds one marker for each tool call a gate is holding.
func PendingDir(w base.World) string { return OutputPath(w, ".gate-pending") }

// pendingGuard orders one marker's write against its removal. Whoever takes the marker away first (the
// exit function or PendingClear) closes the guard, and nothing writes the marker after that: a signal that
// comes between the marker's registration and its write leaves no marker behind.
type pendingGuard struct {
	mu      sync.Mutex
	closed  bool // nothing writes the marker any more
	removed bool // the marker is gone: a removal succeeded
}

// take closes the guard and removes the marker. A removal that succeeded is never repeated; one that
// failed is tried again by the next caller. No command, lock or sleep is used under the mutex, so the
// verb's side never stops while it holds it.
func (g *pendingGuard) take(fsys base.FS, file string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	if g.removed {
		return nil
	}
	err := fsys.Remove(file)
	if err == nil {
		g.removed = true
	}
	return err
}

// errPendingEnding is PendingMark's answer when the process was already ending when the marker would have
// been written.
var errPendingEnding = errors.New("gate marker: not written, the process is ending")

// PendingMark says that a gate starts to hold a tool call. The state directory is never created here. When no
// marker could be written the error says why, and the returned hold still answers PendingOverlap.
//
// The marker is taken away when the verb returns or panics and when INT, QUIT, TERM or HUP ends the process
// (World.AtExit), so a hook that is ended while it holds a call leaves no marker for the others to wait on.
// PendingClear is still the caller's to call at the end of its wait.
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
		return h, fmt.Errorf("gate marker: %s is not a directory", base.ShownName(OutputDir(w)))
	}
	file := filepath.Join(PendingDir(w), name)
	g := &pendingGuard{}
	if w.AtExit != nil {
		// Registered before the write: the removal is never owed by a marker nobody would remove.
		w.AtExit(func(x base.World) { g.take(x.FS, file) })
		if w.Sleep != nil {
			// A signal that came before the registration has run the exit functions already, and this one
			// would never run: the verb's Sleep does not return then, so no marker is written.
			w.Sleep(0)
		}
	}
	if err := w.FS.Mkdir(PendingDir(w), 0o755); err != nil {
		return h, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return h, errPendingEnding
	}
	if err := w.FS.WriteFile(file, []byte(fmt.Sprintf("%d %d\n", w.Pid, w.Now().Unix())), 0o644); err != nil {
		return h, err
	}
	h.File, h.guard = file, g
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
		data, err := base.ReadPlain(w.FS, filepath.Join(PendingDir(w), name))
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

// PendingClear takes this call's marker away. Once a removal succeeded (an earlier clear's, or the exit
// function's) nothing is removed again, so a marker a later call wrote under the same name stays; a removal
// that failed is tried again.
func PendingClear(w base.World, h PendingHold) error {
	if h.File == "" {
		return nil
	}
	if h.guard != nil {
		return h.guard.take(w.FS, h.File)
	}
	return w.FS.Remove(h.File)
}
