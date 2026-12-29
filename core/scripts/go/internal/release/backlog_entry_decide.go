package release

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// The backlog's reading of its ledger: which lines are an entry, and what state the entry is in. The line
// grammar is record's; where an entry ends, and what closes one, is decided here. Everything in this file
// takes text and returns data.

// BacklogEmptyMarker is the line that declares a backlog with no entry left: the last line of such a ledger
// that is not blank.
const BacklogEmptyMarker = "**EMPTY \u2014 every entry is closed and rotated to " + backlogDocs + "/backlog.archive" + backlogMD + ".**"

const (
	backlogDocs = "docs"
	backlogMD   = ".md"
	// backlogDroppedForm is the line backlogDroppedRe reads, as a refusal prints it.
	backlogDroppedForm = "`Dropped, not met: operator <YYYY-MM-DD>, \"<the operator's words>\"`"
)

// backlogState is the state of one entry.
type backlogState int

const (
	backlogOpen    backlogState = iota // no close line
	backlogPartial                     // a PARTIAL line and no close line
	backlogPending                     // a close line with no sha whose release is not out: a version above the tree's, or the placeholder
	backlogClosed                      // a close line naming a sha, or a version at or below the tree's
)

// backlogEntry is one entry of the ledger: the lines Start to End-1, counted from 0.
type backlogEntry struct {
	Label      string
	Start, End int
	State      backlogState
	// Landed is the entry's first close line, "" for none. PendingVersion is the version a pending entry
	// waits for ("" for the placeholder).
	Landed         string
	PendingVersion string
	// Receipt is the text after `verify:` on the entry's first such line; HasReceipt says there is one.
	// ReceiptShadowed: a `verify:` line inside a fence stands before it, or is the only one.
	Receipt         string
	HasReceipt      bool
	ReceiptShadowed bool
	// Tagged: a body line carries an efficiency tag. Outcome: a body line opens with the outcome words, or is
	// the line of an entry the operator dropped.
	Tagged, Outcome bool
}

// backlogDoc is a parsed ledger.
type backlogDoc struct {
	Lines   []string
	Info    []record.LedgerLine
	Fenced  []bool // the line is inside a fenced block, delimiters included, by either reading of the fences
	Fences  []record.LedgerFence
	Entries []backlogEntry
}

var (
	backlogLandedRe    = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v[0-9]`)
	backlogLandedAny   = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v`)
	backlogPartialRe   = regexp.MustCompile(`^(<br>)?\*\*PARTIAL \(v`)
	backlogShalessRe   = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v([0-9][0-9.]*)\)\.\*\*`)
	backlogShaRe       = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v[^,\t]*, verified ([0-9a-f]{7,})[^0-9a-f\t]`)
	backlogOutcomeRe   = regexp.MustCompile(`^(<br>)?(\*\*)?Outcome measured:`)
	backlogVerifyRe    = regexp.MustCompile(`^[ \t]*verify:[ \t]*`)
	backlogRawIDRe     = regexp.MustCompile(`BL-[0-9]`)
	backlogVersionRe   = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)
	backlogPlaceholder = "VERSION" + "_PLACEHOLDER"
)

// backlogDroppedRe is the whole line by which an efficiency entry that the operator dropped closes with no outcome. Words that open
// with `<` are the refusal's own template, not filled in.
var backlogDroppedRe = regexp.MustCompile(`^(<br>)?(\*\*)?Dropped, not met:(\*\*)? operator [0-9]{4}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01]), "[^"<A-Za-z0-9]*[A-Za-z0-9][^"]*"\.?$`)

// backlogText says whether a document can be read as a ledger at all: valid UTF-8 with no NUL byte.
func backlogText(doc []byte) bool {
	return utf8.Valid(doc) && !strings.Contains(string(doc), "\x00")
}

// backlogVersionOf reads the tree's version from its version file: the first line with its spaces, tabs
// and carriage returns removed. ok is false when that is not digits joined by dots.
func backlogVersionOf(file []byte) (string, bool) {
	first := string(file)
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	var b strings.Builder
	for i := 0; i < len(first); i++ {
		switch first[i] {
		case ' ', '\t', '\r', '\v', '\f':
		default:
			b.WriteByte(first[i])
		}
	}
	v := b.String()
	return v, backlogVersionRe.MatchString(v)
}

// backlogVersionAbove says whether version a is above version b, field by field as numbers; a missing or
// empty field is 0.
func backlogVersionAbove(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	n := len(x)
	if len(y) > n {
		n = len(y)
	}
	field := func(f []string, i int) string {
		if i >= len(f) {
			return ""
		}
		return strings.TrimLeft(f[i], "0")
	}
	for i := 0; i < n; i++ {
		p, q := field(x, i), field(y, i)
		if len(p) != len(q) {
			return len(p) > len(q)
		}
		if p != q {
			return p > q
		}
	}
	return false
}

// BacklogLandedForm reads a close line. It answers the sha of the form `**LANDED (v<version>, verified
// <sha>)` (seven or more hex digits) or the version of the form `**LANDED (v<version>).**`; a `<br>` may
// open the line. ok is false for a line in neither form.
func BacklogLandedForm(line string) (sha, version string, ok bool) {
	if m := backlogShaRe.FindStringSubmatch(line); m != nil {
		return m[2], "", true
	}
	if m := backlogShalessRe.FindStringSubmatch(line); m != nil {
		return "", m[2], true
	}
	return "", "", false
}

