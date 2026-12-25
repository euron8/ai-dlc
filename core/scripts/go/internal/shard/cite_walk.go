package shard

import (
	"errors"
	"io/fs"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// citeJoin puts a path under a directory, the directory written as it was given.
func citeJoin(dir, rel string) string {
	if dir == "" {
		return rel
	}
	return strings.TrimRight(dir, "/") + "/" + rel
}

// citeWalk lists every regular file under root: directories named .git or node_modules are not entered, a
// link is neither followed nor listed, a fifo, a socket or a device is not listed (reading one can wait for
// ever), and a directory or entry that cannot be read is named in Unread, never passed over. A directory is "." for the root itself, else its path from the root.
func citeWalk(w base.World, root string) citeTree {
	var t citeTree
	pending := []string{""}
	for len(pending) > 0 {
		rel := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		dir, shown := root, "."
		if rel != "" {
			dir, shown = citeJoin(root, rel), rel
		}
		names, err := w.FS.ReadDir(dir)
		if err != nil {
			t.Unread = append(t.Unread, shown)
			continue
		}
		for _, name := range names {
			if name == ".git" || name == "node_modules" {
				continue
			}
			p := name
			if rel != "" {
				p = rel + "/" + name
			}
			info, err := w.FS.Lstat(citeJoin(root, p))
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				t.Unread = append(t.Unread, p)
			case info.IsLink:
			case info.IsDir:
				pending = append(pending, p)
			case info.IsRegular:
				t.Files = append(t.Files, p)
			}
		}
	}
	sort.Strings(t.Files)
	sort.Strings(t.Unread)
	return t
}
