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
// How many links one path may pass through is the system's to say: a path that passed through any is put
// to the system as given, and what it refuses for a reason other than a missing name is refused here.
func PhysicalPath(fsys FS, cwd, p string) (string, error) {
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p // not cleaned: a ".." after a link is taken from where the link leads
	}
	got, links, err := physicalWalk(fsys, p)
	if err != nil {
		return "", err
	}
	if links {
		if _, err := fsys.Stat(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	if strings.HasSuffix(p, "/") { // named as a directory: what is there must be one
		if st, err := fsys.Stat(got); err == nil && !st.IsDir {
			return "", fmt.Errorf("%s: not a directory", p)
		}
	}
	return got, nil
}

// physicalWalk resolves an absolute path name by name; links says whether it followed any.
func physicalWalk(fsys FS, p string) (got string, links bool, err error) {
	rest := strings.Split(p, "/")
	done := "" // the resolved path so far, with no trailing slash; "" is the root
	hops := 0
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "":
			continue
		case ".", "..":
			if err := searchable(fsys, done); err != nil {
				return "", false, err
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
				return next, hops > 0, nil
			}
			return "", false, err
		}
		if !st.IsLink {
			done = next
			continue
		}
		if hops++; hops > 255 { // a loop ends here; the system's own limit is asked for by PhysicalPath
			return "", false, fmt.Errorf("%s: too many levels of symbolic links", p)
		}
		to, err := fsys.Readlink(next)
		if err != nil {
			return "", false, err
		}
		if strings.HasPrefix(to, "/") {
			done = "" // an absolute target starts again from the root
		}
		// A relative target is taken from the link's own directory, which is done.
		rest = append(strings.Split(to, "/"), rest...)
	}
	if done == "" {
		return "/", hops > 0, nil
	}
	return done, hops > 0, nil
}

// PhysicalNew is PhysicalPath for a directory a caller is about to make: directories that are not there yet
// are kept as named under the deepest one that is. A "." or a ".." after a missing directory is an error,
// as the system climbs out of no such directory; so is a directory the system cannot walk.
func PhysicalNew(fsys FS, cwd, p string) (string, error) {
	head := p
	if !strings.HasPrefix(head, "/") {
		head = cwd + "/" + head
	}
	head = strings.TrimRight(head, "/")
	kept := ""
	for {
		dir, err := PhysicalPath(fsys, cwd, head+"/")
		if err == nil {
			if dir = strings.TrimRight(dir, "/") + kept; dir == "" {
				dir = "/"
			}
			return dir, nil
		}
		at := strings.LastIndex(head, "/")
		if !errors.Is(err, fs.ErrNotExist) || at < 0 {
			return "", err
		}
		if missing := head[at+1:]; missing == "." || missing == ".." {
			return "", err
		} else if missing != "" {
			kept = "/" + missing + kept
		}
		head = strings.TrimRight(head[:at], "/")
	}
}

// PhysicalFile is a file a caller names, as the system resolves it: its directory as PhysicalNew gives it,
// its last name kept as given, so a file that is itself a link is still seen as one and a write (a rename)
// is made beside it. A path that ends in "." or ".." names a directory and is resolved whole.
func PhysicalFile(fsys FS, cwd, p string) (string, error) {
	abs := p
	if !strings.HasPrefix(abs, "/") {
		abs = cwd + "/" + abs
	}
	abs = strings.TrimRight(abs, "/")
	cut := strings.LastIndex(abs, "/")
	name := abs[cut+1:]
	if name == "" || name == "." || name == ".." {
		return PhysicalPath(fsys, cwd, p)
	}
	dir, err := PhysicalNew(fsys, cwd, abs[:cut+1])
	if err != nil {
		return "", err
	}
	file := strings.TrimRight(dir, "/") + "/" + name
	if strings.HasSuffix(p, "/") { // named as a directory: the system opens and makes no file by such a name
		if st, err := fsys.Stat(file); err != nil || !st.IsDir {
			return "", fmt.Errorf("%s: not a directory", p)
		}
	}
	return file, nil
}

// searchable says whether a "." or ".." may be taken from dir: the system is asked for dir's own ".",
// which it refuses in a file and in a directory this process may not enter.
func searchable(fsys FS, dir string) error {
	_, err := fsys.Lstat(dir + "/.")
	return err
}
