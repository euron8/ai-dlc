package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// ErrMergeLeadZero: a record that holds a zero byte.
var ErrMergeLeadZero = errors.New("holds a zero byte")

// ErrMergeLeadName: a name that is not s<sprint>-<index>.
var ErrMergeLeadName = errors.New("is not s<N>-<story-index>")

// mergeLeadWait bounds the wait for a record's lock. Every holder only reads and writes the one file.
const mergeLeadWait = 10 * time.Second

// MergeLeadPath is where the record of that name lies: under the directory every worktree of the repository at
// repo shares. repo is a directory; "." is where the caller stands. The error wraps ErrMergeLeadName when the
// name is the fault, and otherwise says git names no such directory there.
func MergeLeadPath(w base.World, repo, name string) (string, error) {
	if _, _, ok := MergeLeadNameSplit(name); !ok {
		return "", fmt.Errorf("'%s' %w", base.ShownName(name), ErrMergeLeadName)
	}
	at, said, err := MergeLeadAsk(w, repo)
	if err != nil {
		return "", err
	}
	return MergeLeadPathFrom(w, at, said, name)
}

// MergeLeadAsk is the question MergeLeadPath puts to git, for a caller that looks for several records: at and said are
// what MergeLeadPathFrom takes. said is never empty without an error.
func MergeLeadAsk(w base.World, repo string) (at, said string, err error) {
	if _, at, err = base.PhysicalPathAsked(w.FS, w.Cwd, repo); err != nil {
		return "", "", err
	}
	st, err := w.FS.Stat(at)
	if err != nil {
		return "", "", err
	}
	if !st.IsDir {
		return "", "", fmt.Errorf("%s is not a directory", base.ShownName(repo))
	}
	out := w.Run(base.Cmd{Dir: at, Argv: []string{"git", "rev-parse", "--git-common-dir"}, Unset: base.GitVars()})
	if out.Err != nil {
		return "", "", out.Err
	}
	if out.Exit != 0 || strings.TrimRight(string(out.Stdout), "\n") == "" {
		return "", "", fmt.Errorf("%s is not in a git repository", base.ShownName(repo))
	}
	return at, string(out.Stdout), nil
}

// MergeLeadPathFrom is MergeLeadPath for a caller that has asked git already: said is what
// `git rev-parse --git-common-dir`, with none of base.GitVars, printed in the directory at. at is as MergeLeadPath
// takes it: no link in it, and every name as it was asked for.
func MergeLeadPathFrom(w base.World, at, said, name string) (string, error) {
	if _, _, ok := MergeLeadNameSplit(name); !ok {
		return "", fmt.Errorf("'%s' %w", base.ShownName(name), ErrMergeLeadName)
	}
	common := strings.TrimRight(said, "\n")
	if common == "" {
		return "", fmt.Errorf("%s is not in a git repository", base.ShownName(at))
	}
	if !strings.HasPrefix(common, "/") {
		var err error
		if _, common, err = base.PhysicalPathAsked(w.FS, at, common); err != nil {
			return "", err
		}
	}
	return common + "/ai-dlc/stories/" + name, nil
}

// MergeLeadLock is held around the read and the write of every change to the record at path. Its name holds a
// ".", so no record can have it.
func MergeLeadLock(path string) base.LockSpec {
	return base.LockSpec{Dir: path + ".lock", Wait: mergeLeadWait}
}

// MergeLeadRead is every read of a record. One that is not there is the reader's not-exist error; one that holds a
// zero byte anywhere is ErrMergeLeadZero: a record is text, and no line of it is then trusted.
func MergeLeadRead(w base.World, path string) ([]byte, error) {
	data, err := w.FS.ReadFile(path)
	if err == nil && bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("%s %w", base.ShownName(path), ErrMergeLeadZero)
	}
	return data, err
}

// MergeLeadGet is the value on the first line of a key. A record that is not there holds no key; one that
// MergeLeadRead refuses is an error.
func MergeLeadGet(w base.World, path, key string) (value string, found bool, err error) {
	data, err := MergeLeadRead(w, path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	value, found = MergeLeadTextGet(data, key)
	return value, found, nil
}

// MergeLeadPut replaces a key's line, or adds it, and keeps every other key.
func MergeLeadPut(w base.World, path, key, value string) error {
	return MergeLeadPutMany(w, path, []MergeLeadLine{{Key: key, Value: value}})
}

// MergeLeadPutMany is MergeLeadPut for several keys in one write: all of them or none. A key or a value holding a
// line break is ErrMergeLeadValue.
func MergeLeadPutMany(w base.World, path string, lines []MergeLeadLine) error {
	if err := mergeLeadCheck(lines); err != nil {
		return err
	}
	return mergeLeadChange(w, path, func(data []byte) ([]byte, bool) {
		for _, l := range lines {
			data = MergeLeadTextPut(data, l.Key, l.Value)
		}
		return data, len(lines) > 0
	})
}

// MergeLeadPutFirst adds a key the record does not hold. A key it holds stays: kept is then true and has is its
// first value.
func MergeLeadPutFirst(w base.World, path, key, value string) (has string, kept bool, err error) {
	if err := mergeLeadCheck([]MergeLeadLine{{Key: key, Value: value}}); err != nil {
		return "", false, err
	}
	err = mergeLeadChange(w, path, func(data []byte) ([]byte, bool) {
		if has, kept = MergeLeadTextGet(data, key); kept {
			return nil, false
		}
		has = value
		return MergeLeadTextPut(data, key, value), true
	})
	return has, kept, err
}

// MergeLeadAppend adds a line to the end of the record. A key already there keeps its first value.
func MergeLeadAppend(w base.World, path, key, value string) error {
	_, _, err := MergeLeadPutFirst(w, path, key, value)
	return err
}

// mergeLeadChange is every write of a record: read, change and write under the record's lock. change answers
// false to leave the file as it is. A record that is there and that MergeLeadRead refuses stays as it is. A directory on the way
// that is a link leading nowhere is an error, and nothing is made where it points.
func mergeLeadChange(w base.World, path string, change func(data []byte) ([]byte, bool)) error {
	// Named with no closing slash: a mkdir of "link/" makes the directory the link points at.
	if cut := strings.LastIndex(path, "/"); cut > 0 {
		if err := w.FS.Mkdir(path[:cut], 0o777); err != nil {
			return err
		}
	}
	unlock, err := w.Lock(MergeLeadLock(path))
	if err != nil {
		return err
	}
	defer unlock()
	data, err := MergeLeadRead(w, path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if next, write := change(data); write {
		return w.FS.WriteFile(path, next, 0o644)
	}
	return nil
}

// MergeLeadList is the path of every record of a sprint, sorted. path is that of any record of the repository, as
// MergeLeadPath gives it; the records lie beside it. No record is an empty list.
func MergeLeadList(w base.World, path, sprint string) ([]string, error) {
	any := "s" + sprint + "-x"
	if _, _, ok := MergeLeadNameSplit(any); !ok {
		return nil, fmt.Errorf("'%s' %w", base.ShownName(any), ErrMergeLeadName)
	}
	dir := strings.TrimSuffix(path[:strings.LastIndex(path, "/")+1], "/")
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range names {
		if of, _, ok := MergeLeadNameSplit(n); !ok || of != sprint {
			continue
		}
		st, err := w.FS.Stat(dir + "/" + n)
		if errors.Is(err, fs.ErrNotExist) {
			continue // a link that leads nowhere
		}
		if err != nil {
			return nil, err
		}
		if st.IsRegular {
			out = append(out, dir+"/"+n)
		}
	}
	return out, nil
}
