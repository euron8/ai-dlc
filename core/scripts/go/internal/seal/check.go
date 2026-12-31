package seal

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// FileSeal is what the comparison says about one file.
type FileSeal struct {
	File   string              // as it was given
	Status string              // StatusUnsealed, StatusNone, StatusMatch or StatusMismatch
	Path   string              // the path its rows carry; "" for a file outside the state directory
	Row    record.ArtifactSeal // the newest row, when HasRow
	HasRow bool
	Have   string // the sha256 on disk when it was compared; "" when the bytes could not be read
	// Text is the sentence for a file that is refused, with the remedy. For a state-directory file it comes
	// with StatusMismatch and does not name the file. For a review shard it comes with every refusal (changed
	// bytes, no row, a last write by the session) and starts with the file.
	Text string
}

// ToolRow is the last row an agent's or the session's tool left for one file. The session's may be a row under
// another path that LastToolRow counts as the file's: Row.Path says which.
type ToolRow struct {
	File string
	Row  record.ArtifactSeal
	Has  bool
}

// Attest is what a program's own rows say about one file.
type Attest struct {
	File   string
	Status string              // AttestAttested, AttestDiffers or AttestNone
	Row    record.ArtifactSeal // the program's newest row for the path, when HasRow
	HasRow bool
}

func init() {
	base.Register(base.Verb{Name: CheckVerb, Usage: "<file>...", Run: runCheck})
}

// ledgerRows reads a state directory's seal rows when they are first needed, once for a call.
type ledgerRows func() ([]record.ArtifactRow, error)

func loaded(rows []record.ArtifactRow) ledgerRows {
	return func() ([]record.ArtifactRow, error) { return rows, nil }
}

// seat is where sealedPath put a file.
type seat struct {
	phys   string  // the file the system opens, with no link in its directory
	path   string  // the path its rows carry; "" for a file outside the state directory
	views  [2]view // it as it was asked for, and as it is stored
	sealed bool    // it is a file of the sealed set
	placed bool    // where its rows are kept is established; false with sealed: no row can be looked up
}

// The two ways the names of one path are read.
const (
	asAsked  = 0 // each name as it was asked for
	asStored = 1 // each name as its directory holds it
)

// led is where a path leads, asAsked and asStored; "" where it leads nowhere.
type led [2]string

// view is one file, its state directory and its rows with every name read in one of the two ways. Each view
// is judged whole and apart from the other, and the stricter answer stands: a row found under one reading
// never clears a file that the other refuses.
type view struct {
	how    int
	dir    string               // the state directory
	root   string               // its root
	at     []string             // the file, and the one it leads to when its own name is a link
	path   string               // the path its rows carry; "" for a file outside the state directory
	own    []record.ArtifactRow // with sealed and placed: the rows that are this file's, in ledger order
	named  []record.ArtifactRow // of those, the rows of this tree under its path, for a file found by name
	text   []record.ArtifactRow // asAsked: of those, the rows whose path and tree read as the file was asked for
	byName []record.ArtifactRow // of those, the rows under the one name the file was asked for: a link has the rows of two names
	near   []record.ArtifactRow // rows of this tree under the file's path but for characters outside ASCII, whose own path opens no other plain file; one that opens this file is in own too
	sealed bool
	placed bool
}

