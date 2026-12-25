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

// ToolRow is the last row an agent's or the session's tool left for one file.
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
	phys   string               // the file the system opens, with no link in its directory
	path   string               // the path its rows carry; "" for a file outside the state directory
	own    []record.ArtifactRow // with sealed and placed: the rows that are this file's, in ledger order
	named  []record.ArtifactRow // of those, the rows of this tree under its path, for a file found by name
	sealed bool                 // it is a file of the sealed set
	placed bool                 // where its rows are kept is established; false with sealed: no row can be looked up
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
// by its name and compared as a missing file.
func sealedPath(w base.World, p place, load ledgerRows, file string) (seat, error) {
	phys, err := physicalFile(w, file)
	if err != nil {
		return seat{}, fault(CauseEnvironment, "%s cannot be placed: %v", file, err)
	}
	s := seat{phys: phys}
	at := []string{phys}
	led, err := base.PhysicalPath(w.FS, w.Cwd, phys)
	switch {
	case err == nil:
		if strings.TrimRight(led, "/") != phys {
			at = append(at, strings.TrimRight(led, "/"))
		}
	case notThere(w, phys, err):
	default:
		return seat{}, fault(CauseEnvironment, "%s cannot be followed to the file it opens: %v", file, err)
	}
	var paths []string
	for _, f := range at {
		if rel, ok := under(f, p.phys); ok && Sealed(rel) {
			paths = append(paths, p.name+"/"+rel)
		}
	}
	rows, err := load()
	if err != nil {
		return seat{}, err
	}
	var newest string
	var lost bool
	if s.own, s.named, newest, lost, err = fileRows(w, p, rows, at, paths); err != nil {
		return seat{}, err
	}
	spelled, _ := plainSpelling(absolute(w, file))
	asked, _ := plainSpelling(p.asked)
	reads, spelledUnder := under(spelled, asked)
	switch {
	case len(paths) > 0:
		// With no row of its own and a row under its path whose tree is gone, its rows cannot be told.
		s.path, s.sealed, s.placed = paths[0], true, len(s.own) > 0 || !lost
	case len(s.own) > 0:
		s.path, s.sealed, s.placed = newest, true, true
	case spelledUnder && Sealed(reads):
		s.path, s.sealed, s.placed = p.name+"/"+reads, true, false
	default:
		if rel, ok := under(phys, p.phys); ok {
			s.path, s.placed = p.name+"/"+rel, true
		}
	}
	return s, nil
}

