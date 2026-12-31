package seal

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// AdmitMarker says, per file, whether its closing completion marker may be consumed. A file outside the
// sealed set, or one whose last line is no marker, is admitted. A marker with sha= is admitted when that
// is the hash of the body above it and the row the comparison compares the file with matches, or when no
// row exists in the place that file's rows are kept; where that row cannot be established it is refused.
// A bare marker (no sha=) is a line any writer can append: it is admitted only while its seat's role file
// is still in the legacy state, and a role file that is not there refuses. A marker that cannot be read as
// one text (readMarker) is refused. Whether a file is
// of the sealed set is the comparison's answer about the file the system opens (sealedPath), and a file
// whose path reads as a sealed one is of the set as well; the admission has no answer of its own.
// The error is a Fault: no file was named (a caller that meant to pass some must not read "all admitted"),
// or something could not be read, looked at or compared, which admits nothing.
func AdmitMarker(w base.World, files []string) ([]Admission, error) {
	var out []Admission
	opened := books{}
	for _, f := range files {
		if f == "" {
			continue
		}
		a, err := admitOne(w, opened, f)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		return nil, fault(CauseUsage, "no file was named, so no marker was admitted")
	}
	return out, nil
}

func admitOne(w base.World, b books, file string) (Admission, error) {
	admitted := Admission{File: file, Admitted: true}
	noDir := Admission{File: file, Text: base.ShownName(file) + ": its directory does not exist, so no marker on it can be admitted"}
	// A spelling with a ".." in it is read as text only where the system opens the same file for it;
	// where a link before the ".." makes the two differ, the text names one file and the bytes come from
	// another, and nothing sealed is admitted so: not a path that reads as sealed, and not a file the
	// comparison says is of the sealed set.
	logical, climbs := plainSpelling(absolute(w, file))
	if climbs {
		phys, opened, err := physicalNamed(w, file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Admission{}, fault(CauseEnvironment, "%s cannot be placed, so its marker cannot be judged: %v", base.ShownName(file), err)
		}
		if err != nil {
			return noDir, nil
		}
		_, named, nerr := physicalNamed(w, logical)
		if nerr != nil && !base.NothingThere(nerr) {
			return Admission{}, fault(CauseEnvironment, "%s cannot be placed as its path reads, so its marker cannot be judged: %v", base.ShownName(file), nerr)
		}
		if nerr != nil || named != opened {
			sealed := readsSealed(logical) || readsSealed(opened) || readsSealed(phys)
			if !sealed {
				// The file the system opens is asked, as it was named: the text names another.
				j, err := b.judge(w, file, file)
				if err != nil {
					return Admission{}, fault(CauseOf(err), "%s: the content-seal comparison could not run, so no marker on it is admitted: %v", base.ShownName(file), err)
				}
				sealed = j.sealed()
			}
			if sealed {
				return Admission{File: file, Text: base.ShownName(file) + ": its \"..\" follows a link, so the path names one file and the system opens another; no marker on it can be admitted. Name the file without the \"..\"."}, nil
			}
			// Neither is of the sealed set: judged below as any file outside it, by the path as it reads.
		}
	}
	// The directory is entered as the path reads and as it was given: a name after a file holds no file to
	// judge, and a directory that cannot be looked at leaves open whether there is one.
	given, _ := splitPath(absolute(w, file))
	read, _ := splitPath(logical)
	for _, at := range []string{read, given + "/."} {
		dir, err := isDir(w, at)
		if err != nil {
			return Admission{}, fault(CauseEnvironment, "the directory of %s cannot be looked at, so no marker on it can be judged: %v", base.ShownName(file), err)
		}
		if !dir {
			return noDir, nil
		}
	}
	data, rerr := w.FS.ReadFile(logical)
	if errors.Is(rerr, fs.ErrNotExist) {
		return admitted, nil // no file, no marker: the caller's own read reports it
	}
	var m marker
	garbled := false
	if rerr == nil {
		if m, garbled = readMarker(data); m.Kind == "" {
			return admitted, nil
		}
	}
	// Whether the file is of the sealed set, and which row it is compared with, is the comparison's own
	// answer about the file the system opens: there is no second one here.
	j, err := b.judge(w, logical, file)
	if err != nil {
		return Admission{}, fault(CauseOf(err), "%s: the content-seal comparison for its %s: marker could not run, so it is not admitted: %v", base.ShownName(file), orWord(m.Kind, "closing"), err)
	}
	if !j.sealed() {
		return admitted, nil
	}
	if rerr != nil {
		return Admission{}, fault(CauseEnvironment, "%s cannot be read, so its marker cannot be judged: %v", base.ShownName(file), rerr)
	}
	if garbled {
		return Admission{File: file, Text: garbledText(record.EngineDir(w), file, m)}, nil
	}
	if m.HasSha {
		return admitSealed(w, file, j, data, m)
	}
	root, _ := splitPath(j.roleState())
	if seatNamesRole(m.Seat) {
		for _, c := range roleFiles(root, m.Seat) {
			info, err := w.FS.Stat(c)
			if err != nil && base.NothingThere(err) || err == nil && info.IsDir {
				continue
			}
			var role []byte
			if err == nil {
				role, err = w.FS.ReadFile(c)
			}
			if err != nil {
				return Admission{}, fault(CauseEnvironment, "the role file %s cannot be read, so the bare %s: marker of %s cannot be judged: %v", base.ShownName(c), m.Kind, base.ShownName(file), err)
			}
			if windowClosed(m.Kind, string(role)) {
				return Admission{File: file, Text: closedText(record.EngineDir(w), file, m, c)}, nil
			}
			return admitted, nil
		}
	}
	return Admission{File: file, Text: noRoleText(record.EngineDir(w), file, m, root)}, nil
}

