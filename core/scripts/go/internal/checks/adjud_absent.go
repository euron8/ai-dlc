package checks

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// checksNameMax is the bytes a name of one-byte letters may have on the disks in use.
const checksNameMax = 255

// checksAbsent says whether a Stat of path that failed with err means that nothing is there: the name is missing,
// or it lies below something that is missing or is no directory. After any other failure what is there is not known.
func checksAbsent(w base.World, path string, err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	for i := 1; i < len(path); i++ {
		if path[i] != '/' {
			continue
		}
		switch up, uerr := w.FS.Stat(path[:i]); {
		case errors.Is(uerr, fs.ErrNotExist), uerr == nil && !up.IsDir:
			return true
		case uerr != nil:
			return false
		}
	}
	return false
}

// checksStat is Stat for a path taken from a text, which may be no path at all: there is false when nothing is at it,
// when it holds a NUL, and when a part of it is too long to be a name in the directory it would lie in. An error means
// it is not known.
func checksStat(w base.World, path string) (st base.Info, there bool, err error) {
	if strings.IndexByte(path, 0) >= 0 {
		return base.Info{}, false, nil
	}
	st, err = w.FS.Stat(path)
	if err == nil {
		return st, true, nil
	}
	if checksAbsent(w, path, err) {
		return base.Info{}, false, nil
	}
	for at := 0; at < len(path); {
		end := len(path)
		if i := strings.IndexByte(path[at:], '/'); i >= 0 {
			end = at + i
		}
		if end-at > checksNameMax {
			if _, uerr := w.FS.Stat(path[:at] + "."); uerr == nil { // the directory can be entered, so the name is at fault
				return base.Info{}, false, nil
			}
			break
		}
		at = end + 1
	}
	return base.Info{}, false, err
}
