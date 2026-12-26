package record

import (
	"fmt"

	"ai-dlc/internal/base"
)

// SuppressEntriesRead reads one escalation file through the World. A file that cannot be read is an error,
// never an empty document: the caller decides what a missing file means for its rule.
func SuppressEntriesRead(w base.World, path string) (SuppressEntryDoc, error) {
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return SuppressEntryDoc{Path: path}, fmt.Errorf("escalation file %s: %w", base.ShownName(path), err)
	}
	d, err := SuppressEntriesParse(data)
	if err != nil {
		return SuppressEntryDoc{Path: path}, fmt.Errorf("escalation file %s: %w", base.ShownName(path), err)
	}
	d.Path = path
	return d, nil
}
