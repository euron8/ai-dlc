package update

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// projGuard refuses a name that could leave the project, or that names nothing. It is refused and never
// rewritten: only the system knows what a ".." after a link means.
func projGuard(rel string) error {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.IndexByte(rel, 0) >= 0 || strings.Contains("/"+rel+"/", "/../") {
		return fmt.Errorf("refused the project path %s: it must be relative to the project's root, with no \"..\" in it", base.ShownName(rel))
	}
	return nil
}

// projBlobID is the id git gives a file of these bytes when no filter is applied.
func projBlobID(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// projBelow is the name of an entry of the directory rel.
func projBelow(rel, name string) string { return strings.TrimSuffix(rel, "/") + "/" + name }
