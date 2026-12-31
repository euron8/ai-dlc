package steer

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// CiteQuery is one citation to verify: did a genuine operator message carry this quote, at or after Since
// and, when AuthorizedAt is given, within CiteToleranceSeconds of it. AcceptCaptured comes from the command
// line or the calling program only, never from the environment.
type CiteQuery struct {
	Corpus
	Quote          string
	Since          string
	AuthorizedAt   string
	AcceptCaptured bool
	Requests       string // the history of typed requests a quoted entry is known by; empty is the World's own
	Answers        string // the history of picked answers, likewise
	// Quoting are other projects whose histories also mark quotes (OwnLines).
	Quoting []string
}

// CitePair is one citation of a batch: the quote and the time its record states, "" for no bound.
type CitePair struct {
	Quote        string
	AuthorizedAt string
}

// CiteAnswer is the answer to one citation.
type CiteAnswer struct {
	Exit      int      // 0 a match, 1 no match or a refused input, 2 the question could not be put
	Answer    string   // "MATCH <time>", or a NOMATCH token
	MatchedAt string   // the matching record's time
	Route     string   // on a match: "transcript", or "captured" for the accepted-capture route
	Report    string   // which corpus the answer was taken over, and how much of it
	Notes     []string // what goes to standard error, the report among them
	Unread    bool     // the exit is 2 for an operator history that cannot be read; the corpus was read
}

// Routes a match can come by.
const (
	RouteTranscript = "transcript"
	RouteCaptured   = "captured"
)

// citer answers citations over one opened corpus, reading no member twice.
type citer struct {
	w       base.World
	o       opened
	rd      *reader
	since   bound
	sinceOK bool // false: a lower bound was given and cannot be read
	sinceIn string
	own     ownSplit
}

// newCiter opens the corpus of a query. Its quote, its time and its route are each pair's own.
func newCiter(w base.World, q CiteQuery) (*citer, error) {
	since := q.Since
	origin, err := OriginRead(w)
	if err != nil {
		return nil, fmt.Errorf("the harness-origin declaration cannot be read: %w", err)
	}
	ci := &citer{w: w, sinceOK: true, sinceIn: since, own: OwnLines(w, q.Requests, q.Answers, q.Quoting...)}
	if since != "" {
		ci.since.ms, ci.since.set = ParseTime(since, LocalZone(w))
		ci.sinceOK = ci.since.set
	}
	if ci.o, err = q.Corpus.open(w, ci.since); err != nil {
		return nil, err
	}
	ci.rd = newReader(w, origin, ci.o.single)
	return ci, nil
}

func refused(token string, notes ...string) CiteAnswer {
	return CiteAnswer{Exit: 1, Answer: token, Notes: notes}
}

