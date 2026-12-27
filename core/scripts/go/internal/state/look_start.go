package state

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// lookRun is one look-up: its World, whose root is the tree asked about, its arguments and its rows.
type lookRun struct {
	w       base.World
	asked   base.World // the World as the runner gave it
	verb    string
	args    lookArgs
	rows    lookRows
	from    int
	more    string // the command that prints the rest
	sprintN string
}

// lookStart reads the arguments and finds the tree. stop is false when it could, and the answer to return
// otherwise.
func lookStart(w base.World, verb string, args []string, flags map[string]int) (l *lookRun, res base.Result, stop bool) {
	all := map[string]int{lookRootFlag: lookFlagValue, lookSprintFlag: lookFlagValue}
	for f, k := range flags {
		all[f] = k
	}
	a, ok := lookArgsRead(args, all)
	l = &lookRun{w: w, asked: w, verb: verb, args: a, from: 1}
	if ok && a.has(lookSprintFlag) {
		l.sprintN = a.Value[lookSprintFlag]
		_, ok = lookNumber(l.sprintN)
	}
	if !ok {
		return l, base.Usage(w, verb), true
	}
	root := w.Root
	if a.has(lookRootFlag) {
		root = a.Value[lookRootFlag]
	}
	if root == "" {
		return l, base.Refuse(w, "%s: no project root: stand in the project, or pass %s", verb, lookRootFlag), true
	}
	tree, err := base.PhysicalPath(w.FS, w.Cwd, root)
	if err != nil {
		return l, base.Refuse(w, "%s: the project root %s cannot be resolved: %v", verb, base.ShownName(root), err), true
	}
	if i, err := w.FS.Stat(tree); err != nil || !i.IsDir {
		return l, base.Refuse(w, "%s: the project root %s is no directory", verb, base.ShownName(root)), true
	}
	l.w = lookAt(w, tree)
	return l, base.Result{}, false
}

// lookFiles is the file layer of a look-up: it reads plain files alone. A pipe or a device under a record's name
// would hold every reader of that record, those of the lower packages too.
type lookFiles struct{ base.FS }

var errLookNoFile = errors.New("it is no regular file")

func (f lookFiles) plain(path string) error {
	if i, err := f.Stat(path); err == nil && !i.IsRegular {
		return errLookNoFile
	}
	return nil // what cannot be looked at the read itself says
}

func (f lookFiles) ReadFile(path string) ([]byte, error) {
	if err := f.plain(path); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(path)
}

func (f lookFiles) ReadTail(path string, max int64) ([]byte, error) {
	if err := f.plain(path); err != nil {
		return nil, err
	}
	return f.FS.ReadTail(path, max)
}

// lookAt is the World with its root moved to another tree and its reads held to plain files.
func lookAt(w base.World, tree string) base.World {
	w.Root = tree
	w.FS = base.FSOver(lookFiles{w.FS}, w.FS)
	w.Layout = base.LayoutOf(tree, func(p string) (exists, isDir bool) {
		i, err := w.FS.Stat(p)
		return err == nil, err == nil && i.IsDir
	})
	return w
}

// rel is a path as a row shows it: from the root, and quoted when its name is odd.
func (l *lookRun) rel(path string) string { return base.ShownName(lookRel(l.w.Root, path)) }

// command is a printed command of the program, with the tree named when the caller does not stand in it or
// the runner would take another one.
func (l *lookRun) command(verb string, words ...string) string {
	cwd := l.cwd()
	if own, err := base.PhysicalPath(l.w.FS, l.w.Cwd, l.asked.Root); cwd != l.w.Root || err != nil || own != l.w.Root {
		words = append([]string{lookRootFlag, l.w.Root}, words...)
	}
	return lookCommand(l.w.Root, cwd, verb, words...)
}

func (l *lookRun) cwd() string {
	if cwd, err := base.PhysicalPath(l.w.FS, l.w.Cwd, "."); err == nil {
		return cwd
	}
	return l.w.Cwd
}

