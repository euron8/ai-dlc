package update

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerListedID is one entry that has an id.
type ledgerListedID struct {
	ID     string
	Closed bool
}

// ledgerNoID is an entry with no id, by its whole opening line: a label is cut at a dash, which can drop an
// id. Line counts from 1.
type ledgerNoID struct {
	Line int
	Text string
}

// ledgerStrayID is a line that leads with an id and opens no entry of that id. Line counts from 1.
type ledgerStrayID struct {
	Line int
	ID   string
}

// ledgerIDList is what a ledger says of the ids in it.
type ledgerIDList struct {
	Listed []ledgerListedID // every entry with an id, in the order of the ledger
	NoID   []ledgerNoID
	Stray  []ledgerStrayID
}

// ledgerIDs lists the ids of a ledger. says holds one answer per line of doc. An entry is closed when
// re-verification skips it, or when a title that wraps ends on a close that rotation takes.
func ledgerIDs(doc []byte, says []ledgerArchives) ledgerIDList {
	closes := make([]ledgerCloses, len(says))
	for i, s := range says {
		closes[i] = s.ledgerCloses
	}
	lines := record.LedgerSplit(doc)
	var out ledgerIDList
	var adopted []int
	listed := map[int]string{} // the id an entry is listed with, by the index of its opening line
	for _, e := range ledgerItems(doc, closes) {
		adopted = append(adopted, e.Adopted...)
		id := record.LedgerEntryID(e.Label)
		if id == "" {
			out.NoID = append(out.NoID, ledgerNoID{e.At + 1, lines[e.At]})
			continue
		}
		listed[e.At] = id
		// Every other close that lets an entry leave is one re-verification takes too: each archive pattern is
		// its close pattern with the bold made mandatory.
		closed := e.Closed || slices.ContainsFunc(says[e.At:e.End], func(s ledgerArchives) bool { return s.WrappedTitleEnd })
		out.Listed = append(out.Listed, ledgerListedID{id, closed})
	}
	for i, l := range lines {
		if id := ledgerLeadID(l); id != "" && id != listed[i] && !slices.Contains(adopted, i) {
			out.Stray = append(out.Stray, ledgerStrayID{i + 1, id})
		}
	}
	return out
}

// ledgerLeadID is the id a line leads with: the first one in it, when what stands before it holds bold, a
// backtick or '#' and no two ASCII letters side by side. An id after a word is a mention, and one with no
// mark is prose. "" for a line that leads with none.
func ledgerLeadID(line string) string {
	letters := false // two ASCII letters side by side stand before this place
	for i := 0; i < len(line) && !letters; i++ {
		rest := line[i:]
		if (strings.HasPrefix(rest, "PC-") || strings.HasPrefix(rest, "BL-")) && (i == 0 || !base.IsAlnumC(line[i-1])) {
			if id := record.LedgerEntryID(rest); id != "" {
				lead := line[:i]
				if strings.Contains(lead, "**") || strings.ContainsAny(lead, "`#") {
					return id
				}
				return ""
			}
		}
		letters = i > 0 && base.IsAlphaC(line[i-1]) && base.IsAlphaC(line[i])
	}
	return ""
}
