package round

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/seal"
)

// The finding headings: what a `### ` heading may be, and the ids the findings are closed by.

var (
	mergeAdvKeysOrdinal = regexp.MustCompile(`^([0-9]+)\.md$`)
	mergeAdvKeysCross   = regexp.MustCompile(`^cross-([0-9]+)\.md$`)
	mergeAdvKeysMerged  = regexp.MustCompile(`^shard_tool_use_ids:[ \t\r\v\f]+.*[A-Za-z0-9-]+=[A-Za-z0-9_]+`)
	mergeAdvKeysPass    = regexp.MustCompile(`-adversarial-p[0-9].*\.md$`)
)

// mergeAdvKeysOwn is the shard file a file is keyed as: its name, a draft's ending dropped, the ordinal read
// as a number.
func mergeAdvKeysOwn(file string) string {
	own := strings.TrimSuffix(file[strings.LastIndex(file, "/")+1:], ".draft")
	if m := mergeAdvKeysOrdinal.FindStringSubmatch(own); m != nil {
		return mergeAdvNumber(m[1]) + ".md"
	}
	if m := mergeAdvKeysCross.FindStringSubmatch(own); m != nil {
		return "cross-" + mergeAdvNumber(m[1]) + ".md"
	}
	return own
}

// mergeAdvKeysReserved: under `## Findings` a `### ` heading is a finding and carries a severity word.
func mergeAdvKeysReserved(p MergeAdvParsed, file string) string {
	if p.NoSeverity == 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d is a `### ` heading under `## Findings` with no severity word; there a `### ` heading is reserved for a finding and carries one of CRITICAL / MAJOR / MINOR / NIT, UPPERCASE (FINDING GRAMMAR in %s) -- move it under its own `## ` section, or demote it to `#### `",
		file, p.NoSeverity, mergeAdvHdrGrammar)
}

// mergeAdvKeysIDs asks, on the convergence axis alone, that every CRITICAL and MAJOR finding has an id, that
// no id stands twice in the file at any severity, that no fence is open at its end, and that no `## Shard: `
// line keys the findings after it under another file.
func mergeAdvKeysIDs(p MergeAdvParsed, file, axis string) string {
	if axis != MergeAdvAxisConvergence {
		return ""
	}
	for _, f := range p.Findings {
		if f.ID == "" && (f.Severity == "CRITICAL" || f.Severity == "MAJOR") {
			return fmt.Sprintf("%s:%d is a %s finding heading from which no finding id is derived (FINDING GRAMMAR, THE FINDING ID, in %s) -- write it in the keyed form `### F-<n> — %s — <title>`: J3 (%s) closes a MAJOR only by a `source: <shard>#<id>` token keyed on that id, so a keyless heading can never be closed",
				file, f.Line, f.Severity, mergeAdvHdrGrammar, f.Severity, mergeAdvHdrJoinRule)
		}
	}
	first := map[string]int{}
	for _, f := range p.Findings {
		if f.ID == "" {
			continue
		}
		if at, seen := first[f.ID]; seen {
			return fmt.Sprintf("%s:%d repeats finding id %s of the heading at line %d (FINDING GRAMMAR, THE FINDING ID, in %s) -- give each finding its own id in the keyed form `### F-<n> — MAJOR — <title>`: J3 (%s) closes a MAJOR only by a `source: <shard>#<id>` token keyed on that id, and one token cannot close two findings",
				file, f.Line, f.ID, at, mergeAdvHdrGrammar, mergeAdvHdrJoinRule)
		}
		first[f.ID] = f.Line
	}
	if p.OpenFence != 0 {
		return fmt.Sprintf("%s:%d opens a fence that is still open at end of file (FINDING GRAMMAR in %s) -- close it with a bare run of its own character: J3 (%s) reads the merged shards as one text, so an open fence hides every later shard's findings from it",
			file, p.OpenFence, mergeAdvHdrGrammar, mergeAdvHdrJoinRule)
	}
	own := mergeAdvKeysOwn(file)
	for _, s := range p.Shards {
		if s.File != own {
			return fmt.Sprintf("%s:%d is a `## Shard: ` heading, which J3 (%s) reads as shard file %s, not this shard's own %s (FINDING GRAMMAR, THE FINDING ID, in %s) -- remove it, or retitle it so it does not open `## Shard: `: the merge writes each shard's own `## Shard:` heading, and in the merged pass every finding after this line keys as %s#<id>, which no `source: %s#<id>` token closes",
				file, s.Line, mergeAdvHdrJoinRule, s.File, own, mergeAdvHdrGrammar, s.File, own)
		}
	}
	return ""
}

// mergeAdvKeysIsMerged: a line of the pass is the field only a merge writes, with at least one id in it.
func mergeAdvKeysIsMerged(data []byte) bool {
	for _, l := range mergeAdvLines(data) {
		if mergeAdvKeysMerged.MatchString(l) {
			return true
		}
	}
	return false
}

// mergeAdvKeysSeries reads the series and the pass off a pass file's name; both "" for a name that is not
// `<stem>-adversarial-p<M>.md`.
func mergeAdvKeysSeries(name string) (stem, pass string) {
	if !mergeAdvKeysPass.MatchString(name) {
		return "", ""
	}
	const mid = "-adversarial-p"
	i := strings.LastIndex(name, mid)
	return name[:i], strings.TrimSuffix(name[i+len(mid):], ".md")
}

// mergeAdvKeysCarries: one line of the file is exactly want.
func mergeAdvKeysCarries(data []byte, want string) bool {
	for _, l := range mergeAdvLines(data) {
		if l == want {
			return true
		}
	}
	return false
}

// mergeAdvKeysShaOf is the sha256 of bytes in lower-case hex.
func mergeAdvKeysShaOf(data []byte) string { return seal.Sha(data) }
