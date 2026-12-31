package seal

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Fault is why a question could not be answered. It is never a refusal and never a pass: a caller that gets
// one stops, and re-dispatching a writer does not repair it.
type Fault struct {
	Cause string // CauseUsage, CauseEnvironment or CauseLedger
	Text  string
}

func (f *Fault) Error() string { return f.Text }

func fault(cause, format string, a ...any) *Fault {
	return &Fault{Cause: cause, Text: fmt.Sprintf(format, a...)}
}

// CauseOf is the cause an error carries; CauseEnvironment for an error that is no Fault.
func CauseOf(err error) string {
	var f *Fault
	if errors.As(err, &f) {
		return f.Cause
	}
	return CauseEnvironment
}

// place is a state directory as the reads and the appends see it.
type place struct {
	exists bool
	phys   string         // the directory with no link in it, each name as its directory holds it
	named  string         // the same directory with each name as it was asked for
	name   string         // its last name as spelled: what a row's path starts with
	root   string         // the physical form of its spelled parent: a row's root
	rootAs string         // the same root with each name as it was asked for
	world  base.World     // the caller's, with Root set so that record finds this directory's ledger
	asked  string         // the directory as it was named, made absolute: what a file spelled under it starts with
	dirs   map[string]led // a row's directory, or file, and where it leads; read once each
}

// absolute is a path as World.FS is given it: taken against the working directory and nothing else, so the
// system resolves it and a ".." after a link climbs from where the link leads. The comparison judges the
// file a caller's own read of the same name opens.
func absolute(w base.World, p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	return w.Cwd + "/" + p
}

// splitPath cuts a path into its directory and its last name, as dirname and basename do.
func splitPath(p string) (dir, name string) {
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/", ""
	}
	i := strings.LastIndex(p, "/")
	switch {
	case i < 0:
		return ".", p
	case i == 0:
		return "/", p[1:]
	}
	return p[:i], p[i+1:]
}

// kept is w for the judgement of one file in one state directory, or for finding that directory: what a directory lists is
// asked of it once (base.NamesKept). The next file, and the next state directory, takes a new one: a file placed by an older
// answer than the rows it is compared with is found under neither name when another program renames its directory between.
func kept(w base.World) base.World {
	w.FS = base.NamesKept(w.FS)
	return w
}

// stateOf reads where a state directory is. The ledger is found through record, which looks under a
// root for record.OutputName: a directory of any other name is refused, never read as holding no rows.
func stateOf(w base.World, state string) (place, error) {
	if state == "" {
		return place{}, fault(CauseUsage, "no state directory was named")
	}
	abs := absolute(w, state)
	parent, name := splitPath(abs)
	if name == "." || name == ".." { // named by a step out of a directory: the directory the system resolves
		_, at, err := base.PhysicalPathAsked(w.FS, w.Cwd, abs) // its last name is judged below as it was asked for
		if err != nil {
			return place{}, fault(CauseEnvironment, "the state directory %s does not resolve: %v", base.ShownName(state), err)
		}
		abs = at
		parent, name = splitPath(abs)
	}
	if name != record.OutputName {
		return place{}, fault(CauseUsage, "the state directory %s is not named %s, so its write ledger cannot be found", base.ShownName(state), record.OutputName)
	}
	p := place{name: name, world: w, asked: abs, dirs: map[string]led{}}
	info, err := w.FS.Stat(abs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return place{}, fault(CauseEnvironment, "the state directory %s cannot be read: %v", base.ShownName(state), err)
	case !info.IsDir:
		return place{}, fault(CauseEnvironment, "the state directory %s is not a directory", base.ShownName(state))
	default:
		p.exists = true
	}
	root, rootNamed, err := base.PhysicalPathAsked(w.FS, w.Cwd, parent)
	if err != nil {
		return place{}, fault(CauseEnvironment, "the directory holding %s does not resolve: %v", base.ShownName(state), err)
	}
	p.root, p.rootAs = root, rootNamed
	p.world.Root = root
	p.phys, p.named = strings.TrimRight(root, "/")+"/"+name, strings.TrimRight(rootNamed, "/")+"/"+name
	if p.exists {
		if p.phys, p.named, err = base.PhysicalPathAsked(w.FS, w.Cwd, abs); err != nil {
			return place{}, fault(CauseEnvironment, "the state directory %s does not resolve: %v", base.ShownName(state), err)
		}
	}
	return p, nil
}

