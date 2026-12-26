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

// mergeAdvOutAttested is what the merge's newest row in the write ledger says of a pass file's bytes.
func mergeAdvOutAttested(w base.World, state, file string) (string, *mergeAdvMainStop) {
	rows, err := seal.ProgramRow(w, state, mergeAdvOutProgram, []string{file})
	if err != nil {
		return "", mergeAdvMainCannot("the program row of %s could not be read: %v", file, err)
	}
	return rows[0].Status, nil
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
