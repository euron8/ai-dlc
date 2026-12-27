package hooks

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() { Attach("notify", evNotify, 1, OperNotify) }

// OperNotify announces that a session waits on the operator: the terminal bell, and one desktop notification
// where the system has osascript. The idle prompt of a session that waits on its own live beat is not
// announced, unless a timed decision is open. Nothing is written under the project.
func OperNotify(w base.World, p Payload) Answer {
	text := operNotifyText(p.Message)
	if text == "" {
		return Answer{}
	}
	idle := p.NotificationType == operNotifyIdle
	if idle && !operNotifySay(operNotifyBeat(w), operNotifyOpen(w)) {
		return Answer{}
	}
	if limit := operNotifyLimit(w.Now(), p.Deadline); limit > 0 {
		// How it ends changes nothing: absent, failed or stopped at its limit, the bell still goes out.
		w.Run(base.Cmd{Argv: operNotifyArgv(text), Timeout: limit})
	}
	return Answer{Terminal: operNotifyBell}
}

// operNotifyBeat says whether a wait is running. A lease that cannot be read holds no notice back.
func operNotifyBeat(w base.World) bool {
	return operNotifyReadable(w, record.LeasePath(w)) && record.LeaseLive(w)
}

// operNotifyOpen says whether the operator may still answer a decision. A file that is there and cannot be
// read counts as one that holds such a decision.
func operNotifyOpen(w base.World) bool {
	file := record.DecPendingPaths(w)[0]
	if !operNotifyReadable(w, file) {
		return true
	}
	entries, err := record.DecEntriesRead(w, []string{file})
	return err != nil || operNotifyAnyOpen(entries)
}

// operNotifyReadable: the path is a plain file, or nothing is there.
func operNotifyReadable(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return errors.Is(err, fs.ErrNotExist) || err == nil && st.IsRegular
}
