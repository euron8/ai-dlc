package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// Why a block may have another cause than the failed checks alone. A caller that clears a gate on the one
// failed check it knows does so only when there is no such word.
const (
	adjudNoEscalations  = "no-escalations-file"
	adjudNoTranscripts  = "no-corpus"
	adjudVerifierError  = "verifier-error"
	adjudUnverifiedCite = "unverified-cite"
	// adjudPartlyCovered: other failures are suppressed or waived, and these are not.
	adjudPartlyCovered = "partly-covered"
	// adjudWaiverOpen: a FAIL_WAIVED row names no waiver that covers it.
	adjudWaiverOpen = "waiver-unresolved"
)

// AdjudSuppressedBy is the value of the verdict verb that holds the SUPPRESSED entries each lifted check stands on, as
// record.GatelogCoversText writes them. It is there when there are any.
const AdjudSuppressedBy = "suppressed_by"

const adjudTimedDecision = "Timed decision: "

// adjudCover is the escalation entries that may lift a failure, after each one's authorization was found in the
// operator's own words or in a timed decision that releases it.
type adjudCover struct {
	reason     string // why the entries could not be asked or checked at all
	inForce    []SuppressInForceRow
	waivers    []SuppressWaiverRow
	unverified int
	errors     int
	unbounded  int // found in the transcripts with no time to look around
}

// cover lists the entries and checks each. Whatever cannot be checked covers nothing.
func (c *adjudCase) cover(transcript, dir string) adjudCover {
	opts := c.suppressions()
	esc := opts.Escalations
	st, err := c.w.FS.Stat(esc)
	if errors.Is(err, fs.ErrNotExist) {
		return adjudCover{reason: adjudNoEscalations}
	}
	var (
		out     adjudCover
		inForce []SuppressInForceRow
		waivers []SuppressWaiverRow
	)
	if err == nil && !st.IsRegular {
		err = errors.New("not a plain file")
	}
	if err == nil {
		inForce, err = SuppressInForce(c.w, opts)
	}
	if err == nil {
		waivers, err = SuppressWaivers(c.w, opts)
	}
	if err != nil {
		checksSay(c.w.Stderr, "UNVERIFIABLE: the escalation entries cannot be listed, so none covers anything: %v\n", err)
		return adjudCover{reason: adjudVerifierError}
	}
	if len(inForce)+len(waivers) == 0 {
		return out
	}
	corpus, ok, err := c.corpus(transcript, dir)
	if err != nil {
		checksSay(c.w.Stderr, "UNVERIFIABLE: the transcripts cannot be read, so no entry covers anything: %v\n", err)
		return adjudCover{reason: adjudVerifierError}
	}
	if !ok {
		return adjudCover{reason: adjudNoTranscripts}
	}
	var asks []adjudAsk
	for _, r := range inForce {
		asks = append(asks, adjudAsk{auth: r.Auth, header: r.Short, kind: "in-force SUPPRESSED"})
	}
	for _, r := range waivers {
		asks = append(asks, adjudAsk{auth: r.Auth, header: r.Key, kind: "waiving"})
	}
	good := c.verify(asks, corpus, esc, &out)
	for i, r := range inForce {
		if good[i] {
			out.inForce = append(out.inForce, r)
		}
	}
	for i, r := range waivers {
		if good[len(inForce)+i] {
			out.waivers = append(out.waivers, r)
		}
	}
	return out
}

// corpus is where the operator's words are looked for: the directory named, else the directory of the
// transcript named, since an entry is often authorized in another session, else that transcript alone. A place that
// cannot be read is an error, and no later one is read in its stead.
func (c *adjudCase) corpus(transcript, dir string) (corpus steer.Corpus, ok bool, err error) {
	if dir != "" {
		if ok, err := c.holds(dir); err != nil || ok {
			return steer.Corpus{Dir: dir}, ok, err
		}
	}
	if transcript == "" {
		return steer.Corpus{}, false, nil
	}
	beside := transcript[:strings.LastIndexByte(transcript, '/')+1]
	if beside == "" {
		beside = "."
	}
	if ok, err := c.holds(beside); err != nil || ok {
		return steer.Corpus{Dir: beside}, ok, err
	}
	if st, there, err := checksStat(c.w, transcript); err != nil || !there || !st.IsRegular {
		return steer.Corpus{}, false, err
	}
	_, err = c.w.FS.ReadTail(transcript, 1)
	return steer.Corpus{Transcript: transcript}, err == nil, err
}

// holds says whether a directory counts as a corpus (steer.HoldsTranscript). A directory that cannot be listed, and one
// that does not count and has a transcript that cannot be read, are errors.
func (c *adjudCase) holds(dir string) (bool, error) {
	if steer.HoldsTranscript(c.w, dir) {
		return true, nil
	}
	st, there, err := checksStat(c.w, dir)
	if err != nil || !there || !st.IsDir {
		return false, err
	}
	names, err := c.w.FS.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".jsonl") {
			continue
		}
		p := strings.TrimRight(dir, "/") + "/" + n
		st, there, err := checksStat(c.w, p)
		if err == nil && there && !st.IsDir {
			if !st.IsRegular {
				return false, checksErrorf("the transcript %s is there and is no plain file", p)
			}
			_, err = c.w.FS.ReadTail(p, 0)
		}
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

type adjudAsk struct{ auth, header, kind string }

