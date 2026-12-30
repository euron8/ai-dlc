package round

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// convCiteKey is one question about the operator's words.
type convCiteKey struct{ Dir, File, Quote, Since, At, Requests, Answers string }

// convCorpus is the transcripts a citation or a timer is read from: the directory when it holds one, else the
// file when it can be read. ok is false when there is neither.
func (r *convRun) convCorpus() (c steer.Corpus, ok bool) {
	if steer.HoldsTranscript(r.w, r.args.TranscriptDir) {
		return steer.Corpus{Dir: r.args.TranscriptDir}, true
	}
	if f := r.args.Transcript; f != "" {
		if st, err := r.w.FS.Stat(f); err == nil && !st.IsDir {
			if _, err := r.w.FS.ReadTail(f, 0); err == nil {
				return steer.Corpus{Transcript: f}, true
			}
		}
	}
	return steer.Corpus{}, false
}

// convBlind is the answer for a record nothing could check: the gate refuses it, the other verbs take it as it
// stands and name it.
func (r *convRun) convBlind(rec, what, why string) convReleased {
	if r.full() {
		return convReleased{Why: what + " cannot be verified: " + why + ". Fix: pass `--transcript-dir` with the directory that holds the session's transcripts."}
	}
	line := convOneLine(rec) + "\t" + convOneLine(why)
	r.core.Unverifiable = convAddLine(r.core.Unverifiable, line)
	r.say("NOT VERIFIED: %s: %s: %s", rec, what, why)
	return convReleased{Open: true}
}

const convNoCorpus = "no readable transcript was given"

// convReleaseCited judges a record on the operator's words it quotes.
func (r *convRun) convReleaseCited(rec string, f convRecordFacts, idx int) (convReleased, error) {
	if f.Auth == "" {
		return convReleased{Why: "it carries neither `operator_authorization:` nor `timed_decision:`, and a record releases a stop only on one of them. " + convFixAuthorized + "."}, nil
	}
	quote := steer.AuthRowQuote(f.Auth)
	if why := convQuoteShort(quote); why != "" {
		return convReleased{Why: why}, nil
	}
	if why := convQuoteOdd(quote); why != "" {
		return convReleased{Why: why, Odd: true}, nil
	}
	const what = "its operator_authorization"
	corpus, ok := r.convCorpus()
	if !ok {
		return r.convBlind(rec, what, convNoCorpus), nil
	}
	since, at := r.passes[idx].At, steer.AuthRowTime(f.Auth)
	home, err := r.convRecordProject(rec)
	if err != nil {
		return convReleased{}, err
	}
	// A quoted entry is known by the histories of the record's own project; with none, by the World's.
	requests, answers := "", ""
	if home != "" {
		project := r.w
		project.Root = home
		requests, answers = record.HistoryRequestsPath(project), record.HistoryAnswersPath(project)
	}
	key := convCiteKey{corpus.Dir, corpus.Transcript, quote, since, at, requests, answers}
	a, known := r.core.cites[key]
	if !known {
		a = steer.Cite(r.w, steer.CiteQuery{Corpus: corpus, Quote: quote, Since: since, AuthorizedAt: at, Requests: requests, Answers: answers})
		if r.core.cites == nil {
			r.core.cites = map[convCiteKey]steer.CiteAnswer{}
		}
		r.core.cites[key] = a
	}
	where := corpus.Dir + corpus.Transcript
	switch convCiteMeans(a.Exit, a.Answer) {
	case convCiteYes:
		return convReleased{Unbounded: at == ""}, nil
	case convCiteBlind:
		if a.Exit == 1 {
			return r.convBlind(rec, what, "the transcripts in "+where+" hold no record of the lead session"), nil
		}
		why := strings.Join(a.Notes, "; ")
		// The transcripts were given and read: what is missing is not a directory.
		if a.Unread && r.full() {
			return convReleased{Why: what + " cannot be verified: " + why, Unread: true}, nil
		}
		if a.Unread {
			return r.convBlind(rec, what, why), nil
		}
		return r.convBlind(rec, what, "the transcripts could not be asked: "+why), nil
	case convCiteBadTime:
		return convReleased{Why: fmt.Sprintf("its operator_authorization states a time that cannot be read (%s). Fix: write the time of the operator's message as YYYY-MM-DDTHH:MM:SSZ.", at)}, nil
	}
	near := ""
	if at != "" {
		near = " near " + at
	}
	return convReleased{Why: fmt.Sprintf("it quotes \"%s\", which no operator message in %s carries at or after %s%s (%s). Fix: put the decision to the operator and quote the answer with its time.",
		quote, where, convOr(since, "the start"), near, a.Answer)}, nil
}

