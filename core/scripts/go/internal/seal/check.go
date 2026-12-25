package seal

import (
	"fmt"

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

// sealedPath places a file under the state directory: the path its rows carry and whether it is under seal.
// A file that cannot be placed (a directory above it that cannot be searched) is a Fault, never "outside
// the sealed set"; a file whose directory is gone is placed by its name and compared as a missing file.
func sealedPath(w base.World, p place, file string) (phys, path string, sealed bool, err error) {
	phys, err = physicalFile(w, file)
	if err != nil {
		return "", "", false, fault(CauseEnvironment, "%s cannot be placed: %v", file, err)
	}
	rel, ok := under(phys, p.phys)
	if !ok {
		return phys, "", false, nil
	}
	return phys, p.name + "/" + rel, Sealed(rel), nil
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
		if out[i], err = checkOne(w, p, rows, f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func checkOne(w base.World, p place, rows []record.ArtifactRow, file string) (FileSeal, error) {
	phys, path, sealed, err := sealedPath(w, p, file)
	if err != nil {
		return FileSeal{}, err
	}
	fs := FileSeal{File: file, Status: StatusUnsealed, Path: path}
	if !sealed {
		return fs, nil
	}
	fs.Row, fs.HasRow = newestFor(rows, path, p.root)
	if fs.HasRow {
		_, fs.Have, _ = hashFile(w, phys)
	}
	fs.Status = compare(fs.Row, fs.HasRow, fs.Have)
	if fs.Status == StatusMismatch {
		fs.Text = mismatchText(fs.Row, fs.Have, path[len(p.name)+1:])
	}
	return fs, nil
}

// NewestRow is the newest seal row for a file under seal, whoever wrote it; ok is false for a file with no
// row, a file outside the sealed set, and a state directory or ledger that does not exist.
func NewestRow(w base.World, state, file string) (row record.ArtifactSeal, ok bool, err error) {
	p, rows, err := open(w, state)
	if err != nil || !p.exists {
		return row, false, err
	}
	_, path, sealed, err := sealedPath(w, p, file)
	if err != nil || !sealed {
		return row, false, err
	}
	row, ok = newestFor(rows, path, p.root)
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
		_, path, sealed, err := sealedPath(w, p, f)
		if err != nil {
			return nil, err
		}
		if sealed {
			out[i].Row, out[i].Has = lastToolFor(rows, path, p.root)
		}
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
