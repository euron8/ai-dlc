package checks

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// checksAsked is a path as the system resolves it, each name as it was asked for: what a compare that accepts when
// two paths are equal judges, so that a name written in another case is not taken for the stored one.
func checksAsked(w base.World, cwd, p string) (string, error) {
	_, asked, err := base.PhysicalPathAsked(w.FS, cwd, p)
	return asked, err
}

// checksAskedFile is base.PhysicalFile with each name as it was asked for.
func checksAskedFile(w base.World, cwd, p string) (string, error) {
	if _, err := base.PhysicalFile(w.FS, cwd, p); err != nil {
		return "", err
	}
	if !strings.HasPrefix(p, "/") {
		p = cwd + "/" + p
	}
	cut := strings.LastIndex(p, "/")
	head, tail := p[:cut], p[cut:]
	if tail == "/" || tail == "/." || tail == "/.." {
		return checksAsked(w, cwd, p)
	}
	for {
		dir, err := checksAsked(w, cwd, head+"/")
		if err == nil {
			return strings.TrimRight(dir, "/") + tail, nil
		}
		if head = strings.TrimRight(head, "/"); head == "" || !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		cut = strings.LastIndex(head, "/")
		head, tail = head[:cut], head[cut:]+tail
	}
}
