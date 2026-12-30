package round

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Who wrote what in one repair round, joined from the write ledger to the files the round's parts cite. A row
// the lead wrote names no agent: it is no writer and no citation's evidence.

// joinWrMode says what a round's file set is.
type joinWrMode int

const (
	joinWrFiles    joinWrMode = iota // the sprint slot, less its shards and rounds directories
	joinWrDocument                   // the section copies of one document
	joinWrSubject                    // the requirements subject's own files and section copies
	joinWrSections                   // a lane round over an earlier round's kept section copies
)

// joinWrPartCites is the files one part's edit lines name, as it spells them. Part is the part's file name.
type joinWrPartCites struct {
	Part   string
	Tokens []string
}

// joinWrSubjectSet is a subject split's files as its record spells them, from the project root: Set is what a
// part may write, Sectioned the files whose parts edit section copies, Outside the files no part owns.
type joinWrSubjectSet struct{ Set, Sectioned, Outside []string }

// joinWrSpell is the state directory's spellings. State is where it is as named, Above and AboveReal the
// directory that holds it (as named, and with no link in it), each ending in a slash; Name is its last name,
// which opens every path of the write ledger; Rel is its path from the project root.
type joinWrSpell struct{ State, Above, AboveReal, Name, Rel string }

// joinWrSqueeze makes every run of slashes one.
func joinWrSqueeze(s string) string {
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	return s
}

// joinWrSpellOf builds the spellings. real is the state directory with no link in it.
func joinWrSpellOf(state, real, rel string) joinWrSpell {
	state = strings.TrimSuffix(state, "/")
	above := func(p string) string { return p[:strings.LastIndex(p, "/")+1] }
	return joinWrSpell{State: state, Above: above(joinWrSqueeze(state)), AboveReal: above(real), Name: joinBase(state), Rel: rel}
}

// Token is a cited file as the write ledger spells it. subject: the part may also spell it from the root.
func (s joinWrSpell) Token(t string, subject bool) string {
	t = strings.TrimPrefix(strings.TrimPrefix(joinWrSqueeze(t), s.Above), s.AboveReal)
	if subject {
		return s.Recorded(t)
	}
	return t
}

// Recorded is a path spelled from the project root as the write ledger spells it.
func (s joinWrSpell) Recorded(p string) string {
	if rest, ok := strings.CutPrefix(p, s.Rel+"/"); ok && s.Rel != "" {
		return s.Name + "/" + rest
	}
	return p
}

// Tool is the write ledger's spelling of a file a tool was given, "" for one the ledger takes no row of. The
// cut is at the first directory of the state directory's name.
func (s joinWrSpell) Tool(p string) string {
	if rest, ok := strings.CutPrefix(p, s.State+"/"); ok && joinWrRecorded(rest) {
		return s.Name + "/" + rest
	}
	if i := strings.Index(p, "/"+s.Name+"/"); i >= 0 {
		rest := p[i+len(s.Name)+2:]
		for j := i; j >= 0; {
			if joinWrRecorded(p[j+len(s.Name)+2:]) {
				return s.Name + "/" + rest
			}
			next := strings.Index(p[j+1:], "/"+s.Name+"/")
			if next < 0 {
				break
			}
			j += 1 + next
		}
	}
	if rest, ok := strings.CutPrefix(p, s.Name+"/"); ok && joinWrRecorded(rest) {
		return p
	}
	return ""
}

// joinWrRecorded: a path under the state directory that a write row is kept for.
func joinWrRecorded(rest string) bool {
	if strings.HasPrefix(rest, "planning-artifacts/") {
		return true
	}
	sprint, ok := strings.CutPrefix(rest, "specs/s")
	return ok && sprint != "" && base.IsDigitC(sprint[0]) && strings.Contains(sprint[1:], "/")
}

