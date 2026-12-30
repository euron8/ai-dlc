package state

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/round"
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

// archPassField is the value of a key in a pass's provenance block, without the CR of a CRLF line end.
func archPassField(text, key string) string {
	return strings.TrimSuffix(round.ConvBlockField([]byte(text), key), "\r")
}

// archShaCut is a value cut to the length a sha is shown at.
func archShaCut(v string) string {
	if r := []rune(v); len(r) > 12 {
		return string(r[:12])
	}
	return v
}

// archShownSha is an artifact sha as the inventory shows it. Of a list of `<stem>@<sha>` pairs each sha is cut and each
// stem stays whole, for a cut of the whole list would show little but the first stem. A comment behind the pairs, from
// a word that opens with `#`, is left out. Any other value is cut as one, a single pair too.
func archShownSha(v string) string {
	words := base.FieldsAwk(v)
	if i := slices.IndexFunc(words, func(w string) bool { return strings.HasPrefix(w, "#") }); i >= 0 {
		words = words[:i]
	}
	if len(words) < 2 {
		return archShaCut(v)
	}
	for i, w := range words {
		stem, sha, ok := round.ConvShaPair(w)
		if !ok {
			return archShaCut(v)
		}
		words[i] = stem + archShaCut(sha)
	}
	return strings.Join(words, " ")
}

// archInventoryLine is one record's line of the inventory.
func archInventoryLine(name, text string, kind archRecordKind) string {
	if kind == archPassRecord {
		verdict := archPassField(text, "verdict")
		if verdict == "" {
			verdict = "none recorded"
		}
		return fmt.Sprintf("- `%s` -- verdict: %s; artifact_sha: %s\n", name, verdict, archShownSha(archPassField(text, "artifact_sha")))
	}
	sources, count := 0, map[string]int{}
	for _, l := range retroLines(text) {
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
