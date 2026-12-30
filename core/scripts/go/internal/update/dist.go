package update

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// Dist reads one repository of releases at named commits. For as long as the value lives it remembers what a whole
// commit id names, never a failure and never what another name of a commit resolved to. One value serves one command,
// and is not for use from two goroutines. An error from any method means "could not
// tell"; it is never "absent".
type Dist struct {
	w       base.World
	dir     string
	real    string              // dir with no link in it, once asked for
	commits map[string]string   // by whole commit id
	trees   map[string]distTree // by commit id
	texts   map[string][]byte   // by blob id
}

// DistOpen makes the reader for the repository at dir: a bare one, or the top of a checkout.
func DistOpen(w base.World, dir string) *Dist {
	return &Dist{w: w, dir: dir, commits: map[string]string{}, trees: map[string]distTree{}, texts: map[string][]byte{}}
}

// distShared is had, the reader a command has open already, when it reads the repository at dir, and a new one otherwise.
func distShared(w base.World, had *Dist, dir string) *Dist {
	if had != nil && had.dir == dir {
		return had
	}
	return DistOpen(w, dir)
}

// Dir is the repository read, as it was given.
func (d *Dist) Dir() string { return d.dir }

// Git runs git on the repository, the variables of DistGitVars dropped, and leaves its exit to the caller. Git
// does not look above dir: a damaged clone inside a project's git directory must not be answered by the project.
func (d *Dist) Git(stdin []byte, args ...string) base.Out {
	if d.real == "" {
		if d.dir == "" {
			return base.Out{Exit: 2, Err: errors.New("no repository of releases was named")}
		}
		real, err := base.PhysicalPath(d.w.FS, d.w.Cwd, d.dir)
		if err != nil {
			return base.Out{Exit: 2, Err: err}
		}
		if strings.Contains(real, ":") {
			return base.Out{Exit: 2, Err: fmt.Errorf("%s: git cannot be kept to a repository whose path holds a colon", base.ShownName(real))}
		}
		d.real = real
	}
	return d.w.Run(base.Cmd{
		Dir:   d.real,
		Argv:  append([]string{"git"}, args...),
		Stdin: stdin,
		Unset: DistGitVars(),
		Env:   []string{"GIT_CEILING_DIRECTORIES=" + path.Dir(d.real)},
	})
}

// Commit is the full commit id of ref. A name that can move, as HEAD or a branch, is asked for every time.
func (d *Dist) Commit(ref string) (string, error) {
	if id, ok := d.commits[ref]; ok {
		return id, nil
	}
	if ref == "" || strings.IndexByte(ref, 0) >= 0 {
		return "", errors.New("no commit was named")
	}
	out := d.Git(nil, "rev-parse", "-q", "--verify", "--end-of-options", ref+"^{commit}")
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !distIsID(id) {
		return "", fmt.Errorf("%s names no commit in %s%s", base.ShownName(ref), base.ShownName(d.dir), distSaid(out))
	}
	d.commits[id] = id
	if distIsID(ref) {
		d.commits[ref] = id // a tag's id names its commit for good
	}
	return id, nil
}

// known keeps the full id of a commit that was just resolved in this repository. Anything else is not kept.
func (d *Dist) known(id string) {
	if distIsID(id) {
		d.commits[id] = id
	}
}

// distSaid is why a git call failed, to end a sentence with.
func distSaid(out base.Out) string { return base.GitSaid(out) }

// tree is the whole tree of ref, listed once for each commit.
func (d *Dist) tree(ref string) (distTree, error) {
	id, err := d.Commit(ref)
	if err != nil {
		return distTree{}, err
	}
	if t, ok := d.trees[id]; ok {
		return t, nil
	}
	out := d.Git(nil, "ls-tree", "-r", "-t", "-l", "-z", "--full-tree", id)
	if out.Err != nil || out.Exit != 0 {
		return distTree{}, fmt.Errorf("the tree of %s could not be listed%s", base.ShownName(ref), distSaid(out))
	}
	t, err := distParseTree(out.Stdout)
	if err != nil {
		return distTree{}, fmt.Errorf("%s: %w", base.ShownName(ref), err)
	}
	d.trees[id] = t
	return t, nil
}

// find is the entry of ref at path.
func (d *Dist) find(ref, path string) (distEntry, bool, error) {
	t, err := d.tree(ref)
	if err != nil {
		return distEntry{}, false, err
	}
	return t.find(path)
}

// Show is the exact bytes of the file at path in ref; of a link, the text it holds. A directory is an error.
func (d *Dist) Show(ref, path string) (data []byte, present bool, err error) {
	e, present, err := d.find(ref, path)
	if err != nil || !present {
		return nil, false, err
	}
	if e.kind != "blob" {
		return nil, false, fmt.Errorf("%s is a directory in %s", base.ShownName(path), base.ShownName(ref))
	}
	if text, ok := d.texts[e.id]; ok {
		return bytes.Clone(text), true, nil
	}
	out := d.Git(nil, "cat-file", "blob", e.id)
	if out.Err != nil || out.Exit != 0 {
		return nil, false, fmt.Errorf("%s could not be read from %s%s", base.ShownName(path), base.ShownName(ref), distSaid(out))
	}
	d.texts[e.id] = bytes.Clone(out.Stdout)
	return out.Stdout, true, nil
}

// Has says whether ref's tree names path, a file or a directory.
func (d *Dist) Has(ref, path string) (bool, error) {
	_, present, err := d.find(ref, path)
	return present, err
}

// Blob is the object id of path in ref; of a directory, its tree's.
func (d *Dist) Blob(ref, path string) (id string, present bool, err error) {
	e, present, err := d.find(ref, path)
	return e.id, present, err
}

// Files is every file of ref's tree, in the order of the paths' bytes. The caller does not change it.
func (d *Dist) Files(ref string) ([]DistFile, error) {
	t, err := d.tree(ref)
	return t.files, err
}

// Changes is what differs from base to theirs under the given paths, or anywhere when none is given. A path is
// taken as it is written: no character in it is a pattern.
func (d *Dist) Changes(base, theirs string, under ...string) ([]DistChange, error) {
	a, err := d.tree(base)
	if err != nil {
		return nil, err
	}
	b, err := d.tree(theirs)
	if err != nil {
		return nil, err
	}
	for _, u := range under {
		if u == "" || u == "/" {
			return nil, errors.New("a place to compare was given no name")
		}
	}
	return distDiff(a, b, under), nil
}

// IsAncestor says whether older is newer or one of its ancestors.
func (d *Dist) IsAncestor(older, newer string) (bool, error) {
	a, err := d.Commit(older)
	if err != nil {
		return false, err
	}
	b, err := d.Commit(newer)
	if err != nil {
		return false, err
	}
	out := d.Git(nil, "merge-base", "--is-ancestor", a, b)
	if out.Err != nil || out.Exit > 1 || out.Exit < 0 {
		return false, fmt.Errorf("the history of %s could not be read%s", base.ShownName(newer), distSaid(out))
	}
	return out.Exit == 0, nil
}
