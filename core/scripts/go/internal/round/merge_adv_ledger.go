package round

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// mergeAdvLedgerFile reads one ledger. One that is not there holds no rows; one that is there and is no plain
// file, or cannot be read, stops the merge.
func mergeAdvLedgerFile(w base.World, which, path string) ([]byte, *mergeAdvMainStop) {
	dir, name := mergeAdvPlaceSplit(path)
	at, err := mergePhysical(w, dir)
	if err != nil {
		return nil, mergeAdvMainCannot("the %s ledger %s cannot be read: %v", which, path, err)
	}
	at += "/" + name
	info, err := w.FS.Stat(at)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var data []byte
	if err == nil && !info.IsRegular {
		err = errors.New("it is no plain file")
	}
	if err == nil {
		data, err = w.FS.ReadFile(at)
	}
	if err != nil {
		return nil, mergeAdvMainCannot("the %s ledger %s cannot be read: %v", which, path, err)
	}
	return data, nil
}

// mergeAdvLedgerRead reads the three ledgers of a sprint for the merge that writes the pass file out.
func mergeAdvLedgerRead(w base.World, rec mergeAdvPlaceRecords, out string) (rows mergeAdvLedgerRows, stop *mergeAdvMainStop) {
	above, _ := mergeAdvPlaceSplit(rec.State)
	pass := strings.TrimPrefix(out, strings.TrimSuffix(above, "/")+"/") // as a row spells it
	for _, l := range []struct {
		which, path string
		take        func([]byte) string
	}{
		{"write", rec.Writes, func(d []byte) (why string) { rows.Writes, why = mergeAdvLedgerWrites(d, rec.Prefix, pass); return why }},
		{"spawn", rec.Spawns, func(d []byte) (why string) { rows.Spawns, why = mergeAdvLedgerSpawns(d); return why }},
		{"probe", rec.Probes, func(d []byte) (why string) { rows.Probes, why = mergeAdvLedgerProbes(d); return why }},
	} {
		data, stop := mergeAdvLedgerFile(w, l.which, l.path)
		if stop != nil {
			return rows, stop
		}
		if why := l.take(data); why != "" {
			return rows, mergeAdvLedgerBad(l.which, l.path, why)
		}
	}
	return rows, nil
}

// mergeAdvLedgerMetas reads the dispatch each meta file names. A file that is absent has no entry.
func mergeAdvLedgerMetas(w base.World, rows []mergeAdvJoinRow, writes string) (map[string]string, *mergeAdvMainStop) {
	metas := map[string]string{}
	for _, r := range rows {
		if r.Meta == "" {
			continue
		}
		at, there, err := mergeAdvPlaceFile(w, r.Meta)
		if err != nil {
			return nil, mergeAdvMainCannot("a subagent meta file named by %s cannot be read: %v", writes, err)
		}
		if !there {
			continue
		}
		data, err := w.FS.ReadFile(at)
		if err == nil && mergeAdvLedgerPairs(data) {
			got, ok := record.TranscriptSubagentParse(r.Agent, data)
			if ok {
				metas[r.Meta] = got.ToolUseID
				continue
			}
		}
		return nil, mergeAdvMainCannot("a subagent meta file named by %s does not parse as JSON", writes)
	}
	return metas, nil
}
