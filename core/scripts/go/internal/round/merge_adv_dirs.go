package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// MergeAdvCheckShardDirs says, for each shard directory a brief names, whether a merge takes
// its placement and its name. Only the path is judged: the directory need not exist yet. What depends on the
// kind of merge or on the shards' bytes is not judged here. The error means no directory was named.
func MergeAdvCheckShardDirs(w base.World, dirs []string) ([]MergeAdvDirRow, error) {
	if len(dirs) == 0 {
		return nil, errors.New("no shard directory was named; pass <planning>/s<N>/shards/<dir>")
	}
	var out []MergeAdvDirRow
	for _, d := range dirs {
		out = append(out, mergeAdvDirRow(d))
	}
	return out, nil
}

// mergeAdvPlaceFile is where a file is: its directory with no link in it, and its own name as spelled (which
// may itself be a link). ok says whether a plain file is there. err is set when that could not be told, and a
// caller refuses it: it is never "none is there".
func mergeAdvPlaceFile(w base.World, p string) (at string, ok bool, err error) {
	i := strings.LastIndex(p, "/")
	name := p[i+1:]
	if name == "" || name == "." || name == ".." {
		return "", false, nil
	}
	dir, err := mergePhysical(w, p[:i+1]+".")
	if err != nil {
		if !mergePathGone(err) {
			return "", false, err
		}
		return "", false, nil
	}
	at = strings.TrimSuffix(dir, "/") + "/" + name
	ok, err = mergeAdvPlaceIsFile(w, at)
	return at, ok, err
}

// mergeAdvPlaceRead reads a plain file a caller names; ok is false when none is there, and err is set when it
// could not be read.
func mergeAdvPlaceRead(w base.World, p string) (data []byte, ok bool, err error) {
	at, ok, err := mergeAdvPlaceFile(w, p)
	if !ok || err != nil {
		return nil, false, err
	}
	if data, err = w.FS.ReadFile(at); err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// mergeAdvPlaceLocate finds a shard directory that exists and reads its placement. The names are judged as
// the caller spelled them, so a link counts under its own name. err is set when the directory is there and
// could not be asked or entered.
func mergeAdvPlaceLocate(w base.World, arg string) (at mergeAdvPlaceDir, refusal string, err error) {
	dir := strings.TrimSuffix(arg, "/")
	if dir == "" {
		return at, mergeAdvPlaceAbsentText(dir), nil
	}
	closed := func(err error) error { return fmt.Errorf("shard directory %s is not enterable: %v", arg, err) }
	phys, err := mergePhysical(w, dir)
	if mergePathGone(err) {
		return at, mergeAdvPlaceAbsentText(dir), nil
	}
	if err != nil {
		return at, "", closed(err)
	}
	is, err := mergeAdvPlaceIsDir(w, phys)
	if err != nil {
		return at, "", closed(err)
	}
	if !is {
		return at, mergeAdvPlaceAbsentText(dir), nil
	}
	// The "." is taken only out of a directory this process may enter.
	if _, err := mergePhysical(w, dir+"/."); err != nil {
		return at, "", closed(err)
	}
	head, tail := mergeAdvPlaceTail(dir)
	top := ""
	switch {
	case head != "":
		if top, err = mergePhysical(w, head); err != nil {
			return at, "", closed(err)
		}
	case !strings.HasPrefix(dir, "/"):
		top = w.Cwd
	}
	spelled := strings.TrimSuffix(top, "/")
	for _, c := range tail {
		spelled += "/" + c
	}
	if spelled == "" {
		spelled = "/"
	}
	at, refusal = mergeAdvPlacePlace(spelled)
	return at, refusal, nil
}

// mergeStat is a file's stat, links followed. there is false when nothing is there; err is set when that could
// not be told.
func mergeStat(w base.World, p string) (st base.Info, there bool, err error) {
	st, err = w.FS.Stat(p)
	if mergePathGone(err) {
		return base.Info{}, false, nil
	}
	return st, err == nil, err
}

// mergeAdvPlaceNames is the names in a directory a shell pattern would see: sorted, none that opens with a
// dot; none for a directory that is not there. err is set when it could not be listed.
func mergeAdvPlaceNames(w base.World, dir string) (out []string, err error) {
	names, err := w.FS.ReadDir(dir)
	if mergePathGone(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	return out, nil
}

// mergeAdvPlaceIsFile: a plain file, links followed. err is set when that could not be told.
func mergeAdvPlaceIsFile(w base.World, p string) (bool, error) {
	st, there, err := mergeStat(w, p)
	return there && st.IsRegular, err
}

// mergeAdvPlaceIsDir: a directory, links followed. err is set when that could not be told.
func mergeAdvPlaceIsDir(w base.World, p string) (bool, error) {
	st, there, err := mergeStat(w, p)
	return there && st.IsDir, err
}
