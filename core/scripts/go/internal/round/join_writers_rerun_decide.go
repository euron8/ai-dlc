package round

import (
	"fmt"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The re-run of one part: `<part>.md@<ISO>` says a new remediator was dispatched for it at that time. The
// earlier writes on the files that part cites are set aside; every other file keeps the round's window.

// joinWrRerun is one re-run: the part's file name, the start, and the written files the part cites, sorted.
type joinWrRerun struct {
	Part, Start string
	Files       []string
}

var joinWrISO = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\z`)

// joinWrRerunSpecs reads the starts. The files are resolved against every written file of the round, before any
// row is set aside. A start that is refused is left out and the others are still judged.
func joinWrRerunSpecs(args []string, cites []joinWrPartCites, written []string, s joinWrScope, dir string) (specs []joinWrRerun, refusals []string) {
	named := map[string]bool{}
	for _, arg := range args {
		if arg == "" {
			continue
		}
		no := func(format string, v ...any) { refusals = append(refusals, fmt.Sprintf(format, v...)) }
		at := strings.LastIndex(arg, "@")
		if at < 0 {
			no("--rerun %s is not <part>.md@<ISO>", arg)
			continue
		}
		one := joinWrRerun{Part: arg[:at], Start: arg[at+1:]}
		if !joinWrISO.MatchString(one.Start) {
			no("--rerun %s: the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '%s')", arg, one.Start)
			continue
		}
		if one.Start < s.Since || one.Start > s.Until {
			no("--rerun %s: the re-run start %s is outside the window [%s, %s]", arg, one.Start, s.Since, s.Until)
			continue
		}
		if named[one.Part] {
			no("--rerun names %s twice; one part has one re-run start", one.Part)
			continue
		}
		named[one.Part] = true
		i := slices.IndexFunc(cites, func(c joinWrPartCites) bool { return c.Part == one.Part })
		if i < 0 {
			no("--rerun %s: %s is not a part under %s", arg, one.Part, dir)
			continue
		}
		for _, tok := range cites[i].Tokens {
			if hits := joinWrResolve(written, tok); len(hits) == 1 {
				one.Files = joinWrAdd(one.Files, hits[0])
			}
		}
		if len(one.Files) == 0 {
			no("--rerun %s: %s cites no file written in the window, so it has nothing to re-run", arg, one.Part)
			continue
		}
		slices.Sort(one.Files)
		specs = append(specs, one)
	}
	return specs, refusals
}

// joinWrSpan is the rows of one file before a start: who, how many, and from when to when.
type joinWrSpan struct {
	agents      []string
	rows        int
	first, last string
}

func (s *joinWrSpan) add(r joinWrRow) {
	if s.rows == 0 {
		s.first, s.last = r.TS, r.TS
	}
	s.agents = joinWrAdd(s.agents, r.Agent)
	s.rows++
	s.first, s.last = min(s.first, r.TS), max(s.last, r.TS)
}

func (s *joinWrSpan) text() string {
	if s == nil || s.rows == 0 {
		return "none"
	}
	return fmt.Sprintf("%s (%d rows, %s..%s)", strings.Join(s.agents, " "), s.rows, s.first, s.last)
}

// joinWrNarrowed is what the starts leave: the rows that stand, a line for each re-run, the rows set aside.
type joinWrNarrowed struct {
	Rows       []joinWrRow
	Lines      []string
	Superseded int
	Refusals   []string
}

// joinWrRerunPart is what is worked out for one re-run.
type joinWrRerunPart struct {
	joinWrRerun
	recordOnly bool
	before     map[string]*joinWrSpan // by file: the rows before the start
	earlier    map[string]bool        // agents that wrote one of the files before the start
	accounts   []string               // agents that wrote the part's own record from the start on
	superseded map[string]bool        // agents with a row set aside
	reruns     map[string]bool        // the re-run writers
	owned      bool                   // the record's author is settled, or refused already
	doubled    string                 // no start can pass: the writers with their spans
	said       map[string]bool
}

func (p *joinWrRerunPart) once(key ...string) bool {
	k := strings.Join(key, "\x00")
	if p.said[k] {
		return false
	}
	p.said[k] = true
	return true
}

// joinWrRerunNarrow sets aside the rows before each start and refuses a re-run that is not a new dispatch, or
// whose superseded writer wrote anything else, or whose own record is not the re-run writer's. rows are the
// round's file rows and recs the rows on the parts' own records, both with nested writers folded. A part none
// of whose files was written from the start on is re-run for its record alone, and its rows all stand.
func joinWrRerunNarrow(specs []joinWrRerun, rows, recs []joinWrRow, s joinWrScope) (out joinWrNarrowed) {
	no := func(format string, v ...any) { out.Refusals = append(out.Refusals, fmt.Sprintf(format, v...)) }
	var parts []*joinWrRerunPart
	owner := map[string]*joinWrRerunPart{} // the re-run a file is narrowed by
	for _, one := range specs {
		p := &joinWrRerunPart{joinWrRerun: one, recordOnly: true, before: map[string]*joinWrSpan{}, earlier: map[string]bool{},
			superseded: map[string]bool{}, reruns: map[string]bool{}, said: map[string]bool{}}
		parts = append(parts, p)
		for _, f := range one.Files {
			owner[f] = p
		}
	}
	for _, r := range rows {
		p := owner[r.Path]
		if p == nil {
			continue
		}
		if r.TS >= p.Start {
			p.recordOnly = false
			continue
		}
		p.earlier[r.Agent] = true
		if p.before[r.Path] == nil {
			p.before[r.Path] = &joinWrSpan{}
		}
		p.before[r.Path].add(r)
	}
	for _, r := range recs {
		name, _ := s.Record(r.Path)
		for _, p := range parts {
			if name == p.Part && r.TS >= p.Start {
				p.accounts = joinWrAdd(p.accounts, r.Agent)
			}
		}
	}
	for _, p := range parts {
		if !p.recordOnly {
			continue
		}
		for _, f := range p.Files {
			delete(owner, f)
		}
		const only = "--rerun %[1]s: no file %[1]s cites was written at or after the re-run start, so this is a record-only re-run, and its own part record %[2]s was written after the start by "
		switch {
		case len(p.accounts) == 0:
			continue
		case len(p.accounts) > 1:
			no(only+"more than one agent (%[3]s); a record-only re-run has exactly one writer", p.Part, s.Records+p.Part, strings.Join(p.accounts, " "))
		case p.earlier[p.accounts[0]]:
			no(only+"%[3]s, which wrote %[1]s's files before it; the re-run is a NEW dispatch, never the writer it re-runs", p.Part, s.Records+p.Part, p.accounts[0])
		default:
			p.reruns[p.accounts[0]] = true
			continue
		}
		p.owned = true
		for _, a := range p.accounts {
			p.once("foreign", a)
		}
	}
	aside := make([]bool, len(rows))
	for i, r := range rows {
		if p := owner[r.Path]; p != nil {
			if r.TS < p.Start {
				aside[i], p.superseded[r.Agent] = true, true
			} else {
				p.reruns[r.Agent] = true
			}
		}
	}
	for _, p := range parts {
		p.doubled = joinWrRerunNoStart(rows, p.Files)
	}
	for i, r := range rows {
		for _, p := range parts {
			if !p.superseded[r.Agent] {
				continue
			}
			mine := slices.Contains(p.Files, r.Path)
			if !mine {
				no("--rerun %[1]s: %[2]s is a superseded writer of %[1]s and also wrote %[3]s at %[4]s, outside the files %[1]s cites; it was not only %[1]s's writer, so its earlier writes cannot be set aside", p.Part, r.Agent, r.Path, r.TS)
			}
			switch {
			case r.TS < p.Start:
			case !mine:
				no("--rerun %[1]s: %[2]s is a superseded writer of %[1]s and wrote %[3]s at %[4]s, at or after the re-run start; the original is still writing", p.Part, r.Agent, r.Path, r.TS)
			case p.doubled != "":
				if p.once("double") {
					no("DOUBLE-WRITE %[1]s: %[2]s was written by %[3]s; no --rerun %[1]s@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored) -- preserve %[1]s's current bytes, confirm every writer of %[1]s has stopped, re-dispatch a NEW remediator for %[1]s, and join with --rerun %[1]s@<that dispatch's dispatched-at>; if the new seat read the preserved bytes, the joined part is not independent and that must be disclosed", p.Part, r.Path, p.doubled)
				}
			case p.once("same", r.Agent):
				no("--rerun %s: %s wrote %s both before the re-run start and at %s, after it; the re-run is a NEW dispatch, and its writer must not be one of the writers it supersedes", p.Part, r.Agent, r.Path, r.TS)
			}
		}
		if !aside[i] {
			out.Rows = append(out.Rows, r)
		}
	}
	const finished = "--rerun %[1]s: %[2]s, the re-run writer of %[1]s, also wrote %[3]s at %[4]s, which belongs to no file %[1]s cites; the re-run is a NEW dispatch, never a finished part's agent"
	for _, r := range rows {
		for _, p := range parts {
			if p.reruns[r.Agent] && !slices.Contains(p.Files, r.Path) && p.once("outside", r.Agent, r.Path) {
				no(finished, p.Part, r.Agent, r.Path, r.TS)
			}
		}
	}
	for _, r := range recs {
		name, _ := s.Record(r.Path)
		for _, p := range parts {
			if p.superseded[r.Agent] {
				if r.TS >= p.Start && p.once("late record", r.Agent, name) {
					no("--rerun %[1]s: %[2]s is a superseded writer of %[1]s and wrote the part record %[3]s at %[4]s, at or after the re-run start; a superseded writer writes no account after it is superseded", p.Part, r.Agent, r.Path, r.TS)
				}
				if name != p.Part && p.once("other record", r.Agent, name) {
					no("--rerun %[1]s: %[2]s is a superseded writer of %[1]s and also wrote %[3]s at %[4]s, another part's record; it was not only %[1]s's writer, so its earlier writes cannot be set aside", p.Part, r.Agent, r.Path, r.TS)
				}
			}
			if name == p.Part && r.TS >= p.Start {
				if p.reruns[r.Agent] {
					p.owned = true
				} else if p.once("foreign", r.Agent) {
					no("--rerun %[1]s: %[2]s wrote %[1]s's own part record %[3]s at %[4]s, at or after the re-run start, and is not its re-run writer; the covering account is the re-run writer's alone", p.Part, r.Agent, r.Path, r.TS)
				}
			}
			if p.reruns[r.Agent] && name != p.Part && p.once("finished", r.Agent, name) {
				no(finished, p.Part, r.Agent, r.Path, r.TS)
			}
		}
	}
	for _, p := range parts {
		if !p.owned {
			no("--rerun %[1]s: no row on %[1]s's own part record %[2]s at or after the re-run start was written by its re-run writer; the account covering the superseded bytes must be the re-run's", p.Part, s.Records+p.Part)
		}
	}
	for _, p := range parts {
		line, word := "rerun: "+p.Part+" since "+p.Start, "; superseded on "
		if p.recordOnly {
			line, word = line+"; record-only, by "+strings.Join(p.accounts, " "), "; kept on "
		}
		for _, f := range p.Files {
			b := p.before[f]
			if !p.recordOnly && owner[f] != p {
				b = nil // another re-run narrows this file
			}
			line += word + f + ": " + b.text()
			if !p.recordOnly && b != nil {
				out.Superseded += b.rows
			}
		}
		out.Lines = append(out.Lines, line)
	}
	return out
}

// joinWrRerunNoStart says that no start can leave one writer over files: two or more agents wrote them and none
// began after every other had stopped. It answers "" when some start could, and when a writer has one row
// there that may be another writer's under a second id. spans lists the writers by their first row.
func joinWrRerunNoStart(rows []joinWrRow, files []string) (spans string) {
	type writer struct {
		agent string
		joinWrSpan
		alias bool
	}
	var ws []*writer
	for _, r := range rows {
		if !slices.Contains(files, r.Path) {
			continue
		}
		i := slices.IndexFunc(ws, func(w *writer) bool { return w.agent == r.Agent })
		if i < 0 {
			i = len(ws)
			ws = append(ws, &writer{agent: r.Agent})
		}
		ws[i].add(r)
		ws[i].alias = r.Session != "" && r.ToolID != "" && r.Transcript != "" && r.OwnTranscript == "false"
	}
	if len(ws) < 2 {
		return ""
	}
	slices.SortFunc(ws, func(a, b *writer) int {
		return strings.Compare(a.first+"\x00"+a.agent, b.first+"\x00"+b.agent)
	})
	var out []string
	for _, w := range ws {
		after := true
		for _, o := range ws {
			after = after && (o == w || w.first > o.last)
		}
		if after || w.rows == 1 && w.alias {
			return ""
		}
		out = append(out, w.agent+" ("+w.first+".."+w.last+")")
	}
	return strings.Join(out, ", ")
}
