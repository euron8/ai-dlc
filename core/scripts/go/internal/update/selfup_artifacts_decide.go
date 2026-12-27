package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The pull's artifacts: a head line naming the release, then one path a line, from the project's root.
const selfupArtifactsHead = "ai-dlc-pull-artifacts 1 "

// selfupArtifactsParse reads the list's text and the release it is for.
func selfupArtifactsParse(text []byte) (theirs string, paths []string, err error) {
	body, ended := strings.CutSuffix(string(text), "\n")
	if !ended {
		return "", nil, fmt.Errorf("its last line has no end")
	}
	lines := strings.Split(body, "\n")
	theirs, ok := strings.CutPrefix(lines[0], selfupArtifactsHead)
	if ok && theirs != "" && !selfupFullCommit(theirs) && !strings.ContainsFunc(theirs, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		// The shell wrote the ref as it was given when it could not resolve it: the list of no commit we can ask for.
		return theirs, nil, nil
	}
	if !ok || !selfupFullCommit(theirs) {
		return "", nil, fmt.Errorf("its first line is not %q and a commit id", selfupArtifactsHead)
	}
	for i, p := range lines[1:] {
		if err := selfupArtifactPath(p); err != nil {
			return "", nil, fmt.Errorf("line %d: %v", i+2, err)
		}
	}
	return theirs, lines[1:], nil
}

// selfupArtifactPath refuses what no line of the list can name.
func selfupArtifactPath(p string) error {
	if p == "" || p[0] == '/' || strings.ContainsAny(p, "\n\x00") {
		return fmt.Errorf("%s is no path from the project's root", base.ShownName(p))
	}
	return nil
}

// selfupArtifactsText renders the list.
func selfupArtifactsText(theirs string, paths []string) []byte {
	return []byte(selfupArtifactsHead + theirs + "\n" + strings.Join(append(append([]string(nil), paths...), ""), "\n"))
}