func (ci *citer) pair(quote, authorizedAt string, acceptCaptured bool) CiteAnswer {
	needle := QuoteNormal(quote)
	// The floor is a fact about the quote, so it is decided before any record is read.
	if n := QuoteLength(needle); n < CiteFloor {
		return refused(CiteShort, fmt.Sprintf("%s: the cited quote is %d character(s) after white space is collapsed and trimmed, under the floor of %d; a quote that short is carried by too many operator turns to be evidence of any one", CiteShort, n, CiteFloor))
	}
	if strings.Contains(needle, capitalSigma) {
		return refused(CiteNoMatch, "the cited quote holds a capital sigma (U+03A3), whose lower case depends on its place in a word, so no record can be shown to carry it; cite words without it")
	}
	var at bound
	if authorizedAt != "" {
		// A time with no zone is UTC here: the window must not move with the machine the check runs on.
		if at.ms, at.set = ParseTime(authorizedAt, nil); !at.set {
			return refused(CiteUnparseableAt, fmt.Sprintf("the authorization time %q is not a timestamp, so the citation's window cannot be computed; refusing, not verifying unbounded", authorizedAt))
		}
	}
	if !ci.sinceOK {
		return refused(CiteNoMatch, fmt.Sprintf("the lower bound %q is not a timestamp, so no record can be shown to follow it", ci.sinceIn))
	}
	const tol = int64(CiteToleranceSeconds) * 1000
	o := ci.o
	matched := func(hit *candidate, report string) CiteAnswer {
		return CiteAnswer{Answer: CiteMatch + " " + hit.stamp, MatchedAt: hit.stamp, Route: RouteTranscript,
			Report: report, Notes: []string{report}}
	}
	// The members that can hold the cited moment first. Only a match is an answer there: every other
	// answer is taken over the whole corpus.
	if at.set && !o.single {
		var set []string
		for _, f := range o.files {
			if mt, known := o.mtimes[f]; known && mt < at.ms-tol {
				continue
			}
			set = append(set, f)
		}
		_, cands, err := ci.rd.candidates(set, true)
		if err != nil {
			return CiteAnswer{Exit: 2, Notes: []string{err.Error()}}
		}
		if found := firstCarrier(cands, needle, ci.own, ci.since, at); found.hit != nil {
			return matched(found.hit, fmt.Sprintf("cite: scanned %d transcript(s) from %s, of %d", len(set), base.ShownName(o.id), len(o.files)))
		}
	}
	count, cands, err := ci.rd.candidates(o.files, false)
	if err != nil {
		return CiteAnswer{Exit: 2, Notes: []string{err.Error()}}
	}
	found := firstCarrier(cands, needle, ci.own, ci.since, at)
	if found.hit != nil {
		return matched(found.hit, fmt.Sprintf("cite: scanned %d transcript(s) from %s", len(o.files), base.ShownName(o.id)))
	}
	if found.open != nil {
		return CiteAnswer{Exit: 2, Unread: true, Notes: []string{fmt.Sprintf("%s. The message at %s holds the cited words, which may be quoted from an older entry there. Fix: make each file named here readable, then run the command again.", strings.ReplaceAll(found.unread.Error(), "\n", "; "), found.open.stamp)}}
	}
	outside := found.outside
	// A refusal's report says how many damaged lines it was taken without. A match's does not.
	left := ci.leftOut()
	// No record at all is a fact about the corpus, and only when files were read: an empty list is a
	// fact about the lower bound, which the lead writes, and keeps the plain answer.
	if count == 0 {
		report := fmt.Sprintf("cite: 0 records across %d transcript(s) from %s", len(o.files), base.ShownName(o.id)) + left
		token := CiteNoMatch
		if len(o.files) > 0 {
			token = CiteNoRecords
		}
		return CiteAnswer{Exit: 1, Answer: token, Report: report, Notes: []string{report}}
	}
	window := ""
	switch {
	case at.set && outside > 0:
		window = fmt.Sprintf(", though %d operator turn(s) carried it outside the +/-%ds window around the cited authorization time %s: the words were said, but not when this record says they were", outside, CiteToleranceSeconds, authorizedAt)
	case at.set:
		window = fmt.Sprintf(" within +/-%ds of the cited authorization time %s", CiteToleranceSeconds, authorizedAt)
	}
	report := fmt.Sprintf("cite: scanned %d transcript(s) from %s, no genuine operator message carried it%s", len(o.files), base.ShownName(o.id), window)
	ans := CiteAnswer{Exit: 1, Answer: CiteNoMatch, Report: report + left, Notes: []string{report + left}}

	// The words may have been captured in a session whose transcript is gone. That is a diagnosis and
	// acquits nothing, except by the accepted-capture route.
	log := record.HistoryAnswersPath(ci.w)
	raw, err := base.ReadPlain(ci.w.FS, log)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			ans.Notes = append(ans.Notes, fmt.Sprintf("cite: the check for a pruned transcript was not made: %v", err))
		}
		return ans
	}
	onDisk := o.onDisk(ci.w)
	text := string(raw)
	pruned := prunedSessions(text, func(piece string) bool {
		return strings.Contains(QuoteNormal(headingEntry(piece).Body), needle)
	}, onDisk)
	if len(pruned) == 0 {
		return ans
	}
	// U+FFFD stands for bytes that are not valid UTF-8, and programs differ in how many bytes one stands for: a quote
	// that holds it is accepted on no captured answer.
	if acceptCaptured && at.set && !strings.Contains(needle, "\uFFFD") {
		notAccepted := func(err error) CiteAnswer {
			ans.Notes = append(ans.Notes, fmt.Sprintf("cite: the captured answer was not accepted: %v", err))
			return ans
		}
		// DecHistReadBytes opens the requests history too, whatever it is, and opening a pipe can wait for ever.
		requests := record.HistoryRequestsPath(ci.w)
		if _, err := base.ReadPlain(ci.w.FS, requests); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return notAccepted(fmt.Errorf("%s cannot be read: %w", base.ShownName(requests), err))
		}
		// The history read by its counts and read by its headings must both accept an entry; the one
		// named is the one that the reading by headings, the shell's, accepts.
		hist, err := record.DecHistReadBytes(ci.w, log)
		if err != nil {
			return notAccepted(err)
		}
		var byHeading []record.DecHistEntry
		for _, p := range headingPieces(text)[1:] {
			byHeading = append(byHeading, headingEntry(p))
		}
		_, _, counted := captured(hist.Entries, needle, at.ms, onDisk)
		if stamp, session, ok := captured(byHeading, needle, at.ms, onDisk); ok && counted {
			note := fmt.Sprintf("cite: accepted as captured: %s holds it at %s in session %s, whose transcript is not on disk in %s", base.ShownName(log), stamp, session, base.ShownName(o.beside))
			return CiteAnswer{Answer: CiteMatch + " " + stamp, MatchedAt: stamp, Route: RouteCaptured, Report: report,
				Notes: []string{report, note}}
		}
	}
	ans.Answer = CitePruned
	ans.Notes = append(ans.Notes, fmt.Sprintf("cite: %s captured it in session(s) %s, whose transcript is not on disk in %s: pruned, so the words cannot be verified either way", base.ShownName(log), strings.Join(pruned, ", "), base.ShownName(o.beside)))
	return ans
}

