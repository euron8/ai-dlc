package update

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerCloses is what the close grammar says of one line of a ledger: whether it closes the entry it opens,
// and whether it closes the entry it stands in.
type ledgerCloses struct{ Entry, Body bool }

// ledgerReceipt is one receipt of an open entry. Ord and Of count the entry's receipts from 1; both are 0
// for an entry that has an id and no receipt, which is asked about by name alone.
type ledgerReceipt struct {
	Entry   string
	Ord, Of int
	Text    string // what follows "verify:"
	Wide    bool   // it ends in a character that is a space in some locales only
}

const ledgerDash = " \u2014 "

// ledgerReceiptRe opens a receipt's line. A receipt that stands anywhere else in a line is a mention.
var ledgerReceiptRe = regexp.MustCompile("^[ \t]*(?:<br[ \t]*/?[ \t]*>)?[ \t]*[-*]?[ \t]*`?verify:[ \t]*")

// ledgerLabelCut cuts a title at its first dash that stands outside parentheses.
func ledgerLabelCut(l string) string {
	for from := 0; ; {
		at := strings.Index(l[from:], ledgerDash)
		if at < 0 {
			return l
		}
		pre := l[:from+at]
		if strings.Count(pre, "(") <= strings.Count(pre, ")") {
			return pre
		}
		from += at + 1
	}
}

// ledgerLabel is the name an entry goes by: its title without the marks that open it, up to the first dash.
func ledgerLabel(shape, line string) string {
	if shape == "heading" {
		line = strings.TrimLeft(strings.TrimLeft(line, "#"), base.Blanks)
	} else {
		line = strings.TrimPrefix(strings.TrimPrefix(line, "- "), "**")
		line, _, _ = strings.Cut(line, "**")
	}
	line = strings.TrimRightFunc(ledgerLabelCut(line), base.IsSpaceEither)
	return strings.ReplaceAll(line, "`", "")
}

// ledgerItem is one entry of a ledger.
type ledgerItem struct {
	Label   string // the name it goes by, which a backticked-id line below it may give
	Closed  bool
	At, End int             // the index of its opening line and of the line after its last
	Adopted []int           // the indexes of the backticked-id lines that gave it its label
	Texts   []ledgerReceipt // its receipts, with Text and Wide alone
}

// ledgerItems lists every entry of a ledger, open and closed, in order. closes holds one answer per line of
// doc. A fence hides no receipt and no close: only the opening of an entry is judged by fences.
func ledgerItems(doc []byte, closes []ledgerCloses) []ledgerItem {
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	var out []ledgerItem
	for i, l := range lines {
		f := facts[i]
		if f.Shape != "" {
			out = append(out, ledgerItem{Label: ledgerLabel(f.Shape, l), Closed: closes[i].Entry, At: i, End: i + 1})
			continue
		}
		if len(out) == 0 {
			continue
		}
		e := &out[len(out)-1]
		e.End = i + 1
		if f.RelabelID != "" && e.Label != "" && record.LedgerEntryID(e.Label) == "" {
			e.Label = f.RelabelID
			e.Adopted = append(e.Adopted, i)
			continue
		}
		e.Closed = e.Closed || closes[i].Body
		if m := ledgerReceiptRe.FindString(l); m != "" {
			t := strings.TrimRightFunc(l[len(m):], base.IsSpaceEither)
			t = strings.TrimRightFunc(strings.TrimRight(t, "`"), base.IsSpaceEither)
			c := base.TrimRightSpaceC(strings.TrimRight(base.TrimRightSpaceC(l[len(m):]), "`"))
			e.Texts = append(e.Texts, ledgerReceipt{Text: t, Wide: t != c})
		}
	}
	return out
}

// ledgerReceipts lists the receipts of every open entry in the order of the ledger.
func ledgerReceipts(doc []byte, closes []ledgerCloses) []ledgerReceipt {
	var out []ledgerReceipt
	for _, e := range ledgerItems(doc, closes) {
		if e.Label == "" || e.Closed {
			continue
		}
		for i, t := range e.Texts {
			t.Entry, t.Ord, t.Of = e.Label, i+1, len(e.Texts)
			out = append(out, t)
		}
		if len(e.Texts) == 0 && record.LedgerEntryID(e.Label) != "" {
			out = append(out, ledgerReceipt{Entry: e.Label})
		}
	}
	return out
}

