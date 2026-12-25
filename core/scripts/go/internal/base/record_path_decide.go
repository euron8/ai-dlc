package base

import (
	"path"
	"strings"
)

// recordPath: a record that exists as written, is absolute or is empty stays as written; any other is its
// base name in the pass file's directory.
func recordPath(record, passFile string, exists bool) string {
	if exists || record == "" || strings.HasPrefix(record, "/") {
		return record
	}
	dir, _ := path.Split(passFile)
	if dir == "" {
		dir = "./"
	}
	return dir + path.Base(record)
}
