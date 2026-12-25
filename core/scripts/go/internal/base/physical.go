package base

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// PhysicalPath resolves every symbolic link in a path, as `pwd -P` does for a directory: the path of the
// same file with no link in it. A relative path is taken against cwd. The last component may be missing
// (the path of a file about to be written); a missing directory above it is an error. A "." or ".." is
// taken only through a directory this process may search, in a link's own target as in the path given:
// the system refuses to climb back out of a file or out of a directory it may not enter, and so does this.
func PhysicalPath(fsys FS, cwd, p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p // not cleaned: a ".." after a link is taken from where the link leads
	}
	rest := strings.Split(p, "/")
	done := "" // the resolved path so far, with no trailing slash; "" is the root
	for hops := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "":
			continue
		case ".", "..":
			if err := searchable(fsys, done); err != nil {
				return "", err
			}
			if i := strings.LastIndex(done, "/"); part == ".." && i >= 0 {
				done = done[:i]
			}
			continue
		}
		next := done + "/" + part
		st, err := fsys.Lstat(next)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && len(rest) == 0 {
				return next, nil
			}
			return "", err
		}
		if !st.IsLink {
			done = next
			continue
		}
		if hops++; hops > 255 {
			return "", fmt.Errorf("%s: too many levels of symbolic links", p)
		}
		to, err := fsys.Readlink(next)
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(to, "/") {
			done = "" // an absolute target starts again from the root
		}
		// A relative target is taken from the link's own directory, which is done.
		rest = append(strings.Split(to, "/"), rest...)
	}
	if done == "" {
		return "/", nil
	}
	return done, nil
}

// searchable says whether a "." or ".." may be taken from dir: the system lets this process look a name up
// in it, which it refuses in a file and in a directory this process may not enter, whether or not the name
// is there. FS cleans a path before the system sees it, so dir + "/." cannot ask.
func searchable(fsys FS, dir string) error {
	if _, err := fsys.Lstat(dir + "/.physical-path"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