// convReleaseTimed judges a record on the decision it says proceeded on its timer.
func (r *convRun) convReleaseTimed(rec string, f convRecordFacts, idx int) (convReleased, error) {
	p := r.passes[idx]
	if why := convTimedSound(f, p); why != "" {
		return convReleased{Why: why}, nil
	}
	// The first record that may cite the decision too, read with every odd byte dropped or not to be read at all:
	// asked after it, whatever else is wrong with the record is said in its place.
	loose := ""
	taken := func(v convReleased, err error) (convReleased, error) {
		if err == nil && v.Why == "" && loose != "" {
			v.Why, v.Odd = loose, true
		}
		return v, err
	}
	others, err := r.convSiblings(rec)
	if err != nil {
		return convReleased{}, err
	}
	for _, o := range others {
		if convBase(o) == convBase(rec) || !convRecordBefore(o, rec) {
			continue
		}
		other, err := r.convRecordRead(o)
		if bad := convRecordUnusable(o); err != nil && bad != "" {
			loose = convOr(loose, fmt.Sprintf("it cites %s, which %s may cite too and cannot be read: %s", f.Timed, o, bad))
			continue
		}
		if err != nil {
			return convReleased{}, err
		}
		if convTimedSeen(other.Data) == f.Timed {
			why := fmt.Sprintf("it cites %s, which %s already cites; one decision releases one record. Fix: put this stop on a DECISION PENDING block of its own, under a new id.", f.Timed, convBase(o))
			if convTimedID(other.Data) == f.Timed {
				return convReleased{Why: why}, nil
			}
			loose = convOr(loose, why)
		}
	}
	what := "its timed_decision " + f.Timed
	corpus, ok := r.convCorpus()
	if !ok {
		return taken(r.convBlind(rec, what, convNoCorpus), nil)
	}
	q := steer.TimedQuery{Corpus: corpus, ID: f.Timed, Since: p.At, Binds: []string{convBase(p.File)}, BindsBadged: []string{f.Kind}, ActedPath: []string{convBase(rec)}}
	if idx < r.convLast() {
		q.ActedAt = r.passes[idx+1].At
	}
	home, err := r.convRecordProject(rec)
	if err != nil {
		return convReleased{}, err
	}
	project := r.w
	project.Root = home
	if home != "" {
		q.Pending = record.DecPendingPaths(project)
		q.Requests, q.Answers = record.HistoryRequestsPath(project), record.HistoryAnswersPath(project)
	}
	a := steer.Timed(r.w, q)
	switch convTimedMeans(a.Exit, a.Answer) {
	case convCiteBlind:
		if a.Exit == 1 {
			return taken(r.convBlind(rec, what, "the transcripts in "+corpus.Dir+corpus.Transcript+" hold no record of the lead session"), nil)
		}
		why := strings.Join(a.Notes, "; ")
		// The transcripts were given and read: what is missing is not a directory.
		if a.Damaged && r.full() {
			return taken(convReleased{Why: what + " cannot be verified: " + why}, nil)
		}
		return taken(r.convBlind(rec, what, "the transcripts could not be asked: "+why), nil)
	case convCiteNo:
		return convReleased{Why: convTimedRefused(f.Timed, a.Answer, convBase(p.File), f.Kind, corpus.Dir+corpus.Transcript)}, nil
	}
	// Asked while the stop is live only: once a later pass has run no new decision can be dated before it, so the record keeps
	// the release that let that pass run.
	if home != "" && idx == r.convLast() {
		used, err := record.DecReviewUse(project, f.Timed)
		if err != nil {
			return convReleased{}, err
		}
		if used != "" {
			return convReleased{Why: fmt.Sprintf("it cites %s, and %s. Fix: quote the operator in `operator_authorization:`, or put this stop on a DECISION PENDING block of its own, under a new id.", f.Timed, used)}, nil
		}
	}
	if a.Late != "" {
		r.core.Late = convAddLine(r.core.Late, convOneLine(rec)+"\t"+convOneLine(a.Late))
		r.say("LATE ANSWER: %s: an operator record at %s follows the timed decision %s", rec, a.Late, f.Timed)
	}
	// An answer tagged to the decision after the lead proceeded ends the record's authority at the gate; the
	// other verbs do not stop the work that applies it.
	if !r.full() || home == "" {
		return taken(convReleased{}, nil)
	}
	t, err := r.convAnswered(project, f.Timed, a.Act)
	if err != nil {
		return convReleased{}, err
	}
	if t != "" {
		return convReleased{Why: fmt.Sprintf("it cites %s, and the operator answered that decision at %s, after the work proceeded, so the timer no longer releases it. Fix: record the resolution again with the operator's words in `operator_authorization:` and no `timed_decision:`, and when the answer differs from the recommendation apply it and mark the escalation entry `**Reversed:** <UTC time>`.", f.Timed, t)}, nil
	}
	return taken(convReleased{}, nil)
}

