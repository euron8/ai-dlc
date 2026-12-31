package record

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"ai-dlc/internal/base"
)

// historyHeaderWait is how long a writer waits for another that is creating the same file.
const historyHeaderWait = 10 * time.Second

// headerLockDir is the lock a file's first creation is done under: a hidden directory beside the file. It
// is there only while the file is being created.
func headerLockDir(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock")
}

// appendWithHeader adds entry to the file in one write. A file that is not there is first created holding
// header, under a lock, so that of several writers that find no file exactly one writes the header and no
// entry is lost or put above it. A file that is there is never rewritten. An empty entry only creates.
func appendWithHeader(w base.World, path, header, entry string) error {
	_, err := w.FS.Stat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err != nil {
		if err := w.FS.Mkdir(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		unlock, err := w.Lock(base.LockSpec{Dir: headerLockDir(path), Wait: historyHeaderWait})
		if err != nil {
			return err
		}
		_, serr := w.FS.Stat(path)
		if errors.Is(serr, fs.ErrNotExist) {
			// whole or not at all: the file never exists without its header, also when the creator is killed
			serr = w.FS.WriteFile(path, []byte(header), 0o644)
		}
		unlock()
		if serr != nil {
			return serr
		}
	}
	if entry == "" {
		return nil
	}
	return w.FS.Append(path, []byte(entry), 0o644)
}

// HistoryRequestsAppend adds one entry to the file of operator requests, in one write. A file that is not
// there yet is created with its header first, once, whoever gets there first; a file that is there keeps
// the header it has. The entry's form is the caller's and it ends with its newline.
func HistoryRequestsAppend(w base.World, entry string) error {
	return historyAppend(w, HistoryRequestsPath(w), HistoryRequestsHeader, entry)
}

// HistoryAnswersAppend is the same for the file of operator answers.
func HistoryAnswersAppend(w base.World, entry string) error {
	return historyAppend(w, HistoryAnswersPath(w), HistoryAnswersHeader, entry)
}

func historyAppend(w base.World, path, header, entry string) error {
	if entry == "" {
		return errors.New("an empty entry is not appended to " + base.ShownName(path))
	}
	return appendWithHeader(w, path, header, entry)
}

// The two operator histories: what the operator asked for, and what the operator answered. This unit owns
// where they are and how a writer takes them; the reader of their entries is the decisions unit's.
const (
	HistoryRequestsName = "operator-requests-history.md"
	HistoryAnswersName  = "operator-answers-history.md"
)

// HistoryRequestsPath is the file of operator requests.
func HistoryRequestsPath(w base.World) string { return OutputPath(w, HistoryRequestsName) }

// HistoryAnswersPath is the file of operator answers.
func HistoryAnswersPath(w base.World) string { return OutputPath(w, HistoryAnswersName) }
