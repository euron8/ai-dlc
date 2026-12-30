package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// agentWaiverKeys are the spawns of a sprint as an escalation entry may name them, and its rows recorded with an
// invented serial exception.
type agentWaiverKeys struct {
	Names   map[string]bool
	Invalid []agentWaiverRow
}

// agentWaiverRow is one row that needs a repair. Name is "" when it equals the role, which names no one spawn.
type agentWaiverRow struct{ ID, Name string }

func (r agentWaiverRow) key() string {
	if r.ID != "" {
		return r.ID
	}
	return r.Name
}

func agentWaiverKeysOf(rows []record.SpawnRow, stopped []record.SpawnStoppedRow, sprint int64, shardable func(role string) bool) agentWaiverKeys {
	k := agentWaiverKeys{Names: map[string]bool{}}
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
			k.Invalid = append(k.Invalid, agentWaiverRow{r.ToolUseID, name})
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
	agentWaiverStatusRE   = regexp.MustCompile(`^\*\*[Ss]tatus:\*\*` + agentWaiverSpace + `*`)
	agentWaiverTokenRE    = regexp.MustCompile(`[A-Z_]+`)
	agentWaiverSubjectRE  = regexp.MustCompile(`^(Blocker type|Context|Decision|Spawn)`)
	agentWaiverSentenceRE = regexp.MustCompile(agentWaiverEnd)
	agentWaiverWordRE     = regexp.MustCompile(`[^a-z0-9'-]+`)
	agentWaiverClauseRE   = regexp.MustCompile(`[,;:()!?]| - | -- `)
	agentWaiverNegateRE   = regexp.MustCompile(`^(no|not|never|none|nor|without|cannot)$|n't$`)
	agentWaiverExceptRE   = regexp.MustCompile(`exception \([1-4]\)([^-]|$)|exception [1-4]([^0-9-]|$)|data-dependency|pass-repair-pass|authoring-chain|serial-document`)
	agentWaiverAgainRE    = regexp.MustCompile(`re-?dispatch`)
	agentWaiverNameRE     = regexp.MustCompile(`[A-Za-z0-9_.-]+`)
)

// agentWaivers reads the escalation file for a sprint: the headings of the overridden entries that settle the spawn
// check and name no spawn of the sprint, and the rows that no overridden entry names and repairs. An entry runs
// from one `## ` heading to the next; its last status counts.
func agentWaivers(text string, sprint string, keys agentWaiverKeys) (unnamed []string, uncovered []agentWaiverRow) {
	if len(keys.Names) == 0 {
		return nil, nil // every entry would read as naming nothing
	}
	inSprint := regexp.MustCompile(`[Ss]` + regexp.QuoteMeta(sprint) + `([^0-9]|$)`)
	covered := make([]bool, len(keys.Invalid))
	var (
		header, status, field string
		body                  []string
		about, sharded        bool
		remedy                []string // the open remediation field; nil when none is open
	)
	settle := func() {
		if remedy != nil && agentWaiverSharded(strings.Join(remedy, " ")) {
			sharded = true
		}
		remedy = nil
	}
	flush := func() {
		if header == "" || status != "OVERRIDDEN" || !inSprint.MatchString(header) {
			return
		}
		whole, named, has := strings.Join(body, "\n"), false, map[string]bool{}
		for _, w := range agentWaiverNameRE.FindAllString(whole, -1) {
			w = strings.TrimRight(w, ".")
			has[w] = true
			named = named || keys.Names[w]
		}
		if about && !named {
			unnamed = append(unnamed, header)
		}
		if !sharded && !agentWaiverExcepts(whole) {
			return
		}
		for i, r := range keys.Invalid {
			covered[i] = covered[i] || r.ID != "" && has[r.ID] || r.Name != "" && has[r.Name]
		}
	}
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		l, _, _ = strings.Cut(l, "\x00") // a line ends at a NUL byte
		if strings.HasPrefix(l, "## ") {
			settle()
			flush()
			header, body, status, field, sharded = l, []string{l}, "", "", false
			about = agentWaiverHeadRE.MatchString(l)
			continue
		}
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
		if at := agentWaiverStatusRE.FindStringIndex(l); at != nil {
			if t := agentWaiverTokenRE.FindString(l[at[1]:]); t != "" {
				status = t
			}
		}
		if m := agentWaiverBareRE.FindStringSubmatch(l); m != nil {
			field = m[1]
		}
		if blank || strings.HasPrefix(l, "###") {
			field = ""
		}
		about = about || agentWaiverSubjectRE.MatchString(field) && agentWaiverCheckRE.MatchString(l)
		body = append(body, l)
	}
	settle()
	flush()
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
