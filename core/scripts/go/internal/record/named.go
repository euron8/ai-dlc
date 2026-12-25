package record

import (
	"strings"

	"ai-dlc/internal/base"
)

// namedDir is a directory a caller names and may be about to make, as the system resolves it.
func namedDir(w base.World, p string) (string, error) { return base.PhysicalNew(w.FS, w.Cwd, p) }

// namedFile is a file a caller names, as the system resolves it: its directory resolved, its last name kept.
func namedFile(w base.World, p string) (string, error) { return base.PhysicalFile(w.FS, w.Cwd, p) }

// dirAsNamed is the directory a named file stands in, as the caller named it: the path up to its last
// name, with nothing cleaned out of it. filepath.Dir would drop a ".." as text and name another directory.
func dirAsNamed(file string) string {
	cut := strings.LastIndex(file, "/")
	switch {
	case cut < 0:
		return "."
	case strings.TrimRight(file[:cut], "/") == "":
		return "/"
	}
	return file[:cut]
}

// besideAsNamed is a name in the directory a named file stands in.
func besideAsNamed(file, name string) string {
	return strings.TrimRight(dirAsNamed(file), "/") + "/" + name
}