// leftOut says how many damaged lines the corpus's members hold, once all are read; "" for none.
func (ci *citer) leftOut() string {
	count, line, file := 0, 0, ""
	for _, f := range ci.o.files {
		m := ci.rd.cache[f]
		if m.damaged > 0 && count == 0 {
			line, file = m.firstDamaged, base.ShownName(absolute(ci.w, f))
		}
		count += m.damaged
	}
	if count == 0 {
		return ""
	}
	return "; " + leftOutNote(count, line, file)
}

// Cite verifies one citation. Exit 2 with a note says the question could not be put: the corpus, a member
// or the declaration cannot be read, the only message that holds the words may quote them from a history that cannot be
// read, or the accepted-capture route was asked for with no time of day.
func Cite(w base.World, q CiteQuery) CiteAnswer {
	if q.AcceptCaptured && !capturedAtRe.MatchString(q.AuthorizedAt) {
		return CiteAnswer{Exit: 2, Notes: []string{fmt.Sprintf("the accepted-capture route needs an authorization time with a time of day, YYYY-MM-DDTHH:MM (seconds, fraction and zone optional); got %q", q.AuthorizedAt)}}
	}
	ci, err := newCiter(w, q)
	if err != nil {
		return CiteAnswer{Exit: 2, Notes: []string{err.Error()}}
	}
	return ci.pair(q.Quote, q.AuthorizedAt, q.AcceptCaptured)
}

// CiteBatch verifies many citations over one corpus, reading no member twice. Each pair gets the answer a
// single citation gets, its report included, in the pairs' order; no pair's answer touches another's. An
// error says the batch could not be put at all. quoting is CiteQuery.Quoting.
func CiteBatch(w base.World, c Corpus, since string, pairs []CitePair, quoting ...string) ([]CiteAnswer, error) {
	ci, err := newCiter(w, CiteQuery{Corpus: c, Since: since, Quoting: quoting})
	if err != nil {
		return nil, err
	}
	out := make([]CiteAnswer, len(pairs))
	for i, p := range pairs {
		out[i] = ci.pair(p.Quote, p.AuthorizedAt, false)
	}
	return out, nil
}

// CiteVerb is `steering cite`. With neither corpus flag it reads this session's directory.
func CiteVerb(w base.World, args []string) base.Result {
	var sinces, ats []string
	accept := false
	c, rest, ok := corpusFlags(args, map[string]*[]string{"--since": &sinces, "--authorized-at": &ats},
		map[string]*bool{"--accept-captured": &accept})
	since, s1 := one(sinces)
	at, s2 := one(ats)
	if !ok || !s1 || !s2 || len(rest) != 1 || c.Transcript != "" && c.Dir != "" {
		return base.Usage(w, VerbCite)
	}
	if c.Transcript == "" && c.Dir == "" {
		var err error
		if c, err = DeriveCorpus(w, true); err != nil {
			return base.Refuse(w, "%s: no corpus named and this session's transcript was not found: %v", VerbCite, err)
		}
	}
	a := Cite(w, CiteQuery{Corpus: c, Quote: rest[0], Since: since, AuthorizedAt: at, AcceptCaptured: accept})
	for _, n := range a.Notes {
		fmt.Fprintln(w.Stderr, base.ShownName(n))
	}
	if a.Answer != "" {
		fmt.Fprintln(w.Stdout, a.Answer)
	}
	return base.Result{Exit: a.Exit, Values: map[string]string{
		"answer": a.Answer, "matched_at": a.MatchedAt, "report": a.Report, "route": a.Route}}
}
