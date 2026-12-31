package record

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// owedRel is the record's place under the state directory.
const owedRel = "ai-dlc-update/owed-derivations.tsv"

// OwedPath is where the World's project keeps its record of owed derivations.
func OwedPath(w base.World) string { return OutputPath(w, owedRel) }

// ErrOwedAbsent is OwedRead's error for a record that is not there at all: no file and no link. A tree
// that never pulled has none, which is not a damaged record.
var ErrOwedAbsent = errors.New("no record of owed derivations")

// OwedText is the record's bytes. ErrOwedAbsent when nothing is at the path; any other error means
// something is there and cannot be read as a file, so what it owes is unknown.
func OwedText(w base.World, path string) (string, error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", ErrOwedAbsent
		}
		return "", fmt.Errorf("%s exists and cannot be read as a file: %v", base.ShownName(path), err)
	}
	// Only a regular file is opened: opening a pipe or a device can wait for ever.
	st, err := w.FS.Stat(path)
	if err != nil || !st.IsRegular {
		return "", fmt.Errorf("%s exists and cannot be read as a file", base.ShownName(path))
	}
	b, err := w.FS.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("%s exists and cannot be read as a file: %v", base.ShownName(path), err)
	}
	return string(b), nil
}

// OwedRead is the record's rows in file order. ErrOwedAbsent when there is no record; an error naming the
// line when one line is no row; any other error when the record cannot be read.
func OwedRead(w base.World, path string) ([]OwedRow, error) {
	text, err := OwedText(w, path)
	if err != nil {
		return nil, err
	}
	rows, err := OwedParse(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", base.ShownName(path), err)
	}
	return rows, nil
}
