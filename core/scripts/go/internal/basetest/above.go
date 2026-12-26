package basetest

import (
	"strings"

	"ai-dlc/internal/base"
)

// aboveFS lists a directory above the test's own as holding one entry, the one that leads down to the test. The path
// resolver of package base lists every directory above a file when a test has wrapped its World's file system, and
// what stands there is every other test's and every other program's: without this a test costs what they have left.
// A path into another test's directory, resolved through such a wrapper, is refused: its name is not listed.
type aboveFS struct {
	base.FS
	test string // the test's own directory, with no link in it
}

func (f aboveFS) ReadDir(p string) ([]string, error) {
	if strings.HasPrefix(p, "/") {
		if down, above := strings.CutPrefix(f.test, strings.TrimSuffix(p, "/")+"/"); above {
			name, _, _ := strings.Cut(down, "/")
			return []string{name}, nil
		}
	}
	return f.FS.ReadDir(p)
}