// The verbs of a receipt.
const (
	ledgerVerbLacks  = "theirs_lacks"
	ledgerVerbHas    = "theirs_has"
	ledgerVerbSh     = "sh"
	ledgerVerbManual = "manual"
)

// ledgerDirective cuts a receipt into its verb, without the marks a writer put around it, and the rest.
func ledgerDirective(text string) (verb, rest string) {
	verb, rest, _ = strings.Cut(text, " ")
	return strings.TrimFunc(verb, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_')
	}), rest
}

// ledgerAnchor is a receipt that looks for text in one file of the release.
type ledgerAnchor struct {
	Path  string
	Shown string   // the texts as the ledger writes them, without the outer quotes
	Texts []string // each must be there for the file to have the anchor
}

var ledgerQuoteGap = regexp.MustCompile(`" *"`)

// ledgerAnchorOf reads the rest of a theirs_has or theirs_lacks receipt. A non-empty why says what is wrong
// with it.
func ledgerAnchorOf(rest string) (a ledgerAnchor, why string) {
	path, sub, _ := strings.Cut(rest, " ")
	wide := strings.TrimFunc(sub, base.IsSpaceEither) != base.TrimSpaceC(sub)
	sub = strings.TrimPrefix(strings.TrimLeftFunc(sub, base.IsSpaceEither), `"`)
	sub = strings.TrimSuffix(strings.TrimRightFunc(sub, base.IsSpaceEither), `"`)
	a = ledgerAnchor{Path: path, Shown: sub}
	for _, t := range ledgerQuoteGap.Split(sub, -1) {
		if t != "" {
			a.Texts = append(a.Texts, t)
		}
	}
	switch {
	case path == "" || len(a.Texts) == 0:
		return a, "the receipt names no file, or no text to look for in it"
	case wide:
		return a, "beside the text stands a character that only some locales take for a space; remove it"
	case strings.Contains(path, `\`):
		return a, "the path holds a backslash; a path is matched as it is written, so write it bare"
	case strings.Contains(sub, `\`):
		return a, "the text holds a backslash; text is matched as it is written, so write quotes and backticks bare, or use `verify: sh`"
	}
	return a, ""
}

func (a ledgerAnchor) in(text string) bool {
	for _, t := range a.Texts {
		if !strings.Contains(text, t) {
			return false
		}
	}
	return true
}

// ledgerAnchorVerdict is what the two releases say of an anchor.
type ledgerAnchorVerdict int

const (
	ledgerAnchorClosed    ledgerAnchorVerdict = iota // the release changed the answer
	ledgerAnchorVacuous                              // the receipt could never have read as live
	ledgerAnchorLive                                 // live, and base differs from it or cannot
	ledgerAnchorUndecided                            // live, and the pull moved neither side
	ledgerAnchorNearMiss                             // the fix came in with another spelling
	ledgerAnchorNowhere                              // in neither release: live only if the project has the text
)

// ledgerJudgeAnchor compares the file at base and at theirs. near is the other spelling, with
// ledgerAnchorNearMiss.
func ledgerJudgeAnchor(verb string, a ledgerAnchor, atBase, atTheirs string) (v ledgerAnchorVerdict, near string) {
	was, is := a.in(atBase), a.in(atTheirs)
	if verb == ledgerVerbHas {
		switch {
		case is && was:
			return ledgerAnchorUndecided, ""
		case is:
			return ledgerAnchorLive, ""
		case was:
			return ledgerAnchorClosed, ""
		}
		return ledgerAnchorVacuous, ""
	}
	switch {
	case is && was:
		return ledgerAnchorVacuous, ""
	case is:
		return ledgerAnchorClosed, ""
	case was:
		return ledgerAnchorLive, ""
	}
	if len(a.Texts) == 1 && a.Texts[0] == a.Shown {
		for _, s := range ledgerSpellings(a.Shown) {
			if strings.Contains(atTheirs, s) && !strings.Contains(atBase, s) {
				return ledgerAnchorNearMiss, s
			}
		}
	}
	return ledgerAnchorNowhere, ""
}

// ledgerSpellings are the near spellings of an anchor, itself left out: '_' and '-' exchanged, and a colon
// at the end left off.
func ledgerSpellings(a string) []string {
	swapped := strings.NewReplacer("_", "-", "-", "_").Replace(a)
	all := []string{swapped, strings.TrimSuffix(a, ":"), strings.TrimSuffix(swapped, ":")}
	slices.Sort(all)
	return slices.DeleteFunc(slices.Compact(all), func(s string) bool { return s == "" || s == a })
}
