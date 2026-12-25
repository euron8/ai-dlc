package base

import (
	"errors"
	"fmt"
	"time"
)

// PathsMtimeVerb states when each path was last changed.
const PathsMtimeVerb = "paths mtime"

// Mtime is the file's own modification time; a link's is its target's.
func Mtime(w World, path string) (time.Time, error) {
	if path == "" { // the file system would read it as the working directory
		return time.Time{}, errors.New("empty path")
	}
	st, err := w.FS.Stat(path)
	return st.ModTime, err
}

// PathsMtime is the verb: one line a path, every path stated; exit 1 when at least one is MISSING.
func PathsMtime(w World, args []string) Result {
	if len(args) == 0 {
		return Usage(w, PathsMtimeVerb)
	}
	missing := 0
	for _, p := range args {
		t, err := Mtime(w, p)
		if err != nil {
			missing++
		}
		fmt.Fprintln(w.Stdout, mtimeLine(p, t, err == nil))
	}
	return Result{Exit: mtimeExit(missing)}
}

func init() {
	Register(Verb{Name: PathsMtimeVerb, Usage: "<path>...", Run: PathsMtime})
}
