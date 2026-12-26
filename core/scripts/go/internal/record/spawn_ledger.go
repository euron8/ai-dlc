package record

import (
	"errors"
	"io/fs"
	"path/filepath"
	"time"

	"ai-dlc/internal/base"
)

// SpawnLedgerPath is the ledger of dispatches.
func SpawnLedgerPath(w base.World) string { return OutputPath(w, "spawn-ledger.jsonl") }

// SpawnStoppedPath is the ledger of teammates that ended.
func SpawnStoppedPath(w base.World) string { return OutputPath(w, "subagent-context.jsonl") }

// SpawnLedger is what a read of the spawn ledger found.
type SpawnLedger struct {
	Absent  bool // there is no such file: nothing was ever recorded, which is not "nothing was dispatched"
	Rows    []SpawnRow
	Skipped int // lines that were not a JSON object
}

// SpawnStoppedLedger is what a read of the stopped-teammate ledger found.
type SpawnStoppedLedger struct {
	Absent     bool
	Rows       []SpawnStoppedRow
	Skipped    int
	DamagedIDs []string // tool use ids named on the skipped lines
}

// spawnAppend adds one whole row to a ledger of rows, its directory made when missing; see ledgerAppend.
func spawnAppend(w base.World, path string, row []byte) error { return ledgerAppend(w, path, row) }

// ledgerAppend adds whole rows to a ledger of one row a line, with one write call, which needs no lock. The
// directory is made when missing. A last line with no line end gets one first, in the same write: the row
// would otherwise be written onto that line, and neither could be read. Two writers that both see such a line
// leave a blank line, which every reader of these ledgers passes over. A ledger that cannot be read gets no
// row.
func ledgerAppend(w base.World, path string, rows []byte) error {
	if err := w.FS.Mkdir(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	have, _, err := spawnReadFile(w, path)
	if err != nil {
		return err
	}
	if n := len(have); n > 0 && have[n-1] != '\n' {
		rows = append([]byte{'\n'}, rows...)
	}
	return w.FS.Append(path, rows, 0o644)
}

// spawnNow is the clock as every ledger row spells it.
func spawnNow(w base.World) string { return w.Now().UTC().Format(time.RFC3339) }

// spawnReadFile is a ledger's bytes; absent is true, with no error, when there is no such file.
func spawnReadFile(w base.World, path string) (data []byte, absent bool, err error) {
	data, err = w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, true, nil
	}
	return data, false, err
}

// SpawnAppend adds one dispatch to the ledger. An empty TS is filled from the clock.
func SpawnAppend(w base.World, r SpawnRow) error {
	if r.TS == "" {
		r.TS = spawnNow(w)
	}
	return spawnAppend(w, SpawnLedgerPath(w), SpawnEncode(r))
}

// SpawnRead reads the ledger of dispatches. No file is no rows; a file that cannot be read is an error.
func SpawnRead(w base.World) (SpawnLedger, error) {
	data, absent, err := spawnReadFile(w, SpawnLedgerPath(w))
	if err != nil {
		return SpawnLedger{}, err
	}
	rows, skipped := SpawnParse(data)
	return SpawnLedger{Absent: absent, Rows: rows, Skipped: skipped}, nil
}

// SpawnStoppedAppend adds one ended teammate to its ledger. An empty TS is filled from the clock.
func SpawnStoppedAppend(w base.World, r SpawnStoppedRow) error {
	if r.TS == "" {
		r.TS = spawnNow(w)
	}
	return spawnAppend(w, SpawnStoppedPath(w), SpawnStoppedEncode(r))
}

// SpawnStoppedRead reads the ledger of teammates that ended. No file is no rows; a file that cannot be read is
// an error.
func SpawnStoppedRead(w base.World) (SpawnStoppedLedger, error) {
	data, absent, err := spawnReadFile(w, SpawnStoppedPath(w))
	if err != nil {
		return SpawnStoppedLedger{}, err
	}
	rows, skipped, damaged := SpawnStoppedParse(data)
	return SpawnStoppedLedger{Absent: absent, Rows: rows, Skipped: skipped, DamagedIDs: damaged}, nil
}
