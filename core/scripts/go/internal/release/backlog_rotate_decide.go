package release

import (
	"fmt"
	"regexp"
	"strings"
)

// The decisions of a backlog rotation: which ledgers it will not cut, what moves, what stays, and what the
// two files hold afterwards. Everything here takes data and returns data.

var (
	backlogQuotedFenceRe = regexp.MustCompile("^[ \t]*>[ \t>]*(```+|~~~+)")
	backlogCensusHeadRe  = regexp.MustCompile("^[ \t]*#+[ \t]*`?BL-[0-9]")
	backlogCensusBullRe  = regexp.MustCompile("^[ \t]*-?[ \t]*\\*\\*`?BL-[0-9]+`?(\\*\\*([ \t]+\u2014|[ \t]*$)|[ \t]+\u2014)")
	backlogCensusCloseRe = regexp.MustCompile("^(```+|~~~+)[ \t]*$")
)

// backlogIndent counts the columns of a line's leading spaces and tabs, a tab as four.
func backlogIndent(l string) int {
	c := 0
	for i := 0; i < len(l); i++ {
		switch l[i] {
		case ' ':
			c++
		case '\t':
			c += 4
		default:
			return c
		}
	}
	return c
}

// backlogFenceFindings lists why a ledger cannot be cut safely, one sentence each; none means it can. A
// labelled entry line inside a closed fence would be cut out of the block that quotes it; a fence that
// never closes holds every entry after it; a delimiter past column three, behind a quote mark or carrying
// a carriage return is one two readers of the file place differently.
func backlogFenceFindings(d backlogDoc) []string {
	var out []string
	for i, l := range d.Lines {
		t := strings.TrimLeft(l, " \t")
		switch {
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			if c := backlogIndent(l); c > 3 {
				out = append(out, fmt.Sprintf("line %d: a fence delimiter indented %d columns; move it to column 0-3", i+1, c))
			} else if strings.Contains(l, "\r") {
				out = append(out, fmt.Sprintf("line %d: a fence delimiter carrying a carriage return; give the file LF line ends", i+1))
			}
		case backlogQuotedFenceRe.MatchString(l):
			out = append(out, fmt.Sprintf("line %d: a fence delimiter behind a quote mark; take the mark away", i+1))
		}
	}
	inside := make(map[int]int) // line (from 0) strictly inside a closed fence -> the fence's opening line (from 1)
	unterminated := 0
	for _, f := range d.Fences {
		if f.Close == 0 {
			unterminated = f.Open
			continue
		}
		for k := f.Open + 1; k < f.Close; k++ {
			inside[k-1] = f.Open
		}
	}
	entryAt, untermEntry := 0, 0
	for _, e := range d.Entries {
		if open, ok := inside[e.Start]; ok {
			out = append(out, fmt.Sprintf("line %d: the entry line of %s stands inside the fence opened at line %d; a cut there would split the entry starting at line %d", e.Start+1, e.Label, open, entryAt))
			continue
		}
		entryAt = e.Start + 1
		if unterminated != 0 && entryAt < unterminated {
			untermEntry = entryAt
		}
	}
	if unterminated != 0 {
		out = append(out, fmt.Sprintf("a fence opened at line %d is never closed (entry starting at line %d)", unterminated, untermEntry))
	}
	return out
}

// backlogSplit is a ledger cut in two: the indexes of the lines that stay and of the lines that move, each
// in order, and the entries that move.
type backlogSplit struct {
	Live, Moved []int
	Entries     []backlogEntry // the closed entries, in order
	Pending     []backlogEntry
	NoOutcome   []string // labels of closed efficiency entries with neither an outcome line nor a dropped line
	LiveEntries int      // entries that stay
}

// backlogCut decides the split: a closed entry moves whole; every other line stays.
func backlogCut(d backlogDoc) backlogSplit {
	var s backlogSplit
	moved := make([]bool, len(d.Lines))
	for _, e := range d.Entries {
		switch e.State {
		case backlogClosed:
			s.Entries = append(s.Entries, e)
			if e.Tagged && !e.Outcome {
				s.NoOutcome = append(s.NoOutcome, e.Label)
			}
			for k := e.Start; k < e.End; k++ {
				moved[k] = true
			}
			continue
		case backlogPending:
			s.Pending = append(s.Pending, e)
		}
		s.LiveEntries++
	}
	for i := range d.Lines {
		if moved[i] {
			s.Moved = append(s.Moved, i)
		} else {
			s.Live = append(s.Live, i)
		}
	}
	return s
}

