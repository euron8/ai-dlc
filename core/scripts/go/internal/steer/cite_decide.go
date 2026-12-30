package steer

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The two bounds of a citation. Neither is read from the environment or from a flag: a bound a caller can
// widen is no bound.
const (
	// CiteToleranceSeconds is how far an operator record may stand from the time the citation states.
	CiteToleranceSeconds = 7200
	// CiteFloor is the least length of a quote, normalised, in UTF-16 code units.
	CiteFloor = 12
)

// The answers a citation gets. Each is the first word of Values["answer"].
const (
	CiteMatch         = "MATCH"
	CiteNoMatch       = "NOMATCH"
	CiteShort         = "NOMATCH-SHORT"
	CiteUnparseableAt = "NOMATCH-UNPARSEABLE-AT"
	CiteNoRecords     = "NOMATCH-NO-RECORDS"
	CitePruned        = "NOMATCH-TRANSCRIPT-PRUNED"
)

// QuoteNormal is a quote as it is compared: every run of white space one space, the ends trimmed, lower case. The
// lower case is the one the citation rules were written for, in which U+0130 becomes an i and a combining dot.
// There U+03A3 becomes one of two letters by its place in a word; here it is left as it is, so that a text
// holding it equals no quote written with either of them, and a quote holding it is refused (citer.pair).
func QuoteNormal(s string) string {
	parts := strings.Split(strings.Trim(spaceRunRe.ReplaceAllString(s, " "), " "), capitalSigma)
	for i, p := range parts {
		parts[i] = strings.ToLower(strings.ReplaceAll(p, "\u0130", "i\u0307"))
	}
	return strings.Join(parts, capitalSigma)
}

const capitalSigma = "\u03a3"

// QuoteLength is a text's length in UTF-16 code units, the unit CiteFloor is stated in.
func QuoteLength(s string) int { return len(utf16.Encode([]rune(s))) }

