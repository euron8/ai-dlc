package round

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/steer"
)

// Two waits started one after the other by one shell call would sleep one after the other, though one wait can
// watch every path at once. So a wait leaves a marker for the shell that started it, and a wait that finds the
// marker of its own shell does not sleep. A shell is a process id and the time that process started: an id
// alone is given again to a later process.

// waitChainCheck says whether another wait was started by this wait's own shell, and leaves this wait's marker.
// quantum is the wait's length in seconds; a marker older than it, whose shell is gone, is taken away. The call
// writes only markers, under waitCounterDir. When the shell or its start cannot be read the answer is false:
// the wait sleeps and is charged.
func waitChainCheck(w base.World, quantum int64) (chained bool) {
	dir := waitCounterDir(w)
	waitChainPrune(w, dir, quantum)
	if w.Ppid <= 0 {
		waitChainNote(w, "the process that started this wait cannot be read, so a second wait in the same shell call sleeps too")
		return false
	}
	start := waitChainStartOf(w, w.Ppid)
	if start == "" {
		waitChainNote(w, "the start time of process %d, which started this wait, cannot be read, so a second wait in the same shell call sleeps too", w.Ppid)
	}
	path := dir + "/" + waitChainName(w.Ppid)
	marker, there, err := waitChainRead(w, path)
	if err != nil {
		waitChainNote(w, "this shell's marker %s cannot be read, so a second wait in the same shell call sleeps too: %v", base.ShownName(path), err)
	}
	chained = there && waitChainSame(marker, start)
	err = w.FS.Mkdir(dir, 0o755)
	if err == nil {
		err = w.FS.WriteFile(path, waitChainText(w.Now().Unix(), start), 0o644)
	}
	if err != nil {
		waitChainNote(w, "this shell's marker cannot be written, so a second wait in the same shell call sleeps too: %v", err)
	}
	return chained
}

// waitChainPrune takes away the markers that are older than they are kept and whose shell is no longer the
// process that left them. The process table is asked about an old marker only.
func waitChainPrune(w base.World, dir string, quantum int64) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			waitChainNote(w, "%s cannot be read, so no old marker in it is taken away: %v", base.ShownName(dir), err)
		}
		return
	}
	for _, name := range names {
		if !waitHasPrefix(name, waitChainHead) {
			continue
		}
		path := dir + "/" + name
		st, err := w.FS.Stat(path)
		if err != nil || !st.IsRegular || !waitChainStale(w.Now().Unix(), st.ModTime, quantum) {
			continue
		}
		if pid, ok := waitChainPid(name); ok {
			marker, there, err := waitChainRead(w, path)
			if err != nil {
				waitChainNote(w, "the old marker %s cannot be read, so it stays: %v", base.ShownName(path), err)
				continue
			}
			if there && waitChainSame(marker, waitChainStartOf(w, pid)) {
				continue
			}
		}
		if err := w.FS.Remove(path); err != nil {
			waitChainNote(w, "the old marker %s cannot be taken away: %v", base.ShownName(path), err)
		}
	}
}

// waitChainRead reads a marker; only a plain file is one.
func waitChainRead(w base.World, path string) (marker []byte, there bool, err error) {
	marker, _, there, err = waitWatched(w, path)
	return marker, there, err
}

// waitChainStartOf is a process's start as a marker holds it; "" when there is no such process or its start
// cannot be read.
func waitChainStartOf(w base.World, pid int) string {
	started, ok := w.Alive(pid)
	if !ok {
		return ""
	}
	return waitChainStart(started, steer.LocalZone(w))
}

func waitChainNote(w base.World, format string, a ...any) {
	fmt.Fprintf(w.Stderr, "NOTE: %s: %s.\n", WaitVerb, fmt.Sprintf(format, a...))
}
