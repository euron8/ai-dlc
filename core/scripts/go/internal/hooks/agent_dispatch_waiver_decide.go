package hooks

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// agentWaiverKeys are the spawns of a sprint as an escalation entry may name them, and its rows recorded with an
// invented serial exception.
type agentWaiverKeys struct {
	Names   map[string]bool
	Invalid []agentWaiverRow
}

// agentWaiverRow is one row that needs a repair. Name is "" when it equals the role, which names no one spawn. Tells is false
// for a name that Check 22 takes for no one row: an entry then waives the row by its id alone.
type agentWaiverRow struct {
	ID, Name string
	Tells    bool
}

func (r agentWaiverRow) key() string {
	if r.ID != "" {
		return r.ID
	}
	return r.Name
}

func agentWaiverKeysOf(rows []record.SpawnRow, stopped []record.SpawnStoppedRow, sprint int64, shardable func(role string) bool) agentWaiverKeys {
	k := agentWaiverKeys{Names: map[string]bool{}}
	tells := checks.SpawnNameTells(rows, sprint)
	add := func(name string) {
		if name != "" {
			k.Names[name] = true
		}
	}
	for _, r := range rows {
		if r.Sprint == nil || *r.Sprint != sprint {
			continue
		}
		name := r.Name
		if name == r.Role {
			name = ""
		}
		add(r.ToolUseID)
		add(name)
		if r.Shard == agentShardInvalid && shardable(r.Role) && (r.ToolUseID != "" || name != "") {
			k.Invalid = append(k.Invalid, agentWaiverRow{r.ToolUseID, name, tells(r)})
		}
	}
	for _, s := range stopped {
		if s.Sprint != nil && *s.Sprint == sprint {
			add(s.AgentID)
		}
	}
	return k
}

const (
	agentWaiverSpace = `[ \t\n\v\f\r]`
	agentWaiverEnd   = `[.;](` + agentWaiverSpace + `|$)`
)

var (
	agentWaiverHeadRE     = regexp.MustCompile(`Check[ -]?22([^0-9]|$)|CHECK[-_ ]?22([^0-9]|$)|Rule 19([^0-9]|$)`)
	agentWaiverCheckRE    = regexp.MustCompile(`Check[ -]?22([^0-9]|$)`)
	agentWaiverFieldRE    = regexp.MustCompile(`^(- )?\*\*[^*]+:\*\*`)
	agentWaiverBareRE     = regexp.MustCompile(`^\*\*([^*]+):\*\*`)
	agentWaiverRemedyRE   = regexp.MustCompile(`^(- )?\*\*Remediation[^*]*:\*\*`)
	agentWaiverSubheadRE  = regexp.MustCompile(`^###` + agentWaiverSpace + `*Remediation`)
	agentWaiverInlineRE   = regexp.MustCompile(`(^|[^A-Za-z])Remediation:`)
	agentWaiverSubjectRE  = regexp.MustCompile(`^(Blocker type|Context|Decision|Spawn)`)
	agentWaiverSentenceRE = regexp.MustCompile(agentWaiverEnd)
	agentWaiverWordRE     = regexp.MustCompile(`[^a-z0-9'-]+`)
	agentWaiverClauseRE   = regexp.MustCompile(`[,;:()!?]| - | -- `)
	agentWaiverNegateRE   = regexp.MustCompile(`^(no|not|never|none|nor|without|cannot)$|n't$`)
	agentWaiverExceptRE   = regexp.MustCompile(`exception \([1-4]\)([^-]|$)|exception [1-4]([^0-9-]|$)|data-dependency|pass-repair-pass|authoring-chain|serial-document`)
	agentWaiverAgainRE    = regexp.MustCompile(`re-?dispatch`)
)

// agentWaiverText is what the lines of an entry say, its heading the first of them.
type agentWaiverText struct {
	Status  string // the last one a line opens with
	About   bool   // it settles the spawn check
	Sharded bool   // a remediation says the work was dispatched again in shards
	Whole   string
}

// agentWaiverRead reads an entry's lines.
func agentWaiverRead(lines []string) (out agentWaiverText) {
	var (
		field  string
		remedy []string // the open remediation field; nil when none is open
	)
	settle := func() {
		if remedy != nil && agentWaiverSharded(strings.Join(remedy, " ")) {
			out.Sharded = true
		}
		remedy = nil
	}
	out.About, out.Whole = agentWaiverHeadRE.MatchString(lines[0]), strings.Join(lines, "\n")
	for _, l := range lines[1:] {
		blank := base.TrimSpaceC(l) == ""
		if blank || strings.HasPrefix(l, "###") || agentWaiverFieldRE.MatchString(l) {
			settle()
		}
		inline := agentWaiverInlineRE.FindAllStringIndex(l, -1)
		switch {
		case agentWaiverSubheadRE.MatchString(l):
			remedy = []string{""}
		case agentWaiverRemedyRE.MatchString(l):
			remedy = []string{agentWaiverRemedyRE.ReplaceAllString(l, "")}
		case remedy == nil && inline != nil:
			remedy = []string{l[strings.LastIndex(l, "Remediation:")+len("Remediation:"):]}
		case remedy != nil:
			remedy = append(remedy, l)
		}
		if f, _ := checks.EscFieldOf(l); f.Kind == checks.EscFieldStatus && f.Value != "" {
			out.Status = f.Value
		}
		if m := agentWaiverBareRE.FindStringSubmatch(l); m != nil {
			field = m[1]
		}
		if blank || strings.HasPrefix(l, "###") {
			field = ""
		}
		out.About = out.About || agentWaiverSubjectRE.MatchString(field) && agentWaiverCheckRE.MatchString(l)
	}
	settle()
	return out
}

