package update

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ledgerMaxKept is how many entries may stay before a rotation warns that open work piles up. It never
// refuses: rotation is what makes the ledger smaller.
const ledgerMaxKept = 150

// ledgerRetained marks an entry kept as a copy of its first text.
const ledgerRetained = "(original text, retained for the record)"

// ledgerArchives is what the close grammar says of one line for a rotation. A close re-verification takes
// may still lack the bold span that lets an entry leave the ledger.
type ledgerArchives struct {
	ledgerCloses
	EntryBare       bool // Entry, asked of the line without its inline code
	EntryLeaves     bool // the line opens an entry that may leave
	BodyLeaves      bool // the line lets the entry it stands in leave
	WrappedTitleEnd bool // the line ends a title begun above it, and the whole title lets its entry leave
}

// ledgerRotation is a rotation worked out and not yet written.
type ledgerRotation struct {
	Keep, Leave []byte
	Entries     []string // what leaves, an entry each
	Move        LedgerMove
	Refused     []string // why nothing may be written; empty when it may
}

var (
	ledgerCode2 = regexp.MustCompile("``(?:[^`]|`[^`])*``")
	ledgerCodeT = regexp.MustCompile("`.*$")
)

// ledgerBare takes the inline code out of a line, and with an unpaired backtick the rest of the line: a
// close that is only quoted closes nothing.
func ledgerBare(l string) string {
	return ledgerCodeT.ReplaceAllString(ledgerCodeSpan.ReplaceAllString(ledgerCode2.ReplaceAllString(l, ""), ""), "")
}

// ledgerTitle is an entry's whole title, for naming it.
func ledgerTitle(shape, line string) string {
	if shape == "heading" {
		line = strings.TrimLeft(line, "#")
	} else {
		line = strings.TrimPrefix(line, "- ")
	}
	return base.TrimSpaceC(strings.NewReplacer("**", "", "`", "").Replace(line))
}

// ledgerRotate splits a ledger into what stays and what leaves. Every byte is in one of the two.
func ledgerRotate(doc []byte, says []ledgerArchives) ledgerRotation {
	if len(doc) > 0 && doc[len(doc)-1] != '\n' {
		return ledgerRotation{Refused: []string{"the ledger's last line has no line end, so it may have been cut short; end it with one"}}
	}
	if why := ledgerSplits(doc, says); len(why) > 0 {
		return ledgerRotation{Refused: why}
	}
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	var (
		r                   ledgerRotation
		buf                 []byte
		n, at, subAt, subV  int // the entry's lines, its first line, a subheading in it, a receipt below that
		title, id, sub      string
		open, leaves, loose bool
		kept                []ledgerKept
	)
	flush := func() {
		switch {
		case open && leaves:
			r.Leave = append(r.Leave, buf...)
			r.Entries = append(r.Entries, string(buf))
			r.Move.Moved = append(r.Move.Moved, title)
			r.Move.MoveLines += n
			if subV > 0 {
				name := id
				if name == "" {
					name = title
				}
				r.Refused = append(r.Refused, fmt.Sprintf("line %d: the subheading %q is inside the closed entry %q of line %d and a receipt stands below it at line %d; the receipt may belong to a filing of its own. Move it above the entry's first subheading, or give the subheading an id", subAt, sub, name, at, subV))
			}
		default:
			r.Keep = append(r.Keep, buf...)
			r.Move.KeptLines += n
			if open {
				r.Move.Kept++
				kept = append(kept, ledgerKept{string(buf), title, at})
			}
			if open && loose {
				r.Move.Stuck = append(r.Move.Stuck, title)
			}
		}
		buf, n, subAt, subV, id, leaves, loose = nil, 0, 0, 0, "", false, false
	}
	for i, l := range lines {
		f, s := facts[i], says[i]
		if f.Shape != "" {
			flush()
			open, at, title, id = true, i+1, ledgerTitle(f.Shape, l), strings.Trim(f.ID, "`")
			leaves, loose = s.EntryLeaves, s.Entry
		} else {
			if f.RelabelID != "" && id == "" {
				id = f.RelabelID
			}
			if f.Subsection && subV == 0 {
				subAt, sub = i+1, ledgerTitle("heading", l)
			}
			if subAt > 0 && subV == 0 && ledgerReceiptRe.MatchString(l) {
				subV = i + 1
			}
			leaves = leaves || s.BodyLeaves || s.WrappedTitleEnd
			loose = loose || s.Body || strings.Contains(l, ledgerRetained)
		}
		buf = append(append(buf, l...), '\n')
		n++
	}
	flush()
	if len(r.Refused) == 0 {
		r.Refused = ledgerMerged(kept, ledgerEntries(r.Keep))
	}
	if len(r.Refused) > 0 {
		return ledgerRotation{Refused: r.Refused}
	}
	if len(r.Move.Moved) > 0 {
		r.Move.Outcome = LedgerWouldMove
	}
	return r
}

// ledgerKept is an entry that stays.
type ledgerKept struct {
	Text, Title string
	At          int
}

