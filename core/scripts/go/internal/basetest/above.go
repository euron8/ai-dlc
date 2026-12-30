package basetest

import (
	"slices"
	"strings"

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