// agentWaiverRecord is one record of the escalation file with a status of its own, or the one that opens a `## ` entry.
type agentWaiverRecord struct {
	record.SuppressEntry
	Lines []string // its heading and lines, and those of the records with no status that follow it in the entry
}

// agentWaiverEntries cuts a file into its `## ` entries, each the records it holds, itself the first. A record above the
// first `## ` heading is in none.
func agentWaiverEntries(doc record.SuppressEntryDoc) (out [][]agentWaiverRecord) {
	for _, e := range doc.Group(record.SuppressGroupLineStart) {
		lines := append([]string{e.Header}, e.Body...)
		switch {
		case e.Level == 2:
			out = append(out, []agentWaiverRecord{{e, lines}})
		case len(out) == 0:
		default:
			in := &out[len(out)-1]
			if e.Status != "" || checks.EscTwoStatuses(e.Body) {
				*in = append(*in, agentWaiverRecord{e, lines})
			} else {
				last := &(*in)[len(*in)-1]
				last.Lines = append(last.Lines, lines...)
			}
		}
	}
	return out
}

// agentWaivers reads the escalation file for a sprint: the headings of the overridden entries that settle the spawn
// check and name no spawn of the sprint, and the rows that no overridden entry names and repairs. An entry runs from one
// `## ` heading to the next and its last status counts. A row is covered by a record of such an entry that the spawn check
// itself takes for a waiver of the sprint: the record names the row, and it, or a part with no status that follows it, says
// how the work was repaired.
func agentWaivers(doc record.SuppressEntryDoc, sprint string, keys agentWaiverKeys) (unnamed []string, uncovered []agentWaiverRow) {
	if len(keys.Names) == 0 {
		return nil, nil // every entry would read as naming nothing
	}
	inSprint := regexp.MustCompile(`[Ss]` + regexp.QuoteMeta(sprint) + `([^0-9]|$)`)
	covered := make([]bool, len(keys.Invalid))
	for _, records := range agentWaiverEntries(doc) {
		header := records[0].Header
		var lines []string
		for _, r := range records {
			lines = append(lines, r.Lines...)
		}
		entry := agentWaiverRead(lines)
		if entry.Status != "OVERRIDDEN" || !inSprint.MatchString(header) {
			continue
		}
		if entry.About && !slices.ContainsFunc(checks.SpawnWords(entry.Whole), func(w string) bool { return keys.Names[w] }) {
			unnamed = append(unnamed, header)
		}
		for _, r := range records {
			if !checks.SpawnWaives(r.SuppressEntry) || !inSprint.MatchString(r.Header) {
				continue
			}
			if said := agentWaiverRead(r.Lines); !said.Sharded && !agentWaiverExcepts(said.Whole) {
				continue
			}
			has := map[string]bool{}
			for _, w := range checks.SpawnWords(r.Header + "\n" + strings.Join(r.Body, "\n")) {
				has[w] = true
			}
			for i, row := range keys.Invalid {
				covered[i] = covered[i] || row.ID != "" && has[row.ID] || row.Tells && row.Name != "" && has[row.Name]
			}
		}
	}
	for i, r := range keys.Invalid {
		if !covered[i] {
			uncovered = append(uncovered, r)
		}
	}
	return unnamed, uncovered
}

// agentWaiverNorm lowers a text, makes a curly apostrophe straight and ends a clause at a long dash.
func agentWaiverNorm(t string) string {
	return strings.NewReplacer("\u2019", "'", "\u2014", ",", "\u2013", ",").Replace(base.LowerASCII(t))
}

// agentWaiverNegated says whether one of the words is a negator: of the first n when n is above 0, of the last -n
// when it is below, of all when it is 0.
func agentWaiverNegated(t string, n int) bool {
	var words []string
	for _, w := range agentWaiverWordRE.Split(t, -1) {
		if w != "" {
			words = append(words, w)
		}
	}
	if n > 0 && len(words) > n {
		words = words[:n]
	}
	if n < 0 && len(words) > -n {
		words = words[len(words)+n:]
	}
	for _, w := range words {
		if agentWaiverNegateRE.MatchString(w) {
			return true
		}
	}
	return false
}

func agentWaiverLastClause(t string) string {
	c := agentWaiverClauseRE.Split(t, -1)
	return c[len(c)-1]
}

// agentWaiverExcepts says whether a text cites one of the four serial exceptions and does not deny it: no negator in
// the last four words of the clause before it, nor in the first two of the clause after it.
func agentWaiverExcepts(t string) bool {
	for _, s := range agentWaiverSentenceRE.Split(agentWaiverNorm(t), -1) {
		for _, at := range agentWaiverExceptRE.FindAllStringIndex(s, -1) {
			if !agentWaiverNegated(agentWaiverLastClause(s[:at[0]]), -4) &&
				!agentWaiverNegated(agentWaiverClauseRE.Split(s[at[1]:], 2)[0], 2) {
				return true
			}
		}
	}
	return false
}

// agentWaiverSharded says whether a remediation states, in one sentence and not denied, that the work was
// dispatched again in shards. What follows the claim is not read.
func agentWaiverSharded(t string) bool {
	for _, s := range agentWaiverSentenceRE.Split(agentWaiverNorm(t), -1) {
		if !strings.Contains(s, "shard") {
			continue
		}
		for _, at := range agentWaiverAgainRE.FindAllStringIndex(s, -1) {
			if agentWaiverNegated(agentWaiverLastClause(s[:at[0]]), -4) {
				continue
			}
			if i := strings.Index(s[at[0]:], "shard"); i >= 0 {
				if !agentWaiverNegated(s[at[0]:at[0]+i], 0) {
					return true
				}
			} else if strings.Contains(s[:at[0]], "shard") {
				return true
			}
		}
	}
	return false
}