// backlogConserved says whether two index lists, each rising, together name every line of an n-line
// document exactly once.
func backlogConserved(live, moved []int, n int) bool {
	i, j := 0, 0
	for k := 0; k < n; k++ {
		switch {
		case i < len(live) && live[i] == k:
			i++
		case j < len(moved) && moved[j] == k:
			j++
		default:
			return false
		}
	}
	return i == len(live) && j == len(moved)
}

// backlogPick returns the lines of a document at the given indexes.
func backlogPick(lines []string, idx []int) []string {
	out := make([]string, len(idx))
	for i, k := range idx {
		out[i] = lines[k]
	}
	return out
}

// backlogCensus lists the lines of a moved set that look like the opening of a backlog entry in any
// spelling (any heading level, any indent, a backtick before the id, a bullet with or without its space),
// outside fenced blocks. More of them than entries moved means an entry the grammar cannot see would
// leave with the one above it.
func backlogCensus(moved []string) []string {
	var out []string
	inFence := false
	var ch byte
	for i, l := range moved {
		t := l
		for k := 0; k < 3 && strings.HasPrefix(t, " "); k++ {
			t = t[1:]
		}
		if !inFence {
			if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				inFence, ch = true, t[0]
				continue
			}
		} else {
			if t != "" && t[0] == ch && backlogCensusCloseRe.MatchString(t) {
				inFence = false
			}
			continue
		}
		if backlogCensusHeadRe.MatchString(l) || backlogCensusBullRe.MatchString(l) {
			out = append(out, fmt.Sprintf("line %d of the moved set: %s", i+1, l))
		}
	}
	return out
}

// backlogTrailing counts the empty lines at the end of a document.
func backlogTrailing(lines []string) int {
	n := 0
	for i := len(lines) - 1; i >= 0 && lines[i] == ""; i-- {
		n++
	}
	return n
}

// backlogRemainder builds the live file after a move: the lines that stay, ending in as many empty lines
// as the ledger ended in before; when no entry stays and the marker is not already last, the marker goes
// in as the last line that is not blank. marked says whether it was added.
func backlogRemainder(live []string, trailing int, liveEntries int) (out []string, marked bool) {
	out = append(out, live...)
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if liveEntries == 0 {
		if last, ok := backlogLastLine(out); !ok || last != BacklogEmptyMarker {
			out = append(out, "", BacklogEmptyMarker)
			marked = true
		}
	}
	for i := 0; i < trailing; i++ {
		out = append(out, "")
	}
	return out, marked
}

// backlogJoin writes lines back as a document, every line ended by a newline.
func backlogJoin(lines []string) []byte {
	if len(lines) == 0 {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// backlogArchiveHead opens an archive that does not exist yet.
const backlogArchiveHead = "# Carry-over backlog \u2014 archive\n\nEntries closed and rotated out of the live backlog. Nothing here is deleted; this file is the\ndestination, not a wastebasket.\n\n"

// backlogArchiveAfter is the archive after a move. had says whether an archive was there. done is true
// when the archive already ends with the moved block, which is how a move stopped after its first write
// looks: nothing is added then.
func backlogArchiveAfter(archive []byte, had bool, moved []byte) (out []byte, done bool) {
	if !had {
		return append([]byte(backlogArchiveHead), moved...), false
	}
	whole := archive
	if len(whole) > 0 && whole[len(whole)-1] != '\n' {
		whole = append(append([]byte{}, whole...), '\n')
	}
	if len(moved) > 0 && strings.HasSuffix(string(whole), string(moved)) {
		rest := whole[:len(whole)-len(moved)]
		if len(rest) == 0 || rest[len(rest)-1] == '\n' {
			return archive, true
		}
	}
	out = append(out, archive...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, moved...), false
}

// backlogArchiveHolds says whether an archive already holds an entry's lines, from a line start, its
// trailing empty lines left out.
func backlogArchiveHolds(archive []byte, entry []string) bool {
	for len(entry) > 0 && entry[len(entry)-1] == "" {
		entry = entry[:len(entry)-1]
	}
	if len(entry) == 0 {
		return false
	}
	block := string(backlogJoin(entry))
	a := string(archive)
	if a != "" && a[len(a)-1] != '\n' {
		a += "\n"
	}
	return strings.HasPrefix(a, block) || strings.Contains(a, "\n"+block)
}

// backlogHeading says whether a changelog holds a line that opens with the heading of a version.
func backlogHeading(changelog []byte, version string) bool {
	h := "## [" + version + "]"
	for _, l := range strings.Split(string(changelog), "\n") {
		if strings.HasPrefix(l, h) {
			return true
		}
	}
	return false
}
