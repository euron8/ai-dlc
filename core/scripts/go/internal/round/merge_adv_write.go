package round

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// mergeAdvOutDisk reads the pass file as it stands. there: something has its name; a thing that is no plain
// file reads as no bytes, so that it is never taken for this merge's output.
func mergeAdvOutDisk(w base.World, m mergeAdvMapped) (data []byte, there bool, stop *mergeAdvMainStop) {
	at := mergeAdvOutAt(m)
	info, err := w.FS.Stat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err == nil && info.IsRegular {
		data, err = w.FS.ReadFile(at)
	}
	if err != nil {
		return nil, true, mergeAdvMainCannot("%s cannot be read: %v", m.Out, err)
	}
	return data, true, nil
}

// mergeAdvOutAt is the pass file with no link above it.
func mergeAdvOutAt(m mergeAdvMapped) string {
	_, name := mergeAdvPlaceSplit(m.Out)
	return m.Phys + "/" + name
}

// mergeAdvOutAttested is what the merge's newest row in the write ledger says of a pass file's bytes. mergeAdvOutDeclared says which edit it lets
// through.
func mergeAdvOutAttested(w base.World, state, file string) (string, *mergeAdvMainStop) {
	rows, err := seal.ProgramRow(w, state, mergeAdvOutProgram, []string{file})
	if err != nil {
		return "", mergeAdvMainCannot("the program row of %s could not be read: %v", file, err)
	}
	if mergeAdvOutDeclared(w, rows[0]) {
		return seal.AttestAttested, nil
	}
	return rows[0].Status, nil
}

// mergeAdvOutDeclared says whether a pass whose bytes differ from the merge's newest row is that merge's pass with one line added to
// its provenance block, the `resolves_divergence:` that a stop a later pass ran past is lifted by. The record the line names is judged
// on its own. A file that cannot be read differs.
func mergeAdvOutDeclared(w base.World, a seal.Attest) bool {
	if a.Status != seal.AttestDiffers || !a.HasRow {
		return false
	}
	data, err := w.FS.ReadFile(a.File)
	if err != nil {
		return false
	}
	less, ok := mergeAdvDeclaredLess(data)
	return ok && seal.Sha(less) == a.Row.SHA256
}

// mergeAdvOutPublish puts the staged snapshots beside the passes. A failure is noted, and refuses nothing.
func mergeAdvOutPublish(w base.World, m mergeAdvMapped, staged map[string][]byte) {
	for _, note := range mergeAdvSnapPublish(w, m.Phys, staged) {
		mergeSay(w.Stderr, "%s", note)
	}
}

// mergeAdvOutWrite writes the pass file, then the snapshots, then the row that attests the bytes written.
func mergeAdvOutWrite(w base.World, m mergeAdvMapped, state string, pass []byte, staged map[string][]byte) *mergeAdvMainStop {
	at := mergeAdvOutAt(m)
	if err := w.FS.WriteFile(at, pass, 0o644); err != nil {
		return mergeAdvMainCannot("writing %s failed: %v", m.Out, err)
	}
	mergeAdvOutPublish(w, m, staged)
	if got, err := seal.Record(w, state, mergeAdvOutProgram, seal.Sha(pass), at); err != nil || got.Status != seal.RecordAppended {
		mergeSay(w.Stderr, "%s", mergeAdvOutUnattested(m.Out))
	}
	return nil
}
