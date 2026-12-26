package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// CloseBacklogName is the carry-over backlog's place under the output directory.
const CloseBacklogName = "planning-artifacts/carry-over-backlog.md"

// CloseBacklogPath is where the project's carry-over backlog is.
func CloseBacklogPath(w base.World) string { return OutputPath(w, CloseBacklogName) }

// CloseBacklogRead reads a carry-over backlog; a relative path is taken where the caller stands. A file
// that is not there is the zero CloseBacklog and no error; one that is there and cannot be read is an
// error. The reader derives no path: an archive beside the file is read by a second call.
func CloseBacklogRead(w base.World, path string) (CloseBacklog, error) {
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return CloseBacklog{}, nil
	}
	if err != nil {
		return CloseBacklog{}, err
	}
	return CloseBacklogParse(data), nil
}
