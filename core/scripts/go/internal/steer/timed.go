package steer

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// TimedQuery is one timed decision to judge: did the decision ID proceed on a timer the harness witnessed.
// The clock is the World's; no field sets it.
type TimedQuery struct {
	Corpus
	ID          string
	Since       string
	Binds       []string // each must stand in the decision's block
	BindsBadged []string // each must stand on the block's recommended line
	ActedPath   []string // the act is the first write, after the block, of a path any of these names
	ActedAt     string   // the act's time, when the caller holds it
	Pending     []string // the escalation files; none given reads the project's two
	Requests    string   // the history of typed requests a quote is known by; empty is the World's own
	Answers     string   // the history of picked answers, likewise
}

// TimedAnswer is the judgment of one timed decision.
type TimedAnswer struct {
	Exit    int      // 0 a match, 1 no match or a refused input, 2 the question could not be put
	Answer  string   // "MATCH <block> <stated> <act>", or a NOMATCH token and what it names
	Late    string   // the time of an operator record after the quiet window, "" for none
	Heading string   // on a match: when the block was put up
	Stated  string   // on a match: the minute the block stated
	Act     string   // on a match: when the lead acted
	Blocks  []string // each time the block was put up, the newest first, and the first act after it (timedScan.facts)
	Failed  []string // each act that failed, and when its result came
	Notes   []string // what goes to standard error
	// Damaged: a match does not stand, for a damaged line that can have held what refuses it, or for a message that may
	// answer the decision while a history that would tell cannot be read. The exit is 2, and the one note names the line or
	// the history and says what to do.
	Damaged bool
}

func timedRefused(token string, notes ...string) TimedAnswer {
	return TimedAnswer{Exit: 1, Answer: token, Notes: notes}
}

// Timed judges one timed decision over a corpus. Exit 2 with a note says the question could not be put.
func Timed(w base.World, q TimedQuery) TimedAnswer {
	usage := func(text string) TimedAnswer { return TimedAnswer{Exit: 2, Notes: []string{text}} }
	if !decisionIDWholeRe.MatchString(q.ID) {
		return usage(fmt.Sprintf("a timed decision is named DP-<sprint>-<n>; got %q", q.ID))
	}
	for _, v := range append(append(append([]string{}, q.Binds...), q.BindsBadged...), q.Pending...) {
		if v == "" {
			return usage("a bind and a pending file take a value that is not empty")
		}
	}
	var acted []string
	for _, a := range q.ActedPath {
		if a != "" {
			acted = append(acted, a)
		}
	}
	origin, err := OriginRead(w)
	if err != nil {
		return usage(fmt.Sprintf("the harness-origin declaration cannot be read: %v", err))
	}
	zone := LocalZone(w)
	// A lower bound that cannot be read denies: the lead writes it, and dropping it would answer an
	// unbounded question in a bounded one's name.
	// A corpus that cannot be read is asked about first: it is "could not ask", whatever the bound says.
	var since bound
	if q.Since != "" {
		since.ms, since.set = ParseTime(q.Since, zone)
	}
	o, err := q.Corpus.open(w, since)
	if err != nil {
		return usage(err.Error())
	}
	if q.Since != "" && !since.set {
		return timedRefused(TimedNoHeading, fmt.Sprintf("timed: the lower bound %q is not a timestamp, so no block can be shown to follow it", q.Since))
	}
	scan := newTimedScan(q.ID, acted, since)
	rd := newReader(w, origin, o.single)
	rd.see, rd.mtimes = scan.see, o.mtimes
	count, cands, err := rd.candidates(o.files, false)
	if err != nil {
		return usage(err.Error())
	}
	for _, f := range o.files {
		m, err := rd.read(f)
		if err != nil {
			return usage(err.Error())
		}
		// Nothing of the lead's or the operator's stands in a subagent's file.
		if m.foreign {
			continue
		}
		for _, d := range m.lost {
			scan.lost = append(scan.lost, lostLine{file: f, damagedLine: d})
		}
	}
	notes := []string{fmt.Sprintf("timed: scanned %d transcript(s) from %s", len(o.files), o.id)}
	shown := func(file string) string { return base.ShownName(absolute(w, file)) }
	// The histories are read once, and only for a message that names a decision id and has a heading line, as a quoted entry
	// does. unread is one that cannot be read.
	var histories [2][]byte
	asked, unread := false, ""
	scan.split = func(message string) ([]record.DecHistLine, bool) {
		if !asked {
			asked = true
			logs := []string{q.Requests, q.Answers}
			for i, own := range []string{record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)} {
				log := logs[i]
				if log == "" {
					log = own
				}
				raw, err := w.FS.ReadFile(log)
				switch {
				case err == nil:
					histories[i] = raw
				case !errors.Is(err, fs.ErrNotExist) && unread == "":
					unread = log
				}
			}
		}
		if unread != "" {
			return nil, false
		}
		return record.DecOwnWords([]byte(message), histories[0], histories[1]), true
	}
	// A refusal says how many damaged lines it was taken without.
	no := func(token string) TimedAnswer {
		if n := len(scan.lost); n > 0 {
			notes = append(notes, "timed: "+leftOutNote(n, scan.lost[0].n, shown(scan.lost[0].file)))
		}
		return timedRefused(token, notes...)
	}
	// An empty list is a fact about the lower bound and denies as no block, never as an unreadable corpus.
	if len(o.files) > 0 && count == 0 {
		return no(TimedNoRecords)
	}
	if len(scan.heads) == 0 && !scan.unbadged {
		if len(o.files) > 0 {
			gone := map[string]bool{}
			var list []string
			for _, log := range []string{record.HistoryAnswersPath(w), record.HistoryRequestsPath(w)} {
				raw, err := w.FS.ReadFile(log)
				if err != nil {
					if !errors.Is(err, fs.ErrNotExist) {
						notes = append(notes, fmt.Sprintf("timed: the check for a pruned transcript did not read a history: %v", err))
					}
					continue
				}
				for _, sid := range prunedSessions(string(raw), func(piece string) bool {
					return bounded(piece, q.ID)
				}, o.onDisk(w)) {
					if !gone[sid] {
						gone[sid] = true
						list = append(list, sid)
					}
				}
			}
			if len(list) > 0 {
				notes = append(notes, fmt.Sprintf("timed: %s is named by session(s) %s, whose transcript is not on disk in %s", q.ID, strings.Join(list, ", "), o.beside))
				return no(TimedPruned)
			}
		}
		return no(TimedNoHeading)
	}
	if len(scan.heads) == 0 {
		return no(TimedNoRecommendation)
	}
	// The operator records that can answer THIS decision. may holds them and the unsure ones, and open the unsure alone.
	var spoke, may, open []candidate
	for _, c := range cands {
		if !c.timed {
			continue
		}
		can, unsure := answerable(c.raw, c.fromArgs, q.ID, scan.split)
		if can {
			spoke = append(spoke, c)
		}
		if can || unsure {
			may = append(may, c)
		}
		if unsure {
			open = append(open, c)
		}
	}
	for _, list := range [][]candidate{spoke, may, open} {
		sort.SliceStable(list, func(i, j int) bool { return list[i].ms < list[j].ms })
	}

	pending := q.Pending
	if len(pending) == 0 {
		pending = record.DecPendingPaths(w)
	}
	var entries []record.DecEntry
	var texts []string
	for _, f := range pending {
		text, err := w.FS.ReadFile(f)
		if err != nil {
			continue
		}
		entries = append(entries, record.DecEntriesParse(f, text)...)
		texts = append(texts, string(text))
	}
	minute, entryOK := entryMinute(entries, texts, q.ID)
	var at bound
	if q.ActedAt != "" {
		at.ms, at.set = ParseTime(q.ActedAt, zone)
	}
	now := w.Now().UnixMilli()
	judged := func(records []candidate) timedVerdict {
		return judge(scan, records, q.Binds, q.BindsBadged, q.ActedAt, at, minute, entryOK, now)
	}
	v := judged(spoke)
	var a TimedAnswer
	if v.heading == "" {
		a = no(v.answer)
	} else if len(open) > 0 && judged(may).heading == "" {
		// The match falls to the unsure records, so one of them stands in its window.
		var held candidate
		for _, c := range open {
			if c.ms > scan.first && c.ms <= v.end {
				held = c
				break
			}
		}
		a = TimedAnswer{Exit: 2, Damaged: true, Notes: []string{fmt.Sprintf("%s cannot be read, and a message at %s may answer %s. Fix: make that file readable, then run the command again.", shown(unread), held.stamp, q.ID)}}
	} else if d, ok := scan.doubt(may, v); ok {
		a = TimedAnswer{Exit: 2, Damaged: true, Notes: []string{timedDoubtNote(q.ID, shown(d.file), d.damagedLine)}}
	} else {
		a = TimedAnswer{Answer: v.answer, Late: v.late, Heading: v.heading, Stated: v.stated, Act: v.act, Notes: notes}
	}
	a.Blocks, a.Failed = scan.facts()
	return a
}

