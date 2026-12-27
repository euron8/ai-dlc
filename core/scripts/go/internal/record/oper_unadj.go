package record

import (
	"errors"
	"io/fs"
	"time"

	"ai-dlc/internal/base"
)

// operLogRead is the flow log's bytes; a log that is not there holds no row.
func operLogRead(w base.World) ([]byte, error) {
	data, err := w.FS.ReadFile(HandoffLogPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// OperUnadjAppend writes one row saying that a series could not be judged: the session, line (OperUnadjLine's),
// then body. It writes nothing, and answers false, when the newest row of the kind already holds that line. A
// log that cannot be read is an error and nothing is written.
func OperUnadjAppend(w base.World, session, line string, body []string) (written bool, err error) {
	log, err := operLogRead(w)
	if err != nil {
		return false, err
	}
	if row, found := OperLogNewest(log, OperKindUnadj); found && operUnadjSaid(row, line) {
		return false, nil
	}
	entry := "## " + w.Now().UTC().Format("2006-01-02T15:04:05Z") + " -- " + OperKindUnadj + "\n" +
		"- Session: " + OperOneLine(session) + "\n" + line + "\n"
	for _, l := range body {
		entry += OperOneLine(l) + "\n"
	}
	if err := HandoffLogAppend(w, entry+"\n"); err != nil {
		return false, err
	}
	return true, nil
}

// OperPauseLatest is when the pipeline was last paused: the later of the pause flag's time and the time of
// the newest USER_PAUSE row. paused is false when the flag is down, whatever the log holds. A flag whose time
// cannot be had, a log that cannot be read and a newest row whose time does not parse are errors: paused is
// then true and at is not to be relied on.
func OperPauseLatest(w base.World) (at time.Time, paused bool, err error) {
	flag, err := base.Mtime(w, HandoffPauseFlagPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, true, err
	}
	log, err := operLogRead(w)
	if err != nil {
		return flag, true, err
	}
	row, found := OperLogNewest(log, OperKindPause)
	if found && !row.TimeOK {
		return flag, true, errors.New("the newest " + OperKindPause + " row of the flow log has no time that can be read")
	}
	return operPauseLater(flag, row, found), true, nil
}
