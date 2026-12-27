package round

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinWrIn is one round as the join's arguments and its parts give it.
type joinWrIn struct {
	Mode joinWrMode
	// State is the state directory as an absolute path; "" is the project's own.
	State  string
	Sprint string
	// Path is the round's file set in the write ledger's spelling: the sprint slot, or the directory of section
	// copies. A subject round's is the whole state directory and Path is not read.
	Path      string
	Repair    string // the repair directory's own name
	RepairDir string // the repair directory as a refusal prints it
	Since     string
	Until     string
	Reruns    []string // each --rerun as given
	Parts     []joinFile
	// Cites is, for every part, the files its edit lines cite, an escalated entry's and a no-edit line's left
	// out; sorted, each once. A part with no citation has an entry with no token.
	Cites []joinWrPartCites
	// Edits is, for every part by name, one value for each edit field of an entry not escalated that does not
	// say "no edit", and one for each repaired or ruled entry with no edit field. A part with none has a nil list.
	Edits map[string][]string
	// Subject is a subject split's files as its record spells them, from the project root.
	Subject joinWrSubjectSet
}

// joinWrOut is what the ledgers say of the round.
type joinWrOut struct {
	// Fault says why the round could not be judged: a ledger, a transcript or a meta file that is there and could
	// not be read. Nothing else here is an answer then.
	Fault string
	// Refusals are in the order they are printed. The first BeforeParts of them come before what each part's own
	// fields are refused for.
	Refusals    []string
	BeforeParts int

	Writers    int // distinct writers of the round's files
	Superseded int // rows a re-run set aside
	Aliases    int // rows that are another writer's under a second id

	RerunLines, AliasLines, NestLines []string // the record's header lines, with no line end
	NoLane                            string   // the header's statement that no lane wrote, with no end mark; "" when one did

	Owns  []joinWrOwn       // who wrote each file, after folds, re-runs and aliases
	Cites []joinWrPartCites // the citations in the ledger's spelling, in the order of the parts

	Untimed string // the line on rows whose time cannot be read and that did not stop the join; "" for none
}

// Tail is what the joined line says after the count of writers.
func (o joinWrOut) Tail(rerun bool) string {
	out := ""
	if rerun {
		out = fmt.Sprintf(", %d superseded rows", o.Superseded)
	}
	if o.Aliases > 0 {
		out += fmt.Sprintf(", %d alias rows", o.Aliases)
	}
	return out
}

// joinOddLines is each header line and each written path of a round that no line of the record or the plan can hold.
func joinOddLines(wr joinWrOut) (out []string) {
	lines := append(append(append([]string{wr.NoLane}, wr.RerunLines...), wr.AliasLines...), wr.NestLines...)
	for _, o := range wr.Owns {
		lines = append(lines, o.Path)
	}
	for _, l := range lines {
		if joinOdd(strings.ReplaceAll(l, "\t", " ")) {
			out = append(out, l)
		}
	}
	return out
}