// AuthRowSegments are the quoted segments of an operator-authorization line, in order, the empty ones left
// out. An odd count of quote marks leaves the text after the last one as a segment.
func AuthRowSegments(line string) []string {
	var out []string
	for _, l := range strings.Split(line, "\n") {
		for i, p := range strings.Split(l, `"`) {
			if i%2 == 1 && p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// AuthRowQuote is the quote an operator-authorization line cites: its first quoted segment long enough to
// verify. A line with no quoted segment gives what follows its first `|`, trimmed. When no segment is long
// enough it gives the longest, so that a message can name something the reader finds in the file. A line that
// is not UTF-8 text gives "", which is under every floor: its length and its white space cannot be read.
func AuthRowQuote(line string) string {
	if !utf8.ValidString(line) {
		return ""
	}
	segs := AuthRowSegments(line)
	if len(segs) == 0 {
		rest := line
		if i := strings.Index(line, "|"); i >= 0 {
			rest = line[i+1:]
		}
		for _, l := range strings.Split(rest, "\n") {
			segs = append(segs, strings.Trim(l, " \t\v\f\r"))
		}
	}
	longest := ""
	for _, s := range segs {
		if len(s) > len(longest) {
			longest = s
		}
	}
	for _, s := range segs {
		if QuoteLength(strings.Trim(spaceRunRe.ReplaceAllString(s, " "), " ")) >= CiteFloor {
			return s
		}
	}
	return longest
}

var authRowTimeRe = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?(Z|[+-][0-9]{2}:?[0-9]{2})?`)

// AuthRowTime is the time an operator-authorization line states: the first date with a time of day, to the minute at least,
// on its first line that holds one; "" when it holds none. A time to the minute is that minute.
func AuthRowTime(line string) string {
	for _, l := range strings.Split(line, "\n") {
		if m := authRowTimeRe.FindString(l); m != "" {
			return m
		}
	}
	return ""
}

// AuthSlot is one citation of an operator-authorization line, `<time> | "<quote>"`: the quote is what stands between the
// marks directly after the bar, and no other quoted text of the line stands in for it.
type AuthSlot struct {
	At     string // the time nearest before the bar, "" when a date with a time of day does not stand there
	Quote  string
	Quoted bool // false: no closed quote stands directly after the bar
}

// AuthRowSlots are the citations of one operator-authorization line, in order. The first bar opens one whatever stands
// around it. A later bar, outside every citation's quote, opens one when a quote follows it or a time stands before it;
// any other is a bar of the prose.
func AuthRowSlots(line string) []AuthSlot {
	var out []AuthSlot
	before := ""
	for {
		head, rest, bar := strings.Cut(line, "|")
		before += head
		if !bar {
			return out
		}
		s := AuthSlot{}
		if all := authRowTimeRe.FindAllString(before, -1); len(all) > 0 {
			s.At = all[len(all)-1]
		}
		opened, marked := strings.CutPrefix(strings.TrimLeft(rest, " \t"), `"`)
		if marked {
			if quote, after, closed := strings.Cut(opened, `"`); closed {
				s.Quote, s.Quoted, rest = quote, true, after
			}
		}
		if marked || s.At != "" || len(out) == 0 {
			out = append(out, s)
			before = ""
		}
		line = rest
	}
}

// answerBlock is the answers one result block gives, and the tool use it replies to.
type answerBlock struct {
	useID   string
	answers []string
}

// tuple is what a record keeps for the citation: its texts, with the answer blocks not yet resolved,
// because the question that names them may stand in another member of the corpus.
type tuple struct {
	stamp    string
	ms       int64
	timed    bool
	typed    string
	rest     string // a slash command's arguments, else a queued human message
	fromArgs bool
	blocks   []answerBlock
}

// tupleOf is the record's tuple; ok is false for a record with no citable text of any kind.
func tupleOf(r rec, o Origin) (tuple, bool) {
	t := tuple{stamp: r.stamp, ms: r.ms, timed: r.timed, typed: r.cited(o)}
	args := r.commandArgs()
	t.rest, t.fromArgs = args, args != ""
	if args == "" {
		t.rest = r.queued(o)
	}
	if r.kind == "user" {
		for _, b := range r.blocks {
			if b.kind != "tool_result" {
				continue
			}
			if a := b.answersOf(); len(a) > 0 {
				t.blocks = append(t.blocks, answerBlock{useID: b.useID, answers: a})
			}
		}
	}
	return t, t.typed != "" || t.rest != "" || len(t.blocks) > 0
}

// candidate is one record that can carry a quote: its citable text, normalised.
type candidate struct {
	stamp    string
	ms       int64
	timed    bool
	text     string
	raw      string   // text as written, its line ends kept
	answers  []string // each answer of a question the corpus holds, as written
	fromArgs bool     // the text is a slash command's arguments
}

// resolve turns tuples into candidates against the questions the set of members holds. partial says members
// were left out: a record with an answer block whose question is not in the set would get a text the whole
// corpus does not give it, so it gives no candidate.
func resolve(tuples []tuple, asked map[string]bool, partial bool) []candidate {
	var out []candidate
	for _, t := range tuples {
		var answers []string
		missing := false
		for _, b := range t.blocks {
			if !asked[b.useID] {
				missing = true
				continue
			}
			answers = append(answers, b.answers...)
		}
		if partial && missing {
			continue
		}
		joined := trimSpace(strings.Join(answers, " "))
		c := candidate{stamp: t.stamp, ms: t.ms, timed: t.timed, answers: answers}
		switch {
		case t.typed != "":
			c.text = t.typed
		case joined != "":
			c.text = joined
		default:
			c.text, c.fromArgs = t.rest, t.fromArgs
		}
		if c.text == "" {
			continue
		}
		c.raw, c.text = c.text, QuoteNormal(c.text)
		out = append(out, c)
	}
	return out
}

var (
	dispositionRe = regexp.MustCompile(`^(strike|reword|confirm) lr-s[0-9]+-[0-9]+$`)
	badgeSuffix   = " (recommended)"
)

// carrier decides whether one candidate carries a normalised quote. A quote shaped as a disposition (strike,
// reword or confirm of one residue id) names a choice among options the lead wrote: it is carried only by
// one whole answer equal to it, the recommended badge aside. Any other quote is carried by a candidate whose
// text holds it in one unbroken run of the operator's own lines: words that stand only in a quoted history entry, or
// only on two sides of one, are not carried. An error says the text holds the quote and a history that would tell
// whose words they are cannot be read. split is asked only about a text that holds the quote.
func carrier(needle string, split ownSplit) func(c candidate) (bool, error) {
	plain := strings.TrimSuffix(needle, badgeSuffix)
	if !dispositionRe.MatchString(plain) {
		return func(c candidate) (bool, error) {
			if !strings.Contains(c.text, needle) {
				return false, nil
			}
			lines, err := split(c.raw)
			if err != nil {
				return false, err
			}
			for _, run := range OwnRuns(lines) {
				if strings.Contains(QuoteNormal(run), needle) {
					return true, nil
				}
			}
			return false, nil
		}
	}
	return func(c candidate) (bool, error) {
		for _, a := range c.answers {
			if strings.TrimSuffix(QuoteNormal(a), badgeSuffix) == plain {
				return true, nil
			}
		}
		return false, nil
	}
}

// bound is an optional time: set false means none was given.
type bound struct {
	ms  int64
	set bool
}

// carriers is what a set of candidates says of one quote.
type carriers struct {
	hit     *candidate // the first that carries it, at or after since and inside the window around at
	outside int        // how many carried it outside the window, before the hit
	open    *candidate // the first, there too, that would carry it but for a history that cannot be read
	unread  error      // that history, nil with no open
}

// firstCarrier looks for the quote among the candidates. A candidate whose time cannot be read carries nothing.
func firstCarrier(cands []candidate, needle string, split ownSplit, since, at bound) carriers {
	var found carriers
	carries := carrier(needle, split)
	const tol = int64(CiteToleranceSeconds) * 1000
	for i := range cands {
		c := &cands[i]
		if !c.timed || since.set && c.ms < since.ms {
			continue
		}
		if at.set && (c.ms-at.ms > tol || at.ms-c.ms > tol) {
			if yes, _ := carries(*c); yes {
				found.outside++
			}
			continue
		}
		yes, err := carries(*c)
		if yes {
			found.hit = c
			return found
		}
		if err != nil && found.open == nil {
			found.open, found.unread = c, err
		}
	}
	return found
}

var (
	histSessionRe = regexp.MustCompile(`^- Session: ([A-Za-z0-9-]+)$`)
	histHashRe    = regexp.MustCompile(`^- SHA256: ([0-9a-f]{64})$`)
	histToolRe    = regexp.MustCompile(`^- Tool-use: toolu_[A-Za-z0-9_-]+$`)
	histAnswerRe  = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z) -- AskUserQuestion$`)

	historyLineRe = regexp.MustCompile(`[\n\r\x{2028}\x{2029}]`)
	historyHeadRe = regexp.MustCompile(`(?:^|[\n\r\x{2028}\x{2029}])(## )`)
	historyBodyRe = regexp.MustCompile("(?s)(?:^|[\n\r\\x{2028}\\x{2029}])```text\n(.*?)\n```(?:[\n\r\\x{2028}\\x{2029}]|$)")
)

// histField is the first capture of re on the first field line it matches, "" for none.
func histField(e record.DecHistEntry, re *regexp.Regexp) string {
	for _, l := range e.Fields {
		if m := re.FindStringSubmatch(l); m != nil {
			if len(m) > 1 {
				return m[1]
			}
			return m[0]
		}
	}
	return ""
}

// headingPieces cuts a history at its headings alone: the first piece is what stands before any heading, and each
// other one runs from behind one "## " that opens a line to the next, inside a body too. No count is read, so an
// entry whose count is wrong hides none after it. A line ends at a newline, a carriage return, U+2028 or U+2029.
func headingPieces(text string) []string {
	var out []string
	from := 0
	starts := historyHeadRe.FindAllStringSubmatchIndex(text, -1)
	for _, at := range starts {
		out = append(out, text[from:at[2]])
		from = at[3]
	}
	return append(out, text[from:])
}

// headingEntry is the entry of one piece: its heading ends at a newline alone, and its body at the first closing fence.
func headingEntry(piece string) record.DecHistEntry {
	meta, _, _ := strings.Cut(piece, "\n```text\n")
	heading, _, _ := strings.Cut(piece, "\n")
	e := record.DecHistEntry{Heading: heading, Fields: historyLineRe.Split(meta, -1)[1:], Malformed: true}
	if m := historyBodyRe.FindStringSubmatch(piece); m != nil {
		e.Body, e.Malformed = m[1], false
	}
	return e
}

// prunedSessions are the sessions of the history's pieces that carry what is asked and whose transcript is not on
// disk beside the corpus, in the history's order, each once.
func prunedSessions(text string, carries func(piece string) bool, onDisk func(session string) bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range headingPieces(text) {
		sid := histField(record.DecHistEntry{Fields: historyLineRe.Split(p, -1)}, histSessionRe)
		if sid == "" || seen[sid] || !carries(p) || onDisk(sid) {
			continue
		}
		seen[sid] = true
		out = append(out, sid)
	}
	return out
}

// captured decides the accepted-capture route: ONE entry of the answers history must carry every guard
// itself. It is the record of an answered question with its tool use line; its body, normalised, EQUALS the
// quote; its time is inside the window around at and not before the entry above it; its hash is its body's;
// its session has no transcript on disk. An entry that equals the quote inside the window and whose
// transcript IS on disk refuses the route outright: that transcript was read and lacked the quote. So does an answer
// whose time is no time here, such as 24:00:00 or 30 February: the shell's program reads those as times on a later day.
func captured(entries []record.DecHistEntry, needle string, at int64, onDisk func(session string) bool) (stamp, session string, ok bool) {
	const tol = int64(CiteToleranceSeconds) * 1000
	var prev int64
	havePrev, contradicted := false, false
	for _, e := range entries {
		m := histAnswerRe.FindStringSubmatch(e.Heading)
		var ms int64
		dated := false
		if m != nil {
			if ms, dated = ParseTime(m[1], nil); !dated {
				return "", "", false
			}
		}
		ordered := dated && (!havePrev || ms >= prev)
		if dated {
			prev, havePrev = ms, true
		}
		if e.Malformed || !dated || QuoteNormal(e.Body) != needle {
			continue
		}
		if ms-at > tol || at-ms > tol {
			continue
		}
		sid := histField(e, histSessionRe)
		if sid != "" && onDisk(sid) {
			contradicted = true
			continue
		}
		sha := histField(e, histHashRe)
		if ok || sid == "" || histField(e, histToolRe) == "" || !ordered || sha == "" {
			continue
		}
		sum := sha256.Sum256([]byte(e.Body))
		if hex.EncodeToString(sum[:]) != sha {
			continue
		}
		stamp, session, ok = m[1], sid, true
	}
	if contradicted {
		return "", "", false
	}
	return stamp, session, ok
}
