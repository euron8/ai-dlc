package update

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Entries that give no row of their own, or lost the one they had: a bold line that was read as a title, a
// fence left open, a receipt in the middle of a line.

// ledgerSwallowKind is how an entry was cut off.
type ledgerSwallowKind int

const (
	ledgerSwallowColon   ledgerSwallowKind = iota // a bold line that ends in a colon was read as a title
	ledgerSwallowCapture                          // a bold line took the only receipt of the entry above it
	ledgerSwallowFence                            // an entry opened inside a fence the entry above left open
	ledgerSwallowOpen                             // a fence is open at the end of the ledger
)

type ledgerSwallow struct {
	Entry    string // the line that opened an entry
	Above    string // the entry above it, "" for none
	Kind     ledgerSwallowKind
	Captured bool // a receipt stands below it
}

var ledgerTailParens = regexp.MustCompile(`[\t-\r ]*\(.*\)[\t-\r ]*$`)

func ledgerLabelHasID(label string) bool {
	return record.LedgerEntryID(ledgerTailParens.ReplaceAllString(label, "")) != ""
}

// ledgerSwallows lists the entries that were cut off, in the order of the ledger.
func ledgerSwallows(doc []byte, closes []ledgerCloses) []ledgerSwallow {
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	type entry struct {
		label                   string
		bullet, receipt, closed bool
	}
	var (
		out      []ledgerSwallow
		now, ids entry // ids is the last entry above now that has an id
	)
	flush := func() {
		if now.label == "" || !now.bullet || ledgerLabelHasID(now.label) {
			return
		}
		s := ledgerSwallow{Entry: now.label, Above: ids.label, Captured: now.receipt}
		if strings.HasSuffix(now.label, ":") {
			out = append(out, s)
		} else if now.receipt && ids.label != "" && !ids.receipt && !ids.closed {
			s.Kind = ledgerSwallowCapture
			out = append(out, s)
		}
	}
	for i, l := range lines {
		f := facts[i]
		if f.RelabelID != "" && now.label != "" && record.LedgerEntryID(now.label) == "" {
			now.label = f.RelabelID
			continue
		}
		if f.Shape != "" {
			flush()
			if now.label != "" && ledgerLabelHasID(now.label) {
				ids = now
			}
			above := now.label
			now = entry{label: ledgerLabel(f.Shape, l), bullet: f.Shape == "bullet"}
			if f.FenceReset {
				out = append(out, ledgerSwallow{Entry: now.label, Above: above, Kind: ledgerSwallowFence})
			}
			continue
		}
		now.receipt = now.receipt || ledgerReceiptRe.MatchString(l)
		now.closed = now.closed || closes[i].Body
	}
	flush()
	if now.label != "" && ledgerEndsInFence(doc) {
		out = append(out, ledgerSwallow{Entry: now.label, Kind: ledgerSwallowOpen})
	}
	return out
}

// ledgerEndsInFence asks the entry grammar about one more line below the last.
func ledgerEndsInFence(doc []byte) bool {
	more := append([]byte(nil), doc...)
	if len(more) > 0 && more[len(more)-1] != '\n' {
		more = append(more, '\n')
	}
	facts := record.LedgerLines(append(more, "x\n"...))
	return facts[len(facts)-1].InFence
}

// ledgerMidLine is a receipt that stands in the middle of a line, in an open entry that has no other.
type ledgerMidLine struct {
	Entry string
	Line  int
	Verb  string
}

var (
	ledgerCodeSpan = regexp.MustCompile("`[^`]*`")
	ledgerComment  = regexp.MustCompile(`<!--(?:[^-]|-[^-])*-->`)
	ledgerMidRe    = regexp.MustCompile(`verify:[ \t]*(sh|manual|theirs_has|theirs_lacks)(?:[^A-Za-z0-9_]|$)`)
)

// ledgerMidLines lists them. A receipt quoted in backticks, in a comment, in a fence or in a quotation is a
// mention.
func ledgerMidLines(doc []byte, closes []ledgerCloses) []ledgerMidLine {
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	var (
		out  []ledgerMidLine
		now  ledgerMidLine
		skip bool // closed, or has a receipt on a line of its own
	)
	flush := func() {
		if now.Entry != "" && !skip && now.Line > 0 {
			out = append(out, now)
		}
	}
	for i, l := range lines {
		f := facts[i]
		if f.RelabelID != "" && now.Entry != "" && record.LedgerEntryID(now.Entry) == "" {
			now.Entry = f.RelabelID
			continue
		}
		if f.Shape != "" {
			flush()
			now, skip = ledgerMidLine{Entry: ledgerLabel(f.Shape, l)}, closes[i].Entry
			continue
		}
		skip = skip || closes[i].Body
		if f.InFence {
			continue
		}
		if ledgerReceiptRe.MatchString(l) {
			skip = true
			continue
		}
		if now.Line > 0 || strings.HasPrefix(strings.TrimLeft(l, base.Blanks), ">") {
			continue
		}
		if m := ledgerMidRe.FindStringSubmatch(ledgerComment.ReplaceAllString(ledgerCodeSpan.ReplaceAllString(l, ""), "")); m != nil {
			now.Line, now.Verb = i+1, m[1]
		}
	}
	flush()
	return out
}
