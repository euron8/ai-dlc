package base

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
)

// PhysicalPath resolves every symbolic link in a path, as `pwd -P` does for a directory: the path of the
// same file with no link in it. A relative path is taken against cwd. The last component may be missing
// (the path of a file about to be written); a missing directory above it is an error. A "." or ".." is
// taken only through a directory this process may search, in a link's own target as in the path given:
// the system refuses to climb back out of a file or out of a directory it may not enter, and so does this.
// How many links one path may pass through is the system's to say: a path that passed through any is put
// to the system as given, and what it refuses for a reason other than a missing name is refused here.
// Every existing name is returned as its directory holds it; a last name that is missing is kept as given.
// A directory of the project that may be entered but not listed does not say how it holds a name, and a
// path through it to a name it holds is refused.
func PhysicalPath(fsys FS, cwd, p string) (string, error) {
	got, _, err := PhysicalPathHeld(fsys, cwd, p)
	return got, err
}

// PhysicalPathHeld is PhysicalPath, and says as well whether every name it passed that is no link was
// asked for by its stored name: in the path given and in the text of each link, a name a ".." stepped
// back out of included. A link's own name does not count, as it is in no answer; neither does a name in a
// directory outside the project that may not be listed, which is kept as given. A caller that compares
// the answer with a path it holds, and must not take a path asked for by other names as that one, reads
// held.
func PhysicalPathHeld(fsys FS, cwd, p string) (got string, held bool, err error) {
	got, _, held, err = physicalAsked(fsys, cwd, p)
	return got, held, err
}

// PhysicalPathAsked is PhysicalPath, and returns beside it the same path with every name as it was asked
// for, in the path given and in the text of each link it passed: no link in it either, and equal to the
// answer when every name in it was asked for by its stored name. A caller that judged a path by its names
// before they were returned as stored judges asked.
func PhysicalPathAsked(fsys FS, cwd, p string) (got, asked string, err error) {
	got, asked, _, err = physicalAsked(fsys, cwd, p)
	return got, asked, err
}

func physicalAsked(fsys FS, cwd, p string) (got, asked string, held bool, err error) {
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p // not cleaned: a ".." after a link is taken from where the link leads
	}
	got, asked, links, held, err := physicalWalk(fsys, p)
	if err != nil {
		return "", "", false, err
	}
	if links {
		if _, err := fsys.Stat(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", "", false, err
		}
	}
	if strings.HasSuffix(p, "/") { // named as a directory: what is there must be one
		switch st, err := fsys.Stat(got); {
		case err == nil && !st.IsDir:
			return "", "", false, fmt.Errorf("%s: %w", ShownName(p), notADirectory)
		case err != nil && !errors.Is(err, fs.ErrNotExist): // it cannot be told what is there
			return "", "", false, err
		}
	}
	return got, asked, held, nil
}

