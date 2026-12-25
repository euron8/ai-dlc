package record

import (
	"errors"

	"ai-dlc/internal/base"
)

// statefileOriginDist is the harness-origin declaration, by its path in the distribution.
const statefileOriginDist = "core/schemas/harness-origin.json"

// StatefileOriginPath is where the declaration is in the World's layout.
func StatefileOriginPath(w base.World) (string, error) {
	p, ok := OursPath(w, statefileOriginDist)
	if !ok {
		return "", errors.New("the layout has no place for " + statefileOriginDist)
	}
	return p, nil
}

// StatefileOriginRead reads the installed declaration at run time. A missing file wraps fs.ErrNotExist; a
// file that is there and wrong is StatefileMalformed.
func StatefileOriginRead(w base.World) (StatefileOrigin, error) {
	p, err := StatefileOriginPath(w)
	if err != nil {
		return StatefileOrigin{}, err
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return StatefileOrigin{}, err
	}
	return StatefileOriginParse(data)
}
