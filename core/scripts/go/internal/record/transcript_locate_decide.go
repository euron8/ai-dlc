package record

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// TranscriptSlug is how the harness names a project's transcript directory: the directory the session
// started in, with everything that is not an ASCII letter or digit made a hyphen. The harness replaces per
// UTF-16 unit, so a letter with an accent is one hyphen and a character outside the basic plane is two; a
// byte that is no valid text is one.
func TranscriptSlug(dir string) string {
	var b strings.Builder
	for _, r := range dir {
		switch {
		case r < utf8.RuneSelf && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'):
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--")
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// transcriptSessionOK: a session id is letters, digits and hyphens, and not empty.
func transcriptSessionOK(id string) bool {
	if id == "" {
		return false
	}
	for _, c := range []byte(id) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// transcriptPick chooses the session's transcript from the readable files that carry its id. Exactly one
// must carry it, and its directory must be named for this project: for the root as given, the root's real
// path, or the main checkout of a linked worktree. Anything else is no transcript, with the reason.
func transcriptPick(readable []string, projectDirs []string) (file string, why string) {
	if len(readable) != 1 {
		return "", fmt.Sprintf("%d transcripts carry this session's id", len(readable))
	}
	slug := path.Base(path.Dir(strings.ReplaceAll(readable[0], "\\", "/")))
	for _, d := range projectDirs {
		if d != "" && slug == TranscriptSlug(d) {
			return readable[0], ""
		}
	}
	return "", "the transcript directory " + slug + " is another project's"
}
