package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerDigestOpen and a digest in backticks are the whole line by which a filed block is found again.
const ledgerDigestOpen = "Block digest: "

func ledgerDigestLine(digest string) string { return ledgerDigestOpen + "`" + digest + "`" }

// ledgerFileID says why id cannot name a new entry, "" when it can: a sprint's id with more than the sprint, which both readers
// of an id, the entry grammar's and the one of a release's text, give back whole.
func ledgerFileID(id string) string {
	if ledgerSprintOf(id) == "" || record.LedgerEntryID(id) != id || !slices.Equal(record.ClaimCandidateIDs(id), []string{id}) {
		return base.ShownName(id) + " is no id for a candidate; write PC-S<N>-<SLUG>"
	}
	return ""
}

// ledgerFiledAs is the entry of doc that holds the block's digest line. An entry without an id gives its opening line's
// number. The line above the first entry is in none.
func ledgerFiledAs(doc []byte, digest string) (entry string, filed bool) {
	facts := record.LedgerLines(doc)
	for i, l := range record.LedgerSplit(doc) {
		if facts[i].Shape != "" {
			if entry = strings.TrimPrefix(facts[i].ID, "`"); entry == "" {
				entry = fmt.Sprintf("the entry at line %d", i+1)
			}
		}
		if entry != "" && strings.TrimRight(l, " \t\r") == ledgerDigestLine(digest) {
			return entry, true
		}
	}
	return "", false
}

// ledgerHoldsID says whether an entry of doc, or a line that leads with an id, has this one in any letter case, or a line that opens
// an entry names it further on.
func ledgerHoldsID(doc []byte, id string) bool {
	same := func(other string) bool { return base.EqualFoldASCII(strings.TrimPrefix(other, "`"), id) }
	facts := record.LedgerLines(doc)
	for i, l := range record.LedgerSplit(doc) {
		if facts[i].Shape != "" && slices.ContainsFunc(record.ClaimCandidateIDs(l), same) {
			return true
		}
	}
	ids := ledgerIDs(doc, ledgerGrammarSays(doc))
	return slices.ContainsFunc(ids.Listed, func(e ledgerListedID) bool { return same(e.ID) }) ||
		slices.ContainsFunc(ids.Stray, func(s ledgerStrayID) bool { return same(s.ID) })
}

// ledgerWithBlock is doc with one open entry for the block added at its end. blocks are the rows of one digest: the
// same block in more than one extension is one entry. A heading stands behind its path, never at the start of a line,
// where a close or an entry could be read from it, and one that is not plain text is quoted: the ledger must stay text.
func ledgerWithBlock(doc []byte, id, release string, blocks []LedgerBlock) []byte {
	text := string(doc)
	if text == "" {
		text = "# Push-candidate ledger\n"
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n## %s\n\nDrained from the extensions of this project, held against release %s:\n\n", text, id, release)
	for _, k := range blocks {
		fmt.Fprintf(&b, "%s, block %d, %s\n", k.Path, k.Index, base.ShownName(k.Heading))
	}
	fmt.Fprintf(&b, "\n%s\n\nverify: manual\n", ledgerDigestLine(blocks[0].Digest))
	return []byte(b.String())
}
