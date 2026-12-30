package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
)

// The gate log's discharge rows: one line for each deferred criterion of a story, ending in its verdict. The
// latest row of a story and criterion governs.

// deployBlank stands for each field of a skeleton line that the operations read fills in before the roll.
const deployBlank = "<<PRE-ROLL READ>>"

var (
	deploySkeletonRe = regexp.MustCompile(`^[ \t]*(-[ \t]+)?pre_roll: `)
	deployRowRe      = regexp.MustCompile(`^discharge: [^ \t]+ [^ \t]+[ \t]`)
	deployLooseRe    = regexp.MustCompile(`^[ \t]*(-[ \t]+)?discharge:`)
	deployLiteralRe  = regexp.MustCompile(`^[ \t]*(-[ \t]+)?FAIL literal: (.+)$`)
	deployCarryRe    = regexp.MustCompile(`^CO-S[0-9]+-`)
	deployCoverRe    = regexp.MustCompile(`^### Locked-Requirement Coverage[ \t]*$`)
	deployClauseRe   = regexp.MustCompile(`descoped|deferred|phased|partial|operator-owned|undelivered`)
	deployCiteRe     = regexp.MustCompile(`gate-log:([0-9]+([ \t]*,[ \t]*[0-9]+)*)`)
	deployNumberRe   = regexp.MustCompile(`[0-9]+`)
)

const deployWaived = "WAIVED-BY-RULING"

type deployRow struct {
	line                    int
	story, ac, verdict, bys string // bys: the ruling a waiver names
	renamed                 string // the row's text when it records a corrected literal
	carried                 bool   // it names a carry-over item of this sprint
}

type deployLog struct {
	rows     []deployRow
	loose    []int // discharge lines outside the grammar
	skeleton []int // pre-roll lines nobody filled in
	literals []string
}

func deployLogParse(text, sprint string) deployLog {
	var d deployLog
	for i, l := range retroLines(text) {
		l = strings.TrimSuffix(l, "\r")
		if deploySkeletonRe.MatchString(l) && strings.Contains(l, deployBlank) {
			d.skeleton = append(d.skeleton, i+1)
		}
		if deployRowRe.MatchString(l) {
			f := base.FieldsBlank(l)
			r := deployRow{line: i + 1, story: f[1], ac: f[2], verdict: f[len(f)-1], carried: strings.Contains(l, "CO-S"+sprint+"-")}
			if len(f) > 4 && f[len(f)-2] == deployWaived {
				r.bys, r.verdict = r.verdict, deployWaived+" "+r.verdict
			}
			if strings.Contains(l, "old -> new") {
				r.renamed = l
			}
			d.rows = append(d.rows, r)
			continue
		}
		if deployLooseRe.MatchString(l) {
			d.loose = append(d.loose, i+1)
			continue
		}
		if m := deployLiteralRe.FindStringSubmatch(l); m != nil {
			if lit := strings.TrimSuffix(m[2], " (correct the predicate old -> new, or re-defer)"); lit != "" {
				d.literals = append(d.literals, lit)
			}
		}
	}
	return d
}

// latest is the governing row of each story and criterion, in the order they first came.
func (d deployLog) latest() []deployRow {
	at := map[[2]string]int{}
	var out []deployRow
	for _, r := range d.rows {
		k := [2]string{r.story, r.ac}
		if i, seen := at[k]; seen {
			r.carried = r.carried || out[i].carried
			out[i] = r
		} else {
			at[k] = len(out)
			out = append(out, r)
		}
	}
	return out
}

func deployTally(rows []deployRow) (green, fail, notYet, waived int) {
	for _, r := range rows {
		switch {
		case r.verdict == "GREEN":
			green++
		case r.verdict == "FAIL":
			fail++
		case r.verdict == "NOT-YET-DUE":
			notYet++
		case r.bys != "":
			waived++
		}
	}
	return
}

// deployWaiver is what the escalation files hold for one ruling.
type deployWaiver struct {
	found      bool     // an entry is headed by it
	authorized bool     // it has a line by which an operator authorizes something, whatever its status
	names      []string // those lines where the status is one an operator's decision gives
	open       []string // and those where it is not
	timed      string   // the timed decision it names
	twoTimed   bool     // it names two different ones, so none is asked
}

// deployWaiverPart is an entry's own lines, or those of a smaller entry under it, up to the next heading of level 2 or 3.
type deployWaiverPart struct {
	status string
	twice  bool // a line gives two statuses, so none of them counts
	auth   []string
}