// sealedPath places a file under the state directory: the path its rows carry, whether it is under seal
// and which rows are its own. It is the one answer to "is this a file of the sealed set, and which row is
// it compared with", for the comparison and for the marker admission alike, and it is decided from the
// file the system opens. A name that is itself a link opens the file the link leads to, so the file is
// placed under both: the name as given and the file it leads to.
//   - by name: one of the two stands under the state directory at a sealed path, which is its rows' path;
//   - by file: a sealed row of the ledger names a path that opens the same file, wherever the file stands
//     (a planning or shard directory that is a link, leading out of the state directory or to another
//     place in it; a link that stands for the file);
//   - neither, and the file as spelled reads as a sealed file of this state directory: it is of the sealed
//     set and the row it would be compared with cannot be established (placed is false).
//
// Every answer needs the ledger: a row can make a file one of the sealed set wherever it stands. A ledger
// that cannot be read is the ledger's Fault. A file that cannot be placed (a directory above it that
// cannot be searched) is a Fault, never "outside the sealed set"; a file whose directory is gone is placed
// by its name and compared as a missing file. All of it is asked twice, once for each view; the file is
// sealed when either says so, and placed when no view that says so lacks its rows.
func sealedPath(w base.World, p place, load ledgerRows, file string) (seat, error) {
	phys, name, err := physicalNamed(w, file)
	if err != nil {
		return seat{}, fault(CauseEnvironment, "%s cannot be placed: %v", base.ShownName(file), err)
	}
	s := seat{phys: phys}
	s.views[asAsked] = view{how: asAsked, dir: p.named, root: p.rootAs, at: []string{name}}
	s.views[asStored] = view{how: asStored, dir: p.phys, root: p.root, at: []string{phys}}
	stored, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, name)
	switch {
	case err == nil:
		for how, to := range (led{asAsked: asked, asStored: stored}) {
			if v := &s.views[how]; strings.TrimRight(to, "/") != v.at[0] {
				v.at = append(v.at, strings.TrimRight(to, "/"))
			}
		}
	case notThere(w, name, err):
	default:
		return seat{}, fault(CauseEnvironment, "%s cannot be followed to the file it opens: %v", base.ShownName(file), err)
	}
	rows, err := load()
	if err != nil {
		return seat{}, err
	}
	for how := range s.views {
		if err := s.views[how].place(w, p, rows, file); err != nil {
			return seat{}, err
		}
	}
	s.path, s.placed = s.views[asStored].path, s.views[asStored].placed
	for _, v := range s.views { // the stored view last: its path stands where both have one
		if v.sealed {
			s.placed = v.placed && (s.placed || !s.sealed)
			s.path, s.sealed = v.path, true
			if odd := oddPath(v.path); odd != "" {
				return seat{}, oddName(v.path, odd)
			}
		}
	}
	return s, nil
}

// place finds the file's path and its rows in one view.
func (v *view) place(w base.World, p place, rows []record.ArtifactRow, file string) error {
	var paths []string
	for _, f := range v.at {
		if rel, ok := under(f, v.dir); ok && Sealed(rel) {
			paths = append(paths, p.name+"/"+rel)
		}
	}
	name := ""
	if rel, ok := under(v.at[0], v.dir); ok {
		name = p.name + "/" + rel
	}
	newest, lost, err := v.fileRows(w, p, rows, paths, name)
	if err != nil {
		return err
	}
	spelled, _ := plainSpelling(absolute(w, file))
	asked, _ := plainSpelling(p.asked)
	reads, spelledUnder := under(spelled, asked)
	switch {
	case len(paths) > 0:
		// With no row of its own and a row under its path whose tree is gone, its rows cannot be told.
		v.path, v.sealed, v.placed = paths[0], true, len(v.own) > 0 || !lost
	case len(v.own) > 0:
		v.path, v.sealed, v.placed = newest, true, true
	case spelledUnder && Sealed(reads):
		v.path, v.sealed, v.placed = p.name+"/"+reads, true, false
	default:
		if rel, ok := under(v.at[0], v.dir); ok {
			v.path, v.placed = p.name+"/"+rel, true
		}
	}
	return nil
}

