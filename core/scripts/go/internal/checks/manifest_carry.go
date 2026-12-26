package checks

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const manifestStatePathsDist = "core/schemas/pipeline-state-paths.json"

// ManifestCarry reads what the two carry decisions need beside a gate file and answers both, for a caller that
// holds the gate table. An empty gateFile is the project's own. An error means there is no verdict.
func ManifestCarry(w base.World, gateFile string, rows []ManifestRow) ([]base.Finding, error) {
	if len(rows) == 0 {
		return nil, errManifestNoRows
	}
	file, err := manifestFile(w, gateFile)
	if err != nil {
		return nil, err
	}
	skill, ok := manifestSkillDir(file)
	if !ok {
		return nil, checksErrorf("%s is not <…>/%s%s, so the map beside it cannot be located", file, manifestSkill, manifestStepName)
	}
	text, err := checksReadFile(w, file)
	if err != nil {
		return nil, checksErrorf("cannot read the gate file: %w", err)
	}
	m, err := AdjudReadMap(w, skill+"/"+manifestMapName)
	if err != nil {
		return nil, err
	}
	in := ManifestCarryInput{Rows: rows, Map: m, GateText: manifestText(text),
		Plan: func(gateType string, done []string) (record.GateslicePlanResult, error) {
			return record.GateslicePlan(w, record.GatesliceRequest{Type: gateType, File: file, Done: done})
		}}
	if in.Roots, err = checksReadFile(w, skill+"/"+manifestRootsName); errors.Is(err, fs.ErrNotExist) {
		in.Roots = nil
	} else if err != nil {
		return nil, checksErrorf("the project's read roots cannot be read: %w", err)
	} else if in.Roots == nil {
		in.Roots = []byte{}
	}
	out, err := ManifestCarryFindings(in)
	if err != nil {
		return nil, err
	}
	schema, ok := record.OursPath(w, manifestStatePathsDist)
	if !ok {
		return nil, errors.New("the state-path schema has no place in this layout")
	}
	data, err := checksReadFile(w, schema)
	if err != nil {
		return nil, checksErrorf("the state-path schema cannot be read: %w", err)
	}
	bind, err := ManifestCarryBind(rows, m.CarryExclude, schema, data)
	return append(out, bind...), err
}