// joinWrRow is one write a dispatched agent made. An evidence field is "" when the row has none.
type joinWrRow struct {
	Path, Agent, TS             string
	Session, ToolID, Transcript string
	OwnTranscript               string // whether the agent's own transcript was there, as written; "-" when the row does not say
	Line                        int
	NoTime                      string // why its time cannot be read; TS is "" then
	Old                         bool   // with NoTime: it is from before the round
	badPath, badAgent           bool
	oddPath                     bool // the path holds a character that no path is recorded with
}

// joinWrField is a value of a row: a text with its control characters and backslashes escaped, anything else
// as written; "" when it is absent, null or a lone hyphen.
func joinWrField(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return string(raw)
	}
	if s = joinWrEscape(s); s == "-" {
		return ""
	}
	return s
}

func joinWrEscape(s string) string {
	return strings.NewReplacer("\\", `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`).Replace(s)
}

func joinWrIsText(raw json.RawMessage) bool { return len(raw) > 0 && raw[0] == '"' }

// joinWrPlainID: an agent id that can be one id only: no blank, control character, slash, backslash or
// unreadable character.
func joinWrPlainID(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return r <= ' ' || r == 0x7f || r == '/' || r == '\\' || r == '\uFFFD'
	})
}

// joinWrLoad is the dispatched agents' writes of a ledger, in file order. since is the start of the round. A row
// whose agent_id may stand under a key that cannot be read is taken for an agent's.
func joinWrLoad(rows []record.ArtifactRow, since string) []joinWrRow {
	var out []joinWrRow
	untimed := joinRowTimes(rows, since)
	for _, r := range rows {
		agent := r.Fields["agent_id"]
		if r.Kind != record.ArtifactKindWrite || len(agent) == 0 && !joinRowLost(r, "agent_id") || string(agent) == "null" || string(agent) == `""` {
			continue
		}
		one := joinWrRow{Path: joinWrEscape(r.Path()), Agent: r.AgentID(), TS: r.TS(), Session: joinWrField(r.Fields["session"]),
			ToolID: joinWrField(r.Fields["tool_use_id"]), Transcript: joinWrField(r.Fields["transcript_path"]), OwnTranscript: "-",
			Line: r.Line, badPath: r.Path() == "" || strings.ContainsRune(r.Path(), '\uFFFD'), oddPath: joinRowOdd(r.Path())}
		if t, ok := untimed[r.Line]; ok {
			one.TS, one.NoTime, one.Old = "", t.Why, t.Old
		}
		if raw, ok := r.Fields["agent_transcript"]; ok {
			one.OwnTranscript = string(raw)
		}
		if !joinWrIsText(agent) || !joinWrPlainID(one.Agent) {
			one.Agent, one.badAgent = string(agent), true
		}
		out = append(out, one)
	}
	return out
}

// joinWrScope is what a round's rows are read by. All: the file set lies under the shards directory, so
// neither directory is left out. Records is the repair directory, ending in a slash.
type joinWrScope struct {
	Since, Until                  string
	Path, Shards, Rounds, Records string
	All                           bool
}

// joinWrScopeOf is the scope of a round of one sprint whose repair directory is named repair.
func joinWrScopeOf(mode joinWrMode, state, sprint, repair, path, since, until string) joinWrScope {
	slot := state + "/planning-artifacts/s" + sprint
	if mode == joinWrSubject {
		path = state
	}
	return joinWrScope{Since: since, Until: until, Path: path, Shards: slot + "/shards", Rounds: slot + "/rounds",
		Records: slot + "/shards/" + repair + "/", All: mode != joinWrFiles}
}

// Holds: the path is one of the files the round may write.
func (s joinWrScope) Holds(p string) bool {
	if p != s.Path && !strings.HasPrefix(p, s.Path+"/") {
		return false
	}
	return s.All || !strings.HasPrefix(p, s.Shards+"/") && !strings.HasPrefix(p, s.Rounds+"/")
}

// Record is the part whose own record the path is.
func (s joinWrScope) Record(p string) (part string, ok bool) {
	part, ok = strings.CutPrefix(p, s.Records)
	return part, ok && strings.HasSuffix(part, ".md") && !strings.Contains(part, "/")
}

