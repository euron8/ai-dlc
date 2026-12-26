package round

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// convFileBoth is a file's path with no link in its directory: every name as its directory holds it, and as it was
// asked for. A last name that is a link is not followed. A caller that refuses, or asks more, of the file it finds
// goes by either; one that lets the file through goes by the second alone.
func convFileBoth(w base.World, file string) (at [2]string, err error) {
	if at[0], err = base.PhysicalFile(w.FS, w.Cwd, file); err != nil {
		return at, err
	}
	dir, err := mergePhysical(w, convDir(file)+"/")
	at[1] = convHJoin(dir, convBase(file))
	return at, err
}

// convDirBoth is the directory a file is in with no link in it, in the same two spellings.
func convDirBoth(w base.World, file string) ([2]string, error) {
	return mergePathBoth(w, convDir(file)+"/")
}

// convEither is the spelling of a directory whose last name is of a kind, the one asked for first; "" for neither.
func convEither(dirs [2]string, kind func(name string) bool) string {
	for _, d := range []string{dirs[1], dirs[0]} {
		if kind(convBase(d)) {
			return d
		}
	}
	return ""
}

// convSeriesFiles lists the passes of a series: the plain files in the prefix's directory whose names are
// members (convSeriesMember). A directory that is not there holds no pass; one that cannot be listed, or a member
// that cannot be looked at, is an error.
func convSeriesFiles(w base.World, prefix string) ([]string, error) {
	dir, part := convSeriesSplit(prefix)
	list := dir
	if list == "" {
		list = "."
	}
	names, err := w.FS.ReadDir(list)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("the directory of the series cannot be listed: %w", err)
	}
	var out []string
	for _, n := range names {
		if !convSeriesMember(n, part) {
			continue
		}
		st, err := w.FS.Stat(dir + n)
		if err != nil && !mergePathGone(err) {
			return nil, fmt.Errorf("%s cannot be looked at: %w", base.ShownName(dir+n), err)
		}
		if err == nil && st.IsRegular {
			out = append(out, dir+n)
		}
	}
	return out, nil
}

// convSpelledDir is the directory a file is in as its path is spelled, with `.` and `..` read as text and no link
// followed; "" when no directory stands there.
func convSpelledDir(w base.World, file string) (string, error) {
	dir := convPlain(convAbs(w, convDir(file)))
	is, err := mergeAdvPlaceIsDir(w, dir)
	if err != nil {
		return "", fmt.Errorf("the directory of %s cannot be looked at: %w", base.ShownName(file), err)
	}
	if !is {
		return "", nil
	}
	return dir, nil
}

// convEraAsk is the side of the cap's rule the series stands on, by the nearest installed rulebook above its first
// pass. The directories are those of the path as it is spelled; when no directory stands there, those of the path
// with no link in it. An answer that rests on a directory, a rulebook or a git that could not be read comes with an
// error; it is the side taken when what could not be read says nothing.
func (r *convRun) convEraAsk() (ConvEra, error) {
	first := r.passes[0]
	dir, err := convSpelledDir(r.w, first.File)
	if err != nil {
		return ConvEra{}, err
	}
	if dir == "" || r.reading == convReadOpened {
		if dir, err = base.PhysicalPath(r.w.FS, r.w.Cwd, convDir(first.File)+"/"); err != nil {
			return ConvEra{}, fmt.Errorf("the directory of %s cannot be resolved: %w", base.ShownName(first.File), err)
		}
	}
	era, err := convEraResolve(r.w, ConvEraToken, convHJoin(dir, convBase(first.File)), first.At)
	if err != nil {
		return era, fmt.Errorf("the cap's rule cannot be dated: %w", err)
	}
	return era, nil
}

// convRecover finds, in the history of the repository a file is in, the bytes of that file whose sha256 is
// the one wanted: every committed version of the path, on any branch, is hashed until one matches. A file in no
// repository has no such bytes; a git that cannot be run, or that fails over a repository, is an error.
func convRecover(w base.World, file, sha string) (data []byte, ok bool, err error) {
	if sha == "" {
		return nil, false, nil
	}
	dir, name := convAbs(w, convDir(file)), convBase(file)
	log := mergeGit(w, dir, "log", "--all", "--format=%H", "--", "./"+name)
	if log.Err != nil || log.Exit != 0 && convEraHasGit(w, dir) {
		return nil, false, fmt.Errorf("the history of %s cannot be read: %w", base.ShownName(file), mergeGitFailed(dir, log))
	}
	for _, c := range base.FieldsAwk(string(log.Stdout)) {
		show := mergeGit(w, dir, "show", c+":./"+name)
		if show.Err == nil && show.Exit != 0 {
			// A commit that took the file away holds no bytes of it: then the tree of that commit lists nothing there.
			if held := mergeGit(w, dir, "ls-tree", c, "--", "./"+name); held.Err == nil && held.Exit == 0 && len(held.Stdout) == 0 {
				continue
			}
		}
		if show.Err != nil || show.Exit != 0 {
			return nil, false, fmt.Errorf("the history of %s cannot be read: %w", base.ShownName(file), mergeGitFailed(dir, show))
		}
		if convSha(show.Stdout) == sha {
			return show.Stdout, true, nil
		}
	}
	return nil, false, nil
}

// convParentStep refuses a file whose directory is named through a `..` when the path read as text and the
// directory the system opens are two directories: the files would come from one and the rules from the other.
// A path that leads to no directory when read as text has one reading, the system's, and is not refused.
func convParentStep(w base.World, file string) error {
	dir := convAbs(w, convDir(file))
	steps := false
	for _, s := range strings.Split(dir, "/") {
		steps = steps || s == ".."
	}
	if !steps {
		return nil
	}
	text := convPlain(dir)
	is, err := mergeAdvPlaceIsDir(w, text)
	if err != nil {
		return fmt.Errorf("the directory of %s cannot be looked at: %w", base.ShownName(file), err)
	}
	if !is {
		return nil
	}
	same, err := w.FS.SameFile(dir, text)
	if err != nil {
		return fmt.Errorf("the directory of %s cannot be resolved: %w", base.ShownName(file), err)
	}
	if !same {
		return fmt.Errorf("%s names its directory through `..` after a link, so the path as spelled (%s) and the directory opened are two directories; name it by a path with no `..`", base.ShownName(file), base.ShownName(text))
	}
	return nil
}