// fileRows is the rows of the ledger that are one file's: the rows of this tree under one of its paths,
// and every sealed row whose own tree and path open the same file, whatever the path and the tree are
// called (the state directory reached through a link, a directory below it that is one, a name that is a
// link). A row is looked up by the file it opens, never by its name alone; named is the rows under the
// file's own paths, in this tree under any name of it, and newest the path the last row carries. lost says
// a row under one of the file's paths names a tree that is not there. A row whose directory does not exist opens
// no file and is passed over; one whose directory cannot be searched is a Fault, since it cannot be told
// whose row it is. Each row path is resolved once for a state directory.
func fileRows(w base.World, p place, rows []record.ArtifactRow, at, paths []string) (own, named []record.ArtifactRow, newest string, lost bool, err error) {
	for _, r := range rows {
		rel, ok := strings.CutPrefix(r.Seal.Path, p.name+"/")
		if !ok || !Sealed(rel) {
			continue
		}
		byPath := false
		for _, path := range paths {
			if r.Seal.Path != path {
				continue
			}
			if thisTree(r, p.root) {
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
				if info, serr := w.FS.Stat(r.Seal.Root); serr == nil && !info.IsDir {
					lost = true
				}
			case notThere(w, r.Seal.Root, err):
				lost = true
			}
		}
		if !byPath {
			root := r.Seal.Root
			if root == "" {
				if !thisTree(r, p.root) {
					continue
				}
				root = p.root
			}
			if !strings.HasPrefix(root, "/") {
				continue
			}
			opens, err := rowOpens(w, p, strings.TrimRight(root, "/")+"/"+r.Seal.Path)
			if err != nil {
				return nil, nil, "", false, err
			}
			same := false
			for _, f := range at {
				same = same || (opens[0] != "" && f == opens[0]) || (opens[1] != "" && f == opens[1])
			}
			if !same {
				continue
			}
		}
		own, newest = append(own, r), r.Seal.Path
		if byPath {
			named = append(named, r)
		}
	}
	return own, named, newest, lost, nil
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
// its last name leads to. Both are "" where the directory does not exist.
func rowOpens(w base.World, p place, full string) ([2]string, error) {
	dir, name := splitPath(full)
	at, seen := p.dirs[dir]
	if !seen {
		d, err := base.PhysicalPath(w.FS, w.Cwd, dir)
		switch {
		case err == nil:
			at = strings.TrimRight(d, "/")
		case notThere(w, dir, err):
		default:
			return [2]string{}, fault(CauseEnvironment, "the directory %s of a ledger row cannot be searched, so the file it seals cannot be told: %v", dir, err)
		}
		p.dirs[dir] = at
	}
	if at == "" {
		return [2]string{}, nil
	}
	key := "\x00" + full
	led, seen := p.dirs[key]
	if !seen {
		d, err := base.PhysicalPath(w.FS, w.Cwd, at+"/"+name)
		switch {
		case err == nil:
			led = strings.TrimRight(d, "/")
		case notThere(w, at+"/"+name, err):
		default:
			return [2]string{}, fault(CauseEnvironment, "the file %s of a ledger row cannot be followed, so the file it seals cannot be told: %v", at+"/"+name, err)
		}
		p.dirs[key] = led
	}
	return [2]string{at + "/" + name, led}, nil
}

// Check compares each file under seal with its newest row in the state directory's ledger. A file outside
// the sealed set is StatusUnsealed and not compared; a file with no row is StatusNone, never StatusMatch;
// a state directory that does not exist, like a ledger that does not, has no rows. The error is a Fault:
// the comparison could not be made, which is neither a pass nor a refusal.
func Check(w base.World, state string, files []string) ([]FileSeal, error) {
	p, err := stateOf(w, state)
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
		if out[i], _, err = checkOne(w, p, loaded(rows), f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkOne is the comparison of one file. placed is false for a file of the sealed set whose rows cannot
// be looked up: its StatusNone says no row was found, never that none exists.
func checkOne(w base.World, p place, load ledgerRows, file string) (fs FileSeal, placed bool, err error) {
	s, err := sealedPath(w, p, load, file)
	if err != nil {
		return FileSeal{}, false, err
	}
	fs = FileSeal{File: file, Status: StatusUnsealed, Path: s.path}
	if !s.sealed {
		return fs, s.placed, nil
	}
	fs.Row, fs.HasRow = newestOf(s.own)
	if fs.HasRow {
		_, fs.Have, _ = hashFile(w, s.phys)
	}
	// The newest row under the file's own path decides before a newer row that only opens the same file:
	// a row found by file can refuse a file, and never clears one its own path's row refuses.
	if row, ok := newestOf(s.named); ok && compare(row, true, fs.Have) == StatusMismatch {
		fs.Row = row
	}
	fs.Status = compare(fs.Row, fs.HasRow, fs.Have)
	if fs.Status == StatusMismatch {
		fs.Text = mismatchText(fs.Row, fs.Have, s.path[len(p.name)+1:])
	}
	return fs, s.placed, nil
}

// NewestRow is the newest seal row for a file under seal, whoever wrote it; ok is false for a file with no
// row, a file outside the sealed set, and a state directory or ledger that does not exist.
func NewestRow(w base.World, state, file string) (row record.ArtifactSeal, ok bool, err error) {
	p, rows, err := open(w, state)
	if err != nil || !p.exists {
		return row, false, err
	}
	s, err := sealedPath(w, p, loaded(rows), file)
	if err != nil {
		return row, false, err
	}
	row, ok = newestOf(s.own)
	return row, ok, nil
}

// LastToolRow is, per file, the last row an agent's or the session's tool left. A program's row is passed
// over, so a mark's row cannot hide a session's edit before it. A caller that refuses a file last written
// by the top-level session reads Row.Actor == ActorSession.
func LastToolRow(w base.World, state string, files []string) ([]ToolRow, error) {
	p, rows, err := open(w, state)
	if err != nil {
		return nil, err
	}
	out := make([]ToolRow, len(files))
	for i, f := range files {
		out[i].File = f
		if !p.exists {
			continue
		}
		s, err := sealedPath(w, p, loaded(rows), f)
		if err != nil {
			return nil, err
		}
		out[i].Row, out[i].Has = lastToolOf(s.own)
	}
	return out, nil
}

// FirstToolTime is the earliest time of a tool row in this tree's ledger: when the recorder first ran here.
// A caller that knows a file was written after that time may refuse it for having no row.
func FirstToolTime(w base.World, state string) (ts string, ok bool, err error) {
	p, rows, err := open(w, state)
	if err != nil || !p.exists {
		return "", false, err
	}
	ts, ok = firstToolTime(rows, p.root)
	return ts, ok, nil
}

// ProgramRow says, per file, whether the newest row the named program left for its path, at any root,
// records the bytes on disk. It does not ask whether the file is in the sealed set: a program's row on its
// own output is that output's attestation. A file that is missing, or not under the state directory, is
// AttestNone.
func ProgramRow(w base.World, state, program string, files []string) ([]Attest, error) {
	p, rows, err := open(w, state)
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
		phys, err := physicalFile(w, f)
		if err != nil {
			return nil, fault(CauseEnvironment, "%s cannot be placed: %v", f, err)
		}
		rel, ok := under(phys, p.phys)
		if !ok {
			continue
		}
		_, have, missing := hashFile(w, phys)
		if missing {
			continue
		}
		if have == "" {
			if info, err := w.FS.Stat(phys); err != nil || info.IsDir {
				continue
			}
		}
		out[i].Row, out[i].HasRow = newest[p.name+"/"+rel]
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
	fmt.Fprintf(w.Stderr, "seal: %v\n", err)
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
	for i, f := range args {
		if f == "" {
			return refused(w, fault(CauseUsage, "an empty file name was given"))
		}
		fs, review, err := checkReview(w, f)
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
		fmt.Fprintf(w.Stdout, "%s\t%s\n", a.File, a.Status)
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
func checkReview(w base.World, file string) (fs FileSeal, review bool, err error) {
	phys, perr := physicalFile(w, file)
	if perr != nil || !looksReview(phys) {
		return fs, false, nil
	}
	loc, err := ReviewLocate(w, file)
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
