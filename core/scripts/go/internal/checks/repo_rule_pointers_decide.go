package checks

import (
	"bytes"

	"ai-dlc/internal/base"
)

// RepoRuleBodyPointers is the rule bodies a text sends its reader to: one file name for each sentence that is
// the words READ AND FOLLOW, one space and the body's path in backticks, in the order they stand, a repeated
// one repeated. nil when the text holds none.
func RepoRuleBodyPointers(text []byte) (names []string) {
	const open, name, end = "READ AND FOLLOW `rule-bodies/", "rule-", ".md`"
	for {
		_, rest, found := bytes.Cut(text, []byte(open+name))
		if !found {
			return names
		}
		text = rest
		n := 0
		for n < len(rest) && base.IsDigitC(rest[n]) {
			n++
		}
		if n > 0 && bytes.HasPrefix(rest[n:], []byte(end)) {
			names = append(names, name+string(rest[:n])+end[:len(end)-1])
		}
	}
}