// convAnswered is when the operator answered the decision after the act, in either history; "" when in neither. An answer
// picked on a menu counts when a record can quote it.
func (r *convRun) convAnswered(project base.World, id, act string) (string, error) {
	log := record.HistoryRequestsPath(project)
	// Two readings, the one that ends a line at a NUL and then the one that takes each line whole: a tag either finds on an
	// entry ends the release.
	for _, read := range []func(base.World, string) (record.DecHistList, error){record.DecHistRead, record.DecHistReadBytes} {
		hist, err := read(project, log)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if t := convAnsweredAfter(hist.Entries, id, act); t != "" {
			return t, nil
		}
	}
	picked, err := record.DecReviewAnswered(project, id, act)
	if err != nil {
		return "", err
	}
	for _, p := range picked {
		// The way on is to quote the answer, so one that no record can quote ends no release.
		if convQuotable(p.Words) {
			return p.At, nil
		}
	}
	return "", nil
}

// convRecordProject is the nearest directory above a record that holds the project's output directory: above the
// record's directory as it is spelled; only when no directory stands as spelled, above the one the system opens.
// "" for none.
func (r *convRun) convRecordProject(rec string) (string, error) {
	above := func(dir string) (string, error) {
		for {
			is, err := mergeAdvPlaceIsDir(r.w, strings.TrimSuffix(dir, "/")+"/"+record.OutputName)
			if err != nil {
				return "", fmt.Errorf("the project of %s cannot be found: %w", base.ShownName(rec), err)
			}
			if is {
				return dir, nil
			}
			i := strings.LastIndexByte(dir, '/')
			if i <= 0 {
				return "", nil
			}
			dir = dir[:i]
		}
	}
	if err := convParentStep(r.w, rec); err != nil && r.reading == convReadOne {
		r.two = true
		return "", err
	}
	spelled, err := convSpelledDir(r.w, rec)
	if err != nil {
		return "", err
	}
	if spelled != "" && r.reading != convReadOpened {
		return above(spelled)
	}
	dir, err := base.PhysicalPath(r.w.FS, r.w.Cwd, convDir(rec))
	if err != nil {
		return "", fmt.Errorf("the directory of %s cannot be resolved: %w", base.ShownName(rec), err)
	}
	return above(dir)
}
