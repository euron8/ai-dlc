package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// adoptFileRel is the declaration's place under the state directory.
func adoptFileRel() string { return "planning-artifacts" + "/" + "spec-adoption" + ".md" }

// AdoptFileShown is the declaration's place as a message names it, from the project's root.
func AdoptFileShown() string { return OutputName + "/" + adoptFileRel() }

// AdoptFilePath is where a project's declaration is.
func AdoptFilePath(w base.World) string { return OutputPath(w, adoptFileRel()) }

// ErrAdoptFileAbsent is AdoptFileRead's error for a project with no declaration.
var ErrAdoptFileAbsent = errors.New("no spec-adoption declaration")

// AdoptFileRead reads the project's declaration. The error is ErrAdoptFileAbsent when there is none; any
// other error is a declaration that could not be read. problem is set for one that is there and does not
// read whole.
func AdoptFileRead(w base.World) (f AdoptFile, problem *AdoptFileProblem, err error) {
	path := AdoptFilePath(w)
	st, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return f, nil, ErrAdoptFileAbsent
	}
	if err != nil {
		return f, nil, err
	}
	if !st.IsRegular {
		return f, nil, errors.New(AdoptFileShown() + " is not a plain file")
	}
	text, err := w.FS.ReadFile(path)
	if err != nil {
		return f, nil, err
	}
	f, problem = AdoptFileParse(text)
	return f, problem, nil
}

// AdoptFileWrite writes the project's declaration whole, making its directory.
func AdoptFileWrite(w base.World, f AdoptFile) error {
	if err := w.FS.Mkdir(OutputPath(w, "planning-artifacts"), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(AdoptFilePath(w), AdoptFileFormat(f), 0o644)
}
