package record

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
)

// StatefileStampPath is the installed version stamp. The distribution has none: its version is the VERSION
// file, which base.ReadVersion reads, so there the stamp is simply absent.
func StatefileStampPath(w base.World) string {
	return filepath.Join(w.Root, ".claude", ".ai-dlc-version")
}

// StatefileStampRead reads the version stamp. The error wraps fs.ErrNotExist when there is no stamp and
// StatefileMalformed when it holds no version or no commit; any other error means it could not be read.
func StatefileStampRead(w base.World) (StatefileStamp, error) {
	p := StatefileStampPath(w)
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return StatefileStamp{}, err
	}
	s, err := StatefileStampParse(data)
	if err != nil {
		return StatefileStamp{}, fmt.Errorf("%s: %w", base.ShownName(p), err)
	}
	return s, nil
}