// joinWrJudge says who wrote the round's files, and refuses a round that is not one writer a file, one part a
// file and one writer a part.
func joinWrJudge(w base.World, in joinWrIn) joinWrOut {
	fault := func(format string, v ...any) joinWrOut { return joinWrOut{Fault: fmt.Sprintf(format, v...)} }
	if in.State != "" {
		if joinBase(strings.TrimSuffix(in.State, "/")) != record.OutputName || !strings.HasPrefix(in.State, "/") {
			return fault("the state directory %s is not an absolute path ending in %s", in.State, record.OutputName)
		}
	}
	spell, w, err := joinWrSpellings(w, in.State)
	if err != nil {
		return fault("the state directory cannot be resolved: %v", err)
	}
	at := record.ArtifactLedgerPath(w)
	led := record.ArtifactWrites(w)
	switch led.Answer {
	case record.ArtifactAbsent:
		return joinWrOut{Refusals: []string{"no write ledger at " + at + "; disjointness cannot be proven"}, BeforeParts: 1}
	case record.ArtifactUnreadable:
		return fault("the write ledger %s cannot be read: %v", at, led.Err)
	case record.ArtifactUnparseable:
		return fault("the write ledger %s does not parse as JSON lines", at)
	}
	var out joinWrOut
	byPart := map[string]joinWrPartCites{}
	for _, c := range in.Cites {
		byPart[c.Part] = c
	}
	for _, p := range in.Parts {
		c, cited := byPart[p.Name]
		if _, judged := in.Edits[p.Name]; !cited || !judged {
			return fault("the citations of the part %s were not read", p.Name)
		}
		one := joinWrPartCites{Part: p.Name}
		for _, tok := range c.Tokens {
			one.Tokens = append(one.Tokens, spell.Token(tok, in.Mode == joinWrSubject))
		}
		out.Cites = append(out.Cites, one)
	}

	all := joinWrLoad(led.Rows, in.Since)
	out.Untimed = joinWrUntimedNote(all)
	scope := joinWrScopeOf(in.Mode, spell.Name, in.Sprint, in.Repair, in.Path, in.Since, in.Until)
	holds := scope.Holds
	var subject *joinWrSubjectSet
	if in.Mode == joinWrSubject {
		subject = &joinWrSubjectSet{}
		for _, l := range []struct {
			to   *[]string
			from []string
		}{{&subject.Set, in.Subject.Set}, {&subject.Sectioned, in.Subject.Sectioned}, {&subject.Outside, in.Subject.Outside}} {
			for _, p := range l.from {
				if p != "" {
					*l.to = append(*l.to, spell.Recorded(p))
				}
			}
		}
		holds = func(p string) bool { return scope.Holds(p) && subject.names(p) }
	}
	rows, why := joinWrPick(all, scope, holds)
	if why != "" {
		return fault("the write ledger %s%s", at, why)
	}
	if subject != nil {
		rows, out.Refusals = joinWrSubjectRows(rows, *subject)
	}

	var recs []joinWrRow
	if len(in.Reruns) > 0 {
		if recs, why = joinWrPick(all, scope, func(p string) bool { _, ok := scope.Record(p); return ok }); why != "" {
			return fault("the write ledger %s%s", at, why)
		}
	}
	folds, unfolded, why := joinWrFolds(w, all, scope, append(append([]joinWrRow(nil), rows...), recs...))
	if why != "" {
		return fault("%s", why)
	}
	rows, out.NestLines = joinWrFoldApply(rows, folds)

	if len(in.Reruns) > 0 {
		specs, refused := joinWrRerunSpecs(in.Reruns, out.Cites, joinWrPaths(joinWrOwns(rows)), scope, in.RepairDir)
		out.Refusals = append(out.Refusals, refused...)
		if len(specs) > 0 {
			folded, lines := joinWrFoldApply(recs, folds)
			out.NestLines = append(out.NestLines, lines...)
			cut := joinWrRerunNarrow(specs, rows, folded, scope)
			rows, out.RerunLines, out.Superseded = cut.Rows, cut.Lines, cut.Superseded
			out.Refusals = append(out.Refusals, cut.Refusals...)
		}
	}

	seen, err := joinWrAliasLook(w, rows)
	if err != nil {
		return fault("%v", err)
	}
	rows, lines, refused := joinWrAlias(rows, seen, spell)
	out.AliasLines, out.Aliases = lines, len(lines)
	out.Refusals = append(out.Refusals, refused...)

	out.Owns = joinWrOwns(rows)
	out.Writers = len(joinWrAgents(out.Owns))
	out.Refusals = append(out.Refusals, joinWrOverlaps(out.Owns, unfolded)...)
	out.BeforeParts = len(out.Refusals)
	if len(rows) == 0 {
		if out.NoLane, refused, why = joinWrNoLane(all, scope, out.Cites, in.Edits, subject); why != "" {
			return fault("the write ledger %s%s", at, why)
		}
		out.Refusals = append(out.Refusals, refused...)
	}
	out.Refusals = append(out.Refusals, joinWrCover(out.Owns, out.Cites, scope.Path, func(tok string) string {
		return joinWrRemedy(all, scope, tok, len(in.Reruns) > 0)
	})...)
	return out
}

// joinWrSpellings is the state directory's spellings, and the World whose project holds it.
func joinWrSpellings(w base.World, state string) (joinWrSpell, base.World, error) {
	root := w.Root
	if state == "" {
		state = record.OutputDir(w)
	}
	state = strings.TrimSuffix(state, "/")
	real, err := joinPhysical(w, state) // where nothing stands there is no ledger either
	if err != nil {
		return joinWrSpell{}, w, err
	}
	rel, ok := strings.CutPrefix(state, strings.TrimSuffix(root, "/")+"/")
	if !ok {
		_, top, err := base.PhysicalPathAsked(w.FS, w.Cwd, root)
		if err != nil {
			return joinWrSpell{}, w, err
		}
		rel, ok = strings.CutPrefix(real, strings.TrimSuffix(top, "/")+"/")
	}
	if !ok {
		rel = "" // it lies outside the project, which spells no file of it
	}
	w.Root = state[:max(strings.LastIndex(state, "/"), 1)]
	return joinWrSpellOf(state, real, rel), w, nil
}

