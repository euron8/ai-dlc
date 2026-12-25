package record

import (
	"errors"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// StatefileApplyingPath is the marker an update holds from its first write until the tree is whole. Its
// content is the engine's.
func StatefileApplyingPath(w base.World) string {
	return filepath.Join(w.Root, ".claude", ".ai-dlc-applying")
}

// StatefileApplying says whether an update is being applied: the marker is there, a link that leads nowhere
// included. A marker that could not be looked for is an error, never "no".
func StatefileApplying(w base.World) (bool, error) {
	_, err := w.FS.Lstat(StatefileApplyingPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
