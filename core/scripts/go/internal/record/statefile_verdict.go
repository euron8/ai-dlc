package record

import (
	"errors"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// StatefileVerdictPath is the ledger of verdict-file writes by dispatched agents.
func StatefileVerdictPath(w base.World) string {
	return OutputPath(w, "gate-adjudication/.verdict-writes.jsonl")
}

// StatefileVerdictAppend adds one row, in one append.
func StatefileVerdictAppend(w base.World, r StatefileVerdictWrite) error {
	p := StatefileVerdictPath(w)
	if err := w.FS.Mkdir(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return w.FS.Append(p, StatefileVerdictLine(r), 0o644)
}

// StatefileVerdictRead returns every row in file order and how many lines were skipped. A missing ledger is no
// rows and no error; one that cannot be read is an error.
func StatefileVerdictRead(w base.World) (rows []StatefileVerdictWrite, skipped int, err error) {
	data, err := w.FS.ReadFile(StatefileVerdictPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	rows, skipped = StatefileVerdictParse(data)
	return rows, skipped, nil
}
