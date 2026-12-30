package record

import (
	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The two texts by which a release names an id of a project's own ledger: the id itself, and the message
// line that says the release does not discharge it. One reader and one writer, for the release steps, the
// rule that judges a release's messages and the engine that reads them. A line here is one line without its
// newline. Every class is ASCII and is read byte by byte.

// ClaimCandidateIDPattern is what a candidate id looks like: PC-S and digits, then any number of slugs.
const ClaimCandidateIDPattern = `PC-S[0-9]+(-[A-Za-z0-9_.-]+)*`

// claimNotDischargedOpen opens the message line that names an id the release does not discharge.
const claimNotDischargedOpen = "Not-discharged: "

var (
	claimIDRe    = regexp.MustCompile(ClaimCandidateIDPattern)
	claimIDAllRe = regexp.MustCompile(`^` + ClaimCandidateIDPattern + `$`)
	claimIDTail  = regexp.MustCompile(`[-_.]+$`)
	// claimNearRe reads a line already in small letters.
	claimNearRe = regexp.MustCompile("^[\t-\r >*-]*`?not[\t-\r _-]*discharg")
)

// ClaimCandidateID says whether s is a candidate id and nothing else.
func ClaimCandidateID(s string) bool { return claimIDAllRe.MatchString(s) }

// ClaimCandidateIDs returns the candidate ids a text names, each once, in the order they first appear. An
// id that follows a letter, a digit, '_' or '-' is part of a longer word and is not one; '-', '_' and '.'
// at the end of a match belong to the sentence around it.
func ClaimCandidateIDs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range claimIDRe.FindAllStringIndex(text, -1) {
		if m[0] > 0 {
			if c := text[m[0]-1]; base.IsAlnumC(c) || c == '_' || c == '-' {
				continue
			}
		}
		id := claimIDTail.ReplaceAllString(text[m[0]:m[1]], "")
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ClaimNotDischargedLine is the message line that names an id the release does not discharge.
func ClaimNotDischargedLine(id string) string { return claimNotDischargedOpen + id }

// ClaimNotDischarged reads that line: the id, and ok when the line is exactly in that form.
func ClaimNotDischarged(line string) (id string, ok bool) {
	if len(line) <= len(claimNotDischargedOpen) || line[:len(claimNotDischargedOpen)] != claimNotDischargedOpen {
		return "", false
	}
	id = line[len(claimNotDischargedOpen):]
	if !ClaimCandidateID(id) {
		return "", false
	}
	return id, true
}

// ClaimNotDischargedNearMiss says whether a line opens as that line does, in any letter case and behind any
// quote or list marks, and is not in its exact form. A reader of the exact form takes such a line for a
// plain mention of the id.
func ClaimNotDischargedNearMiss(line string) bool {
	if _, ok := ClaimNotDischarged(line); ok {
		return false
	}
	return claimNearRe.MatchString(base.LowerASCII(line))
}
