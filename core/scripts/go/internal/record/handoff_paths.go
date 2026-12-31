package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"ai-dlc/internal/base"
)

// The files a handoff is read from and written to, all in the state directory.
const (
	handoffPauseFlagName   = "pipeline-paused.flag"
	handoffEntryMarkerName = ".handoff-in-progress"
	handoffStampName       = ".handoff-complete"
	handoffLogName         = "pipeline-continuation-log.md"
	handoffDriverDirName   = ".driver"
	handoffDriverDirEnv    = "AI_DLC_DRIVER_DIR"
)

// The three signals between the pipeline and a session driver.
const (
	HandoffDriverHandoff = "handoff"
	HandoffDriverTurns   = "turns"
	HandoffDriverIdle    = "idle"
)

// HandoffPauseFlagPath is the flag whose existence means the pipeline is paused.
func HandoffPauseFlagPath(w base.World) string { return OutputPath(w, handoffPauseFlagName) }

// HandoffEntryMarkerPath is the empty file that says a handoff was entered and has not finished.
func HandoffEntryMarkerPath(w base.World) string { return OutputPath(w, handoffEntryMarkerName) }

// HandoffStampPath is the completion stamp the stop guard writes once every handoff step is recorded.
func HandoffStampPath(w base.World) string { return OutputPath(w, handoffStampName) }

// HandoffLogPath is the pipeline flow log.
func HandoffLogPath(w base.World) string { return OutputPath(w, handoffLogName) }

// HandoffDriverDir is where the session driver's signals are: AI_DLC_DRIVER_DIR when it is set, otherwise
// .driver in the state directory. Every reader and writer takes the one answer. The variable's path is
// taken as the system resolves it, with directories that are not there yet kept as named (a signal makes
// them); one that does not resolve is an error, and no signal is read or written.
func HandoffDriverDir(w base.World) (string, error) {
	if d := w.Env(handoffDriverDirEnv); d != "" {
		dir, err := namedDir(w, d)
		if err != nil {
			return "", errors.New(handoffDriverDirEnv + "=" + base.ShownName(d) + " does not resolve: " + err.Error())
		}
		return dir, nil
	}
	return OutputPath(w, handoffDriverDirName), nil
}

// HandoffDriverPath is one of the three driver signals; name is one of the HandoffDriver constants.
func HandoffDriverPath(w base.World, name string) (string, error) {
	switch name {
	case HandoffDriverHandoff, HandoffDriverTurns, HandoffDriverIdle:
		dir, err := HandoffDriverDir(w)
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, name), nil
	}
	return "", errors.New("no driver signal is named " + name)
}

// handoffExists: the path is there. An answer that could not be had (a directory that cannot be searched)
// is an error, never "absent".
func handoffExists(w base.World, p string) (bool, error) {
	_, err := w.FS.Stat(p)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// handoffTouch makes the file exist, empty, with the time of now: what the old `touch` left for a file
// that only ever exists.
func handoffTouch(w base.World, p string) error {
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(p, nil, 0o644)
}

// handoffFile looks at a path that is there only as a regular file, links followed. Nothing at the path is
// false and no error. Anything else that stands there, a directory say, is false and an error.
func handoffFile(w base.World, p string) (st base.Info, there bool, err error) {
	st, err = w.FS.Stat(p)
	switch {
	case base.NothingThere(err):
		return base.Info{}, false, nil
	case err != nil:
		return base.Info{}, false, err
	case !st.IsRegular:
		return base.Info{}, false, fmt.Errorf("%s is no regular file", base.ShownName(p))
	}
	return st, true, nil
}

// HandoffPaused says whether the pause flag is up: a regular file at its path. Something else there is no
// pause, and an error says so.
func HandoffPaused(w base.World) (bool, error) {
	_, up, err := handoffFile(w, HandoffPauseFlagPath(w))
	return up, err
}

// handoffPauseWait is how long a writer of the pause flag waits for another one.
const handoffPauseWait = 10 * time.Second

// handoffPauseLocked runs step on the pause flag's path under the flag's lock, a hidden directory beside
// the flag that is there only while one writer works. Every writer of the flag in this package goes
// through it, so a look at the flag and the write that follows are one step among them. Two things are
// outside it: a shell script, which takes no such lock, and a writer whose process a signal is ending,
// whose lock is released while its last write may still follow.
func handoffPauseLocked(w base.World, step func(p string) error) error {
	p := HandoffPauseFlagPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	unlock, err := w.Lock(base.LockSpec{Dir: headerLockDir(p), Wait: handoffPauseWait})
	if err != nil {
		return err
	}
	defer unlock()
	return step(p)
}

// HandoffPauseRaise puts the pause flag up, with the time of now: what the old `touch` did, and what the
// reader of the flag's time relies on. A flag that is already up keeps its bytes (the stop guard writes a
// line into it that a later check reads) and gets the new time: its text is read and written back whole
// under the flag's lock. A flag that is there and
// cannot be read is an error, and stays as it is.
func HandoffPauseRaise(w base.World) error {
	return handoffPauseLocked(w, func(p string) error {
		data, err := w.FS.ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return w.FS.WriteFile(p, data, 0o644)
	})
}

// HandoffPauseText is the pause flag's text: "" for a flag with none; up is false when the flag is down.
func HandoffPauseText(w base.World) (text string, up bool, err error) {
	data, err := w.FS.ReadFile(HandoffPauseFlagPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return string(data), true, nil
}

// HandoffPauseRaiseWith puts the pause flag up holding text, replacing what it held.
func HandoffPauseRaiseWith(w base.World, text string) error {
	return handoffPauseLocked(w, func(p string) error { return w.FS.WriteFile(p, []byte(text), 0o644) })
}

// HandoffPauseClear takes the pause flag down. A flag already down is no error, takes no lock and makes
// nothing.
func HandoffPauseClear(w base.World) error {
	if _, err := w.FS.Lstat(HandoffPauseFlagPath(w)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return handoffPauseLocked(w, func(p string) error { return w.FS.Remove(p) })
}

// HandoffEntered says whether the entry marker is there.
func HandoffEntered(w base.World) (bool, error) { return handoffExists(w, HandoffEntryMarkerPath(w)) }

// HandoffEnter writes the entry marker.
func HandoffEnter(w base.World) error { return handoffTouch(w, HandoffEntryMarkerPath(w)) }

// HandoffEntryClear removes the entry marker; a marker already gone is no error.
func HandoffEntryClear(w base.World) error { return w.FS.Remove(HandoffEntryMarkerPath(w)) }

// HandoffDriverSignal touches one driver signal, making the directory first.
func HandoffDriverSignal(w base.World, name string) error {
	p, err := HandoffDriverPath(w, name)
	if err != nil {
		return err
	}
	return handoffTouch(w, p)
}

// HandoffDriverSignalled says whether one driver signal is there.
func HandoffDriverSignalled(w base.World, name string) (bool, error) {
	p, err := HandoffDriverPath(w, name)
	if err != nil {
		return false, err
	}
	return handoffExists(w, p)
}

// HandoffDriverSignalClear removes one driver signal; one already gone is no error.
func HandoffDriverSignalClear(w base.World, name string) error {
	p, err := HandoffDriverPath(w, name)
	if err != nil {
		return err
	}
	return w.FS.Remove(p)
}
