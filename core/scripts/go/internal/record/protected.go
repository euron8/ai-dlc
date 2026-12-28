package record

import (
	"errors"
	"io"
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

// ProtectedLoad reads the set of the World's project: the core lists, the first consumer file found, and the place
// the sprint status schema declares the stories to lie. A consumer file or a schema that is there and cannot be read
// is malformed, and a set with a malformed file protects every path. A declared place that makes no pattern is told
// in one line on standard error, and adds none.
func ProtectedLoad(w base.World) ProtectedSet {
	s := protectedCore(w.Root)
	for _, rel := range protectedExtFiles {
		file := filepath.Join(w.Root, filepath.FromSlash(rel))
		data, there, ok := protectedRead(w, file)
		if !ok {
			s.BadFile = file
			return s
		}
		if there {
			if s = protectedExtend(s, file, data); s.BadFile != "" {
				return s
			}
			break
		}
	}
	rel, ok := base.InLayout(w.Layout, sprintSchemaDist)
	if !ok {
		return s
	}
	file := filepath.Join(w.Root, filepath.FromSlash(rel))
	data, there, ok := protectedRead(w, file)
	if !ok {
		s.BadFile = file
		return s
	}
	if !there {
		return s
	}
	s, note := protectedStories(s, file, data)
	if note != "" {
		io.WriteString(w.Stderr, note+"\n")
	}
	return s
}

// protectedRead reads a file that adds to the set. there is false when nothing is at the path. ok is false when
// something is there that is no file that can be read: no permission, a link that goes nowhere or in a circle, a
// directory.
func protectedRead(w base.World, file string) (data []byte, there, ok bool) {
	info, err := w.FS.Stat(file)
	if errors.Is(err, fs.ErrNotExist) {
		// Only a look that does not follow tells a link that goes nowhere from nothing at the path.
		if _, lerr := w.FS.Lstat(file); errors.Is(lerr, fs.ErrNotExist) {
			return nil, false, true
		}
		return nil, true, false
	}
	if err != nil || info.IsDir {
		return nil, true, false
	}
	data, err = w.FS.ReadFile(file)
	return data, true, err == nil
}
