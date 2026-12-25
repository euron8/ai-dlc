package record

import (
	"errors"
	"io/fs"
	"path/filepath"

	"ai-dlc/internal/base"
)

// protectedExtFiles are the places the consumer's additions may be, in the order they are looked for. They are
// the same in both layouts.
var protectedExtFiles = []string{
	".claude/skills/ai-dlc/extensions/protected-paths.json",
	"skills/ai-dlc/extensions/protected-paths.json",
}

// ProtectedLoad reads the set of the World's project: the core lists and the first consumer file found. A
// consumer file that cannot be read is malformed, and a set with a malformed file protects every path.
func ProtectedLoad(w base.World) ProtectedSet {
	s := protectedCore(w.Root)
	for _, rel := range protectedExtFiles {
		file := filepath.Join(w.Root, filepath.FromSlash(rel))
		info, err := w.FS.Stat(file)
		if errors.Is(err, fs.ErrNotExist) {
			// Nothing at the path is no consumer file. A link that goes nowhere is one that could not be
			// loaded: only a look that does not follow tells the two apart.
			if _, lerr := w.FS.Lstat(file); errors.Is(lerr, fs.ErrNotExist) {
				continue
			}
			s.BadFile = file
			return s
		}
		// Anything else at the path that is not a file that can be read (no permission, a link that goes
		// nowhere or in a circle, a directory) is a consumer file that could not be loaded.
		if err != nil || info.IsDir {
			s.BadFile = file
			return s
		}
		data, err := w.FS.ReadFile(file)
		if err != nil {
			s.BadFile = file
			return s
		}
		return protectedExtend(s, file, data)
	}
	return s
}