// judged is what the comparison says about a file whose marker is asked about, over every state directory
// that could keep its rows.
type judged struct {
	spelled  string // the state directory the path is spelled under, when it reads as a sealed file there
	named    bool   // that directory carries the name the ledger is found by
	state    string // the first state directory that says the file, as it was asked for, is of the sealed set
	status   string // the worst answer: StatusMismatch, StatusMatch, StatusNone; StatusUnsealed when none says sealed
	text     string // with StatusMismatch: the comparison's sentence
	unplaced bool   // a state directory says the file is of its sealed set and cannot look its rows up
}

// sealed says whether the file is of the sealed set: by the file the system opens, or by its spelling.
func (j judged) sealed() bool { return j.status != StatusUnsealed || j.spelled != "" }

// roleState is the state directory beside whose parent a seat's role file is looked for.
func (j judged) roleState() string {
	if j.spelled != "" {
		return j.spelled
	}
	return j.state
}

// books is the state directories one admission call has opened, by the spelling each is asked under; a
// ledger is read at most once for a spelling.
type books map[string]*book

type book struct {
	p    place
	err  error
	rows []record.ArtifactRow
	rerr error
	read bool
}

func (b books) open(w base.World, state string) *book {
	if k, ok := b[state]; ok {
		return k
	}
	k := &book{}
	k.p, k.err = stateOf(w, state)
	b[state] = k
	return k
}

func (k *book) load() ([]record.ArtifactRow, error) {
	if !k.read {
		k.rows, k.rerr = ledger(k.p)
		k.read = true
	}
	return k.rows, k.rerr
}

// judge asks the comparison about one file, in every state directory that could keep its rows: every
// directory of the ledger's name the path is spelled under, each asked as it is spelled, the
// session's own, and every directory of the ledger's name that the path as given names or passes through
// while its links are followed. The path is asked again as it reads with each link on the way replaced
// by the link's target, under every such directory that reading is spelled under: a file is of the sealed
// set where any reading of its path says so. One that says "changed" decides. Otherwise one that counts the file as
// sealed and cannot look its rows up refuses, and "matches" and "no row" are answers only where there is
// none. A state directory that does not exist compares nothing.
func (b books) judge(w base.World, logical, given string) (judged, error) {
	j := judged{status: StatusUnsealed}
	if state, rel, ok := markerState(logical); ok && Sealed(rel) {
		_, name := splitPath(state)
		j.spelled, j.named = state, name == record.OutputName
	}
	crossed, readings, err := statesCrossed(kept(w), given)
	if err != nil {
		return j, fault(CauseEnvironment, "%s cannot be followed to the file it opens: %v", base.ShownName(given), err)
	}
	states := append(append(statesSpelled(logical), record.OutputDir(w)), crossed...)
	seen := map[string]bool{}
	rank := map[string]int{StatusUnsealed: 0, StatusNone: 1, StatusMatch: 2, StatusMismatch: 3}
	stored := "" // the first one that says so by the file's stored names alone
	ask := func(state, file string) error {
		w := kept(w)
		k := b.open(w, state)
		if k.err != nil {
			return k.err
		}
		if !k.p.exists || seen[k.p.asked+"\x00"+file] {
			return nil
		}
		seen[k.p.asked+"\x00"+file] = true
		seal, s, err := checkOne(w, k.p, k.load, file)
		if err != nil || seal.Status == StatusUnsealed {
			return err
		}
		if j.state == "" && s.views[asAsked].sealed {
			j.state = state
		}
		if stored == "" {
			stored = state
		}
		if !s.placed {
			j.unplaced = true
		}
		if rank[seal.Status] > rank[j.status] {
			j.status, j.text = seal.Status, seal.Text
		}
		return nil
	}
	for _, state := range states {
		if err := ask(state, logical); err != nil {
			return j, err
		}
	}
	for _, reading := range readings {
		for _, state := range statesSpelled(reading) {
			if err := ask(state, reading); err != nil {
				return j, err
			}
		}
	}
	if j.state == "" {
		j.state = stored
	}
	if j.state == "" {
		j.state = states[0]
	}
	return j, nil
}