// physicalWalk resolves an absolute path name by name; asked is the answer with every name as it was
// asked for, links says whether it followed any link, and held whether every name it passed was asked
// for by its stored name.
func physicalWalk(fsys FS, p string) (got, asked string, links, held bool, err error) {
	held = true
	rest := strings.Split(p, "/")
	done := "" // the resolved path so far, with no trailing slash; "" is the root
	as := ""   // the same with every name as it was asked for
	hops := 0
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "":
			continue
		case ".", "..":
			if err := searchable(fsys, done); err != nil {
				return "", "", false, false, err
			}
			if i := strings.LastIndex(done, "/"); part == ".." && i >= 0 {
				done = done[:i]
				as = as[:strings.LastIndex(as, "/")]
			}
			continue
		}
		next := done + "/" + part
		st, err := fsys.Lstat(next)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && len(rest) == 0 {
				return next, as + "/" + part, hops > 0, held, nil
			}
			return "", "", false, false, err
		}
		if !st.IsLink {
			stored, err := storedName(fsys, done, part, false)
			if err != nil {
				return "", "", false, false, err
			}
			held = held && stored == part
			as += "/" + part
			done += "/" + stored
			continue
		}
		if hops++; hops > 255 { // a loop ends here; the system's own limit is asked for by PhysicalPath
			return "", "", false, false, fmt.Errorf("%s: %w", ShownName(p), linkLoop)
		}
		to, err := fsys.Readlink(next)
		if err != nil {
			return "", "", false, false, err
		}
		if strings.HasPrefix(to, "/") {
			done, as = "", "" // an absolute target starts again from the root
		}
		// A relative target is taken from the link's own directory, which is done.
		rest = append(strings.Split(to, "/"), rest...)
	}
	if done == "" {
		return "/", "/", hops > 0, held, nil
	}
	return done, as, hops > 0, held, nil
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
// its last name not followed, so a file that is itself a link is still seen as one and a write (a rename)
// is made beside it. A last name that is there is returned as its directory holds it; one that is not is
// kept as given. A path that ends in "." or ".." names a directory and is resolved whole.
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
	dir = strings.TrimRight(dir, "/")
	switch st, err := fsys.Lstat(dir + "/" + name); {
	case err == nil:
		if name, err = storedName(fsys, dir, name, st.IsLink); err != nil {
			return "", err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	file := dir + "/" + name
	if strings.HasSuffix(p, "/") { // named as a directory: the system opens and makes no file by such a name
		st, err := fsys.Stat(file)
		if err != nil && !NothingThere(err) {
			return "", err
		}
		if err != nil || !st.IsDir {
			return "", fmt.Errorf("%s: %w", ShownName(p), notADirectory)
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

// storedName is the name by which dir holds what name opens there. dir is a resolved directory ("" is the
// root) and name is one the system found in it. A name the directory lists is the stored name; any other
// is answered by the one entry that is the same file (for a link, as PhysicalFile's last name: the one
// link with the same text). The directory is the only one who knows, so nothing is matched as text. Two
// entries that fit are refused, both named. No refusal here says the name is missing.
func storedName(fsys FS, dir, name string, link bool) (string, error) {
	at := dir
	if at == "" {
		at = "/"
	}
	names, listed, err := namesUntil(fsys, at, name)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) && outsideProject(fsys, dir) {
			return name, nil // a directory the project does not hold, and may not list: as given
		}
		return "", noStoredName{fmt.Sprintf("%s: its directory cannot be listed, so its stored name is not known: %v", ShownName(dir+"/"+name), err)}
	}
	if listed {
		return name, nil
	}
	asked := dir + "/" + name
	text := ""
	if link {
		if text, err = fsys.Readlink(asked); err != nil {
			return "", fmt.Errorf("%s: %v", ShownName(asked), err)
		}
	}
	var fit []string
	for _, n := range names {
		entry := dir + "/" + n
		if link {
			if st, err := fsys.Lstat(entry); err != nil || !st.IsLink {
				continue
			}
			if to, err := fsys.Readlink(entry); err == nil && to == text {
				fit = append(fit, n)
			}
			continue
		}
		if same, err := fsys.SameFile(entry, asked); err != nil || !same {
			continue // another file, or a link that leads nowhere
		}
		if st, err := fsys.Lstat(entry); err == nil && !st.IsLink { // a link to the file is not its name
			fit = append(fit, n)
		}
	}
	switch len(fit) {
	case 1:
		return fit[0], nil
	case 0:
		return "", noStoredName{fmt.Sprintf("%s: its directory lists no name for it", ShownName(asked))}
	}
	for i, n := range fit {
		fit[i] = ShownName(n)
	}
	return "", noStoredName{fmt.Sprintf("%s: its directory holds it under more than one name (%s), and it was asked for by none of them", ShownName(asked), strings.Join(fit, ", "))}
}

// lookingFS is a file system that stops reading a directory at the name it is asked for.
type lookingFS interface {
	namesUntil(dir, name string) (names []string, found bool, err error)
}

// namesUntil reads a directory's names until it meets name. When it does not meet it, names is every name
// the directory holds, sorted.
func namesUntil(fsys FS, dir, name string) (names []string, found bool, err error) {
	if l, ok := fsys.(lookingFS); ok {
		return l.namesUntil(dir, name)
	}
	if names, err = fsys.ReadDir(dir); err != nil {
		return nil, false, err
	}
	i := sort.SearchStrings(names, name)
	return names, i < len(names) && names[i] == name, nil
}

// readUntil reads names in pieces and stops at the one asked for: what is after it is not read, so an error
// there is not seen. An error before it is returned, never taken for a directory that does not hold it.
func readUntil(read func(n int) ([]string, error), name string) (names []string, found bool, err error) {
	for {
		piece, err := read(256)
		for _, n := range piece {
			if n == name {
				return nil, true, nil
			}
		}
		names = append(names, piece...)
		if err == io.EOF {
			sort.Strings(names)
			return names, false, nil
		}
		if err != nil {
			return nil, false, err
		}
	}
}

// noStoredName is the refusal of a name that is there and whose stored name cannot be told. It is never
// "not there".
type noStoredName struct{ text string }

func (e noStoredName) Error() string { return e.text }

// projectFS is a file system that knows which project it was made for.
type projectFS interface {
	project() (root string, seeking bool)
}

// outsideProject says whether a resolved directory is neither the project's root nor below it: no parent
// of it, and not itself, is the same file as the root. A file system that was told of no project holds
// every directory, and one a root is still looked for with holds none.
func outsideProject(fsys FS, dir string) bool {
	p, ok := fsys.(projectFS)
	if !ok {
		return false
	}
	root, seeking := p.project()
	if seeking {
		return true
	}
	if root == "" {
		return false
	}
	for {
		at := dir
		if at == "" {
			at = "/"
		}
		if same, err := fsys.SameFile(at, root); err != nil || same {
			return false // the root, or below it; a root that cannot be asked about holds everything
		}
		if dir == "" {
			return true
		}
		dir = dir[:strings.LastIndex(dir, "/")]
	}
}
