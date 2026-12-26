package checks

import (
	"strings"

	"ai-dlc/internal/base"
)

const adjudMapDist = "core/skills/ai-dlc/enforcement-map.yaml"

// AdjudReadMap reads the enforcement map at path; an empty path is the map's place in the project's layout. A
// file that is not there, cannot be read or cannot be parsed is an error, never an empty map.
func AdjudReadMap(w base.World, path string) (AdjudMap, error) {
	if path == "" {
		p, ok := base.InLayout(w.Layout, adjudMapDist)
		if !ok {
			return AdjudMap{}, checksErrorf("the enforcement map has no place in this layout")
		}
		path = strings.TrimRight(w.Root, "/") + "/" + p
	}
	text, err := checksReadFile(w, path)
	if err != nil {
		return AdjudMap{}, checksErrorf("the enforcement map cannot be read: %w", err)
	}
	m, err := AdjudParseMap(text)
	if err != nil {
		return AdjudMap{}, checksErrorf("the enforcement map %s cannot be parsed: %w", path, err)
	}
	m.Path = path
	return m, nil
}

// checksReadFile reads a plain file. Anything else there (a directory, a fifo) is an error: reading one of
// those can wait for ever.
func checksReadFile(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, checksErrorf("%s: not a plain file", path)
	}
	return w.FS.ReadFile(path)
}
