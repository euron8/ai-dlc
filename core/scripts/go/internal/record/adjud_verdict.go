package record

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

const adjudDirName = "gate-adjudication"

// ErrAdjudExists: the file is there already, and a file of this kind is written once.
var ErrAdjudExists = errors.New("already exists, and is written once")

// AdjudDir is the directory of the verdicts and of the records beside them.
func AdjudDir(w base.World) string { return OutputPath(w, adjudDirName) }

// AdjudVerdictPath is the verdict of one gate pass.
func AdjudVerdictPath(w base.World, nonce string) string {
	return AdjudDir(w) + "/" + nonce + AdjudVerdictSuffix
}

// adjudRead reads a plain file. A missing one is an error wrapping fs.ErrNotExist; a directory or a fifo is an
// error.
func adjudRead(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s: not a plain file", base.ShownName(path))
	}
	return w.FS.ReadFile(path)
}

// adjudNonceOK: a nonce that names a file of the directory it is put in, and no other.
func adjudNonceOK(nonce string) error {
	if nonce == "" || strings.ContainsAny(nonce, "/\x00\n") {
		return fmt.Errorf("%q names no gate pass", nonce)
	}
	return nil
}

// AdjudVerdictRead reads the verdict at path; a relative path is taken from where the caller stands. A missing
// file is an error wrapping fs.ErrNotExist, and an empty one is ErrAdjudNotJSON.
func AdjudVerdictRead(w base.World, path string) (AdjudVerdict, error) {
	data, err := adjudRead(w, path)
	if err != nil {
		return AdjudVerdict{}, err
	}
	v, err := AdjudVerdictParse(data)
	if err != nil {
		return AdjudVerdict{}, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	v.Path, v.Stem = path, AdjudVerdictStem(path)
	return v, nil
}

// AdjudThere says whether a name is taken, by a link that leads nowhere too. An error means it cannot be told.
func AdjudThere(w base.World, path string) (bool, error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// adjudWriteWait is how long a writer waits for another that writes the same file.
const adjudWriteWait = 10 * time.Second

// AdjudWriteOnce writes a file that is never written again: a name that is taken is ErrAdjudExists and stays as
// it is. The look and the write are made under one lock beside the file, so of two writers one writes. The
// directory must be there.
func AdjudWriteOnce(w base.World, path string, data []byte) error {
	dir := path[:strings.LastIndexByte(path, '/')+1] + "." // the lock would make it
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return fmt.Errorf("%s: its directory is not there", base.ShownName(path))
	}
	unlock, err := w.Lock(base.LockSpec{Dir: path + ".lock", Wait: adjudWriteWait})
	if err != nil {
		return err
	}
	defer unlock()
	there, err := AdjudThere(w, path)
	if err != nil {
		return err
	}
	if there {
		return fmt.Errorf("%s: %w", base.ShownName(path), ErrAdjudExists)
	}
	return w.FS.WriteFile(path, data, 0o644)
}
