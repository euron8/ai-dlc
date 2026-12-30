package record

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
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
	Malformed bool          // read only: no count, a count that ends at no closing fence or that the hash proves wrong, or no body

	nulless   bool // a copy with its NULs dropped
	proven    bool // malformed, and its hash shows where its body ends: nothing inside that body is a swallowed entry
	recovered bool // read out of a damaged body (DecHistRecover): it can hold a decision and nothing else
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
	Kind   byte
	Text   string
	Top    bool // a quoted line that stands where an entry would, outside every body
	proven bool // on an 'X' line: the hash shows where the body ends
}

// decHistScan reads histories and a message held as one run of lines. A body ends at the entry's own count,
// so a heading, a fence or a made-up entry typed inside a message is body. A run of lines the same, heading
// through closing fence, as a well-formed entry already read, or one whose count is proven wrong, is a quoted entry.
// One found only inside a body that its hash shows whole marks a quote in a body, never a heading that opens an entry.
type decHistScan struct {
	by    decHistReading
	a     []string                  // the lines the entries' shape is read from, from index 1
	raw   []string                  // the same lines whole: what is handed on
	known map[string][]decHistKnown // a heading line -> each entry on record with it
	inner bool                      // the lines read stand inside a body that its hash shows whole
	part  byte                      // 'q' the requests history, 'a' the answers history, 'm' the history listed
	show  bool
	out   []decHistRec
	hs    int // the open entry's heading; 0 for none
	he    int
	body  bool
	fit   bool
	ends  []int // the closing lines that an open entry whose count is proven wrong is on record with

	spans []decHistSpan // every entry read, in order
}

