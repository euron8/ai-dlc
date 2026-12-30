package release

import (
	"fmt"
	"slices"
	"strings"
)

// commitFilesListed reads git's listing of some paths of a commit, and answers the blob of each path it holds. A path that is
// no plain file there is an error, and so is a record that git was not asked for.
func commitFilesListed(listing, rev string, asked []string) (blobs map[string]string, err error) {
	blobs = map[string]string{}
	if listing == "" {
		return blobs, nil
	}
	for _, rec := range strings.Split(strings.TrimSuffix(listing, "\x00"), "\x00") {
		// "<mode> <type> <object>\t<path>"
		meta, path, _ := strings.Cut(rec, "\t")
		if !slices.Contains(asked, path) {
			return nil, fmt.Errorf("git answered for %q in commit %s, which was not asked for", path, rev)
		}
		m := strings.Split(meta, " ")
		if len(m) != 3 || m[1] != "blob" || !strings.HasPrefix(m[0], "100") || !claimObjectNameRe.MatchString(m[2]) {
			return nil, fmt.Errorf("%s is not a plain file in commit %s", path, rev)
		}
		blobs[path] = m[2]
	}
	return blobs, nil
}
