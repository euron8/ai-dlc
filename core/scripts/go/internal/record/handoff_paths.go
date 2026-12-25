package record

import (
	"errors"
	"io/fs"
	"path/filepath"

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
// .driver in the state directory. Every reader and writer takes the one answer.
func HandoffDriverDir(w base.World) string {
	if d := w.Env(handoffDriverDirEnv); d != "" {
		return base.Abs(w.Cwd, d)
	}
	return OutputPath(w, handoffDriverDirName)
}

// HandoffDriverPath is one of the three driver signals; name is one of the HandoffDriver constants.
func HandoffDriverPath(w base.World, name string) (string, error) {
	switch name {
	case HandoffDriverHandoff, HandoffDriverTurns, HandoffDriverIdle:
		return filepath.Join(HandoffDriverDir(w), name), nil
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

// HandoffPaused says whether the pause flag is up.
func HandoffPaused(w base.World) (bool, error) { return handoffExists(w, HandoffPauseFlagPath(w)) }

// HandoffPauseRaise puts the pause flag up. A flag that is already up is left as it is: the stop guard
// writes a line into it that a later check reads, and raising the flag again must not empty it. One empty
// append makes the file or leaves its bytes alone, with no look before it for a writer to slip into.
func HandoffPauseRaise(w base.World) error {
	p := HandoffPauseFlagPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.Append(p, nil, 0o644)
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
	p := HandoffPauseFlagPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(p, []byte(text), 0o644)
}

// HandoffPauseClear takes the pause flag down; a flag already down is no error.
func HandoffPauseClear(w base.World) error { return w.FS.Remove(HandoffPauseFlagPath(w)) }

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
