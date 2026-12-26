package round

import (
	"ai-dlc/internal/base"

	"strings"
)

// A serial opening pass of the chain-of-evidence review has no review shard: one reviewer wrote the pass file,
// and every finding of it that is CRITICAL or MAJOR is owed a repaired or escalated entry naming it as source.

// The block a skill writes about its own invocation; its lines are no findings.
const (
	joinCoeProvenance    = "SKILL_INVOCATION_" + "PROVENANCE v1"
	joinCoeProvenanceEnd = "SKILL_INVOCATION_" + "PROVENANCE_END"
)

// joinCoePassName is the serial pass's file name.
func joinCoePassName(pass string) string { return "coe-adversarial-p" + pass + ".md" }

// joinCoeKeys is the id of every finding of a serial pass file that is owed an entry: a third-level heading
// under `## Findings`, outside code fences and the provenance block, that holds CRITICAL or MAJOR anywhere and
// has an id. Each id once, in order.
func joinCoeKeys(pass []byte) (keys []string) {
	var fence mergeReviewFence
	skip, findings := false, false
	seen := map[string]bool{}
	for _, l := range joinFieldLines(pass) {
		if joinIndex(l, joinCoeProvenanceEnd) >= 0 {
			skip = false
			continue
		}
		if joinIndex(l, joinCoeProvenance) >= 0 {
			skip = true
			continue
		}
		if skip || fence.Skip(l) {
			continue
		}
		if joinHasPrefix(l, "## ") {
			findings = strings.TrimRight(l, base.Blanks) == "## Findings"
			continue
		}
		if !joinHasPrefix(l, "### ") || !findings || joinIndex(l, "CRITICAL") < 0 && joinIndex(l, "MAJOR") < 0 {
			continue
		}
		if id, ok := MergeFindingID(l); ok && !seen[id] {
			seen[id] = true
			keys = append(keys, id)
		}
	}
	return keys
}

// joinCoeLabel reads a `<word>:` line: blanks and hyphens, then emphasis marks, the word in lower case,
// emphasis marks, a colon. rest is what follows the colon.
func joinCoeLabel(line, word string) (rest string, ok bool) {
	i := 0
	for i < len(line) && (base.IsSpaceC(line[i]) || line[i] == '-') {
		i++
	}
	mark := func() {
		for i < len(line) && (line[i] == '*' || line[i] == '_' || line[i] == '`') {
			i++
		}
	}
	mark()
	if !joinHasPrefix(line[i:], word) {
		return "", false
	}
	i += len(word)
	mark()
	if i >= len(line) || line[i] != ':' {
		return "", false
	}
	return line[i+1:], true
}

// joinCoeClosed is every source token, by its last name, of the parts' entries that are repaired or escalated.
// An entry's source line stands above its disposition line; a heading or a shard marker ends the entry.
func joinCoeClosed(parts []joinFile) map[string]bool {
	closed := map[string]bool{}
	for _, p := range parts {
		src := ""
		for _, l := range joinFieldLines(p.Data) {
			if joinHasPrefix(l, "### ") || joinHasPrefix(l, "<!-- shard:") {
				src = ""
				continue
			}
			if rest, ok := joinCoeLabel(l, "source"); ok {
				src = rest
				continue
			}
			rest, ok := joinCoeLabel(l, "disposition")
			if !ok {
				continue
			}
			v := strings.TrimLeft(joinStrip(base.LowerASCII(rest), "*_`"), base.Blanks)
			n := 0
			for n < len(v) && (v[n] >= 'a' && v[n] <= 'z' || v[n] == '-') {
				n++
			}
			if v = v[:n]; (v == "repaired" || v == "escalated") && src != "" {
				for _, t := range joinCoeTokens(src) {
					closed[joinBase(t)] = true
				}
			}
			src = ""
		}
	}
	return closed
}

// joinCoeTokens splits a source line's value at blanks, commas and semicolons.
func joinCoeTokens(s string) (out []string) {
	at := -1
	for i := 0; i <= len(s); i++ {
		if i < len(s) && !base.IsSpaceC(s[i]) && s[i] != ',' && s[i] != ';' {
			if at < 0 {
				at = i
			}
			continue
		}
		if at >= 0 {
			out = append(out, s[at:i])
			at = -1
		}
	}
	return out
}

// joinCoeOpen is the refusal for each owed finding of the serial pass that no entry closes.
func joinCoeOpen(pass string, passFile []byte, parts []joinFile) (refusals []string) {
	closed := joinCoeClosed(parts)
	name := joinCoePassName(pass)
	for _, k := range joinCoeKeys(passFile) {
		if !closed[name+"#"+k] {
			refusals = append(refusals, name+"#"+k+" is a CRITICAL/MAJOR finding of the serial pass "+pass+" that no repaired or escalated entry names as its source: (the pass-"+pass+" join, arm P1J, fails it)")
		}
	}
	return refusals
}
