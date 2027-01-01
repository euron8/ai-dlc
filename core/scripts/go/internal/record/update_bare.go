package record

import (
	"path/filepath"

	"ai-dlc/internal/base"
)

// UpdateBarePath is the record of bare update commands, beside the updater's own records in the git directory that
// every worktree of the repository shares.
func UpdateBarePath(common string) string { return common + "/ai-dlc-pull/bare-commands" }

// UpdateBareAppend records one bare update command of the session, typed in the World's project at the time at.
func UpdateBareAppend(w base.World, at, session string) error {
	line := updateBareLine(at, session)
	if line == "" {
		return nil
	}
	common, err := GitCommonDir(w, w.Root)
	if err != nil {
		return err
	}
	path := UpdateBarePath(common)
	if err := w.FS.Mkdir(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return w.FS.Append(path, []byte(line), 0o644)
}
