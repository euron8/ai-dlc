package record

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// The worklist's place under the state directory: this directory, and the nonce with this end.
const (
	lookWorklistDir = "gate-adjudication"
	lookWorklistEnd = ".worklist"
)

// LookWorklistPath is the worklist of the gate at a nonce. A nonce that cannot name a file is an error.
func LookWorklistPath(w base.World, nonce string) (string, error) {
	if why := checkpointNonceRefusal(nonce); why != "" {
		return "", errors.New(why)
	}
	return OutputPath(w, lookWorklistDir+"/"+nonce+lookWorklistEnd), nil
}

// LookWorklistRead reads the worklist of a nonce. there is false when there is no such file; one that is there
// and cannot be read, or is damaged, is an error.
func LookWorklistRead(w base.World, nonce string) (rows []LookWorklistRow, there bool, err error) {
	path, err := LookWorklistPath(w, nonce)
	if err != nil {
		return nil, false, err
	}
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, lerr := w.FS.Lstat(path); errors.Is(lerr, fs.ErrNotExist) {
			return nil, false, nil
		}
	}
	if err != nil {
		return nil, true, fmt.Errorf("cannot read %s: %w", base.ShownName(path), err)
	}
	if rows, err = LookWorklistParse(data); err != nil {
		return nil, true, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return rows, true, nil
}

// LookWorklistWrite puts the worklist of a nonce in place whole, with its directory when that is not there.
func LookWorklistWrite(w base.World, nonce string, rows []LookWorklistRow) (path string, err error) {
	if path, err = LookWorklistPath(w, nonce); err != nil {
		return "", err
	}
	data, err := LookWorklistEncode(rows)
	if err != nil {
		return "", err
	}
	if err := w.FS.Mkdir(OutputPath(w, lookWorklistDir), 0o755); err != nil {
		return "", err
	}
	return path, w.FS.WriteFile(path, data, 0o644)
}
