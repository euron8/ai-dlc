package hooks

import (
	"errors"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// remedCandidate is one file that may be a repair record: its path, and the sprint directory it is in, "" for the
// one beside the verdicts.
type remedCandidate struct{ Path, Dir string }

// remedCandidates is the repair records of the planning artifacts, in name order.
func remedCandidates(w base.World) []remedCandidate {
	top := record.OutputPath(w, "planning-artifacts")
	var out []remedCandidate
	dirs, _ := w.FS.ReadDir(top)
	for _, d := range dirs {
		if !strings.HasPrefix(d, "s") {
			continue
		}
		names, _ := w.FS.ReadDir(top + "/" + d)
		for _, n := range names {
			if remedRepairName(n) {
				out = append(out, remedCandidate{top + "/" + d + "/" + n, d})
			}
		}
	}
	return out
}

// remedSprintOf is the sprint a pass's own verdict names; "" when it cannot be read.
func remedSprintOf(w base.World, stem string) string {
	file := record.AdjudVerdictPath(w, stem)
	if !remedRegular(w, file) {
		return ""
	}
	data, err := w.FS.ReadFile(file)
	if err != nil {
		return ""
	}
	return remedVerdictSprint(data)
}

// remedSession is this session's transcript, read at most once and only when a record needs it.
type remedSession struct {
	path string
	read bool
	none bool   // there is no transcript this process can read
	data []byte // nil when it is there and could not be read: then no record is borne out by it
}

func (s *remedSession) load(w base.World) {
	if s.read {
		return
	}
	s.read = true
	if s.path == "" {
		s.none = true
		return
	}
	st, err := w.FS.Stat(s.path)
	if err != nil {
		s.none = true
		return
	}
	if !st.IsRegular {
		return
	}
	data, err := w.FS.ReadFile(s.path)
	if err != nil {
		s.none = errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrNotExist)
		return
	}
	s.data = data
}

// remedRepairs looks for a repair record for every pass that is owed one. Each pass is lifted by a record bound to
// its own nonce alone.
func remedRepairs(w base.World, clock remedClock, log *remedLog, transcript string, owed []remedOwed) remedLift {
	var l remedLift
	planned := remedCandidates(w)
	session := &remedSession{path: transcript}
	for _, o := range owed {
		sprint, why, by, older := "", "", "", map[string]bool{}
		asked := false
		beside := remedCandidate{Path: strings.TrimSuffix(record.AdjudVerdictPath(w, o.Stem), remedVerdictSuffix) + ".repair.md"}
		for _, c := range append([]remedCandidate{beside}, planned...) {
			if !remedRegular(w, c.Path) {
				continue
			}
			if c.Dir != "" {
				if !asked {
					asked, sprint = true, remedSprintOf(w, o.Stem)
				}
				if remedOlderSprint(c.Dir, sprint) {
					older[c.Dir] = true
					continue
				}
			}
			text, err := w.FS.ReadFile(c.Path)
			if err != nil {
				continue
			}
			id, bad, ok := remedRepairClaim(c.Path, text, o)
			if !ok {
				if bad != "" {
					why = bad
				}
				continue
			}
			if !session.read && !clock.has(remedReadTime) {
				l.Late = true
				why = base.ShownName(c.Path) + ": the time for this call ran out before remediator_agent_id '" + id + "' could be looked for in the transcript"
				continue
			}
			session.load(w)
			if !session.none && !remedShows(session.data, id) {
				why = base.ShownName(c.Path) + ": remediator_agent_id '" + id + "' appears in NO dispatch in this session's transcript"
				continue
			}
			if session.none {
				log.event("GATE_REMEDIATION_UNCORROBORATED",
					base.ShownName(c.Path[strings.LastIndexByte(c.Path, '/')+1:])+" lifts the Rule 28 deny on structure alone.",
					"No readable transcript, so remediator_agent_id '"+id+"' could not be corroborated.",
					"Failed OPEN on this arm; the structural arms held. Retro should read the record.")
			}
			by = c.Path
			break
		}
		if by != "" {
			l.lifted(o, by)
			continue
		}
		if len(older) > 0 {
			if why != "" {
				why += "; "
			}
			why += remedOlderNote(len(older), o.Stem, sprint)
		}
		l.missed(why)
	}
	return l
}

// remedAuthLift is what the operator's authorizations lifted.
type remedAuthLift struct {
	remedLift
	Unbounded bool   // a quote was verified with no time to hold it to
	At        string // what the last one was held to
}

// remedAuths looks for a verified operator authorization for every pass that is owed a repair.
func remedAuths(w base.World, clock remedClock, transcript string, owed []remedOwed) remedAuthLift {
	var l remedAuthLift
	for _, o := range owed {
		file := strings.TrimSuffix(record.AdjudVerdictPath(w, o.Stem), remedVerdictSuffix) + ".authorization.md"
		var claim remedAuthRead
		if remedRegular(w, file) {
			if data, err := w.FS.ReadFile(file); err == nil {
				claim = remedAuthOf(data)
			}
		}
		if claim == (remedAuthRead{}) {
			l.missed("")
			continue
		}
		if !clock.has(remedReadTime) {
			l.Late = true
			l.missed("")
			continue
		}
		corpus, there := remedCorpusOf(w, transcript)
		at := ""
		switch {
		case !there:
		case claim.Timed != "":
			if remedTimed(w, corpus, claim.Timed, "AUTHORIZE", o.Stem) {
				at = "timed decision " + claim.Timed
			}
		default:
			stated := steer.AuthRowTime(claim.Words)
			// The record may stand in another project, whose histories also mark the quoted lines of a message. One that
			// cannot be looked for lifts nothing.
			quoting, err := record.DecQuotingProjects(w, []string{file})
			if err != nil {
				break
			}
			a := steer.Cite(w, steer.CiteQuery{Corpus: corpus, Quote: steer.AuthRowQuote(claim.Words), AuthorizedAt: stated, Quoting: quoting})
			if remedMatched(a) {
				if at = stated; at == "" {
					l.Unbounded, at = true, "no stated time"
				}
			}
		}
		if at == "" {
			l.missed("")
			continue
		}
		l.At = at
		l.lifted(o, file)
	}
	return l
}