// fileRows finds the rows of the ledger that are the view's file's: the rows of this tree under one of its paths,
// and every sealed row whose own tree and path open the same file, whatever the path and the tree are
// called (the state directory reached through a link, a directory below it that is one, a name that is a
// link). A row is looked up by the file it opens, never by its name alone; named is the rows under the
// file's own paths, in this tree under any name of it, byName those under name, the path the file was asked
// for by, whose tree reads as it was asked for too (the rows the shell seal picks its one row from, so no row
// it passes over can hide that one, but for a ".." after a link, which the shell drops as text), and newest the
// path the last row carries. lost says
// a row under one of the file's paths names a tree that is not there. A row whose directory does not exist opens
// no file and is passed over; one whose directory cannot be searched is a Fault, since it cannot be told
// whose row it is. Each row path is resolved once for a state directory.
func (v *view) fileRows(w base.World, p place, rows []record.ArtifactRow, paths []string, name string) (newest string, lost bool, err error) {
	for _, r := range rows {
		near := false
		for _, path := range paths {
			near = near || nearlySame(r.Seal.Path, path)
		}
		// A character outside ASCII before the path or after it leaves a path outside the sealed set.
		rel, ok := strings.CutPrefix(r.Seal.Path, p.name+"/")
		sealed := ok && Sealed(rel)
		if !sealed && !near {
			continue
		}
		byPath := false
		for _, path := range paths {
			if r.Seal.Path != path {
				continue
			}
			if thisTree(r, v.root) {
				byPath = true
				continue
			}
			if !strings.HasPrefix(r.Seal.Root, "/") {
				lost = true // a tree that is no absolute path cannot be found
				continue
			}
			// The row names another tree by its text: the same tree under another name is this tree, and
			// a tree that is not there cannot be told from this one moved.
			switch same, err := w.FS.SameFile(r.Seal.Root, p.root); {
			case err == nil && same:
				byPath = true
			case err == nil:
				// Another tree, when a directory is there; a file there is no tree.
				dir, derr := isDir(w, r.Seal.Root)
				if derr != nil {
					return "", false, fault(CauseEnvironment, "the tree %s of a ledger row cannot be looked at: %v", base.ShownName(r.Seal.Root), derr)
				}
				lost = lost || !dir
			case notThere(w, r.Seal.Root, err):
				lost = true
			default:
				return "", false, fault(CauseEnvironment, "the tree %s of a ledger row cannot be told from this one: %v", base.ShownName(r.Seal.Root), err)
			}
		}
		if !byPath {
			root := r.Seal.Root
			if root == "" {
				root = v.root
			}
			if !strings.HasPrefix(root, "/") {
				continue
			}
			opens, err := rowOpens(w, p, strings.TrimRight(root, "/")+"/"+r.Seal.Path)
			if err != nil {
				return "", false, err
			}
			same := false
			for _, f := range v.at {
				same = same || (opens[0][v.how] != "" && f == opens[0][v.how]) || (opens[1][v.how] != "" && f == opens[1][v.how])
			}
			if near && thisTree(r, v.root) {
				none := same || opens[1][v.how] == "" // it leads to this file, or to none
				if !none {
					// A second name of this file's bytes (a hard link) is no other file. Then the look: a last name
					// that is not there resolves too.
					one, err := w.FS.SameFile(v.at[0], opens[1][v.how])
					if err == nil || base.NothingThere(err) {
						var info base.Info
						info, err = w.FS.Stat(opens[1][v.how])
						none = one || !info.IsRegular // no look, no plain file
					}
					if err != nil && !base.NothingThere(err) {
						return "", false, fault(CauseEnvironment, "the file of a ledger row at %s cannot be looked at: %v", base.ShownName(opens[1][v.how]), err)
					}
				}
				if none {
					v.near = append(v.near, r)
				}
			}
			if !same || !sealed {
				continue
			}
		}
		v.own, newest = append(v.own, r), r.Seal.Path
		if byPath {
			if near && thisTree(r, v.root) { // a link has two paths: under one of them, near the other
				v.near = append(v.near, r)
			}
			v.named = append(v.named, r)
			if v.how == asAsked && thisTree(r, v.root) {
				v.text = append(v.text, r)
				if r.Seal.Path == name {
					v.byName = append(v.byName, r)
				}
			}
		}
	}
	return newest, lost, nil
}

// notThere says an error means the path names nothing: it does not exist, or a name on the way to it is
// a file and no directory. A path that is itself there names something, whatever the error.
func notThere(w base.World, path string, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	for at := strings.TrimRight(path, "/"); at != "" && at != "/" && at != "."; at, _ = splitPath(at) {
		if info, err := w.FS.Stat(at); err == nil {
			return at != strings.TrimRight(path, "/") && !info.IsDir
		}
	}
	return false
}

// rowOpens is the file a row's tree and path open: with no link in its directory, and the file a link in
// its last name leads to, each in both readings. Both are "" where the directory does not exist.
func rowOpens(w base.World, p place, full string) (opens [2]led, err error) {
	dir, name := splitPath(full)
	at, seen := p.dirs[dir]
	if !seen {
		stored, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, dir)
		switch {
		case err == nil:
			at = led{asAsked: strings.TrimRight(asked, "/"), asStored: strings.TrimRight(stored, "/")}
		case notThere(w, dir, err):
		default:
			return opens, fault(CauseEnvironment, "the directory %s of a ledger row cannot be searched, so the file it seals cannot be told: %v", base.ShownName(dir), err)
		}
		p.dirs[dir] = at
	}
	if at[asStored] == "" {
		return opens, nil
	}
	key := "\x00" + full
	to, seen := p.dirs[key]
	if !seen {
		file := at[asAsked] + "/" + name
		stored, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, file)
		switch {
		case err == nil:
			to = led{asAsked: strings.TrimRight(asked, "/"), asStored: strings.TrimRight(stored, "/")}
		case notThere(w, file, err):
		default:
			return opens, fault(CauseEnvironment, "the file %s of a ledger row cannot be followed, so the file it seals cannot be told: %v", base.ShownName(file), err)
		}
		p.dirs[key] = to
	}
	return [2]led{{at[asAsked] + "/" + name, at[asStored] + "/" + name}, to}, nil
}