// In: the row's time is inside the window, both ends included. A time that cannot be read is "", so never.
func (s joinWrScope) In(r joinWrRow) bool {
	return r.TS >= s.Since && r.TS <= s.Until
}

// joinWrReadable says why a row this round reads names no one file or no one agent, "" when it names both.
func joinWrReadable(r joinWrRow) string {
	if r.NoTime != "" {
		r.TS = "a time that cannot be read"
	}
	if r.badPath {
		return fmt.Sprintf(" holds a write by agent %s at %s whose path is not readable text", r.Agent, r.TS)
	}
	for _, c := range strings.Split(r.Path, "/") {
		if c == "." || c == ".." {
			return fmt.Sprintf(" holds a write to %s by agent %s at %s whose path climbs or stands still (a \".\" or \"..\" in it), so the file it names cannot be told", r.Path, r.Agent, r.TS)
		}
	}
	if r.badAgent && r.Agent == "" {
		return fmt.Sprintf(" holds a write to %s at %s that has no agent_id and has a key that cannot be read", r.Path, r.TS)
	}
	if r.badAgent {
		return fmt.Sprintf(" holds a write to %s at %s whose agent_id is not one plain id (%s)", r.Path, r.TS, r.Agent)
	}
	return ""
}

// joinWrPick is the rows of the window that keep accepts. why is not "" when one of them, or a row whose path
// nobody can read, stops the join. So does a row that may be of the window, its time being unreadable.
func joinWrPick(all []joinWrRow, s joinWrScope, keep func(p string) bool) (rows []joinWrRow, why string) {
	for _, r := range all {
		r.badPath = r.badPath || r.oddPath && !keep(r.Path) // it may be a damaged spelling of a file that is kept
		if r.NoTime != "" && !r.Old && (r.badPath || keep(r.Path)) {
			return nil, joinWrUntimed(r)
		}
		if !s.In(r) || !r.badPath && !keep(r.Path) {
			continue
		}
		if why = joinWrReadable(r); why != "" {
			return nil, why
		}
		rows = append(rows, r)
	}
	return rows, ""
}

// joinWrUntimed says that a row's time cannot be read, and what to do about it.
func joinWrUntimed(r joinWrRow) string {
	what := "to " + r.Path
	if r.badPath {
		what = "to a path that is not readable text"
	}
	if r.badAgent {
		what += " by an agent whose id cannot be read"
	} else {
		what += " by agent " + r.Agent
	}
	return fmt.Sprintf(" holds at line %d a write %s that %s, so whether it was made in this round cannot be told; find in that agent's transcript what it wrote and when, and correct the line (where no time can be found, give this round's --until: the write then counts); take the line out only when the write was made outside this round; then run `"+base.Command(JoinVerb, "<the arguments of this round's join>")+"` again", r.Line, what, r.NoTime)
}

// joinWrUntimedNote names the rows whose time cannot be read and that are no write of this round to a file it holds: "" for none.
func joinWrUntimedNote(all []joinWrRow) string {
	var old, other []string
	for _, r := range all {
		switch line := fmt.Sprint(r.Line); {
		case r.NoTime == "":
		case r.Old:
			old = append(old, line)
		default:
			other = append(other, line)
		}
	}
	var out []string
	if len(old) > 0 {
		out = append(out, "written before this round: "+strings.Join(old, ", "))
	}
	if len(other) > 0 {
		out = append(out, "on no file this round holds: "+strings.Join(other, ", "))
	}
	if len(out) == 0 {
		return ""
	}
	return "WRITE-LEDGER: agents' rows whose time cannot be read, by line -- " + strings.Join(out, "; ")
}

// joinWrOwn is one agent that wrote one file.
type joinWrOwn struct{ Path, Agent string }

// joinWrOwns is who wrote what, sorted, each pair once.
func joinWrOwns(rows []joinWrRow) []joinWrOwn {
	var out []joinWrOwn
	for _, r := range rows {
		out = append(out, joinWrOwn{r.Path, r.Agent})
	}
	slices.SortFunc(out, func(a, b joinWrOwn) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return strings.Compare(a.Agent, b.Agent)
	})
	return slices.Compact(out)
}

