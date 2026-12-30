package record

import (
	"bytes"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The entry grammar of a ledger of filed items: which lines open an entry, what id a line carries, and
// which lines sit inside a fenced block. It takes text and returns text; it touches nothing outside. One
// reader, so the backlog rules and the update engine cannot disagree about a line. Where an entry ENDS is
// each caller's own rule, built on what this reports; no splitter is exported.
//
// Every class here is ASCII and every separator is a space or a tab: a letter or a space outside ASCII is
// an ordinary byte of the line.

// LedgerLine is what the grammar says about one line of a ledger.
type LedgerLine struct {
	// Shape is "heading" or "bullet" for a line that opens an entry, "" for every other line. A fenced
	// line opens no entry unless it carries an id (see FenceReset); a heading with no id that is deeper
	// than the id-keyed heading entry it sits in opens none either (see Subsection).
	Shape string
	// ID is the entry id an entry-shaped line's label starts with, a leading backtick included as written;
	// "" for a line of no shape and for a label that starts with no id.
	ID string
	// Level is the count of leading '#' on a line of shape "heading" and on a Subsection line; 0 otherwise.
	Level int
	// RelabelID is the bare id of a backticked-id line (a column-0 `PC-…` span, then an em dash, to the end
	// of the line, outside a fence): the entry above takes it as its label when its own carries no id. It
	// is no boundary. "" on every other line.
	RelabelID string
	// Subsection is true for a heading with no id that is deeper than the id-keyed heading entry it sits
	// in: the entry above keeps it. Its Shape is "".
	Subsection bool
	// FenceReset is true for an entry-shaped line that carries an id and stood inside a fence: it ends the
	// fence and opens its entry.
	FenceReset bool
	// InFence is true for a line inside a fenced block, the two delimiter lines included. A FenceReset line
	// is not inside one.
	InFence bool
}

var (
	ledgerIDRe      = regexp.MustCompile("^`?(PC|BL)-[A-Za-z0-9_.-]*[A-Za-z0-9_-]")
	ledgerBareBold  = regexp.MustCompile("^\\*\\*`?(PC|BL)-[A-Za-z0-9_.-]+`?\\*\\*([ \t]+\u2014|[ \t]*$)")
	ledgerHeadingRe = regexp.MustCompile("^#{2,6}[ \t]")
	ledgerHeadStrip = regexp.MustCompile("^#{2,6}[ \t]+")
	ledgerBullStrip = regexp.MustCompile("^(- )?\\*\\*")
	ledgerRelabelRe = regexp.MustCompile("^`PC-[A-Za-z0-9_.-]+`[ \t]+\u2014[ \t]*$")
	ledgerBLBullet  = regexp.MustCompile("^BL-[0-9]+(\\*\\*([ \t]+\u2014|[ \t]*$)|[ \t]+\u2014)")
	ledgerBLRe      = regexp.MustCompile("^BL-[0-9]+")
	ledgerEffTagRe  = regexp.MustCompile("\\*\\*(DEFECT|NOTE)( \\(efficiency\\)\\.|, efficiency\\.|\\. \\[efficiency rank [0-9]+\\])")
)

// LedgerEntryID returns the entry id a label starts with: PC- or BL-, then letters, digits, '_', '.', '-',
// ending on a letter, a digit, '_' or '-'; one leading backtick is allowed and is returned with the id.
// "" when the label starts with none.
func LedgerEntryID(label string) string {
	return ledgerIDRe.FindString(label)
}

// ledgerLabelOf strips the entry prefix from an entry-shaped line: the heading marks, or the bullet's
// opening.
func ledgerLabelOf(shape, line string) string {
	if shape == "heading" {
		return line[len(ledgerHeadStrip.FindString(line)):]
	}
	return line[len(ledgerBullStrip.FindString(line)):]
}

// ledgerRun is the length of the run of c at the start of s.
func ledgerRun(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// ledgerBlank says whether s holds only spaces and tabs.
func ledgerBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return false
		}
	}
	return true
}

// LedgerSplit cuts a document into its lines at each newline byte. A last line with no newline is a line;
// an empty document has none. A carriage return stays in its line.
func LedgerSplit(doc []byte) []string {
	if len(doc) == 0 {
		return nil
	}
	parts := bytes.Split(doc, []byte("\n"))
	if len(parts[len(parts)-1]) == 0 {
		parts = parts[:len(parts)-1]
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = string(p)
	}
	return out
}

// LedgerFence is one fenced block of a ledger read with no entry line able to end it: Open is the line of
// its opening delimiter and Close the line of its closing one, both counted from 1; Close is 0 for a fence
// that runs to the end of the document.
type LedgerFence struct {
	Open, Close int
}

// LedgerFences returns the fenced blocks of a document in order, by the delimiter rule LedgerLines uses
// and nothing else: a run of three or more backticks or tildes after any spaces and tabs opens one (a
// backtick run with a backtick later in the line does not), and a run of the same byte at least as long,
// followed only by spaces and tabs, closes it.
func LedgerFences(doc []byte) []LedgerFence {
	var (
		out    []LedgerFence
		in     bool
		ch     byte
		width  int
		openAt int
	)
	for i, l := range LedgerSplit(doc) {
		t := strings.TrimLeft(l, " \t")
		if !in {
			if c, n, ok := ledgerFenceOpen(t); ok {
				in, ch, width, openAt = true, c, n, i+1
			}
			continue
		}
		if ledgerFenceClose(t, ch, width) {
			out = append(out, LedgerFence{Open: openAt, Close: i + 1})
			in = false
		}
	}
	if in {
		out = append(out, LedgerFence{Open: openAt})
	}
	return out
}