// Check compares each file under seal with its newest row in the state directory's ledger. A file outside
// the sealed set is StatusUnsealed and not compared; a file with no row is StatusNone, never StatusMatch;
// a state directory that does not exist, like a ledger that does not, has no rows. The error is a Fault:
// the comparison could not be made, which is neither a pass nor a refusal.
func Check(w base.World, state string, files []string) ([]FileSeal, error) {
	p, err := stateOf(kept(w), state)
	if err != nil {
		return nil, err
	}
	out := make([]FileSeal, len(files))
	if !p.exists {
		for i, f := range files {
			out[i] = FileSeal{File: f, Status: StatusNone}
		}
		return out, nil
	}
	rows, err := ledger(p)
	if err != nil {
		return nil, err
	}
	for i, f := range files {
		if out[i], _, err = checkOne(kept(w), p, loaded(rows), f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkOne is the comparison of one file, and where the file was put. A file of the sealed set that is not
// placed has rows that cannot be looked up: its StatusNone says no row was found, never that none exists.
func checkOne(w base.World, p place, load ledgerRows, file string) (fs FileSeal, s seat, err error) {
	s, err = sealedPath(w, p, load, file)
	if err != nil {
		return FileSeal{}, seat{}, err
	}
	fs = FileSeal{File: file, Status: StatusUnsealed, Path: s.path}
	if !s.sealed {
		return fs, s, nil
	}
	near := false
	if fs.Row, fs.HasRow, near, fs.Have, err = decidingRow(w, s); err != nil {
		return FileSeal{}, seat{}, err
	}
	fs.Status = compare(fs.Row, fs.HasRow, fs.Have)
	switch {
	case fs.Status != StatusMismatch:
	case near:
		fs.Text = nearText(fs.Row, fs.Have)
	default:
		fs.Text = mismatchText(record.EngineDir(w), fs.Row, fs.Have, s.path[len(p.name)+1:], s.path)
	}
	return fs, s, nil
}

// decidingRow is the row one file is compared with, and the hash on disk; ok is false for a file with no row.
// A row found only by the file's stored names can refuse the file and never answers for it: with no row as it
// was asked for, a file has none that fits. In each view the newest row under
// the file's own path decides before a newer row that only opens the same file, and the newest one whose path
// and tree read as the file was asked for before a newer one that names the tree otherwise: a row found by file can
// refuse a file, and never clears one that either of them refuses. For a file asked for by a link's name, the
// newest row under that name that names the tree as it was asked for is judged as well: a later one under the name
// it leads to, or under the tree's other name, does not take its place.
// Of the two views' rows, one that refuses
// the file decides, the one as it was asked for first. After them comes the newest row of each path that is near
// the file's (view.near), which near says: it can refuse the file too, and never answers for it. The error is a
// file whose bytes could not be read, which is neither a match nor a change.
func decidingRow(w base.World, s seat) (row record.ArtifactSeal, ok, near bool, have string, err error) {
	read := false
	for _, v := range s.views {
		if len(v.own) == 0 && len(v.near) == 0 {
			continue
		}
		if !read {
			if _, have, _, err = hashFile(w, s.phys); err != nil {
				return row, false, false, "", err
			}
			read = true
		}
		for _, rows := range [][]record.ArtifactRow{v.text, v.byName, v.named, v.own} {
			if n, has := newestOf(rows); has && compare(n, true, have) == StatusMismatch {
				return n, true, false, have, nil
			}
		}
		if r, has := newestOf(v.own); has && v.how == asAsked {
			row, ok = r, true
		}
	}
	for _, v := range s.views {
		for _, rows := range eachPath(v.near) {
			if n, has := newestOf(rows); has && compare(n, true, have) == StatusMismatch {
				return n, true, true, have, nil
			}
		}
	}
	if !ok {
		return row, false, false, "", nil
	}
	return row, true, false, have, nil
}

// NewestRow is the row a file under seal is compared with, whoever wrote it: its newest, or an older one that
// refuses the file as Check says. ok is false for a file with no row, a file outside the sealed set, and a
// state directory or ledger that does not exist.
func NewestRow(w base.World, state, file string) (row record.ArtifactSeal, ok bool, err error) {
	w.FS = base.NamesKept(w.FS)
	p, rows, err := open(w, state)
	if err != nil || !p.exists {
		return row, false, err
	}
	s, err := sealedPath(w, p, loaded(rows), file)
	if err != nil {
		return row, false, err
	}
	row, ok, _, _, err = decidingRow(w, s)
	return row, ok, err
}

// LastToolRow is, per file, the last row an agent's or the session's tool left. A program's row is passed
// over, so a mark's row cannot hide a session's edit before it. A caller that refuses a file last written
// by the top-level session reads Row.Actor == ActorSession, so the session's row is given where it is the last
// one in either view, the last whose path and tree read as the file was asked for, the last under the one name it
// was asked for by, or the last under a path near the file's (view.near). Any other row is given only as the file was asked for.
func LastToolRow(w base.World, state string, files []string) ([]ToolRow, error) {
	p, rows, err := open(kept(w), state)
	if err != nil {
		return nil, err
	}
	out := make([]ToolRow, len(files))
	for i, f := range files {
		out[i].File = f
		if !p.exists {
			continue
		}
		s, err := sealedPath(kept(w), p, loaded(rows), f)
		if err != nil {
			return nil, err
		}
		for _, v := range s.views {
			for _, rows := range [][]record.ArtifactRow{v.own, v.text, v.byName} {
				if row, ok := lastToolOf(rows); ok && (v.how == asAsked && !out[i].Has || row.Actor == ActorSession) {
					out[i].Row, out[i].Has = row, true
				}
			}
			for _, rows := range eachPath(v.near) {
				if row, ok := lastToolOf(rows); ok && row.Actor == ActorSession {
					out[i].Row, out[i].Has = row, true
				}
			}
		}
	}
	return out, nil
}

// FirstToolTime is the earliest time of a tool row in this tree's ledger: when the recorder first ran here.
// A caller that knows a file was written after that time may refuse it for having no row.
func FirstToolTime(w base.World, state string) (ts string, ok bool, err error) {
	w.FS = base.NamesKept(w.FS)
	p, rows, err := open(w, state)
	if err != nil || !p.exists {
		return "", false, err
	}
	if rows, err = ownRoots(w, p, rows); err != nil {
		return "", false, err
	}
	ts, ok = firstToolTime(rows, p.root)
	return ts, ok, nil
}

// ownRoots gives the rows with the root of each one that names this tree by another name set to this tree's
// root: which tree a root names is the file system's to say. A tree that is not there is another one.
func ownRoots(w base.World, p place, rows []record.ArtifactRow) ([]record.ArtifactRow, error) {
	own := map[string]bool{}
	out := append([]record.ArtifactRow(nil), rows...)
	for i, r := range out {
		root := r.Seal.Root
		if root == p.root || !strings.HasPrefix(root, "/") {
			continue
		}
		same, asked := own[root]
		if !asked {
			var err error
			if same, err = w.FS.SameFile(root, p.root); err != nil && !notThere(w, root, err) {
				return nil, fault(CauseEnvironment, "the tree %s of a ledger row cannot be told from this one: %v", base.ShownName(root), err)
			}
			own[root] = same
		}
		if same {
			out[i].Seal.Root = p.root
		}
	}
	return out, nil
}

// ProgramRow says, per file, whether the newest row the named program left for its path, at any root,
// records the bytes on disk. It does not ask whether the file is in the sealed set: a program's row on its
// own output is that output's attestation. A file that is missing, or not under the state directory, is
// AttestNone; both are read by the names they were asked for, as an attestation lets the file through. A file
// that is there and cannot be read is a Fault, never AttestNone.
func ProgramRow(w base.World, state, program string, files []string) ([]Attest, error) {
	p, rows, err := open(kept(w), state)
	if err != nil {
		return nil, err
	}
	newest := programNewest(rows, program)
	out := make([]Attest, len(files))
	for i, f := range files {
		out[i] = Attest{File: f, Status: AttestNone}
		if !p.exists {
			continue
		}
		phys, named, err := physicalNamed(kept(w), f)
		if err != nil {
			return nil, fault(CauseEnvironment, "%s cannot be placed: %v", base.ShownName(f), err)
		}
		rel, ok := under(named, p.named)
		if !ok {
			continue
		}
		if odd := oddPath(rel); odd != "" {
			return nil, oddName(rel, odd)
		}
		_, have, _, err := hashFile(w, phys)
		if err != nil {
			return nil, err
		}
		if have == "" { // no file there, or a directory
			continue
		}
		out[i].Row, out[i].HasRow = newest[p.name+"/"+rel]
		if stored, ok := under(phys, p.phys); ok && out[i].HasRow {
			// A newer row of the program's under the stored path takes back what the older one attests.
			last := programLast(rows, program, p.name+"/"+rel, p.name+"/"+stored)
			if attest(last, true, have) != AttestAttested {
				out[i].Row = last
			}
		}
		out[i].Status = attest(out[i].Row, out[i].HasRow, have)
	}
	return out, nil
}

// open is a state directory and its seal rows; no rows when the directory does not exist.
func open(w base.World, state string) (place, []record.ArtifactRow, error) {
	p, err := stateOf(w, state)
	if err != nil || !p.exists {
		return p, nil, err
	}
	rows, err := ledger(p)
	return p, rows, err
}

func refused(w base.World, err error) base.Result {
	fmt.Fprintf(w.Stderr, "seal: %s\n", base.ShownName(err.Error()))
	return base.Result{Exit: 2, Values: map[string]string{"cause": CauseOf(err)}}
}

// runCheck is `seal check <file>...`: one line per file on Stdout, `<file><TAB><status>`, and one finding
// per file that is refused: a file whose bytes differ from its newest row, and a review shard with no row
// or one the session wrote last. Values["row"] is the worst status over the files that are under seal.
func runCheck(w base.World, args []string) base.Result {
	if len(args) == 0 {
		res := base.Usage(w, CheckVerb)
		res.Values = map[string]string{"cause": CauseUsage}
		return res
	}
	state := record.OutputDir(w)
	answers := make([]FileSeal, len(args))
	var inState []int
	var stateFiles []string
	var asked ReviewAsked
	for i, f := range args {
		if f == "" {
			return refused(w, fault(CauseUsage, "an empty file name was given"))
		}
		fs, review, err := checkReview(w, f, &asked)
		if err != nil {
			return refused(w, err)
		}
		if review {
			answers[i] = fs
			continue
		}
		inState = append(inState, i)
		stateFiles = append(stateFiles, f)
	}
	if len(stateFiles) > 0 {
		got, err := Check(w, state, stateFiles)
		if err != nil {
			return refused(w, err)
		}
		for j, i := range inState {
			answers[i] = got[j]
		}
	}
	res := base.Result{Values: map[string]string{}}
	var statuses []string
	for _, a := range answers {
		fmt.Fprintf(w.Stdout, "%s\t%s\n", base.ShownName(a.File), a.Status)
		statuses = append(statuses, a.Status)
		if a.Text != "" {
			res.Findings = append(res.Findings, base.Finding{Rule: "seal", Path: a.File, Text: a.Text})
			res.Exit = 1
		}
	}
	if row := worst(statuses); row != "" {
		res.Values["row"] = row
	}
	return res
}

// checkReview answers for a file that is a review shard, compared the review way and never as legacy.
// review is false for any other file, which the state directory's comparison then answers.
func checkReview(w base.World, file string, asked *ReviewAsked) (fs FileSeal, review bool, err error) {
	phys, named, perr := physicalNamed(w, file)
	if perr != nil && !base.NothingThere(perr) {
		return fs, false, fault(CauseEnvironment, "%s cannot be placed: %v", base.ShownName(file), perr)
	}
	if perr != nil || !looksReview(phys) && !looksReview(named) {
		return fs, false, nil
	}
	loc, _, err := reviewLocate(kept(w), file, asked)
	if err != nil {
		return fs, false, err
	}
	if !SealedReview(loc.Rel) {
		return fs, false, nil
	}
	ans, err := reviewAt(w, file, loc, false)
	if err != nil {
		return fs, false, err
	}
	if loc.storedOnly && ans.Status == ReviewSound {
		return fs, false, nil
	}
	fs = FileSeal{File: file, Path: loc.Rel, Row: ans.Row, HasRow: ans.HasRow, Have: ans.Have}
	switch {
	case ans.Status == ReviewSound:
		fs.Status = StatusMatch
	case !ans.HasRow:
		fs.Status, fs.Text = StatusNone, ans.Text
	default:
		fs.Status, fs.Text = StatusMismatch, ans.Text
	}
	return fs, true, nil
}
