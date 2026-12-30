package basetest

import (
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"ai-dlc/internal/base"
)

// aboveFS lists a directory above the test's own as holding only the entries that lead down to the test. The path
// resolver of package base lists every directory above a file when a test has wrapped its World's file system, and
// what stands there is every other test's and every other program's: without this a test costs what they have left.
// A path into another test's directory, resolved through such a wrapper, is refused: its name is not listed.
type aboveFS struct {
	base.FS
	own []string // the test's own directories, with no link in them: more than one when its project is shared
}

func (f aboveFS) ReadDir(p string) ([]string, error) {
	if strings.HasPrefix(p, "/") {
		var names []string
		for _, own := range f.own {
			if own == p || strings.HasPrefix(p, own+"/") {
				return f.FS.ReadDir(p)
			}
			if down, above := strings.CutPrefix(own, strings.TrimSuffix(p, "/")+"/"); above {
				if name, _, _ := strings.Cut(down, "/"); !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		if len(names) > 0 {
			slices.Sort(names)
			return names, nil
		}
	}
	return f.FS.ReadDir(p)
}

// namesAbove is system, but that a directory above the test's own lists the next name down to it is not asked of the
// system (base.NamesAbove): every path that a test resolves leads down through the same few. It holds only where those
// names are the ones their directories hold. The last name of each of own is made in this process with the letters it is
// given; the path above it may come from the environment or from a test, so it is asked once, and in other letters system
// is left as it is. On a volume that stores an accented letter in other bytes than it was given (HFS+) that last name is
// not seen to differ.
func namesAbove(system base.FS, own []string) base.FS {
	var tops []string // without one that lies below another: what is asked there goes to the system anyway
	for _, dir := range own {
		if !slices.ContainsFunc(own, func(o string) bool { return strings.HasPrefix(dir, o+"/") }) {
			tops = append(tops, dir)
		}
	}
	for _, dir := range tops {
		if !spelledAsStored(system, filepath.Dir(dir)) {
			return system
		}
	}
	return base.NamesAbove(system, tops)
}

// storedPaths keeps the answers of spelledAsStored for the process, by the path as it was asked for.
var storedPaths sync.Map

// spelledAsStored says whether a directory's path has no link in it and each name as its directory holds it. That it
// could not be told is false and is not kept: the next to ask asks again.
func spelledAsStored(system base.FS, dir string) bool {
	if yes, ok := storedPaths.Load(dir); ok {
		return yes.(bool)
	}
	at, err := base.PhysicalPath(system, "/", dir)
	if err != nil {
		return false
	}
	storedPaths.Store(dir, at == dir)
	return at == dir
}
