package record

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// JoinStat says what stands at a path, a link followed. there is false when nothing does: no such name, or a
// file where the path needs a directory. Any other answer of the system is an error, never "nothing there".
func JoinStat(w base.World, p string) (st base.Info, there bool, err error) {
	st, err = w.FS.Stat(p)
	return joinStood(w, p, st, err)
}

// JoinLstat is JoinStat for the name itself, a link not followed.
func JoinLstat(w base.World, p string) (st base.Info, there bool, err error) {
	st, err = w.FS.Lstat(p)
	return joinStood(w, p, st, err)
}

func joinStood(w base.World, p string, st base.Info, err error) (base.Info, bool, error) {
	switch {
	case err == nil:
		return st, true, nil
	case JoinNotThere(w, p, err):
		return base.Info{}, false, nil
	}
	return base.Info{}, false, err
}

// JoinNotThere says whether err, met on the path p, means that nothing stands there: there is no such
// name, or the deepest name above p that can be looked at is no directory.
func JoinNotThere(w base.World, p string, err error) bool {
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	for i := strings.LastIndexByte(p, '/'); i > 0; i = strings.LastIndexByte(p[:i], '/') {
		if st, err := w.FS.Stat(p[:i]); err == nil {
			return !st.IsDir
		}
	}
	return false
}