// ledgerFenceOpen says whether t, a line with its leading spaces and tabs gone, opens a fence, and with
// which byte and how long a run.
func ledgerFenceOpen(t string) (ch byte, n int, ok bool) {
	if n = ledgerRun(t, 0x60); n < 3 {
		if n = ledgerRun(t, 0x7e); n < 3 {
			return 0, 0, false
		}
	}
	if t[0] == 0x60 && strings.Contains(t[n:], "`") {
		return 0, 0, false
	}
	return t[0], n, true
}

// ledgerFenceClose says whether t closes a fence opened by a run of width bytes ch.
func ledgerFenceClose(t string, ch byte, width int) bool {
	n := ledgerRun(t, ch)
	return n >= 3 && n >= width && ledgerBlank(t[n:])
}

// LedgerLines reads a whole ledger and returns one LedgerLine per line, in order (LedgerSplit's lines).
func LedgerLines(doc []byte) []LedgerLine {
	lines := LedgerSplit(doc)
	out := make([]LedgerLine, len(lines))
	var (
		in      bool // inside a fence
		stray   bool // a fence was broken out of, and its closer has not been seen
		fenceCh byte
		fenceN  int
		lvl     int // the level of the id-keyed heading entry the walk is inside; 0 for none
		hl      int // the level of the last heading that opened an entry; 0 after a bullet or a title
	)
	for i, l := range lines {
		wasIn := in
		var ll LedgerLine
		sh := ""
		if ledgerBareBold.MatchString(l) {
			sh = "bullet"
		}
		if strings.HasPrefix(l, "- **") {
			sh = "bullet"
		} else if ledgerHeadingRe.MatchString(l) {
			sh = "heading"
		}
		t := strings.TrimLeft(l, " \t")
		if !in {
			if c, n, ok := ledgerFenceOpen(t); ok {
				if stray && ledgerBlank(t[n:]) {
					stray = false // the closer of the fence a reset broke out of
				} else {
					in, fenceCh, fenceN, stray = true, c, n, false
				}
				sh = ""
			} else if sh != "" && ledgerRun(t, '`') < 3 && ledgerRun(t, '~') < 3 {
				stray = false
			}
		} else {
			if ledgerFenceClose(t, fenceCh, fenceN) {
				in = false
				sh = ""
			}
			if in && sh != "" {
				if LedgerEntryID(ledgerLabelOf(sh, l)) != "" {
					in, stray = false, true
					ll.FenceReset = true
				} else {
					sh = ""
				}
			}
		}
		if !in && sh == "" && ledgerRelabelRe.MatchString(l) {
			id := l[1:]
			ll.RelabelID = id[:strings.IndexByte(id, '`')]
		}
		if !in && len(l) >= 2 && l[0] == '#' && (l[1] == ' ' || l[1] == '\t') {
			lvl, hl = 0, 0
		}
		switch {
		case sh == "heading":
			lv := ledgerRun(l, '#')
			ll.Level = lv
			if LedgerEntryID(ledgerLabelOf(sh, l)) != "" {
				lvl, hl = lv, lv
			} else if lvl > 0 && lv > lvl {
				sh = ""
				ll.Subsection = true
			} else {
				lvl, hl = 0, lv
			}
		case sh == "bullet":
			lvl, hl = 0, 0
		case ll.RelabelID != "" && hl > 0:
			lvl = hl
		}
		ll.Shape = sh
		if sh != "" {
			ll.ID = LedgerEntryID(ledgerLabelOf(sh, l))
		}
		ll.InFence = (wasIn || in) && !ll.FenceReset
		out[i] = ll
	}
	return out
}

// LedgerBacklogLabel returns the backlog label (BL- and digits) of an entry-shaped line, "" when it has
// none. It is asked only about a line whose Shape is not "": a heading takes the label its text starts
// with; a bullet takes one only in the strict form, the id closed by the bold marks and then an em dash or
// the end of the line, or the id and an em dash inside the bold span.
func LedgerBacklogLabel(line string) string {
	if ledgerHeadingRe.MatchString(line) && !strings.HasPrefix(line, "- **") {
		return ledgerBLRe.FindString(ledgerLabelOf("heading", line))
	}
	rest := ledgerLabelOf("bullet", line)
	if !ledgerBLBullet.MatchString(rest) {
		return ""
	}
	return ledgerBLRe.FindString(rest)
}

// LedgerEfficiencyTag says whether a line carries an efficiency tag: a bold span that opens with DEFECT or
// NOTE and one of the three tag spellings, anywhere in the line.
func LedgerEfficiencyTag(line string) bool {
	return ledgerEffTagRe.MatchString(line)
}

// LedgerPathClass is the set of bytes a path token in a recorded command is made of, written as a
// character class: every other byte ends a token. LedgerPathByte is the same set as a test.
const LedgerPathClass = "A-Za-z0-9_./$-"

// LedgerPathByte says whether b is one of LedgerPathClass's bytes.
func LedgerPathByte(b byte) bool {
	switch {
	case b >= 'A' && b <= 'Z', b >= 'a' && b <= 'z', b >= '0' && b <= '9':
		return true
	}
	return b == '_' || b == '.' || b == '/' || b == '$' || b == '-'
}