// decHistKnown is an entry on record: its first and its closing line, and whether it was read only inside a body.
type decHistKnown struct {
	from, to int
	inner    bool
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

// store adds the entry from..to to those a later run is compared with. From the two histories
// read beside the listed one only an entry of that file's own kind counts, so a copy quoted there never
// hides its original.
func (s *decHistScan) store(from, to int) {
	if s.part != 'm' && strings.HasSuffix(s.a[from], decHistAnswerEnd) != (s.part == 'a') {
		return
	}
	s.known[s.a[from]] = append(s.known[s.a[from]], decHistKnown{from, to, s.inner})
}

// run is the closing line of the longest stored entry that the lines from the dated heading i repeat, within lim;
// 0 when none does. Where a heading would open an entry, top, one read only inside a body is passed over: it was
// never listed, so the entry that stands there is the first that can be.
func (s *decHistScan) run(i, lim int, top bool) int {
	end := 0
	for _, at := range s.known[s.a[i]] {
		from, n := at.from, at.to-at.from
		if i+n > lim || i+n <= end || top && at.inner {
			continue
		}
		m := 1
		for m <= n && s.by.same(s.a[i+m], s.a[from+m]) {
			m++
		}
		if m > n {
			end = i + n
		}
	}
	return end
}

func (s *decHistScan) quoted(i, e, lim int, top bool) int {
	if e < lim && s.a[e+1] == "" {
		e++
	}
	for ; i <= e; i++ {
		if s.show {
			s.out = append(s.out, decHistRec{Kind: 'Q', Text: s.raw[i], Top: top})
		}
	}
	return e
}

func (s *decHistScan) text(i, lim int) {
	for ; i <= lim; i++ {
		if decHistDated(s.a[i]) {
			if e := s.run(i, lim, false); e != 0 {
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
		if e := s.run(i, lim, false); e != 0 {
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
	for _, to := range s.ends {
		s.store(s.hs, to)
	}
	s.fit, s.ends = false, s.ends[:0]
}

func decHistBlank(l string) bool { return strings.Trim(l, " \t\r") == "" }

// decHistProvenCap is the most bytes of a body that are hashed to find where it ends.
const decHistProvenCap = 1_000_000

// provenEnd is the first bare closing-fence line, from the line from+1 to lim, at which the whole lines from from,
// joined, have the hash sum; 0 when none does. whole and cut are the bytes of that body with its lines taken whole
// and with each cut at a NUL, as the shell counts them. The lines are hashed once.
func (s *decHistScan) provenEnd(from, lim int, sum string) (end, whole, cut int) {
	h := sha256.New()
	var got []byte
	for e := from; e <= lim && whole <= decHistProvenCap; e++ {
		if e > from {
			if s.raw[e] == decHistFenceClose {
				if got = h.Sum(got[:0]); hex.EncodeToString(got) == sum {
					return e, whole, cut
				}
			}
			h.Write([]byte{'\n'})
			whole, cut = whole+1, cut+1
		}
		h.Write([]byte(s.raw[e]))
		whole, cut = whole+len(s.raw[e]), cut+len(decSeen(s.raw[e]))
	}
	return 0, 0, 0
}

// keepProven records the open entry, whose opening fence is at open and whose count is proven wrong, as quotable:
// to the proven closing line, and to the counted one e where the count ended at a fence. The lines between the end
// that the count or the first fence gives and the proven one are read for the entries that stand in them, which
// stay quotable too: nothing that reading marked as quoted becomes the operator's own words.
func (s *decHistScan) keepProven(open, e, proven, lim int, counted bool) {
	s.ends = append(s.ends, proven)
	if counted {
		s.ends = append(s.ends, e)
	} else {
		e = s.roughEnd(open+1, lim)
	}
	within := &decHistScan{by: s.by, a: s.a, raw: s.raw, known: s.known, part: s.part, inner: true}
	within.scan(e+1, proven)
}

func (s *decHistScan) scan(i, lim int) {
	s.hs, s.body, s.fit = 0, false, false
	var need int64
	var sum string // the open entry's own hash line, the first after its count
	for ; i <= lim; i++ {
		l := s.a[i]
		if decHistDated(l) {
			s.shut()
			if e := s.run(i, lim, true); e != 0 {
				i = s.quoted(i, e, lim, true)
				continue
			}
			s.hs, need, sum, s.body = i, 0, "", false
			s.emit('H', i, 3)
			s.spans = append(s.spans, decHistSpan{head: i})
			continue
		}
		// A fence line that opens no body: before any entry, or with the entry's count still to come.
		if s.hs == 0 || l != decHistFenceOpen || (!s.body && need == 0 && s.countAhead(i, lim)) {
			if s.hs != 0 && !s.body {
				if need == 0 {
					if n, ok := decHistCountOf(l); ok {
						need = n + 1
					}
				} else if h, ok := strings.CutPrefix(l, decHistHash); ok && sum == "" {
					sum = h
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
		// The count is proven wrong when the hash is that of a body that ends at another closing fence and has another
		// number of bytes. With the count's own number, whole or cut at each NUL, as the two readings count, the count is
		// right: the entry stands as it did, and its hash still shows that its body holds no swallowed entry.
		proven, intact, counted := 0, false, s.fit
		if !s.body && need != 0 && sum != "" {
			if p, whole, cut := s.provenEnd(i+1, lim, sum); p != 0 && !(s.fit && p == e) {
				switch {
				case int64(whole) != need-1 && int64(cut) != need-1:
					proven, intact, s.fit = p, true, false
				case !s.fit:
					intact = true
				}
			}
		}
		fence := e // where the count ends
		if !s.fit {
			s.spoil()
			if intact && s.show {
				s.out[len(s.out)-1].proven = true
			}
			if proven != 0 {
				e = proven
			} else {
				e = s.roughEnd(i+1, lim)
			}
		}
		at := &s.spans[len(s.spans)-1]
		if at.open == 0 {
			at.open = i
		}
		at.bodies = append(at.bodies, [2]int{i + 1, e - 1})
		s.text(i+1, e-1)
		// After the body is handed on: what keepProven records stands in it, and must not be read as its own quote.
		if proven != 0 {
			s.keepProven(i, fence, proven, lim, counted)
		}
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
	s := &decHistScan{by: by, a: []string{""}, raw: []string{""}, known: map[string][]decHistKnown{}}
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
			e.Malformed, e.proven = true, e.proven || r.proven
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

// DecHistRecover reads out of entries the ones that an entry cut off before its closing fence, or in mid-line, took
// into itself. In the unquoted body lines of a malformed entry, each dated heading, at a line's start or further on,
// gives an entry with that heading and, as Fields, the unquoted "- " lines below it up to a blank line, a fence or
// another heading. A heading with a full time that stands further on in an entry's own heading line, or in one of
// its field lines, where a cut before the body or a fence typed in it leaves them, gives an entry with the "- "
// lines directly below it. In an entry that is not malformed a "- Question" line is the lead's text and starts one
// only where the heading of an answer ends it and a "- Question" line follows. A recovered entry has no words, and
// it can hold a decision and nothing else: it is no reply to read, confirms nothing and releases nothing. One that
// is a well-formed entry of entries or known by its heading and field lines is a copy and is left out, and so is
// what stands in the body of an entry whose hash shows where it ends.
func DecHistRecover(entries []DecHistEntry, known ...[]DecHistEntry) []DecHistEntry {
	have := map[string]bool{}
	for _, list := range append([][]DecHistEntry{entries}, known...) {
		for _, e := range list {
			if !e.Malformed && !e.nulless && !e.recovered {
				have[decEntryKey(e)] = true
			}
		}
	}
	var out []DecHistEntry
	once := func(e DecHistEntry) {
		if key := decEntryKey(e); !have[key] {
			have[key] = true
			out = append(out, e)
		}
	}
	// add takes a heading and its field lines, and the same with the NULs dropped where a field line holds one.
	add := func(heading string, fields []string) {
		if len(fields) == 0 {
			return
		}
		once(DecHistEntry{Heading: heading, Fields: fields, Malformed: true, recovered: true})
		if !slices.ContainsFunc(fields, func(f string) bool { return strings.IndexByte(f, 0) >= 0 }) {
			return
		}
		n := DecHistEntry{Heading: decNulless(heading), Malformed: true, nulless: true, recovered: true}
		for _, f := range fields {
			n.Fields = append(n.Fields, decNulless(f))
		}
		once(n)
	}
	for _, d := range entries {
		if d.recovered {
			continue
		}
		if at := decHistGluedAt(d.Heading); at >= 0 {
			add(d.Heading[at+3:], decHistFieldRun(d.Fields))
		}
		for i, f := range d.Fields {
			at := decHistGluedAt(f)
			if at < 0 {
				continue
			}
			fields := decHistFieldRun(d.Fields[i+1:])
			// A cut inside the question leaves the next answer's heading at the line's end, above that answer's own question.
			cutQuestion := f[at+3+len("0000-00-00T00:00:00Z"):] == decHistAnswerEnd &&
				slices.ContainsFunc(fields, func(g string) bool { return strings.HasPrefix(g, "- Question") })
			if !d.Malformed && strings.HasPrefix(f, "- Question") && !cutQuestion {
				continue
			}
			add(f[at+3:], fields)
		}
		if !d.Malformed || d.proven {
			continue
		}
		for i, l := range d.Lines {
			at := decHistHeadingAt(l.Text)
			if l.Quoted || at < 0 {
				continue
			}
			var fields []string
			for _, f := range d.Lines[i+1:] {
				if decHistBlank(f.Text) || strings.HasPrefix(f.Text, decHistFenceClose) || decHistHeadingAt(f.Text) >= 0 {
					break
				}
				if !f.Quoted && strings.HasPrefix(f.Text, "- ") {
					fields = append(fields, f.Text)
				}
			}
			add(l.Text[at+3:], fields)
		}
	}
	return out
}

// decHistFieldRun is the "- " lines that the field lines open with.
func decHistFieldRun(fields []string) []string {
	n := 0
	for n < len(fields) && strings.HasPrefix(fields[n], "- ") {
		n++
	}
	return slices.Clone(fields[:n])
}

// decHistHeadingAt is where the last dated heading of a line starts, -1 for none.
func decHistHeadingAt(l string) int {
	for i := strings.LastIndex(l, "## "); i >= 0; i = strings.LastIndex(l[:i], "## ") {
		if decHistDated(l[i:]) {
			return i
		}
	}
	return -1
}

// decHistGluedAt is where the last heading that a writer gives, "## <time to the second>Z -- ", starts further on than
// the start of a line, -1 for none.
func decHistGluedAt(l string) int {
	const form = "0000-00-00T00:00:00Z -- "
	for i := strings.LastIndex(l, "## "); i > 0; i = strings.LastIndex(l[:i], "## ") {
		t := l[i+3:]
		n := 0
		for n < len(form) && n < len(t) && (form[n] == '0' && t[n] >= '0' && t[n] <= '9' || form[n] != '0' && t[n] == form[n]) {
			n++
		}
		if n == len(form) {
			return i
		}
	}
	return -1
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
