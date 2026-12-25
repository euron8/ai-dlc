package base

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// PhysicalPath resolves every symbolic link in a path, as `pwd -P` does for a directory: the path of the
// same file with no link in it. A relative path is taken against cwd. The last component may be missing
// (the path of a file about to be written); a missing directory above it is an error.
func PhysicalPath(fsys FS, cwd, p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p // not cleaned: a ".." after a link is taken from where the link leads
	}
	rest := strings.Split(p, "/")
	done := "" // the resolved directory so far, with no trailing slash; "" is the root
	for hops := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if i := strings.LastIndex(done, "/"); i >= 0 {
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
