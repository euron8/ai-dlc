package hooks

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const (
	// remedReadTime is what must be left on the clock before a transcript is read. A check that is still
	// running when the clock ends refuses the call, whatever it would have answered.
	remedReadTime = 10 * time.Second
	// remedLogTime is what must be left before a flow log that is not there yet is created: its writer may wait
	// ten seconds for another that is creating it.
	remedLogTime = 12 * time.Second

	remedTimedMark = "Timed decision: "
)

// remedClock is the time one call may still take. The zero time is no bound.
type remedClock struct {
	now func() time.Time
	end time.Time
}

func (c remedClock) has(d time.Duration) bool { return c.end.IsZero() || c.end.Sub(c.now()) >= d }

// remedDirOf is the directory part of a path, as the path spells it.
func remedDirOf(p string) string {
	at := strings.LastIndexByte(p, '/')
	switch {
	case at < 0:
		return "."
	case at == 0:
		return "/"
	}
	return p[:at]
}

// remedCorpusOf is where an operator's words are looked for: every transcript beside this session's, since the
// words may have been said in another session; this one alone when the directory holds none that can be read.
func remedCorpusOf(w base.World, transcript string) (steer.Corpus, bool) {
	if transcript == "" {
		return steer.Corpus{}, false
	}
	if dir := remedDirOf(transcript); steer.HoldsTranscript(w, dir) {
		return steer.Corpus{Dir: dir}, true
	}
	if !remedRegular(w, transcript) {
		return steer.Corpus{}, false
	}
	if _, err := w.FS.ReadTail(transcript, 0); err != nil {
		return steer.Corpus{}, false
	}
	return steer.Corpus{Transcript: transcript}, true
}

// remedPlain says that no file a timed decision is judged from holds a NUL, and that each one that is there can be read.
// The reader of a decision ends a line at a NUL and judges what stands before it, so it can release a decision from
// such a file. The hook lifts nothing on one. For an authorization, and for a NUL in either history file, this is the only
// place that refuses it. That reader finds an operator's reply whose tag has a NUL before the id, and a Reversed line that
// starts with a NUL, and holds on them; on any other line the shell reader and it judge what stands before the NUL. Both
// take a directory in the place of the archive for no archive.
func remedPlain(w base.World) bool {
	for _, p := range append(record.DecPendingPaths(w), record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)) {
		data, err := w.FS.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return false
		}
	}
	return true
}

// remedTimed says whether a timed decision was released for this kind and target.
func remedTimed(w base.World, c steer.Corpus, id, kind, target string) bool {
	if !remedPlain(w) {
		return false
	}
	w.Stdout, w.Stderr = io.Discard, io.Discard
	flag, val := "--dir", c.Dir
	if c.Transcript != "" {
		flag, val = "--transcript", c.Transcript
	}
	r := base.Call(w, record.DecVerifyVerb, id, "--release", kind, target, flag, val)
	return r.Exit == 0 && r.Values["outcome"] == record.DecReleased
}

// remedClaim is an operator's words as an entry cites them, and the entry's header.
type remedClaim struct{ Auth, Header string }

// remedVerify says, for each claim, whether the operator said it: a genuine message in the corpus carries the
// quote at the time the claim states, or its timed decision was released for this entry. late is true when the
// clock left no time to ask; then, as when the question cannot be put, no claim is verified.
func remedVerify(w base.World, clock remedClock, transcript string, claims []remedClaim) (ok []bool, late bool) {
	ok = make([]bool, len(claims))
	if len(claims) == 0 {
		return ok, false
	}
	if !clock.has(remedReadTime) {
		return ok, true
	}
	corpus, there := remedCorpusOf(w, transcript)
	if !there {
		return ok, false
	}
	var pairs []steer.CitePair
	var at []int
	for i, c := range claims {
		if strings.HasPrefix(c.Auth, remedTimedMark) {
			continue
		}
		if c.Auth != "" {
			pairs = append(pairs, steer.CitePair{Quote: steer.AuthRowQuote(c.Auth), AuthorizedAt: steer.AuthRowTime(c.Auth)})
			at = append(at, i)
		}
	}
	if len(pairs) > 0 {
		// The escalation file or its archive may stand in another project, whose histories also mark the quoted lines
		// of a message. One that cannot be looked for verifies no claim by its words.
		quoting, err := record.DecQuotingProjects(w, record.DecPendingPaths(w))
		if err == nil {
			if got, err := steer.CiteBatch(w, corpus, "", pairs, quoting...); err == nil && len(got) == len(pairs) {
				for n, a := range got {
					ok[at[n]] = remedMatched(a)
				}
			}
		}
	}
	for i, c := range claims {
		id, timed := strings.CutPrefix(c.Auth, remedTimedMark)
		if !timed || !strings.HasPrefix(id, "DP-") {
			continue
		}
		if !clock.has(remedReadTime) {
			return ok, true
		}
		ok[i] = remedTimed(w, corpus, id, "ENTRY", c.Header)
	}
	return ok, false
}

func remedMatched(a steer.CiteAnswer) bool {
	return a.Exit == 0 && strings.HasPrefix(a.Answer, steer.CiteMatch+" ")
}

// remedCoverRead is the dispositions that were verified, and how the deny speaks of them.
type remedCoverRead struct {
	Cover      remedCover
	Status     string // where the suppressions were read, or why none was
	Read       bool   // the suppressions were read
	Waivers    string // why no waiver was read, "" when they were or none was needed
	Unverified int    // entries whose words were not found
	Late       bool
}

// remedCoverOf reads the entries in force, and the waivers when they are wanted, and keeps those whose operator
// words were verified. Anything that cannot be read covers nothing.
func remedCoverOf(w base.World, clock remedClock, transcript string, wantWaivers bool) remedCoverRead {
	file := strings.TrimSuffix(w.Root, "/") + "/" + remedPending
	if st, err := w.FS.Stat(file); err != nil || st.IsDir {
		return remedCoverRead{Status: "no-escalations-file:" + base.ShownName(file)}
	}
	inForce, err := checks.SuppressInForce(w, checks.SuppressOptions{Escalations: file})
	if err != nil {
		return remedCoverRead{Status: "refused: " + base.ShownName(err.Error())}
	}
	r := remedCoverRead{Status: "ok:" + base.ShownName(file), Read: true}
	var waivers []checks.SuppressWaiverRow
	if wantWaivers {
		if waivers, err = checks.SuppressWaivers(w, checks.SuppressOptions{Escalations: file}); err != nil {
			waivers, r.Waivers = nil, "refused: "+base.ShownName(err.Error())
		}
	}
	var claims []remedClaim
	for _, s := range inForce {
		claims = append(claims, remedClaim{s.Auth, s.Short})
	}
	for _, s := range waivers {
		claims = append(claims, remedClaim{s.Auth, s.Key})
	}
	ok, late := remedVerify(w, clock, transcript, claims)
	r.Late = late
	for i, good := range ok {
		switch {
		case !good:
			r.Unverified++
		case i < len(inForce):
			r.Cover.InForce = append(r.Cover.InForce, inForce[i])
		default:
			r.Cover.Waivers = append(r.Cover.Waivers, waivers[i-len(inForce)])
		}
	}
	return r
}
