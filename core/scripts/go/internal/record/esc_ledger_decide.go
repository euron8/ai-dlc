package record

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// A push-candidate id opens a ledger heading (`## ` or `### `) or a bold list row (`- **`). The id is the
// whole run of capitals, digits and dashes there.
var escLedgerHeadRE = regexp.MustCompile(`^(?:#{2,3} |- \*\*)(PC-S[0-9]+-[A-Z0-9-]+)`)

// EscLedgerHeadingIDs is the push-candidate ids a ledger text carries as headings or bold list rows, in file
// order, each once.
func EscLedgerHeadingIDs(text []byte) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		if m := escLedgerHeadRE.FindStringSubmatch(line); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}