// joinWrFolds is the writers of rows whose rows are their dispatcher's, and why each other is its own. why is
// not "" when a ledger or a meta file is there and could not be read, or a fold would rest on a damaged one.
func joinWrFolds(w base.World, all []joinWrRow, s joinWrScope, rows []joinWrRow) (folds []joinWrFold, unfolded []joinWrWhy, why string) {
	writers := joinWrAgents(joinWrOwns(rows))
	if len(writers) == 0 {
		return nil, nil, ""
	}
	l := joinWrLinks{StoppedAt: record.SpawnStoppedPath(w), SpawnedAt: record.SpawnLedgerPath(w)}
	var err error
	if l.Stopped, err = record.SpawnStoppedRead(w); err != nil {
		return nil, nil, fmt.Sprintf("the ledger %s cannot be read: %v", l.StoppedAt, err)
	}
	if l.Spawned, err = record.SpawnRead(w); err != nil {
		return nil, nil, fmt.Sprintf("the ledger %s cannot be read: %v", l.SpawnedAt, err)
	}
	if why := joinWrOddID(l); why != "" {
		return nil, nil, "the ledger " + why
	}
	if why := joinWrNumbers(writers, l); why != "" {
		return nil, nil, "the ledger " + why
	}
	folds, unfolded = joinWrFoldResolve(writers, l)
	if len(folds) == 0 {
		return nil, unfolded, ""
	}
	if why := joinWrFoldDamaged(l); why != "" {
		return nil, nil, "the ledger " + why
	}
	metas := map[string][]joinWrMeta{}
	for _, f := range folds {
		asked := map[string]bool{}
		for _, r := range all {
			if r.Agent != f.Child || r.Transcript == "" || !s.In(r) || asked[r.Transcript] {
				continue
			}
			asked[r.Transcript] = true
			at := joinWrBeside(r.Transcript, f.Parent, ".meta.json")
			data, there, err := joinWrRead(w, at)
			if err != nil {
				return nil, nil, err.Error()
			}
			if !there {
				continue
			}
			meta, ok := record.TranscriptSubagentParse(f.Parent, data)
			if !ok {
				return nil, nil, "the meta file " + at + " does not parse as JSON"
			}
			// The meta file's id is taken as written: one a ledger row would spell otherwise names no row.
			spawn, raw := "", meta.Fields["toolUseId"]
			if len(raw) > 0 && string(raw) != "null" && string(raw) != "false" && json.Unmarshal(raw, &spawn) != nil {
				return nil, nil, "the meta file " + at + " holds a toolUseId that is not a text"
			}
			for i := 0; i < len(spawn); i++ {
				if spawn[i] < 0x20 || spawn[i] == 0x7f {
					return nil, nil, "the meta file " + at + " holds a toolUseId with a control character in it"
				}
			}
			metas[f.Child] = append(metas[f.Child], joinWrMeta{at, spawn})
			break // the first transcript that has the parent's meta file beside it, and no other
		}
	}
	folds, undone := joinWrFoldMembers(folds, metas, l)
	return folds, append(unfolded, undone...), ""
}

// joinWrAliasLook reads what the alias rule asks of the writers' transcripts.
func joinWrAliasLook(w base.World, rows []joinWrRow) (joinWrAliasSeen, error) {
	seen := joinWrAliasSeen{Own: map[string]bool{}, Uses: map[joinWrAliasUse]joinWrAliasFound{}}
	own, uses := joinWrAliasAsks(rows)
	for _, p := range own {
		_, there, err := record.JoinLstat(w, p)
		if err != nil {
			return seen, fmt.Errorf("the transcript %s cannot be read: %w", p, err)
		}
		seen.Own[p] = there
	}
	for _, q := range uses {
		data, there, err := joinWrRead(w, q.Path)
		if err != nil {
			return seen, err
		}
		if there {
			got, unread := record.JoinTranscriptUses(data, q.ID)
			seen.Uses[q] = joinWrAliasFound{got, unread}
		}
	}
	return seen, nil
}

// joinWrRead reads a file that may be absent. One that is there and is no plain file is an error.
func joinWrRead(w base.World, p string) (data []byte, there bool, err error) {
	st, there, err := record.JoinStat(w, p)
	if err == nil && !there {
		return nil, false, nil
	}
	if err == nil && !st.IsRegular {
		err = errors.New("it is no plain file")
	}
	if err == nil {
		data, err = w.FS.ReadFile(p)
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s cannot be read: %w", p, err)
	}
	return data, true, nil
}
