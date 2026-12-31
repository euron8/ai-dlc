package record

import (
	"fmt"

	"ai-dlc/internal/base"
)

// statefileSchemaDist is the declaration of every state path, in the distribution.
const statefileSchemaDist = "core/schemas/pipeline-state-paths.json"

// StatefileSchemaPath is where the declaration is in the World's tree.
func StatefileSchemaPath(w base.World) (string, error) {
	p, ok := OursPath(w, statefileSchemaDist)
	if !ok {
		return "", fmt.Errorf("%s is not installed", statefileSchemaDist)
	}
	return p, nil
}

// StatefileSchemaRead reads the declaration of every state path. A missing file is an error too: with no
// declaration no path is classified.
func StatefileSchemaRead(w base.World) (StatefileSchema, error) {
	p, err := StatefileSchemaPath(w)
	if err != nil {
		return StatefileSchema{}, err
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return StatefileSchema{}, err
	}
	s, err := StatefileSchemaParse(data)
	if err != nil {
		return StatefileSchema{}, fmt.Errorf("%s: %w", base.ShownName(p), err)
	}
	return s, nil
}
