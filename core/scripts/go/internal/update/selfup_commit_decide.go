package update

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// selfupIndexInfo is what `git update-index -z --index-info` reads for the commit's entries, and the set of
// their paths.
func selfupIndexInfo(c selfupCommit) (info []byte, asked map[string]bool, err error) {
	if !selfupFullCommit(c.Parent) {
		return nil, nil, fmt.Errorf("the self-update's commit has no parent")
	}
	if len(c.Entries) == 0 {
		return nil, nil, fmt.Errorf("the self-update's commit holds nothing")
	}
	var b bytes.Buffer
	asked = map[string]bool{}
	for _, e := range c.Entries {
		switch {
		case e.Path == "" || strings.IndexByte(e.Path, 0) >= 0 || asked[e.Path]:
			return nil, nil, fmt.Errorf("%s is no path, or is in the self-update's commit twice", base.ShownName(e.Path))
		case e.Blob == "":
			fmt.Fprintf(&b, "0 %s\t%s\x00", strings.Repeat("0", len(c.Parent)), e.Path)
		case !selfupFullCommit(e.Blob) || e.Mode != "100644" && e.Mode != "100755" && e.Mode != "120000":
			return nil, nil, fmt.Errorf("%s has no content id or a mode that is no file's", base.ShownName(e.Path))
		default:
			fmt.Fprintf(&b, "%s %s\t%s\x00", e.Mode, e.Blob, e.Path)
		}
		asked[e.Path] = true
	}
	return b.Bytes(), asked, nil
}
