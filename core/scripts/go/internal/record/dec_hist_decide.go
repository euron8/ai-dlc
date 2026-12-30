package record

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// DecHistEntry is one entry of an operator history: what the operator typed, or answered to a question.
// A writer fills Heading, Before, After and Body and formats it with DecHistFormat. The reader fills all of it.
type DecHistEntry struct {
	Heading   string        // the heading line less "## ": "<UTC time> -- <command, or AskUserQuestion>"
	Before    []string      // the field lines the writer puts before the count, whole, in order
	After     []string      // the field lines after the hash, whole, in order
	Body      string        // the operator's words, no closing newline added or removed
	Lines     []DecHistLine // read only: the body's lines, each marked own or quoted
	Fields    []string      // read only: every non-blank line outside the body, in file order
	Malformed bool          // read only: no count, a count that ends at no closing fence, or no body

	nulless bool // a copy with its NULs dropped
}

// DecHistLine is one line of a body or of a message. Quoted: it belongs to an earlier entry repeated whole,
// so it is not the operator's own words here.
type DecHistLine struct {
	Text   string
	Quoted bool
}

// DecHistList is a history as its entries. Whole is false when a file could not be read: the list then says
// nothing about what the operator did not write.
type DecHistList struct {
	Entries []DecHistEntry
	Whole   bool
}

const (
	decHistFenceOpen  = "```text"
	decHistFenceClose = "```"
	decHistCount      = "- Bytes: "
	decHistHash       = "- SHA256: "
	decHistAnswerEnd  = " -- AskUserQuestion"
)

// DecHistFormat is the entry as the capture hooks write it, byte for byte: the heading, the Before lines, the
// count and the hash of Body, the After lines, an empty line, the body between its fences, an empty line.
func DecHistFormat(e DecHistEntry) string {
	sum := sha256.Sum256([]byte(e.Body))
	var b strings.Builder
	b.WriteString("## " + e.Heading + "\n")
	for _, l := range e.Before {
		b.WriteString(l + "\n")
	}
	b.WriteString(decHistCount + strconv.Itoa(len(e.Body)) + "\n")
	b.WriteString(decHistHash + hex.EncodeToString(sum[:]) + "\n")
	for _, l := range e.After {
		b.WriteString(l + "\n")
	}
	b.WriteString("\n" + decHistFenceOpen + "\n" + e.Body + "\n" + decHistFenceClose + "\n\n")
	return b.String()
}

// decHistRec is one line of the reader's answer. Kind: 'H' a heading that opens an entry, 'F' a non-blank
// line outside a body, 'B' a body line, 'Q' a line of a quoted entry, 'X' the heading of an entry found
// malformed.
type decHistRec struct {
	Kind byte
	Text string
	Top  bool // a quoted line that stands where an entry would, outside every body
}

// decHistScan reads histories and a message held as one run of lines. A body ends at the entry's own count,
// so a heading, a fence or a made-up entry typed inside a message is body. A run of lines the same, heading
// through closing fence, as a well-formed entry already read is a quoted entry.
type decHistScan struct {
	by    decHistReading
	a     []string         // the lines the entries' shape is read from, from index 1
	raw   []string         // the same lines whole: what is handed on
	known map[string][]int // a heading line -> where each well-formed entry with it starts
	last  map[int]int      // an entry's start -> its closing fence
	part  byte             // 'q' the requests history, 'a' the answers history, 'm' the history listed
	show  bool
	out   []decHistRec
	hs    int // the open entry's heading; 0 for none
	he    int
	body  bool
	fit   bool

	spans []decHistSpan // every entry read, in order
}

// decHistSpan is where one entry stands, in line numbers of the scan.
type decHistSpan struct {
	head   int      // its heading
	open   int      // the fence that opens its first body; 0 for none
	bodies [][2]int // the first and the last line of each body; the last is before the first in one with no line
	bad    bool     // found malformed
}

// decHistReading is how the lines of a history are read: what is seen of a line when the entries' shape is read, and
// when two lines below a heading are the same line. Headings are the same when what is seen of them is.
type decHistReading struct {
	seen func(string) string
	same func(a, b string) bool
}

