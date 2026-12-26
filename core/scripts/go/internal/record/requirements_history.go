package record

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// RequirementsHistoryLines is an operator history as its numbered lines, for a reader that is given a line
// number and needs the block that line stands in. Entries as such are DecHistRead's.
type RequirementsHistoryLines struct {
	Present bool     // the file is there; false is an answer, not an error
	Lines   []string // Lines[0] is line 1; a line ends at LF alone
}

// RequirementsHistoryRead reads one of the two histories (HistoryAnswersPath, HistoryRequestsPath). No file is
// Present false. A file that is there and cannot be read, or that holds nothing but blanks or a NUL byte, is an
// error: what the operator wrote is then unknown.
func RequirementsHistoryRead(w base.World, path string) (RequirementsHistoryLines, error) {
	st, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, lerr := w.FS.Lstat(path); errors.Is(lerr, fs.ErrNotExist) {
			return RequirementsHistoryLines{}, nil
		}
		return RequirementsHistoryLines{}, fmt.Errorf("%s is a link to nothing", base.ShownName(path))
	}
	if err != nil {
		return RequirementsHistoryLines{}, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	if !st.IsRegular {
		return RequirementsHistoryLines{}, fmt.Errorf("%s is not a regular file", base.ShownName(path))
	}
	b, err := w.FS.ReadFile(path)
	if err != nil {
		return RequirementsHistoryLines{}, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	if requirementsHistoryEmpty(string(b)) {
		return RequirementsHistoryLines{}, fmt.Errorf("%s reads as empty", base.ShownName(path))
	}
	if strings.IndexByte(string(b), 0) >= 0 {
		return RequirementsHistoryLines{}, fmt.Errorf("%s holds a NUL byte", base.ShownName(path))
	}
	return RequirementsHistoryLines{Present: true, Lines: strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")}, nil
}