func (c *adjudCase) verify(asks []adjudAsk, corpus steer.Corpus, esc string, out *adjudCover) []bool {
	good := make([]bool, len(asks))
	note := func(word string, a adjudAsk, format string, args ...any) {
		checksSay(c.w.Stderr, "%s: the %s entry %s, so it covers nothing: %s\n", word, a.kind, fmt.Sprintf(format, args...), a.header)
	}
	unverified := func(a adjudAsk, format string, args ...any) {
		out.unverified++
		note("UNVERIFIED", a, format, args...)
	}
	unverifiable := func(a adjudAsk, format string, args ...any) {
		out.errors++
		note("UNVERIFIABLE", a, format, args...)
	}
	var (
		pairs []steer.CitePair
		of    []int
	)
	for i, a := range asks {
		if id, ok := strings.CutPrefix(a.auth, adjudTimedDecision); ok && strings.HasPrefix(id, "DP-") {
			switch r := c.decision(id, a.header, corpus, esc); {
			case r.Exit == 0 && r.Values["outcome"] == record.DecReleased:
				good[i] = true
			case r.Exit == 1:
				unverified(a, "names %s, which does not release it", id)
			default:
				unverifiable(a, "names %s, which could not be checked", id)
			}
			continue
		}
		quote := steer.AuthRowQuote(a.auth)
		pairs = append(pairs, steer.CitePair{Quote: quote, AuthorizedAt: steer.AuthRowTime(a.auth)})
		of = append(of, i)
	}
	if len(pairs) == 0 {
		return good
	}
	// The escalation file may stand in another project, whose histories also mark the quoted lines of a message.
	quoting, err := record.DecQuotingProjects(c.w, adjudEscFiles(esc))
	var answers []steer.CiteAnswer
	if err == nil {
		answers, err = steer.CiteBatch(c.w, corpus, "", pairs, quoting...)
	}
	for j, i := range of {
		switch {
		case err != nil:
			unverifiable(asks[i], "could not be looked for in the transcripts (%v)", err)
		case answers[j].Exit == 0:
			good[i] = true
			if pairs[j].AuthorizedAt == "" {
				out.unbounded++
			}
		case answers[j].Exit == 1:
			unverified(asks[i], "cites words that no operator turn holds around the time it gives")
		default:
			unverifiable(asks[i], "could not be looked for in the transcripts (%s)", strings.Join(answers[j].Notes, "; "))
		}
	}
	return good
}

// adjudJudged is what became of the checks that failed.
type adjudJudged struct {
	waived, suppressed, blocking []string
	covers                       map[string][]record.GatelogCover // by check, the SUPPRESSED entries it is lifted under
	reason                       string                           // "" when the blocking checks are the block's only cause
}

// adjudLift takes from the failed checks those a verified waiver or suppression covers.
func adjudLift(v record.AdjudVerdict, fails []string, cover adjudCover) adjudJudged {
	j := adjudJudged{covers: map[string][]record.GatelogCover{}}
	lifted := AdjudWaivedChecks(v, cover.waivers)
	open := false
	for _, r := range v.Verdicts {
		open = open || r.Verdict.Is(record.AdjudWaived) && !slices.Contains(lifted, r.CheckID.Text)
	}
	for _, id := range fails {
		covers := func(r SuppressInForceRow) bool {
			catalog := r.Catalog
			if catalog == "" {
				catalog = "core"
			}
			return v.Catalog.Is(catalog) && r.Check == id
		}
		switch {
		case slices.Contains(lifted, id):
			j.waived = append(j.waived, id)
			for _, r := range v.Verdicts {
				if w, ok := AdjudWaiverFind(cover.waivers, r.WaiverID.Text); ok && r.CheckID.Text == id && w.Status == suppressStatus {
					j.covers[id] = append(j.covers[id], record.GatelogCover{Heading: w.Key, Expires: w.Expires, Authorized: w.At})
				}
			}
		case slices.ContainsFunc(cover.inForce, covers):
			j.suppressed = append(j.suppressed, id)
			for _, r := range cover.inForce {
				if covers(r) {
					j.covers[id] = append(j.covers[id], record.GatelogCover{Heading: r.Key, Expires: r.Expires, Authorized: r.At})
				}
			}
		default:
			j.blocking = append(j.blocking, id)
		}
	}
	if len(j.blocking) == 0 {
		return j
	}
	record.AdjudSortIDs(j.blocking)
	switch {
	case cover.reason != "":
		j.reason = cover.reason
	case cover.errors > 0:
		j.reason = adjudVerifierError
	case cover.unverified > 0:
		j.reason = adjudUnverifiedCite
	case open:
		j.reason = adjudWaiverOpen
	case len(j.waived)+len(j.suppressed) > 0:
		j.reason = adjudPartlyCovered
	}
	return j
}

// decision asks whether a timed decision releases an entry.
func (c *adjudCase) decision(id, header string, corpus steer.Corpus, esc string) base.Result {
	flag, from := "--dir", corpus.Dir
	if from == "" {
		flag, from = "--transcript", corpus.Transcript
	}
	files := adjudEscFiles(esc)
	return base.Call(c.w, record.DecVerifyVerb, id, "--release", "ENTRY", header, flag, from,
		"--pending", files[0], "--pending", files[1])
}

// adjudEscFiles are the escalation file and the archive beside it.
func adjudEscFiles(esc string) []string { return []string{esc, suppressArchivePath(esc)} }