// take adds one entry's parts, the first of them its own. A part with no status has the entry's.
func (v *deployWaiver) take(parts []deployWaiverPart) {
	for _, p := range parts {
		if p.status == "" && !p.twice {
			p.status, p.twice = parts[0].status, parts[0].twice
		}
		v.authorized = v.authorized || len(p.auth) > 0
		if checks.EscSettled(p.status) && !p.twice {
			v.names = append(v.names, p.auth...)
		} else {
			v.open = append(v.open, p.auth...)
		}
	}
}

// deployWaivers reads the escalation files, line by line, for the rulings the rows name. A heading of level 2 or 3
// that holds a ruling's id in brackets opens it, and the next heading at or above that level closes it. One id
// has one open heading: a smaller heading that names it again takes it over, and what ends that one ends the id. Each
// entry of an id is judged by its own statuses. badText and badLine, from 1, are the first line of an entry that cannot
// be told for a blank or a letter in it, 0 for none.
func deployWaivers(texts []string, rows []deployRow) (out map[string]deployWaiver, badText, badLine int) {
	out = map[string]deployWaiver{}
	for _, r := range rows {
		if r.bys != "" {
			out[r.bys] = deployWaiver{}
		}
	}
	for id, v := range out {
		for n, text := range texts {
			open := 0 // the level of the heading that holds the id, 0 for none
			var parts []deployWaiverPart
			for i, l := range retroLines(text) {
				l = strings.TrimSuffix(l, "\r")
				if level, _ := retroHeading(l); level > 0 {
					names := (level == 2 || level == 3) && strings.Contains(l, "["+id+"]")
					if level <= open || names {
						v.take(parts)
						open, parts = 0, nil
					}
					if names {
						open, v.found = level, true
					}
					if open > 0 && level <= 3 {
						parts = append(parts, deployWaiverPart{})
					}
					continue
				}
				if open == 0 {
					continue
				}
				f, ok := checks.EscFieldOf(l)
				if !ok && (badText == 0 || n+1 < badText || n+1 == badText && i+1 < badLine) {
					badText, badLine = n+1, i+1
				}
				p := &parts[len(parts)-1]
				switch f.Kind {
				case checks.EscFieldStatus:
					p.twice = p.twice || checks.EscTwoStatuses([]string{l})
					if f.Value != "" {
						p.status = f.Value
					}
				case checks.EscFieldAuth:
					if f.Exact {
						p.auth = append(p.auth, l)
					}
				case checks.EscFieldTimed:
					v.twoTimed = v.twoTimed || v.timed != "" && f.Value != "" && f.Value != v.timed
					if v.timed == "" {
						v.timed = f.Value
					}
				}
			}
			v.take(parts)
		}
		out[id] = v
	}
	return out, badText, badLine
}

// deployNames says whether a line names a criterion whole: AC1 is not in AC10 and not in XAC1. A character outside ASCII beside it
// is taken for part of a longer name.
func deployNames(l, ac string) bool {
	for from := 0; ; {
		at := strings.Index(l[from:], ac)
		if at < 0 {
			return false
		}
		at += from
		end := at + len(ac)
		if (at == 0 || !retroWordByte(l[at-1]) && l[at-1] < 0x80) && (end == len(l) || !base.IsAlnumC(l[end]) && l[end] < 0x80) {
			return true
		}
		from = at + 1
	}
}

func retroWordByte(c byte) bool { return base.IsAlnumC(c) || c == '_' || c == '-' }

// deployAsk is a waiver that stands only if the timed decision it names released it.
type deployAsk struct{ story, ac, decision string }

func deployAsks(rows []deployRow, waivers map[string]deployWaiver) []deployAsk {
	var out []deployAsk
	for _, r := range rows {
		if v := waivers[r.bys]; r.bys != "" && v.found && !v.authorized && v.timed != "" && !v.twoTimed {
			out = append(out, deployAsk{r.story, r.ac, v.timed})
		}
	}
	return out
}

