package record

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"ai-dlc/internal/base"
)

// GatelogPath is the gate log of the sprint in progress.
func GatelogPath(w base.World) string { return OutputPath(w, "implementation-artifacts/gate-log.md") }

// GatelogRead returns the log's bytes; ok is false when there is no log. GatelogSections and the functions
// beside it read the bytes, so one read serves every question.
func GatelogRead(w base.World) (data []byte, ok bool, err error) {
	data, err = w.FS.ReadFile(GatelogPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

// gatelogWait is how long a writer waits for another that is adding its entry.
const gatelogWait = 10 * time.Second

// GatelogLock is the lock the log is read and added to under: a hidden directory beside the log, there only
// while an entry is being added.
func GatelogLock(w base.World) base.LockSpec {
	p := GatelogPath(w)
	return base.LockSpec{Dir: filepath.Join(filepath.Dir(p), "."+filepath.Base(p)+".lock"), Wait: gatelogWait}
}

// GatelogAppend adds one composed entry at the end of the log, in one append, with one blank line before it.
// The text is the gate's; an entry that does not open with the heading every reader looks for is refused.
// The read and the append are done under the log's lock, so two first writers leave one title.
func GatelogAppend(w base.World, entry []byte) error {
	_, err := gatelogAdd(w, "", entry)
	return err
}

// GatelogAppendOnce adds the entry of the gate with this nonce unless the log already holds an entry of
// that nonce; added is false when it does. The look and the append are one step under the log's lock, so a
// gate closed twice at once is recorded once.
func GatelogAppendOnce(w base.World, nonce string, entry []byte) (added bool, err error) {
	if nonce == "" {
		return false, errors.New("an entry is recorded once by its nonce, and none was given")
	}
	if !GatelogHasNonce(entry, nonce) {
		return false, errors.New("the entry does not carry the nonce " + nonce + " it is to be recorded once by")
	}
	return gatelogAdd(w, nonce, entry)
}

func gatelogAdd(w base.World, nonce string, entry []byte) (added bool, err error) {
	p := GatelogPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return false, err
	}
	unlock, err := w.Lock(GatelogLock(w))
	if err != nil {
		return false, err
	}
	defer unlock()
	have, _, err := GatelogRead(w)
	if err != nil {
		return false, err
	}
	if nonce != "" && GatelogHasNonce(have, nonce) {
		return false, nil
	}
	add, err := GatelogJoin(have, entry)
	if err != nil {
		return false, err
	}
	return true, w.FS.Append(p, add, 0o644)
}
