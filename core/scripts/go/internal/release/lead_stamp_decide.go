package release

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// leadSaidCut cuts what git printed of a commit as "%P%x00%s%x00%b" into the parents, first parent first, and the
// message as printed, which leadCommitWords judges. Only the parents are judged here.
func leadSaidCut(said []byte, sha string) (parents []string, message []byte, err error) {
	names, message, ok := bytes.Cut(said, []byte{0})
	if len(names) > 0 {
		parents = strings.Split(string(names), " ")
	}
	for _, p := range parents {
		ok = ok && claimObjectNameRe.MatchString(p)
	}
	if !ok {
		return nil, nil, fmt.Errorf("the parents of %s cannot be read from what git printed", sha)
	}
	return parents, message, nil
}

// leadCommitWords is a commit's subject and the rest of its message, of what git printed as "%s%x00%b".
func leadCommitWords(message []byte, sha string) (subject, body string, err error) {
	s, rest, ok := strings.Cut(string(message), "\x00")
	if !ok || strings.Contains(rest, "\x00") || !utf8.Valid(message) {
		return "", "", fmt.Errorf("the message of %s cannot be read: it holds a NUL byte or is not UTF-8", sha)
	}
	return s, rest, nil
}
