package steer

import (
	"errors"
	"io/fs"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// historyUnread is an operator history that is there and cannot be read.
type historyUnread struct {
	path string
	err  error
}

func (e *historyUnread) Error() string {
	return "the operator history " + base.ShownName(e.path) + " cannot be read: " + e.err.Error()
}

func (e *historyUnread) Unwrap() error { return e.err }

// OwnLines gives the function that splits a message as written into its lines, each marked the operator's own or quoted
// from an entry of one of the two operator histories. An empty path is the World's own history. The histories are read
// at most once, and only for a message that has a line that starts with `## `, as a quoted entry does: every line of any
// other message is the operator's own. A history that is not there holds no entry. For one that is there and cannot be read
// the error names it and wraps the read's own error; with two of them it is both errors joined, the requests history
// first. They are read by base.ReadPlain: a directory is a read that fails, and what is neither a plain file nor a directory,
// such as a pipe, is an error and is never opened.
func OwnLines(w base.World, requests, answers string) func(message string) ([]record.DecHistLine, error) {
	if requests == "" {
		requests = record.HistoryRequestsPath(w)
	}
	if answers == "" {
		answers = record.HistoryAnswersPath(w)
	}
	histories := sync.OnceValues(func() ([2][]byte, error) {
		var held [2][]byte
		var unread [2]error
		for i, path := range []string{requests, answers} {
			raw, err := base.ReadPlain(w.FS, path)
			switch {
			case err == nil:
				held[i] = raw
			case !errors.Is(err, fs.ErrNotExist):
				unread[i] = &historyUnread{absolute(w, path), err}
			}
		}
		return held, errors.Join(unread[:]...)
	})
	return func(message string) ([]record.DecHistLine, error) {
		if !headingLine(message) {
			return allOwn(message), nil
		}
		held, err := histories()
		if err != nil {
			return nil, err
		}
		return record.DecOwnWords([]byte(message), held[0], held[1]), nil
	}
}
