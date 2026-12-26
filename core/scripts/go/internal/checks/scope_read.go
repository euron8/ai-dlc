package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// specNul is an error for a file that holds a NUL byte, what stands on either side of it could be one word or
// two, and for one that cannot be read.
func specNul(w base.World, path string) error {
	data, err := w.FS.ReadFile(path)
	if err == nil && bytes.IndexByte(data, 0) >= 0 {
		return fmt.Errorf("%s holds a NUL byte", base.ShownName(path))
	}
	return err
}

// specHistory reads an operator history that holds no NUL byte.
func specHistory(w base.World, path string) (record.DecHistList, error) {
	if err := specNul(w, path); err != nil {
		return record.DecHistList{}, err
	}
	return record.DecHistRead(w, path)
}

// specFile says whether a plain file stands at path. Nothing there, something else there, and a plain file
// where a directory is named on the way are all no; any other failure to look is an error, never a no.
func specFile(w base.World, path string) (bool, error) {
	st, err := specStat(w, path)
	return st.IsRegular, err
}

// specStat looks at a path as specFile does; what is not there is an Info that is neither file nor directory.
func specStat(w base.World, path string) (base.Info, error) {
	st, err := w.FS.Stat(path)
	if err == nil {
		return st, nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return base.Info{}, nil
	}
	for i := strings.LastIndexByte(path, '/'); i > 0; i = strings.LastIndexByte(path[:i], '/') {
		if up, e := w.FS.Stat(path[:i]); e == nil {
			if !up.IsDir {
				return base.Info{}, nil
			}
			break
		}
	}
	return base.Info{}, err
}

// specShownAll is a list of file names as it is printed, one blank between them.
func specShownAll(names []string) string {
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = base.ShownName(n)
	}
	return strings.Join(shown, " ")
}