// TimedVerb is `steering timed`. It always takes a corpus flag.
func TimedVerb(w base.World, args []string) base.Result {
	var sinces, binds, badged, acted, ats, pending []string
	c, rest, ok := corpusFlags(args, map[string]*[]string{"--since": &sinces, "--binds": &binds,
		"--binds-badged": &badged, "--acted-path": &acted, "--acted-at": &ats, "--pending": &pending}, nil)
	since, s1 := one(sinces)
	at, s2 := one(ats)
	if !ok || !s1 || !s2 || len(rest) != 1 || (c.Transcript == "") == (c.Dir == "") {
		return base.Usage(w, VerbTimed)
	}
	a := Timed(w, TimedQuery{Corpus: c, ID: rest[0], Since: since, Binds: binds, BindsBadged: badged,
		ActedPath: acted, ActedAt: at, Pending: pending})
	for _, n := range a.Notes {
		fmt.Fprintln(w.Stderr, base.ShownName(n))
	}
	if a.Answer != "" {
		fmt.Fprintln(w.Stdout, a.Answer)
	}
	if a.Late != "" {
		fmt.Fprintln(w.Stdout, TimedLateRecord+" "+a.Late)
	}
	return base.Result{Exit: a.Exit, Values: map[string]string{
		"answer": a.Answer, "late": a.Late, "heading": a.Heading, "stated": a.Stated, "act": a.Act,
		"blocks": strings.Join(a.Blocks, "\n"), "failed": strings.Join(a.Failed, "\n")}}
}

func init() {
	const corpus = "(--transcript <file> | --dir <dir>)"
	base.Register(base.Verb{Name: VerbAudit, Run: AuditVerb, Usage: "[" + corpus[1:len(corpus)-1] + "] [--since <ISO>] [--count]"})
	base.Register(base.Verb{Name: VerbCite, Run: CiteVerb,
		Usage: "[" + corpus[1:len(corpus)-1] + "] <quote> [--since <ISO>] [--authorized-at <ISO>] [--accept-captured]; a quote that opens with -- goes last, after a bare --"})
	base.Register(base.Verb{Name: VerbTimed, Run: TimedVerb,
		Usage: corpus + " DP-<s>-<n> [--since <ISO>] [--binds <literal>]... [--binds-badged <literal>]... [--acted-path <literal>]... [--acted-at <ISO>] [--pending <file>]..."})
}
