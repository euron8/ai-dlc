package record

import (
	"encoding/json"
	"fmt"
	"slices"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// GateRunRow is one row of a gate as its first half left it.
type GateRunRow struct {
	ID, Kind                            string
	Result, Examined, Evidence, Message string
}

// GateRunExt is a check of one of the project's own extensions, and the entry that defines it.
type GateRunExt struct{ ID, Entry string }

// GateRun is a gate pass between its two halves: what the first half found, read back by the one that closes
// the gate. AdjudRun is the part of it that other readers know.
type GateRun struct {
	AdjudRun
	Rows []GateRunRow // in the order they ran
	Ext  []GateRunExt
	// Repaired is the core checks whose expired suppression the first half set aside, so that they are judged
	// again. A record written without it names none.
	Repaired []string
	// Story is the story index the transition of a gate 3 was asked for, as it was asked: the story its metrics
	// rows are written under. A record written without it names none.
	Story string
}

// gateRunFile is a run record's bytes, key for key.
type gateRunFile struct {
	Gate     string              `json:"gate"`
	GateType string              `json:"gate_type"`
	Sprint   string              `json:"sprint"`
	Step     string              `json:"step"`
	Nonce    string              `json:"nonce"`
	TS       string              `json:"ts"`
	Judgment []string            `json:"judgment"`
	Stories  []string            `json:"stories"`
	Ext      [][]string          `json:"ext"`
	Results  map[string][]string `json:"results"`
	Order    []string            `json:"order"`
	Kinds    map[string]string   `json:"kinds"`
	Repaired []string            `json:"repaired,omitempty"`
	Story    string              `json:"story,omitempty"`
}

// GateRunEncode is a run record's bytes. A record that would not read back is an error, and so is one with an id,
// a name or a path that is not valid text. A row's evidence and message are for a reader: a byte in them that is
// not valid text is replaced.
func GateRunEncode(r GateRun) ([]byte, error) {
	names := append(append([]string{r.Gate, r.GateType, r.Sprint, r.Step, r.Nonce, r.TS}, r.Judgment...), r.Stories...)
	names = append(append(names, r.Repaired...), r.Story)
	for _, e := range r.Ext {
		names = append(names, e.ID, e.Entry)
	}
	for _, row := range r.Rows {
		names = append(names, row.ID, row.Kind, row.Result)
	}
	for _, n := range names {
		if !utf8.ValidString(n) {
			return nil, fmt.Errorf("%q is not valid text", n)
		}
	}
	f := gateRunFile{Gate: r.Gate, GateType: r.GateType, Sprint: r.Sprint, Step: r.Step, Nonce: r.Nonce, TS: r.TS,
		Judgment: append([]string{}, r.Judgment...), Stories: append([]string{}, r.Stories...),
		Ext: [][]string{}, Results: map[string][]string{}, Order: []string{}, Kinds: map[string]string{}, Repaired: r.Repaired, Story: r.Story}
	for _, e := range r.Ext {
		f.Ext = append(f.Ext, []string{e.ID, e.Entry})
	}
	for _, row := range r.Rows {
		f.Order = append(f.Order, row.ID)
		f.Kinds[row.ID] = row.Kind
		f.Results[row.ID] = []string{row.Result, row.Examined, row.Evidence, row.Message}
	}
	data, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if _, err := GateRunParse(data); err != nil {
		return nil, err
	}
	return data, nil
}

// GateRunParse reads a run record's bytes whole. Every row named in the order has a result of four texts and a
// kind, and no row stands twice.
func GateRunParse(data []byte) (GateRun, error) {
	known, err := AdjudRunParse(data)
	if err != nil {
		return GateRun{}, err
	}
	r := GateRun{AdjudRun: known}
	var ext, order = [][]string{}, []string{}
	results, kinds := map[string][]string{}, map[string]string{}
	for _, k := range []struct {
		key string
		to  any
	}{{"ext", &ext}, {"order", &order}, {"results", &results}, {"kinds", &kinds}} {
		raw, ok := known.Fields[k.key]
		if !ok || string(raw) == "null" {
			return GateRun{}, fmt.Errorf("it has no %s", k.key)
		}
		if err := json.Unmarshal(raw, k.to); err != nil {
			return GateRun{}, fmt.Errorf("%s is not in the form a run record has: %w", k.key, err)
		}
	}
	// The two keys a record may lack.
	if raw, ok := known.Fields["story"]; ok {
		if err := json.Unmarshal(raw, &r.Story); err != nil || r.Story == "" {
			return GateRun{}, fmt.Errorf("story holds %s, which is no story index", base.ShownName(string(raw)))
		}
	}
	if raw, ok := known.Fields["repaired"]; ok {
		if err := json.Unmarshal(raw, &r.Repaired); err != nil || string(raw) == "null" || slices.Contains(r.Repaired, "") {
			return GateRun{}, fmt.Errorf("repaired holds %s, which is no list of checks", base.ShownName(string(raw)))
		}
	}
	for _, e := range ext {
		if len(e) != 2 || e[0] == "" {
			return GateRun{}, fmt.Errorf("ext holds %q, which is no check and its entry", e)
		}
		r.Ext = append(r.Ext, GateRunExt{ID: e[0], Entry: e[1]})
	}
	seen := map[string]bool{}
	for _, id := range order {
		cells, kind := results[id], kinds[id]
		if id == "" || seen[id] || len(cells) != 4 || cells[0] == "" || kind == "" {
			return GateRun{}, fmt.Errorf("row %q stands twice, or lacks its kind or its four results", id)
		}
		seen[id] = true
		r.Rows = append(r.Rows, GateRunRow{ID: id, Kind: kind, Result: cells[0], Examined: cells[1], Evidence: cells[2], Message: cells[3]})
	}
	if len(r.Rows) == 0 {
		return GateRun{}, fmt.Errorf("it holds no row")
	}
	return r, nil
}
