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
// is the hash of the body above it and the file matches its newest seal row. A bare marker (no sha=) is a
// line any writer can append: it is admitted only while its seat's role file is still in the legacy state,
// and a role file that cannot be found or read refuses. The path is taken as spelled, as the mark takes it:
// the state directory is the one the spelling names.
// The error is a Fault: no file was named (a caller that meant to pass some must not read "all admitted"),
// or a comparison could not run, which admits nothing.
func AdmitMarker(w base.World, files []string) ([]Admission, error) {
	var out []Admission
	for _, f := range files {
		if f == "" {
			continue
		}
		a, err := admitOne(w, f)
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

func admitOne(w base.World, file string) (Admission, error) {
	admitted := Admission{File: file, Admitted: true}
	noDir := Admission{File: file, Text: file + ": its directory does not exist, so no marker on it can be admitted"}
	// The file is judged where its spelling puts it, as the shell judges it: the names read as text, the
	// state directory the one before the first planning directory. A spelling with a ".." in it is read
	// so only where the system opens the same file for it; where a link before the ".." makes the two
	// differ, the text names one file and the bytes come from another, and nothing sealed is admitted so.
	logical, climbs := plainSpelling(absolute(w, file))
	if climbs {
		opened, err := physicalFile(w, file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Admission{}, fault(CauseEnvironment, "%s cannot be placed, so its marker cannot be judged: %v", file, err)
		}
		if err != nil {
			return noDir, nil
		}
		if named, nerr := physicalFile(w, logical); nerr != nil || named != opened {
			if readsSealed(logical) || readsSealed(opened) {
				return Admission{File: file, Text: file + ": its \"..\" follows a link, so the path names one file and the system opens another; no marker on it can be admitted. Name the file without the \"..\"."}, nil
			}
			// Neither is of the sealed set: judged below as any file outside it, by the path as it reads.
		}
	}
	// The directory is entered as the path reads and as it was given: a name after a file, or a directory
	// that cannot be entered, holds no file to judge.
	given, _ := splitPath(absolute(w, file))
	if dir, _ := splitPath(logical); !isDir(w, dir) || !isDir(w, given+"/.") {
		return noDir, nil
	}
	state, rel, ok := markerState(logical)
	if !ok || !Sealed(rel) {
		return admitted, nil
	}
	data, err := w.FS.ReadFile(logical)
	if errors.Is(err, fs.ErrNotExist) {
		return admitted, nil // no file, no marker: the caller's own read reports it
	}
	if err != nil {
		return Admission{}, fault(CauseEnvironment, "%s cannot be read, so its marker cannot be judged: %v", file, err)
	}
	m := parseMarker(LastLine(data))
	if m.Kind == "" {
		return admitted, nil
	}
	if m.HasSha {
		return admitSealed(w, file, logical, state, data, m)
	}
	root, _ := splitPath(state)
	if seatNamesRole(m.Seat) {
		for _, c := range roleFiles(root, m.Seat) {
			if info, err := w.FS.Stat(c); err != nil || info.IsDir {
				continue
			}
			role, err := w.FS.ReadFile(c)
			if err != nil {
				break
			}
			if windowClosed(m.Kind, string(role)) {
				return Admission{File: file, Text: closedText(file, m, c)}, nil
			}
			return admitted, nil
		}
	}
	return Admission{File: file, Text: noRoleText(file, m, root)}, nil
}

// admitSealed judges a marker that carries sha=: the body above it, then the file against its seal row.
func admitSealed(w base.World, file, logical, state string, data []byte, m marker) (Admission, error) {
	if have := BodyHash(data, false); m.Sha == "" || have != m.Sha {
		return Admission{File: file, Text: bodyDiffersText(file, m, have)}, nil
	}
	if _, name := splitPath(state); name != record.OutputName {
		// A state directory of another name: its ledger is not one this package reads. With no ledger
		// there the file has no row and is admitted; with one, the file cannot be compared and is refused.
		at := state + strings.TrimPrefix(record.ArtifactLedgerPath(base.World{Root: "/"}), "/"+record.OutputName)
		if _, err := w.FS.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			return Admission{File: file, Admitted: true}, nil
		}
		return Admission{File: file, Text: file + ": its state directory " + state + " is not named " + record.OutputName + " and holds a write ledger (" + at + "), which cannot be compared under that name; its marker is not admitted. Name the file under " + record.OutputName + "."}, nil
	}
	got, err := Check(w, state, []string{logical})
	if err != nil {
		return Admission{}, fault(CauseOf(err), "%s: the content-seal comparison for its %s: marker could not run, so it is not admitted: %v", file, m.Kind, err)
	}
	if got[0].Status == StatusMismatch {
		return Admission{File: file, Text: file + " " + got[0].Text}, nil
	}
	return Admission{File: file, Admitted: true}, nil
}