// backlogParse reads a ledger. version is the tree's version, already checked to be digits and dots.
func backlogParse(doc []byte, version string) backlogDoc {
	d := backlogDoc{Lines: record.LedgerSplit(doc), Info: record.LedgerLines(doc), Fences: record.LedgerFences(doc)}
	d.Fenced = make([]bool, len(d.Lines))
	for i := range d.Lines {
		d.Fenced[i] = d.Info[i].InFence
	}
	for _, f := range d.Fences {
		end := f.Close
		if end == 0 {
			end = len(d.Lines)
		}
		for k := f.Open; k <= end; k++ {
			d.Fenced[k-1] = true
		}
	}
	cur := -1
	above := -1 // the entry a section heading ended, until the next label
	secTag, secOut := false, false
	// What section text under an entry says of the entry's close.
	section := func() {
		if above >= 0 && secTag && !d.Entries[above].Tagged {
			d.Entries[above].Tagged = true
			d.Entries[above].Outcome = d.Entries[above].Outcome || secOut
		}
		above, secTag, secOut = -1, false, false
	}
	level := 0 // the heading level of the entry being read; 2 for an entry opened by a bullet
	partial := false
	closeEntry := func(end int) {
		if cur < 0 {
			return
		}
		e := &d.Entries[cur]
		e.End = end
		if e.State == backlogOpen && partial {
			e.State = backlogPartial
		}
		cur, partial = -1, false
	}
	for i, l := range d.Lines {
		if d.Info[i].Shape != "" {
			if label := record.LedgerBacklogLabel(l); label != "" {
				closeEntry(i)
				section()
				d.Entries = append(d.Entries, backlogEntry{Label: label, Start: i})
				cur = len(d.Entries) - 1
				level = 2
				if d.Info[i].Shape == "heading" {
					level = d.Info[i].Level
				}
				continue
			}
		}
		// A heading with no label, outside a fence, at the entry's level or above it, is a section: the entry
		// ends there. A deeper one, and every bullet with no label, is the entry's own text.
		if (d.Info[i].Shape == "heading" || d.Info[i].Subsection) && cur >= 0 && d.Info[i].Level <= level {
			above = cur
			closeEntry(i)
			secTag = record.LedgerEfficiencyTag(l) // the heading's own line is section text too
			continue
		}
		if cur < 0 {
			// Section text under an entry is not moved with it; what it says of the entry is read in section.
			if above >= 0 {
				secTag = secTag || record.LedgerEfficiencyTag(l)
				secOut = secOut || !d.Fenced[i] && backlogOutcomeRe.MatchString(l)
			}
			continue
		}
		e := &d.Entries[cur]
		if record.LedgerEfficiencyTag(l) {
			e.Tagged = true
		}
		if backlogVerifyRe.MatchString(l) && !e.HasReceipt {
			if d.Fenced[i] {
				e.ReceiptShadowed = true
			} else {
				e.HasReceipt = true
				e.Receipt = l[len(backlogVerifyRe.FindString(l)):]
			}
		}
		if d.Fenced[i] {
			continue
		}
		if backlogOutcomeRe.MatchString(l) || backlogDroppedRe.MatchString(l) {
			e.Outcome = true
		}
		if backlogPartialRe.MatchString(l) {
			partial = true
		}
		if e.Landed != "" {
			continue
		}
		switch {
		case backlogLandedRe.MatchString(l):
			e.Landed = l
			e.State = backlogClosed
			if m := backlogShalessRe.FindStringSubmatch(l); m != nil && backlogVersionAbove(m[2], version) {
				e.State, e.PendingVersion = backlogPending, m[2]
			}
		case backlogLandedAny.MatchString(l) && strings.HasPrefix(l[len(backlogLandedAny.FindString(l)):], backlogPlaceholder):
			if e.State == backlogOpen {
				e.State = backlogPending
			}
		}
	}
	closeEntry(len(d.Lines))
	section()
	return d
}

// backlogLastLine is the last line holding a byte other than a space, a tab or a carriage return.
func backlogLastLine(lines []string) (string, bool) {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Trim(lines[i], " \t\r") != "" {
			return lines[i], true
		}
	}
	return "", false
}

// BacklogMarkerLast says whether the document's last line that is not blank is exactly the empty marker.
func BacklogMarkerLast(doc []byte) bool {
	last, ok := backlogLastLine(record.LedgerSplit(doc))
	return ok && last == BacklogEmptyMarker
}

// BacklogDeclaredEmpty says whether a ledger is declared empty: it holds no entry, its last line that is
// not blank is the empty marker, and no line of it carries a backlog id.
func BacklogDeclaredEmpty(doc []byte) bool {
	if !backlogText(doc) || !BacklogMarkerLast(doc) {
		return false
	}
	lines := record.LedgerSplit(doc)
	for i, ll := range record.LedgerLines(doc) {
		if ll.Shape != "" && record.LedgerBacklogLabel(lines[i]) != "" {
			return false
		}
	}
	return !backlogRawIDRe.Match(doc)
}
