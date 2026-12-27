package record

import (
	"fmt"

	"ai-dlc/internal/base"
)

// GateRunRead reads the record of the gate pass at a nonce. A missing file is an error wrapping fs.ErrNotExist.
func GateRunRead(w base.World, nonce string) (GateRun, error) {
	known, err := AdjudRunRead(w, nonce)
	if err != nil {
		return GateRun{}, err
	}
	data, err := w.FS.ReadFile(known.Path)
	if err != nil {
		return GateRun{}, err
	}
	r, err := GateRunParse(data)
	if err != nil {
		return GateRun{}, fmt.Errorf("%s: %w", base.ShownName(known.Path), err)
	}
	r.Path = known.Path
	return r, nil
}

// GateRunWrite puts the record of a gate pass in place whole, under its own nonce.
func GateRunWrite(w base.World, r GateRun) (path string, err error) {
	if err := adjudNonceOK(r.Nonce); err != nil {
		return "", err
	}
	data, err := GateRunEncode(r)
	if err != nil {
		return "", err
	}
	if err := w.FS.Mkdir(AdjudRunDir(w), 0o755); err != nil {
		return "", err
	}
	path = AdjudRunPath(w, r.Nonce)
	return path, w.FS.WriteFile(path, data, 0o644)
}