// ledgerMerged compares the entries that stay with what the new ledger would read as entries. Where a heading
// or a fence that left had kept two apart, they would read as one, and its receipts would answer for the other.
func ledgerMerged(kept []ledgerKept, read []string) []string {
	for i, k := range kept {
		if i < len(read) && read[i] == k.Text {
			continue
		}
		if i < len(read) && i+1 < len(kept) && strings.HasPrefix(read[i], k.Text) {
			next := kept[i+1]
			return []string{fmt.Sprintf("line %d: with the closed entries gone, %q would read as part of the entry %q of line %d; a closed entry above it sets them apart now, by its heading or by an open code fence. Give the entry of line %d an id, or close that fence", next.At, next.Title, k.Title, k.At, next.At)}
		}
		return []string{fmt.Sprintf("line %d: with the closed entries gone, the entry %q would no longer read as it does now, because a closed entry above it holds an open code fence or a heading that sets it apart. Close the fence, or give this entry an id", k.At, k.Title)}
	}
	return nil
}

// ledgerSplits finds the lines that would cut a closed entry in two: a bold line or a heading with no id
// below it, not closed itself, that ends in a colon or takes the entry's only receipt. Nothing tells such a
// line from the title of an entry of its own, so the rotation is refused.
func ledgerSplits(doc []byte, says []ledgerArchives) []string {
	lines, facts := record.LedgerSplit(doc), record.LedgerLines(doc)
	var (
		out                          []string
		entry, cut                   string
		entryAt, cutAt, receiptAt    int
		leaves, receipt, colon, shut bool
	)
	report := func() {
		if cutAt > 0 && !shut && !receipt && (receiptAt > 0 || colon) {
			why := "ends in a colon, as a note does"
			if receiptAt > 0 {
				why = fmt.Sprintf("a receipt follows it at line %d", receiptAt)
			}
			out = append(out, fmt.Sprintf("line %d: %q stands inside the closed entry %q of line %d and %s; rotation would archive the entry's head and leave the rest. If the line is a note, indent it or drop its bold; if it is an entry, give it an id or its own close", cutAt, cut, entry, entryAt, why))
		}
		cutAt, receiptAt, shut = 0, 0, false
	}
	for i, l := range lines {
		f, s := facts[i], says[i]
		switch {
		case f.Shape != "" && f.ID != "":
			report()
			entry, entryAt, leaves, receipt = ledgerTitle(f.Shape, l), i+1, s.EntryLeaves, false
		case f.Shape != "":
			report()
			if entryAt > 0 && leaves {
				cut, cutAt, colon, shut = ledgerTitle(f.Shape, l), i+1, ledgerEndsInColon(f.Shape, l), s.EntryBare
			}
		case cutAt == 0:
			leaves = leaves || s.BodyLeaves || s.WrappedTitleEnd
			receipt = receipt || entryAt > 0 && ledgerReceiptRe.MatchString(l)
		default:
			if colon {
				shut = shut || s.BodyLeaves
			} else {
				shut = shut || s.EntryBare
			}
			if receiptAt == 0 && ledgerReceiptRe.MatchString(l) {
				receiptAt = i + 1
			}
		}
	}
	report()
	return out
}

// ledgerEndsInColon says whether a title ends in a colon: the bold span of a bullet, the line of a heading.
func ledgerEndsInColon(shape, line string) bool {
	if shape == "bullet" {
		line, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimPrefix(line, "- "), "**"), "**")
	}
	return strings.HasSuffix(strings.TrimRightFunc(line, base.IsSpaceEither), ":")
}

const ledgerArchiveHead = "# Push-candidate ledger \u2014 archive\n\n" +
	"Entries closed against upstream, moved out of the live ledger by `" + LedgerRotateApplyVerb + "`. Nothing here is\n" +
	"re-verified. This file is a record, not a worklist: never move an entry back into the live ledger, file it again.\n\n"

// ledgerUnpadded is text without the empty lines at its end, whether they end in LF or CRLF. The last line with
// text keeps its own line end.
func ledgerUnpadded(text string) string {
	for {
		switch {
		case strings.HasSuffix(text, "\n\n"):
			text = text[:len(text)-1]
		case strings.HasSuffix(text, "\n\r\n"):
			text = text[:len(text)-2]
		default:
			return text
		}
	}
}

// ledgerArchiveAfter is the archive once it holds the entries. One that an earlier run left there is not added
// again, whatever number of empty lines either copy ends with; added says how many were added. What reads as an
// entry in the archive depends on what stands above it there, so the entries the archive ends with are held too,
// in whatever order: the archive's can be another one than the ledger's.
func ledgerArchiveAfter(archive []byte, had bool, entries []string) (out []byte, added int) {
	if !had {
		return []byte(ledgerArchiveHead + strings.Join(entries, "")), len(entries)
	}
	out = append(out, archive...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	held := map[string]bool{}
	for _, e := range ledgerEntries(out) {
		held[ledgerUnpadded(e)] = true
	}
	end := "\n" + string(out)
	for matched := true; matched; { // a match takes text off end, so the passes end
		matched = false
		for _, e := range slices.Backward(entries) {
			text := ledgerUnpadded(e)
			end = ledgerUnpadded(end)
			if strings.HasSuffix(end, "\n"+text) {
				held[text], end, matched = true, strings.TrimSuffix(end, text), true
			}
		}
	}
	for _, e := range entries {
		if !held[ledgerUnpadded(e)] {
			out = append(out, e...)
			added++
		}
	}
	return out, added
}

// ledgerEntries cuts a ledger or an archive into its entries; what stands above the first is left out.
func ledgerEntries(doc []byte) []string {
	facts := record.LedgerLines(doc)
	var out []string
	for i, l := range record.LedgerSplit(doc) {
		if facts[i].Shape != "" {
			out = append(out, "")
		}
		if len(out) > 0 {
			out[len(out)-1] += l + "\n"
		}
	}
	return out
}
