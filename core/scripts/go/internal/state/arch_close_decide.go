package state

import (
	"fmt"
	"sort"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The inventory of an architecture step's records in its changelog.

type archRecordKind int

const (
	archNoRecord archRecordKind = iota
	archPassRecord
	archRepairRecord
)

// archRecordOf tells a record of the architecture step by its file's name.
func archRecordOf(name string) archRecordKind {
	stem, ok := strings.CutSuffix(name, ".md")
	if !ok {
		return archNoRecord
	}
	const spine = "ARCHITECTURE-SPINE-"
	if strings.HasPrefix(stem, spine+"adversarial-p") {
		return archPassRecord
	}
	for _, p := range []string{spine, "architecture-"} {
		if rest, ok := strings.CutPrefix(stem, p); ok && strings.Contains(rest, "repair-p") {
			return archRepairRecord
		}
	}
	return archNoRecord
}

var archDispositionRe = regexp.MustCompile(`^- disposition: *([A-Za-z_-]*)`)

// archField is the value of a record's last line with that key.
func archField(lines []string, key string) string {
	v := ""
	for _, l := range lines {
		if rest, ok := strings.CutPrefix(l, key+":"); ok {
			v = strings.TrimLeft(strings.TrimSuffix(rest, "\r"), " ")
		}
	}
	return v
}

// archInventoryLine is one record's line of the inventory.
func archInventoryLine(name, text string, kind archRecordKind) string {
	lines := retroLines(text)
	if kind == archPassRecord {
		verdict, sha := archField(lines, "verdict"), []rune(archField(lines, "artifact_sha"))
		if verdict == "" {
			verdict = "none recorded"
		}
		if len(sha) > 12 {
			sha = sha[:12]
		}
		return fmt.Sprintf("- `%s` -- verdict: %s; artifact_sha: %s\n", name, verdict, string(sha))
	}
	sources, count := 0, map[string]int{}
	for _, l := range lines {
		if strings.HasPrefix(l, "- source:") {
			sources++
		}
		if m := archDispositionRe.FindStringSubmatch(l); m != nil {
			if m[1] == "" {
				m[1] = "(none)"
			}
			count[m[1]]++
		}
	}
	var parts []string
	for word, n := range count {
		parts = append(parts, fmt.Sprintf("%s=%d", word, n))
	}
	sort.Strings(parts)
	if len(parts) == 0 {
		parts = []string{"none recorded"}
	}
	return fmt.Sprintf("- `%s` -- %d entries; dispositions: %s\n", name, sources, strings.Join(parts, ", "))
}

const archRecordsHeading = "## Records (architecture close)"

// archHasRecords: the changelog already carries the section, under this heading or the one the program before
// this verb wrote.
func archHasRecords(changelog string) bool {
	for _, l := range retroLines(changelog) {
		if l == archRecordsHeading || l == "## Records (architecture-close"+".sh)" {
			return true
		}
	}
	return false
}
