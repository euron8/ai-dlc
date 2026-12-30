package seal

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ProgramDiffers says, per file, whether the newest row the named program left for its path records other bytes than
// those on disk, in a ledger that ProgramRow refuses: AttestDiffers with that row, or AttestNone. It attests nothing:
// a row that records the bytes on disk is AttestNone with HasRow set. at is the ledger's path, for the error, and data
// its bytes. A file is known by the name it was asked for alone. An error is a directory that cannot be placed, which
// it wraps, or a line that cannot be read and may name one of the files.
func ProgramDiffers(w base.World, state, program string, files []string, at string, data []byte) ([]Attest, error) {
	rows, lost := damagedRows(data, program)
	asked := func(dir string) (string, error) {
		_, named, err := base.PhysicalPathAsked(w.FS, w.Cwd, dir)
		if err != nil {
			return "", fmt.Errorf("the directory %s cannot be held against the write ledger: %w", base.ShownName(dir), err)
		}
		return named, nil
	}
	top, err := asked(state + "/")
	if err != nil {
		return nil, err
	}
	stateName := state[strings.LastIndexByte(state, '/')+1:]
	out := make([]Attest, len(files))
	for i, f := range files {
		out[i] = Attest{File: f, Status: AttestNone}
		name := f[strings.LastIndexByte(f, '/')+1:]
		in := strings.TrimSuffix(f, name)
		if in == "" {
			in = "./"
		}
		dir, err := asked(in)
		if err != nil {
			return nil, err
		}
		sha, has := rows[stateName+"/"+strings.TrimPrefix(dir+"/", top+"/")+name]
		if damagedNames(lost, name) {
			return nil, fmt.Errorf("the write ledger %s holds a line that cannot be read and names %s; repair the ledger so that each line is one JSON object", base.ShownName(at), base.ShownName(name))
		}
		if !has {
			continue
		}
		out[i].HasRow, out[i].Row.SHA256 = true, sha
		if data, err := w.FS.ReadFile(f); err != nil || Sha(data) != sha {
			out[i].Status = AttestDiffers
		}
	}
	return out, nil
}