// joinWrPaths is the files of a sorted owner list, each once.
func joinWrPaths(owns []joinWrOwn) []string {
	var out []string
	for _, o := range owns {
		out = append(out, o.Path)
	}
	return slices.Compact(out)
}

// joinWrWriters is the agents that wrote one file, sorted.
func joinWrWriters(owns []joinWrOwn, path string) []string {
	var out []string
	for _, o := range owns {
		if o.Path == path {
			out = append(out, o.Agent)
		}
	}
	return out
}

// joinWrAgents is every agent of an owner list, sorted, each once.
func joinWrAgents(owns []joinWrOwn) []string {
	var out []string
	for _, o := range owns {
		out = append(out, o.Agent)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// joinWrShared is the files with two or more writers, sorted.
func joinWrShared(owns []joinWrOwn) []string {
	var out []string
	for _, p := range joinWrPaths(owns) {
		if len(joinWrWriters(owns, p)) > 1 {
			out = append(out, p)
		}
	}
	return out
}

// joinWrSubjectRows keeps the rows on the subject's file set and refuses each write in place to a file whose
// parts edit section copies, or that no part owns. Anything else under the state directory is another's.
func joinWrSubjectRows(rows []joinWrRow, set joinWrSubjectSet) (kept []joinWrRow, refusals []string) {
	for _, o := range joinWrOwns(rows) {
		switch {
		case slices.Contains(set.Outside, o.Path):
			refusals = append(refusals, fmt.Sprintf("%s has no part in this split (unchanged since the base) and was written in the window by %s; no shard owns it", o.Path, o.Agent))
		case slices.Contains(set.Sectioned, o.Path):
			refusals = append(refusals, fmt.Sprintf("%s was written IN PLACE by %s, but the split sectioned it: its parts edit section copies, and an in-place write is a write to text outside every in-scope part (the serial remediator edits it AFTER the join)", o.Path, o.Agent))
		}
	}
	for _, r := range rows {
		if slices.Contains(set.Set, r.Path) && !slices.Contains(set.Outside, r.Path) && !slices.Contains(set.Sectioned, r.Path) {
			kept = append(kept, r)
		}
	}
	return kept, refusals
}

// joinWrResolve is the files a cited token names: each it equals, or whose path ends in it after a slash.
func joinWrResolve(paths []string, token string) []string {
	var out []string
	for _, p := range paths {
		if token != "" && (p == token || strings.HasSuffix(p, "/"+token)) {
			out = append(out, p)
		}
	}
	return out
}

// joinWrOverlaps refuses every file two or more agents wrote, naming why each did not fold into another.
func joinWrOverlaps(owns []joinWrOwn, why []joinWrWhy) []string {
	var out []string
	for _, p := range joinWrShared(owns) {
		ws := joinWrWriters(owns, p)
		line := p + " was written by more than one agent in the window: " + strings.Join(ws, ", ")
		var not []string
		for _, w := range why {
			if slices.Contains(ws, w.Agent) {
				not = append(not, w.Agent+" ("+w.Why+")")
			}
		}
		if len(not) > 0 {
			line += "; not folded as a nested writer: " + strings.Join(not, "; ")
		}
		out = append(out, line)
	}
	return out
}

// joinWrCover joins the files the parts cite to the files that were written: each written file is cited by one
// part, each cited token names one written file, and one part's files have one writer. remedy says what to do
// about a token no write answers.
func joinWrCover(owns []joinWrOwn, cites []joinWrPartCites, path string, remedy func(token string) string) []string {
	type finding struct{ key, text string }
	var found []finding
	add := func(text string, key ...string) { found = append(found, finding{strings.Join(key, "\t"), text}) }
	paths := joinWrPaths(owns)
	cited := map[string][]string{}
	for _, c := range cites {
		var by []string
		for _, tok := range c.Tokens {
			hits := joinWrResolve(paths, tok)
			switch len(hits) {
			case 0:
				add(fmt.Sprintf("%s cites %s, which no dispatched agent wrote under %s in the window -- %s", c.Part, tok, path, remedy(tok)), "UNWRITTEN", c.Part, tok)
			case 1:
				cited[hits[0]] = joinWrAdd(cited[hits[0]], c.Part)
				for _, w := range joinWrWriters(owns, hits[0]) {
					by = joinWrAdd(by, w)
				}
			default:
				all := strings.Join(hits, " ")
				add(fmt.Sprintf("%s cites %s, which matches more than one written file (%s); cite the path, not the basename", c.Part, tok, all), "AMBIG", c.Part, tok, all)
			}
		}
		if len(by) > 1 {
			all := strings.Join(by, " ")
			add(fmt.Sprintf("%s cites files written by more than one agent (%s); a shard record covers one writer's files", c.Part, all), "SPAN", c.Part, all)
		}
	}
	for _, p := range paths {
		switch parts := strings.Join(cited[p], " "); len(cited[p]) {
		case 0:
			by := strings.Join(joinWrWriters(owns, p), " ")
			add(fmt.Sprintf("%s was written in the window by %s and is cited by no shard record -- a missing shard", p, by), "UNCITED", p, by)
		case 1:
		default:
			add(fmt.Sprintf("%s is cited by more than one shard record (%s); one file belongs to one shard", p, parts), "DOUBLE", p, parts)
		}
	}
	slices.SortStableFunc(found, func(a, b finding) int { return strings.Compare(a.key, b.key) })
	var out []string
	for _, f := range found {
		out = append(out, f.text)
	}
	return out
}

// joinWrRemedy says what to do about a cited token no write in the round answers, from every write the ledger
// holds of the one file it names: one this join set aside, the last before the window, the first after it.
func joinWrRemedy(all []joinWrRow, s joinWrScope, token string, rerun bool) string {
	const lost = "the file was written through Bash or another tool that reaches no Edit matcher, or it was never written; re-dispatch that shard writing through Edit, Write or MultiEdit"
	var rows []joinWrRow
	for _, r := range all {
		if !r.badPath && r.NoTime == "" && s.Holds(r.Path) {
			rows = append(rows, r)
		}
	}
	hits := joinWrResolve(joinWrPaths(joinWrOwns(rows)), token)
	if len(hits) != 1 {
		return lost
	}
	var aside, before, after *joinWrRow
	for i := range rows {
		r := &rows[i]
		switch {
		case r.Path != hits[0]:
		case s.In(*r):
			if aside == nil || r.TS < aside.TS {
				aside = r
			}
		case r.TS < s.Since:
			if before == nil || r.TS > before.TS {
				before = r
			}
		case after == nil || r.TS < after.TS:
			after = r
		}
	}
	if aside != nil {
		out := fmt.Sprintf("%s was written in the window at %s by %s, but this join set that write aside", aside.Path, aside.TS, aside.Agent)
		if rerun {
			return out + " (a --rerun supersedes it): the re-run writes it after its start, or the part stops citing it"
		}
		return out + ": see the join's other refusal for that file, or the part stops citing it"
	}
	var out []string
	if before != nil {
		out = append(out, fmt.Sprintf("the ledger's last write of %s was at %s by %s, before --since %s: the part cites an edit it did not make in this window; rewrite the part record through a re-dispatch writing with Write, an entry whose fix was already in place taking `edit: n/a`, then run `"+base.Command(JoinVerb, "<the arguments of this round's join>")+"` with the same --since and a new --until, or re-dispatch that shard if the edit is still owed", before.Path, before.TS, before.Agent, s.Since))
	}
	if after != nil {
		out = append(out, fmt.Sprintf("the ledger's first write of %s after the window was at %s by %s, after --until %s: take a new --until after the shard reports and re-run `"+base.Command(JoinVerb, "<the arguments of this round's join>")+"`", after.Path, after.TS, after.Agent, s.Until))
	}
	if len(out) == 0 {
		return lost
	}
	return strings.Join(out, "; also ")
}

// joinWrAdd appends s to a list that does not hold it.
func joinWrAdd(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}
