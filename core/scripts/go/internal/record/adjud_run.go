package record

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

const adjudRunDirName = "gate-run"

// AdjudRun is the record a gate runner writes when it opens a gate pass. This reader never writes one.
type AdjudRun struct {
	Path     string
	Gate     string // the gate as it was asked for
	GateType string
	Sprint   string // digits
	Step     string
	Nonce    string
	TS       string
	Judgment []string // the checks left to an adjudicator
	Stories  []string
	Fields   map[string]json.RawMessage // every key, as written
}

// AdjudRunDir is the directory of the run records.
func AdjudRunDir(w base.World) string { return OutputPath(w, adjudRunDirName) }

// AdjudRunPath is the run record of one gate pass.
func AdjudRunPath(w base.World, nonce string) string {
	return AdjudRunDir(w) + "/" + nonce + adjudPlainSuffix
}

// AdjudRunRead reads the run record of one gate pass. A missing file is an error wrapping fs.ErrNotExist; a
// record that is not in the form the runner writes, or that names another pass, is an error too.
func AdjudRunRead(w base.World, nonce string) (AdjudRun, error) {
	if err := adjudNonceOK(nonce); err != nil {
		return AdjudRun{}, err
	}
	path := AdjudRunPath(w, nonce)
	data, err := adjudRead(w, path)
	if err != nil {
		return AdjudRun{}, err
	}
	r, err := AdjudRunParse(data)
	if err != nil {
		return AdjudRun{}, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	if r.Nonce != nonce {
		return AdjudRun{}, fmt.Errorf("%s: it is the record of pass %q", base.ShownName(path), r.Nonce)
	}
	r.Path = path
	return r, nil
}

// AdjudRunParse reads a run record's bytes. The gate, its type, the sprint, the step, the nonce and the time are
// text that is not empty, the sprint digits; the judgment checks and the stories are lists of text.
func AdjudRunParse(data []byte) (AdjudRun, error) {
	f, err := adjudObject(data)
	if err != nil {
		return AdjudRun{}, err
	}
	r := AdjudRun{Fields: f}
	for _, k := range []struct {
		key string
		to  *string
	}{{"gate", &r.Gate}, {"gate_type", &r.GateType}, {"sprint", &r.Sprint}, {"step", &r.Step}, {"nonce", &r.Nonce}, {"ts", &r.TS}} {
		v := f.get(k.key)
		if v.Kind != AdjudText || v.Text == "" {
			return AdjudRun{}, fmt.Errorf("%s is not text", k.key)
		}
		*k.to = v.Text
	}
	if strings.Trim(r.Sprint, "0123456789") != "" {
		return AdjudRun{}, fmt.Errorf("the sprint %q is not a number", r.Sprint)
	}
	for _, k := range []struct {
		key string
		to  *[]string
	}{{"judgment", &r.Judgment}, {"stories", &r.Stories}} {
		list, ok := adjudTexts(f.get(k.key))
		if !ok {
			return AdjudRun{}, fmt.Errorf("%s is not a list of text", k.key)
		}
		*k.to = list
	}
	return r, nil
}

// AdjudRunNonces is the pass every run record is named for, in name order. No directory is no pass.
func AdjudRunNonces(w base.World) ([]string, error) {
	names, err := adjudNames(w, AdjudRunDir(w))
	var out []string
	for _, n := range names {
		if strings.HasSuffix(n, adjudPlainSuffix) {
			out = append(out, strings.TrimSuffix(n, adjudPlainSuffix))
		}
	}
	return out, err
}

// adjudNames is a directory's names, none for a directory that is not there.
func adjudNames(w base.World, dir string) ([]string, error) {
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return names, err
}
