package record

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// CloseCycleLogName is the validation cycle log's place under the output directory.
const CloseCycleLogName = "validation-cycle-log" + ".md"

// CloseCycleLogPath is where the project's validation cycle log is.
func CloseCycleLogPath(w base.World) string { return OutputPath(w, CloseCycleLogName) }

// CloseCycleLogRead reads the project's validation cycle log. found is false when no plain file is there; an
// error is a log that is there and cannot be read as text.
func CloseCycleLogRead(w base.World) (log CloseCycleLog, found bool, err error) {
	p := CloseCycleLogPath(w)
	st, err := w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsRegular {
		return log, false, nil
	}
	if err != nil {
		return log, false, err
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return log, false, err
	}
	if !CloseTextValid(data) {
		return log, true, fmt.Errorf("%s is not UTF-8 text", base.ShownName(p))
	}
	return CloseCycleLogParse(string(data)), true, nil
}