// ledger reads the seal rows of a state directory's write ledger. No ledger is no rows. A ledger that
// cannot be read, or that holds a line that is not a row, is a Fault: it is never read as "nothing recorded". So
// is one with a seal row that cannot be read (rowFault).
func ledger(p place) ([]record.ArtifactRow, error) {
	got := record.ArtifactWrites(p.world)
	path := record.ArtifactLedgerPath(p.world)
	switch got.Answer {
	case record.ArtifactAbsent:
		return nil, nil
	case record.ArtifactOK:
		rows := sealRows(got.Rows)
		for _, r := range rows {
			if why := rowFault(r); why != "" {
				return nil, fault(CauseLedger, "line %d of the write ledger %s is a seal row that %s; take the line out, then write or mark its file again", r.Line, base.ShownName(path), why)
			}
		}
		return rows, nil
	case record.ArtifactUnparseable:
		return nil, fault(CauseLedger, "the write ledger %s holds %d line(s) that are not a JSON object, so its rows cannot be trusted", base.ShownName(path), got.Skipped)
	}
	return nil, fault(CauseLedger, "the write ledger %s cannot be read: %v", base.ShownName(path), got.Err)
}

// physicalFile is a file's path with no link in its directory; the last name is not followed, so a file
// that is itself a link is read through it, as the recorder hashed it. Directories that do not exist are
// kept as named under the deepest one that does, so a recorded file whose directory was removed is still
// placed, and compared as a file that is gone. Any other failure (a directory that cannot be searched, a
// link loop, a file where a directory is named) is an error: the file could not be placed. So is a ".."
// among the directories after one that does not exist: the system climbs out of no such directory, and a
// path kept as named with a ".." in it would be judged under a directory it is not in.
func physicalFile(w base.World, file string) (string, error) {
	phys, _, err := physicalNamed(w, file)
	return phys, err
}

// physicalNamed is physicalFile, and gives beside it the same path with each name as it was asked for. A
// comparison that lets a file through when two paths are equal reads named; one that refuses reads phys.
func physicalNamed(w base.World, file string) (phys, named string, err error) {
	dir, rest := splitPath(absolute(w, file))
	for {
		d, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, dir)
		if err == nil {
			at, named := strings.TrimRight(d, "/")+"/"+rest, strings.TrimRight(asked, "/")+"/"+rest
			if rest != "" && rest != "." && rest != ".." && !strings.Contains(rest, "/") {
				// Its directory exists: the last name is base's to give, as it gives every other one.
				if at, err = base.PhysicalFile(w.FS, w.Cwd, at); err != nil {
					return "", "", err
				}
			}
			return at, named, nil
		}
		if !errors.Is(err, fs.ErrNotExist) || dir == "/" || dir == "." {
			return "", "", err
		}
		var name string
		dir, name = splitPath(dir)
		if name == ".." {
			return "", "", fmt.Errorf("%q after a directory that does not exist: %w", name, err)
		}
		if name != "." { // a "." names the directory it stands in, there or not
			rest = name + "/" + rest
		}
	}
}

// under gives a physical file's path below a physical directory.
func under(phys, dir string) (rel string, ok bool) {
	rel, ok = strings.CutPrefix(phys, strings.TrimRight(dir, "/")+"/")
	return rel, ok && rel != ""
}

// hashFile reads a file once. have is "" for a file that is not there, which missing says, and for a directory.
// Any other file that cannot be read is a Fault, never a file whose bytes have changed.
func hashFile(w base.World, path string) (data []byte, have string, missing bool, err error) {
	data, err = w.FS.ReadFile(path)
	if err == nil {
		return data, Sha(data), false, nil
	}
	if base.NothingThere(err) {
		return nil, "", true, nil
	}
	if dir, derr := isDir(w, path); derr == nil && dir {
		return nil, "", false, nil
	}
	return nil, "", false, fault(CauseEnvironment, "%s cannot be read: %v", base.ShownName(path), err)
}