// end prints the rows, what was left out and the count.
func (l *lookRun) end() base.Result {
	shown := lookCap(l.rows, l.from)
	last, open := lookLast(l.rows)
	for _, r := range shown.Rows {
		fmt.Fprintln(l.w.Stdout, r)
	}
	if shown.Left > 0 {
		fmt.Fprintln(l.w.Stdout, lookTruncated(shown, l.more))
	}
	fmt.Fprintln(l.w.Stdout, last)
	return base.Result{Values: map[string]string{
		"rows": strconv.Itoa(len(l.rows)), "unresolved": strconv.Itoa(open), "truncated": strconv.Itoa(shown.Left),
	}}
}

// sprint is the number asked for, or the one the project's sprint status says; "" with a row when it says none.
func (l *lookRun) sprint() string {
	if l.sprintN != "" {
		return l.sprintN
	}
	tree, err := record.SprintTree(l.w, l.w.Root)
	n := 0
	if err == nil {
		n, err = record.SprintNext(l.w, tree)
	}
	if err != nil {
		l.rows.unresolved("sprint number (%v; pass %s N)", err, lookSprintFlag)
		return ""
	}
	l.sprintN = strconv.Itoa(n)
	return l.sprintN
}

// lookAbsentErr says whether an error is that nothing is there. A link that leads nowhere is there, at the path or
// on the way to it.
func lookAbsentErr(w base.World, path string, err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	path = strings.TrimRight(path, "/")
	for at := path; ; {
		if i, err := w.FS.Lstat(at); err == nil {
			if i.IsLink {
				_, err = w.FS.Stat(at)
			}
			return err == nil && at != path
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		up, _, ok := lookCutLast(at, "/")
		if !ok || up == "" {
			return true
		}
		at = up
	}
}

// lookMaxFile is the largest file a look-up reads.
const lookMaxFile = 64 << 20

// lookRead reads a regular file of a size a look-up takes. there is false when nothing is at the path.
func lookRead(w base.World, path string) (data []byte, there bool, err error) {
	i, err := w.FS.Stat(path)
	switch {
	case err != nil && lookAbsentErr(w, path, err):
		return nil, false, nil
	case err != nil:
		return nil, true, err
	case !i.IsRegular:
		return nil, true, errLookNoFile
	case i.Size > lookMaxFile:
		return nil, true, fmt.Errorf("it is too large to look through (%d bytes)", i.Size)
	}
	data, err = w.FS.ReadFile(path)
	return data, true, err
}

// lines reads a file's lines. ok is false when there is nothing to read, and a row then says why.
func (l *lookRun) lines(path string) (lines []string, ok bool) {
	data, there, err := lookRead(l.w, path)
	switch {
	case !there:
		l.rows.absent("%s", l.rel(path))
	case err != nil:
		l.rows.unresolved("%s (cannot be read: %v)", l.rel(path), err)
	default:
		return lookLines(data), true
	}
	return nil, false
}

// quoteHits is a row for each of the last n hits of a file, and whether there was one.
func (l *lookRun) quoteHits(path string, hits []lookHit, n int) bool {
	for _, h := range lookTail(hits, n) {
		l.rows.add("%s:%s", l.rel(path), lookCut(h.String(), lookRowCut))
	}
	return len(hits) > 0
}

// lookNames lists a directory. there is false when nothing is at the path.
func lookNames(w base.World, dir string) (names []string, there bool, err error) {
	if names, err = w.FS.ReadDir(dir); err != nil && lookAbsentErr(w, dir, err) {
		return nil, false, nil
	}
	return names, true, err
}

// lookNewer orders files by the time they were last written, then by name.
func lookNewer(aTime time.Time, aName string, bTime time.Time, bName string) bool {
	if !aTime.Equal(bTime) {
		return aTime.After(bTime)
	}
	return strings.Compare(aName, bName) > 0
}
