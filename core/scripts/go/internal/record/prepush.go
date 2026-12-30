package record

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"ai-dlc/internal/base"
)

// PrepushRecordPath is the record of how pushes ended. It is in the directory every worktree of the repository
// shares. dir is where to ask from; "" asks from where the caller stands.
func PrepushRecordPath(w base.World, dir string) (string, error) {
	common, err := GitCommonDir(w, dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(common, "ai-dlc-prepush-refusals"), nil
}

// PrepushLock is held around the read and the write of an append to the record.
func PrepushLock(record string) base.LockSpec {
	return base.LockSpec{Dir: record + ".lock", Wait: 10 * time.Second}
}

// PrepushStateFor says how the pushes of a commit ended. head "" is the commit checked out at dir.
func PrepushStateFor(w base.World, dir, head string) PrepushAnswer {
	a := PrepushAnswer{State: PrepushUnreadable}
	record, err := PrepushRecordPath(w, dir)
	if err != nil {
		return a
	}
	a.Record = record
	if a.Head, err = prepushHead(w, dir, head); err != nil {
		return a
	}
	return PrepushStateOf(w, record, a.Head)
}

// PrepushStateOf says how the pushes of a commit named in full ended, by the record at a path PrepushStateFor gave. It
// asks git nothing.
func PrepushStateOf(w base.World, record, head string) PrepushAnswer {
	a := PrepushAnswer{State: PrepushUnreadable, Record: record, Head: head}
	data, err := w.FS.ReadFile(record)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return a
	}
	a.State, a.Line = prepushJudge(data, a.Head)
	return a
}

// PrepushAppend records how a push of a commit ended. head "" is the commit checked out at dir. A record that
// is there and cannot be read is an error and stays as it is.
func PrepushAppend(w base.World, dir string, kind PrepushKind, head string) error {
	record, err := PrepushRecordPath(w, dir)
	if err != nil {
		return err
	}
	if head, err = prepushHead(w, dir, head); err != nil {
		return err
	}
	if err := prepushCheck(kind, head); err != nil {
		return err
	}
	unlock, err := w.Lock(PrepushLock(record))
	if err != nil {
		return err
	}
	defer unlock()
	old, err := w.FS.ReadFile(record)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return w.FS.WriteFile(record, prepushAppended(old, w.Now().Unix(), kind, head), 0o644)
}

func prepushHead(w base.World, dir, head string) (string, error) {
	if head != "" {
		return head, nil
	}
	out := base.Git(base.GitWorld(w), dir, "rev-parse", "--verify", "-q", "HEAD")
	got := base.TrimSpaceC(string(out.Stdout))
	if out.Err != nil {
		return "", out.Err
	}
	if out.Exit != 0 || got == "" {
		return "", fmt.Errorf("no commit is checked out at %q", dir)
	}
	return got, nil
}
