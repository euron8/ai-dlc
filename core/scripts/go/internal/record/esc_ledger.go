package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// EscLedgerPaths are the push-candidate ledger of a project root and its archive, in that order.
func EscLedgerPaths(root string) []string {
	dir := root + "/_bmad-output" + "/ai-dlc-update/"
	const name = "push-candidate-ledger"
	return []string{dir + name + ".md", dir + name + ".archive" + ".md"}
}

// EscLedgerIDs reads the push-candidate ids the ledger of a root and its archive carry as headings. A file
// that is not there holds none; found lists the files that are there. A file that is there and cannot be
// read as a plain file is an error: its ids are unknown, never absent.
func EscLedgerIDs(w base.World, root string) (ids map[string]bool, found []string, err error) {
	ids = map[string]bool{}
	for _, p := range EscLedgerPaths(root) {
		if _, err := w.FS.Lstat(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, found, fmt.Errorf("push-candidate ledger %s: %w", base.ShownName(p), err)
		}
		found = append(found, p)
		st, err := w.FS.Stat(p)
		if err != nil {
			return nil, found, fmt.Errorf("push-candidate ledger %s: %w", base.ShownName(p), err)
		}
		if !st.IsRegular {
			return nil, found, fmt.Errorf("push-candidate ledger %s: not a plain file", base.ShownName(p))
		}
		text, err := w.FS.ReadFile(p)
		if err != nil {
			return nil, found, fmt.Errorf("push-candidate ledger %s: %w", base.ShownName(p), err)
		}
		if bytes.IndexByte(text, 0) >= 0 || !utf8.Valid(text) {
			return nil, found, fmt.Errorf("push-candidate ledger %s: holds a NUL byte or bytes that are no UTF-8; it is not text", base.ShownName(p))
		}
		for _, id := range EscLedgerHeadingIDs(text) {
			ids[id] = true
		}
	}
	return ids, found, nil
}
