package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// StatefileCompactionPath is the log of every compaction of the lead.
func StatefileCompactionPath(w base.World) string { return OutputPath(w, "compaction-log.md") }

// StatefileCompactionAppend adds one compaction to the log, in one append.
func StatefileCompactionAppend(w base.World, c StatefileCompaction) error {
	p := StatefileCompactionPath(w)
	st, err := w.FS.Stat(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := w.FS.Mkdir(OutputDir(w), 0o755); err != nil {
		return err
	}
	return w.FS.Append(p, StatefileCompactionRender(err != nil || st.Size == 0, c), 0o644)
}

// StatefileCompactionRead returns every logged compaction in file order; none, and no error, with no log.
func StatefileCompactionRead(w base.World) ([]StatefileCompaction, error) {
	data, err := w.FS.ReadFile(StatefileCompactionPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return StatefileCompactionParse(data), nil
}
