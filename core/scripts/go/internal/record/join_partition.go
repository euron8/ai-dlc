package record

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// JoinPartitionPath is the route file of one repair directory.
func JoinPartitionPath(dir string) string { return dir + "/" + JoinPartitionName }

// JoinPartitionRead reads and checks a repair directory's route file. there is false when it has none; an
// error is a file that is there and cannot be read.
func JoinPartitionRead(w base.World, dir string) (rows []JoinPartitionRow, faults []JoinPartitionFault, there bool, err error) {
	path := JoinPartitionPath(dir)
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, lerr := w.FS.Lstat(path); errors.Is(lerr, fs.ErrNotExist) {
			return nil, nil, false, nil
		}
	}
	if err != nil {
		return nil, nil, true, fmt.Errorf("%s is there and cannot be read: %w", base.ShownName(path), err)
	}
	rows, faults = JoinPartitionValidate(path, data)
	return rows, faults, true, nil
}

// JoinPartitionAppend adds rows under the route file's header, making the directory and the file when they are
// not there. The rows a file already holds stay as they are. When the file with the new rows would not pass
// JoinPartitionValidate, nothing is written and the error names every fault.
func JoinPartitionAppend(w base.World, dir string, rows []JoinPartitionRow) error {
	if len(rows) == 0 {
		return nil
	}
	path := JoinPartitionPath(dir)
	_, serr := w.FS.Lstat(path)
	if serr != nil && !errors.Is(serr, fs.ErrNotExist) {
		return fmt.Errorf("%s cannot be looked at: %w", base.ShownName(path), serr)
	}
	there := serr == nil
	var old []byte
	if there {
		var err error
		if old, err = w.FS.ReadFile(path); err != nil {
			return fmt.Errorf("%s is there and cannot be read: %w", base.ShownName(path), err)
		}
	}
	add, faults := JoinPartitionAdd(path, there, old, rows)
	if len(faults) > 0 {
		var texts []string
		for _, f := range faults {
			texts = append(texts, f.Text)
		}
		return errors.New(strings.Join(texts, "\n"))
	}
	if !there {
		if err := w.FS.Mkdir(dir, 0o777); err != nil {
			return fmt.Errorf("cannot create %s: %w", base.ShownName(dir), err)
		}
	}
	// One write call at the file's end: a row that arrived since the read above is not lost.
	if err := w.FS.Append(path, add, 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", base.ShownName(path), err)
	}
	return nil
}