var (
	// decHistAsShell is the reading of the shell program: its awk ends a line at a NUL and compares numbers as numbers.
	decHistAsShell = decHistReading{decSeen, decSameLine}
	// decHistAsBytes takes a line whole and only equal bytes for the same line.
	decHistAsBytes = decHistReading{func(l string) string { return l }, func(a, b string) bool { return a == b }}
)

// emit hands on line i less its first skip bytes.
func (s *decHistScan) emit(kind byte, i, skip int) {
	if s.show {
		s.out = append(s.out, decHistRec{Kind: kind, Text: s.raw[i][skip:]})
	}
}

func decHistDated(l string) bool {
	if len(l) < 8 || l[:3] != "## " || l[7] != '-' {
		return false
	}
	for _, c := range []byte(l[3:7]) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// decHistCountOf reads a count line; ok is false for any other line.
func decHistCountOf(l string) (n int64, ok bool) {
	d, found := strings.CutPrefix(l, decHistCount)
	if !found || d == "" {
		return 0, false
	}
	for _, c := range []byte(d) {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	if len(d) > 15 {
		return 1 << 60, true // more than any file holds: such a count ends at no fence
	}
	n, _ = strconv.ParseInt(d, 10, 64)
	return n, true
}

func (s *decHistScan) countAhead(j, lim int) bool {
	for j++; j <= lim && !decHistDated(s.a[j]); j++ {
		if _, ok := decHistCountOf(s.a[j]); ok {
			return true
		}
	}
	return false
}

// store adds the well-formed entry from..to to those a later run is compared with. From the two histories
// read beside the listed one only an entry of that file's own kind counts, so a copy quoted there never
// hides its original.
func (s *decHistScan) store(from, to int) {
	if s.part != 'm' && strings.HasSuffix(s.a[from], decHistAnswerEnd) != (s.part == 'a') {
		return
	}
	s.known[s.a[from]] = append(s.known[s.a[from]], from)
	s.last[from] = to
}

// run is the closing fence of the stored entry that the lines from the dated heading i repeat, within lim;
// 0 when none does.
func (s *decHistScan) run(i, lim int) int {
	for _, from := range s.known[s.a[i]] {
		n := s.last[from] - from
		if i+n > lim {
			continue
		}
		m := 1
		for m <= n && s.by.same(s.a[i+m], s.a[from+m]) {
			m++
		}
		if m > n {
			return i + n
		}
	}
	return 0
}

func (s *decHistScan) quoted(i, e, lim int, top bool) int {
	if e < lim && s.a[e+1] == "" {
		e++
	}
	for ; i <= e; i++ {
		if s.show {
			s.out = append(s.out, decHistRec{'Q', s.raw[i], top})
		}
	}
	return e
}

func (s *decHistScan) text(i, lim int) {
	for ; i <= lim; i++ {
		if decHistDated(s.a[i]) {
			if e := s.run(i, lim); e != 0 {
				i = s.quoted(i, e, lim, false)
				continue
			}
		}
		s.emit('B', i, 0)
	}
}

// roughEnd is the first line past the body of a malformed entry: its fence, or, after a quoted run, a dated
// heading that starts none.
func (s *decHistScan) roughEnd(i, lim int) int {
	after := false
	for ; i <= lim && s.a[i] != decHistFenceClose; i++ {
		if !decHistDated(s.a[i]) {
			continue
		}
		if e := s.run(i, lim); e != 0 {
			i = e
			after = true
		} else if after {
			break
		}
	}
	return i
}

// spoil marks the open entry malformed.
func (s *decHistScan) spoil() {
	s.emit('X', s.hs, 3)
	s.spans[len(s.spans)-1].bad = true
}

func (s *decHistScan) shut() {
	if s.fit {
		s.store(s.hs, s.he)
	} else if s.hs != 0 && !s.body {
		s.spoil()
		s.body = true
	}
	s.fit = false
}

func decHistBlank(l string) bool { return strings.Trim(l, " \t\r") == "" }

func (s *decHistScan) scan(i, lim int) {
	s.hs, s.body, s.fit = 0, false, false
	var need int64
	for ; i <= lim; i++ {
		l := s.a[i]
		if decHistDated(l) {
			s.shut()
			if e := s.run(i, lim); e != 0 {
				i = s.quoted(i, e, lim, true)
				continue
			}
			s.hs, need, s.body = i, 0, false
			s.emit('H', i, 3)
			s.spans = append(s.spans, decHistSpan{head: i})
			continue
		}
		// A fence line that opens no body: before any entry, or with the entry's count still to come.
		if s.hs == 0 || l != decHistFenceOpen || (!s.body && need == 0 && s.countAhead(i, lim)) {
			if s.hs != 0 && !s.body && need == 0 {
				if n, ok := decHistCountOf(l); ok {
					need = n + 1
				}
			}
			if !decHistBlank(l) {
				s.emit('F', i, 0)
			}
			continue
		}
		var got int64
		e := i + 1
		for e <= lim && got < need {
			got += int64(len(s.a[e])) + 1
			e++
		}
		s.fit = !s.body && need != 0 && got == need && e <= lim && s.a[e] == decHistFenceClose
		s.he = e
		if !s.fit {
			s.spoil()
			e = s.roughEnd(i+1, lim)
		}
		at := &s.spans[len(s.spans)-1]
		if at.open == 0 {
			at.open = i
		}
		at.bodies = append(at.bodies, [2]int{i + 1, e - 1})
		s.text(i+1, e-1)
		if e <= lim && s.a[e] != decHistFenceClose {
			i = e - 1
		} else {
			i = e
		}
		s.body = true
	}
	s.shut()
}

// decHistRecords reads up to three texts: the requests history and the answers history for their entries
// only, and one of a history to list or a message to split. nil is a text that is not there.
func decHistRecords(requests, answers, listed, message []byte) []decHistRec {
	return decHistRecordsBy(decHistAsShell, requests, answers, listed, message)
}

// decHistRecordsBy is decHistRecords by another reading. The lines handed on are whole in each.
func decHistRecordsBy(by decHistReading, requests, answers, listed, message []byte) []decHistRec {
	return decHistScanBy(by, requests, answers, listed, message).out
}

// decHistScanBy is the scan behind decHistRecordsBy, once it has read everything.
func decHistScanBy(by decHistReading, requests, answers, listed, message []byte) *decHistScan {
	s := &decHistScan{by: by, a: []string{""}, raw: []string{""}, known: map[string][]int{}, last: map[int]int{}}
	type span struct{ lo, hi int }
	add := func(b []byte) span {
		lo := len(s.a)
		for _, l := range splitLines(b) {
			s.a, s.raw = append(s.a, by.seen(l)), append(s.raw, l)
		}
		return span{lo, len(s.a) - 1}
	}
	q, a, m, o := add(requests), add(answers), add(listed), add(message)
	for _, p := range []struct {
		part byte
		at   span
	}{{'q', q}, {'a', a}, {'m', m}} {
		if p.at.hi < p.at.lo {
			continue
		}
		s.part, s.show = p.part, p.part == 'm'
		s.scan(p.at.lo, p.at.hi)
	}
	s.show = true
	if o.hi >= o.lo {
		s.text(o.lo, o.hi)
	}
	return s
}

// decHistEntries turns the reader's lines into entries. A quoted run that stands where an entry would is
// no entry and no part of one: it is left out.
func decHistEntries(recs []decHistRec) []DecHistEntry {
	var out []DecHistEntry
	seenCount, seenHash := false, false
	for _, r := range recs {
		if r.Kind == 'H' {
			out = append(out, DecHistEntry{Heading: r.Text})
			seenCount, seenHash = false, false
			continue
		}
		if len(out) == 0 || r.Top {
			continue
		}
		e := &out[len(out)-1]
		switch r.Kind {
		case 'X':
			e.Malformed = true
		case 'F':
			e.Fields = append(e.Fields, r.Text)
			switch {
			case len(e.Lines) > 0:
			case !seenCount && strings.HasPrefix(r.Text, decHistCount):
				seenCount = true
			case seenCount && !seenHash && strings.HasPrefix(r.Text, decHistHash):
				seenHash = true
			case !seenCount:
				e.Before = append(e.Before, r.Text)
			case seenHash && r.Text != decHistFenceOpen:
				e.After = append(e.After, r.Text)
			}
		case 'B', 'Q':
			e.Lines = append(e.Lines, DecHistLine{Text: r.Text, Quoted: r.Kind == 'Q'})
		}
	}
	for i := range out {
		texts := make([]string, len(out[i].Lines))
		for j, l := range out[i].Lines {
			texts[j] = l.Text
		}
		out[i].Body = strings.Join(texts, "\n")
	}
	return out
}

// DecHistParse reads the history in listed as the shell program does. other is the second history that stands beside
// it, nil when there is none: an entry of other repeated whole in listed is a quoted entry there. listedIsAnswers
// says which of the two listed is.
func DecHistParse(listed, other []byte, listedIsAnswers bool) DecHistList {
	return DecHistList{Entries: decHistEntries(decHistListed(decHistAsShell, listed, other, listedIsAnswers)), Whole: true}
}

// decHistListed is the reader's answer for one history listed beside the other.
func decHistListed(by decHistReading, listed, other []byte, listedIsAnswers bool) []decHistRec {
	if listedIsAnswers {
		return decHistRecordsBy(by, other, nil, listed, nil)
	}
	return decHistRecordsBy(by, nil, other, listed, nil)
}

// decHistByBytes is the entries a comparison by bytes finds, where more is the operator's own: with whole lines and,
// where a history holds a NUL, also with each line cut there, for an entry can have the right count in one of them only,
// and with the NULs dropped from the lines of the entries found whole, for one can stand before the decision's id.
func decHistByBytes(listed, other []byte, listedIsAnswers bool) []DecHistEntry {
	out := decHistEntries(decHistListed(decHistAsBytes, listed, other, listedIsAnswers))
	if bytes.IndexByte(listed, 0) < 0 && bytes.IndexByte(other, 0) < 0 {
		return out
	}
	cut := decHistReading{decSeen, decHistAsBytes.same}
	whole := out
	out = append(out[:len(out):len(out)], decHistEntries(decHistListed(cut, listed, other, listedIsAnswers))...)
	for _, e := range whole {
		n := DecHistEntry{Heading: decNulless(e.Heading), nulless: true}
		for _, f := range e.Fields {
			n.Fields = append(n.Fields, decNulless(f))
		}
		for _, l := range e.Lines {
			n.Lines = append(n.Lines, DecHistLine{Text: decNulless(l.Text), Quoted: l.Quoted})
		}
		out = append(out, n)
	}
	return out
}

// DecOwnWords splits a message not yet recorded into the operator's own lines and the lines of entries of
// either history quoted in it. nil is a history that is not there.
func DecOwnWords(message, requests, answers []byte) []DecHistLine {
	recs := decHistRecords(requests, answers, nil, message)
	out := make([]DecHistLine, 0, len(recs))
	for _, r := range recs {
		out = append(out, DecHistLine{Text: r.Text, Quoted: r.Kind == 'Q'})
	}
	return out
}

// DecHistLines is the reader's answer as lines, one per line read: "H <heading>" opens an entry, "F <line>"
// is a non-blank line outside a body, "B <line>" a body line, "Q <line>" a line of a quoted entry, "X
// <heading>" marks the entry malformed, and a closing "Z" says the list is whole. It is what the old
// program's reader printed, kept so the two can be compared on one file.
func DecHistLines(listed, other []byte, listedIsAnswers bool) []string {
	recs := decHistListed(decHistAsShell, listed, other, listedIsAnswers)
	out := make([]string, 0, len(recs)+1)
	for _, r := range recs {
		out = append(out, string(r.Kind)+" "+r.Text)
	}
	return append(out, "Z")
}

// DecMarkQuoted marks, in the lines of a message, those that these two histories hold as a quoted entry's. It takes no
// mark away, so a line is quoted when either these histories or those that marked it before hold it.
func DecMarkQuoted(lines []DecHistLine, message, requests, answers []byte) {
	for i, l := range DecOwnWords(message, requests, answers) {
		if i < len(lines) && l.Quoted {
			lines[i].Quoted = true
		}
	}
}