// statesSpelled is every directory of the ledger's name that a path is spelled under, the outermost first.
func statesSpelled(logical string) []string {
	cut := "/" + record.OutputName + "/"
	var out []string
	for from := 0; ; {
		i := strings.Index(logical[from:], cut)
		if i < 0 {
			return out
		}
		out = append(out, logical[:from+i+len(cut)-1])
		from += i + len(cut) - 1
	}
}

// statesCrossed is every directory of the ledger's name that a path names or passes through while the
// system resolves it: in the path as given, and in the target of every link followed on the way, a link
// in a target included. A name the path climbs out of again is one of them, and so is every such
// directory above the file the system opens. Each name is taken as base gives it for what is there.
// readings is the path as it reads each time a link on the way is replaced by the link's target: the same
// file, spelled as the link spells it. The walk ends where nothing is there; a name that cannot be read for
// any other reason is an error, as a state directory may stand behind it.
func statesCrossed(w base.World, p string) (out, readings []string, err error) {
	quiet := func(err error) error {
		if base.NothingThere(err) {
			return nil
		}
		return err
	}
	var walk func(p, rest string, depth int) error
	walk = func(p, rest string, depth int) error {
		cur := ""
		parts := strings.Split(p, "/")
		for i, part := range parts {
			if part == "" || part == "." {
				continue
			}
			next := cur + "/" + part
			st, err := w.FS.Lstat(next)
			if err != nil {
				return quiet(err)
			}
			at, err := base.PhysicalFile(w.FS, w.Cwd, next)
			if err != nil {
				return quiet(err)
			}
			if _, name := splitPath(at); name == record.OutputName || part == record.OutputName {
				state := at
				if name != record.OutputName {
					state = next // the ledger is found by the name it was asked for
				}
				dir, err := isDir(w, state)
				if err != nil {
					return err
				}
				if dir {
					out = append(out, state)
				}
			}
			if !st.IsLink {
				cur = at
				continue
			}
			to, err := w.FS.Readlink(next)
			if err != nil {
				return quiet(err)
			}
			if depth >= 40 {
				return errors.New("it passes through more than 40 links")
			}
			if !strings.HasPrefix(to, "/") {
				to = cur + "/" + to
			}
			tail := strings.Join(append(parts[i+1:len(parts):len(parts)], rest), "/")
			readings = append(readings, strings.TrimRight(to+"/"+tail, "/"))
			if err := walk(to, tail, depth+1); err != nil {
				return err
			}
			d, err := base.PhysicalPath(w.FS, w.Cwd, next)
			if err != nil {
				return quiet(err)
			}
			cur = strings.TrimRight(d, "/")
		}
		return nil
	}
	err = walk(absolute(w, p), "", 0)
	return out, readings, err
}

// admitSealed judges a marker that carries sha=: the body above it, then the file against its seal row.
// It is admitted when the row matches, or when the place its rows are kept was looked in and holds none.
func admitSealed(w base.World, file string, j judged, data []byte, m marker) (Admission, error) {
	if have := BodyHash(data, false); m.Sha == "" || have != m.Sha {
		return Admission{File: file, Text: bodyDiffersText(record.EngineDir(w), file, m, have)}, nil
	}
	if j.status == StatusMismatch {
		return Admission{File: file, Text: base.ShownName(file) + " " + j.text}, nil
	}
	if j.spelled != "" && !j.named {
		// Spelled under a state directory of another name: its ledger is not one this package reads, and a
		// ledger there cannot be compared under that name.
		at := j.spelled + strings.TrimPrefix(record.ArtifactLedgerPath(base.World{Root: "/"}), "/"+record.OutputName)
		_, err := w.FS.Lstat(at)
		if err != nil && !base.NothingThere(err) {
			return Admission{}, fault(CauseEnvironment, "%s: whether %s is there cannot be told, so its marker cannot be judged: %v", base.ShownName(file), base.ShownName(at), err)
		}
		if err == nil {
			return Admission{File: file, Text: base.ShownName(file) + ": its state directory " + base.ShownName(j.spelled) + " is not named " + record.OutputName + " and holds a write ledger (" + base.ShownName(at) + "), which cannot be compared under that name; its marker is not admitted. Name the file under " + record.OutputName + "."}, nil
		}
	}
	if j.unplaced {
		return Admission{File: file, Text: unplacedText(file, j.state)}, nil
	}
	// Its row matches; or no row exists in the place its rows are kept; or, spelled under another name
	// with no ledger there, the file the system opens is under no seal.
	return Admission{File: file, Admitted: true}, nil
}

func unplacedText(file, state string) string {
	return base.ShownName(file) + ": it is a sealed file of " + base.ShownName(state) + ", and the row it would be compared with cannot be established: the file the system opens is not where its path reads and no row of the ledger names it, or a row for its path names a tree that is not there. Its marker is not admitted. Write the file again where the state directory itself holds it, which seals it."
}