// deployCovered finds the delivered clauses of the checkpoint that cite a waived row of the gate log.
func deployCovered(checkpoint string, rows []deployRow) []string {
	waived := map[string]deployRow{}
	for _, r := range rows {
		// By its verdict: a row whose waiver names no entry is a waiver row too.
		if strings.HasPrefix(r.verdict, deployWaived) {
			waived[fmt.Sprint(r.line)] = r
		}
	}
	var out []string
	in := false
	for i, l := range retroLines(checkpoint) {
		l = strings.TrimSuffix(l, "\r")
		if n, _ := retroHeading(l); n > 0 {
			in = deployCoverRe.MatchString(l)
			continue
		}
		for from := 0; in; {
			at := strings.Index(l[from:], "delivered")
			if at < 0 {
				break
			}
			at += from
			from = at + len("delivered")
			if at > 0 && base.IsAlphaC(l[at-1]) {
				continue
			}
			clause := l[from:]
			if cut := deployClauseRe.FindStringIndex(clause); cut != nil {
				clause = clause[:cut[0]]
			}
			from += len(clause)
			for _, m := range deployCiteRe.FindAllStringSubmatch(clause, -1) {
				for _, n := range deployNumberRe.FindAllString(m[1], -1) {
					if r, ok := waived[strings.TrimLeft(n, "0")]; ok {
						out = append(out, fmt.Sprintf("FAIL discharge delivered-cites-waiver %s %s line=%d: checkpoint line %d cites this WAIVED-BY-RULING row inside a delivered clause (a waived AC is never evidence for delivered)", r.story, r.ac, r.line, i+1))
					}
				}
			}
		}
	}
	return out
}

// deployDischargeFails is every reason the rows do not stand. released holds the asks a timed decision
// answered with yes; atCheckpoint adds that no row may be left for later.
func deployDischargeFails(d deployLog, sprint string, waivers map[string]deployWaiver, released map[deployAsk]bool, atCheckpoint bool) []string {
	var out []string
	bad := func(kind string, r deployRow, format string, a ...any) {
		out = append(out, fmt.Sprintf("FAIL discharge %s %s %s line=%d: ", kind, r.story, r.ac, r.line)+fmt.Sprintf(format, a...))
	}
	none := deployRow{story: "-", ac: "-"}
	for _, l := range d.skeleton {
		none.line = l
		bad("pre-roll-skeleton", none, "a pre_roll: line still carries %s; the ops read fills every field before the roll", deployBlank)
	}
	if len(d.rows) == 0 {
		return out
	}
	for _, l := range d.loose {
		none.line = l
		bad("unparsed", none, "a discharge: line outside the row grammar in a log that has rows")
	}
	for _, r := range d.latest() {
		if r.verdict != "GREEN" && r.verdict != "FAIL" && r.verdict != "NOT-YET-DUE" && r.bys == "" {
			bad("verdict", r, "verdict %q is outside GREEN, FAIL, NOT-YET-DUE, WAIVED-BY-RULING <id>", r.verdict)
		}
		if atCheckpoint && r.verdict == "NOT-YET-DUE" && !r.carried && !deployCarryRe.MatchString(r.ac) {
			bad("not-yet-due", r, "NOT-YET-DUE never clears an id; before the checkpoint is presented, a later row for the AC is GREEN, FAIL or WAIVED-BY-RULING, or a row records its CO-S%s- id", sprint)
		}
		if r.verdict == "GREEN" && r.renamed != "" {
			quoted := false
			for _, lit := range d.literals {
				quoted = quoted || strings.Contains(r.renamed, lit)
			}
			if !quoted {
				bad("correction", r, "a GREEN row carries old -> new but quotes no literal this gate log records as FAIL literal; a ruling-rewritten conjunct is WAIVED-BY-RULING, never GREEN")
			}
		}
		if r.bys == "" {
			continue
		}
		v, named, open := waivers[r.bys], false, false
		for _, l := range v.names {
			named = named || deployNames(l, r.ac)
		}
		for _, l := range v.open {
			open = open || deployNames(l, r.ac)
		}
		switch {
		case !v.found:
			bad("waiver", r, "no ## or ### escalation entry headed [%s] in the pending escalations or their archive", r.bys)
		case named || (!v.authorized && v.timed != "" && released[deployAsk{r.story, r.ac, v.timed}]):
		case open:
			bad("waiver", r, "entry [%s] carries an Operator authorization: line naming %s, and its status is not RESOLVED or OVERRIDDEN; the status line gives one of the two and no second status", r.bys, r.ac)
		case !v.authorized && v.twoTimed:
			bad("waiver", r, "entry [%s] carries no Operator authorization: line naming %s and names two timed decisions", r.bys, r.ac)
		case !v.authorized && v.timed != "":
			bad("waiver", r, "entry [%s] carries no Operator authorization: line naming %s and no released timed decision; %s does not release it", r.bys, r.ac, v.timed)
		default:
			bad("waiver", r, "entry [%s] carries no Operator authorization: line naming %s", r.bys, r.ac)
		}
	}
	return out
}
