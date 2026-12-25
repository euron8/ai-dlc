package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// inflightSnapshotName is the snapshot file the table lives in. This unit only reads it; the snapshot unit
// is its one writer.
const inflightSnapshotName = "pipeline-snapshot.md"

// InflightSnapshotPath is the snapshot the In-Flight table is read from.
func InflightSnapshotPath(w base.World) string { return OutputPath(w, inflightSnapshotName) }

// InflightRead reads the table from the project's snapshot. found is false when there is no snapshot file; a
// snapshot that is there and cannot be read is an error, never an empty table.
func InflightRead(w base.World) (t InflightTable, found bool, err error) {
	data, err := w.FS.ReadFile(InflightSnapshotPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return InflightParse(nil), false, nil
	}
	if err != nil {
		return InflightTable{}, false, err
	}
	return InflightParse(data), true, nil
}
