package release

import (
	_ "embed"
	"errors"
	"regexp"
	"strings"

	"ai-dlc/internal/record"
)

// Reading an entry for the efficiency rules: its fields, and the step vocabulary its Step and Verdict
// fields are written in. Everything here takes text and returns data. Letters, digits and separators are
// ASCII; a blank is a space or a tab.

//go:embed backlog_eff_steps.txt
var backlogEffStepRows string

// backlogEffStepRules are the rows of the embedded step table.
type backlogEffStepRules struct {
	step    *regexp.Regexp
	notStep map[string]bool
	bucket  map[string]bool
}

// backlogEffStepTable reads the step table.
func backlogEffStepTable(rows string) (backlogEffStepRules, error) {
	r := backlogEffStepRules{notStep: map[string]bool{}, bucket: map[string]bool{}}
	for _, l := range record.LedgerSplit([]byte(rows)) {
		if l == "" || l[0] == '#' {
			continue
		}
		word, value, ok := strings.Cut(l, "\t")
		if !ok || value == "" {
			return r, errors.New("the step table holds a row with no value: " + l)
		}
		switch word {
		case "step":
			re, err := regexp.Compile(value)
			if err != nil || re.NumSubexp() != 1 || r.step != nil {
				return r, errors.New("the step table's pattern cannot be used: " + value)
			}
			r.step = re
		case "not-step":
			r.notStep[value] = true
		case "bucket":
			r.bucket[value] = true
		default:
			return r, errors.New("the step table holds a row of no known kind: " + l)
		}
	}
	if r.step == nil || len(r.bucket) == 0 {
		return r, errors.New("the step table holds no pattern or no bucket")
	}
	return r, nil
}

// backlogEffSteps is the vocabulary: the steps that have a file, and the buckets.
type backlogEffSteps struct {
	step, bucket map[string]bool
}

const backlogEffGate = "gate-validation"

// backlogEffVocabulary builds the vocabulary from the paths of the step files on disk. No step is an error.
func backlogEffVocabulary(r backlogEffStepRules, paths []string) (backlogEffSteps, error) {
	v := backlogEffSteps{step: map[string]bool{}, bucket: r.bucket}
	for _, p := range paths {
		m := r.step.FindStringSubmatch(p)
		if m == nil || p[strings.LastIndexByte(p, '/')+1:] != m[1]+backlogMD || r.notStep[m[1]] || m[1][0] == '_' {
			continue
		}
		v.step[m[1]] = true
	}
	if len(v.step) == 0 {
		return v, errors.New("no step file was found, so no step can be judged")
	}
	return v, nil
}

// has says whether a token names a step or a bucket: `pre-step`, a step with a file, a bucket, or
// `gate-validation[<step>]` for any step but gate-validation, which alone names none.
func (v backlogEffSteps) has(tok string) bool {
	if tok == "pre-step" {
		return true
	}
	if tok == backlogEffGate {
		return false
	}
	if strings.HasPrefix(tok, backlogEffGate+"[") && strings.HasSuffix(tok, "]") {
		m := tok[len(backlogEffGate)+1 : len(tok)-1]
		return m != backlogEffGate && v.step[m]
	}
	return v.step[tok] || v.bucket[tok]
}

// backlogEffRemoval is one line of a removal close: a catch search, or (Absent) a phrase that is gone.
type backlogEffRemoval struct {
	Absent bool
	Text   string
}

// backlogEffFields is what one entry says to the efficiency rules.
type backlogEffFields struct {
	Tagged   bool // an efficiency tag
	Landed   bool // a close line naming a version
	Analysis bool // cites the analysis directory, with no line saying it is no efficiency filing
	Ruling   bool // cites the step-value ruling and its file
	NoStep   bool // says there is no pipeline step
	Baseline bool // a baseline naming a sprint
	Movement bool // an expected movement that says something
	Target   bool // states a target number

	Step       string // "" for none
	MoveText   string // every expected movement, blanks collapsed
	HasOutcome bool
	Outcome    string // the last outcome paragraph, blanks collapsed
	Dropped    bool   // the line of an entry the operator dropped
	HasVerdict bool
	Verdict    string // the first verdict field, as written
	Removal    []backlogEffRemoval
}

var (
	backlogEffNotFilingRe = regexp.MustCompile(`^(<br>)?(\*\*)?Not an efficiency filing:(\*\*)?[ \t]*[^ \t\r*]`)
	backlogEffBaselineRe  = regexp.MustCompile("^`?s3[0-9][0-9]([^0-9]|$)")
	backlogEffAlnumRe     = regexp.MustCompile(`[A-Za-z0-9]`)
	backlogEffNoTargetRe  = regexp.MustCompilePOSIX(`[Nn]o target( number)?|[Nn]ot an? target`)
	backlogEffTargetRe    = regexp.MustCompile(`[Tt]arget( number)?( of| is| was| at| for)?[: ]+[~<>]?[$]?[0-9]`)
	backlogEffCompareRe   = regexp.MustCompile(`(at or below|at or under|at most|no more than|or less|or below|under|below|<=) *[$]?[0-9]`)
)

const (
	backlogEffRulingText = "A step with no measured value goes"
	backlogEffRulingFile = "." + "claude/rules/operator-rulings" + backlogMD
	backlogEffAnalysis   = backlogDocs + "/analysis/"
	backlogEffNoStepText = "no graph pipeline step"
)

// backlogEffField reads a labelled field: the label opens the line, after an optional `<br>` or `- ` and
// optional bold marks, and is closed by a colon; the value is the rest, its leading blanks gone.
func backlogEffField(l, name string) (string, bool) {
	if s := strings.TrimPrefix(l, "<br>"); s != l {
		l = s
	} else {
		l = strings.TrimPrefix(l, "- ")
	}
	l = strings.TrimPrefix(l, "**")
	if !strings.HasPrefix(l, name+":") {
		return "", false
	}
	return strings.TrimLeft(strings.TrimPrefix(l[len(name)+1:], "**"), " \t"), true
}

// backlogEffStrip drops backticks and stars.
func backlogEffStrip(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "`", ""), "*", "")
}

// backlogEffRead reads an entry; lines[0] is its heading. A line marked in weak is read for what brings the
// entry under a rule (a tag, a close line, the analysis directory, a target) and never for what satisfies one.
func backlogEffRead(lines []string, weak []bool) backlogEffFields {
	var (
		f          backlogEffFields
		text, good strings.Builder
		oc, moves  string
		inOutcome  bool
		notFiling  bool
	)
	for i, l := range lines {
		if i > 0 && backlogCiteVerifyRe.MatchString(l) {
			continue
		}
		skip := i < len(weak) && weak[i]
		text.WriteString(l + " ")
		if !skip {
			good.WriteString(l + " ")
		}
		if i == 0 {
			continue
		}
		if record.LedgerEfficiencyTag(l) {
			f.Tagged = true
		}
		if backlogLandedRe.MatchString(l) {
			f.Landed = true
		}
		if v, ok := backlogEffField(l, "Expected movement"); ok && backlogEffAlnumRe.MatchString(v) {
			moves += v + "\n"
			f.Movement = f.Movement || !skip
		}
		if skip {
			continue
		}
		if inOutcome {
			if backlogCiteBlankRe.MatchString(l) {
				inOutcome = false
			} else {
				oc += " " + l
			}
		}
		if backlogOutcomeRe.MatchString(l) {
			f.HasOutcome, inOutcome, oc = true, true, l
		}
		if backlogDroppedRe.MatchString(l) {
			f.Dropped = true
		}
		if v, ok := backlogEffField(l, "Removal catch search"); ok {
			f.Removal = append(f.Removal, backlogEffRemoval{Text: backlogCiteSpacesRe.ReplaceAllString(v, " ")})
		}
		if v, ok := backlogEffField(l, "Removal absent"); ok {
			f.Removal = append(f.Removal, backlogEffRemoval{Absent: true, Text: backlogCiteSpacesRe.ReplaceAllString(v, " ")})
		}
		if v, ok := backlogEffField(l, "Baseline"); ok && backlogEffBaselineRe.MatchString(v) {
			f.Baseline = true
		}
		if v, ok := backlogEffField(l, "Step"); ok && f.Step == "" {
			v = backlogEffStrip(v)
			if j := strings.IndexAny(v, " \t"); j >= 0 {
				v = v[:j]
			}
			f.Step = strings.TrimRight(v, ".,;:")
		}
		if v, ok := backlogEffField(l, "Verdict"); ok && !f.HasVerdict {
			f.Verdict, f.HasVerdict = v, true
		}
		if backlogEffNotFilingRe.MatchString(l) {
			notFiling = true
		}
	}
	all := backlogCiteSpacesRe.ReplaceAllString(text.String(), " ")
	said := backlogCiteSpacesRe.ReplaceAllString(good.String(), " ")
	f.Outcome = backlogCiteSpacesRe.ReplaceAllString(oc, " ")
	f.MoveText = backlogCiteSpacesRe.ReplaceAllString(moves, " ")
	f.Analysis = strings.Contains(all, backlogEffAnalysis) && !notFiling
	f.Ruling = strings.Contains(said, backlogEffRulingText) && strings.Contains(said, backlogEffRulingFile)
	f.NoStep = strings.Contains(said, backlogEffNoStepText)
	f.Target = backlogEffTargetRe.MatchString(backlogEffNoTargetRe.ReplaceAllString(all, "")) || backlogEffCompareRe.MatchString(f.MoveText)
	return f
}

// removalKey is the entry's removal lines as one string, "" for none.
func (f backlogEffFields) removalKey() string {
	var b strings.Builder
	for _, r := range f.Removal {
		if r.Absent {
			b.WriteString("A:" + r.Text + "\n")
		} else {
			b.WriteString("S:" + r.Text + "\n")
		}
	}
	return b.String()
}

// The answers of a Verdict field.
const (
	backlogEffNoWay = iota // absent, or in no known form
	backlogEffFell
	backlogEffDidNotFall
)

// backlogEffVerdictRead reads a Verdict field: `<group> fell` or `<group> did not fall`, the whole field, an
// optional last period, stars and backticks dropped; a group is tokens of the vocabulary joined by ` plus `.
func backlogEffVerdictRead(f backlogEffFields, v backlogEffSteps) (way int, group []string) {
	if !f.HasVerdict {
		return backlogEffNoWay, nil
	}
	s := strings.TrimSuffix(strings.TrimRight(backlogEffStrip(f.Verdict), " \t"), ".")
	if g := strings.TrimSuffix(s, " did not fall"); g != s {
		s, way = g, backlogEffDidNotFall
	} else if g := strings.TrimSuffix(s, " fell"); g != s {
		s, way = g, backlogEffFell
	} else {
		return backlogEffNoWay, nil
	}
	group = strings.Split(s, " plus ")
	for _, t := range group {
		if !v.has(t) {
			return backlogEffNoWay, nil
		}
	}
	return way, group
}

// backlogEffOnStep says whether a verdict's group names the entry's step and no bucket other than it.
func backlogEffOnStep(group []string, step string, v backlogEffSteps) bool {
	on := false
	for _, t := range group {
		if t == step {
			on = true
		} else if v.bucket[t] {
			return false
		}
	}
	return on
}

// backlogEffEntry is one entry as the efficiency rules cut it: from its heading to the next entry, or to a
// second-level heading that opens none.
type backlogEffEntry struct {
	Label string
	Line  int // the heading's line, from 1
	Lines []string
	// Weak marks the lines that satisfy nothing: inside a fence, or past the end of the ledger's own entry.
	// It is nil when there is none.
	Weak []bool
}

func (e backlogEffEntry) body() string { return strings.Join(e.Lines, "\n") }

// readings are the entry's fields read with every line and, where some lines are weak, read without them: an
// entry passes a rule only when it passes on both.
func (e backlogEffEntry) readings() []backlogEffFields {
	out := []backlogEffFields{backlogEffRead(e.Lines, nil)}
	if e.Weak != nil {
		out = append(out, backlogEffRead(e.Lines, e.Weak))
	}
	return out
}

// backlogEffEntries cuts a parsed ledger into its entries.
func backlogEffEntries(d backlogDoc) []backlogEffEntry {
	var out []backlogEffEntry
	for k, e := range d.Entries {
		limit := len(d.Lines)
		if k+1 < len(d.Entries) {
			limit = d.Entries[k+1].Start
		}
		end := e.Start + 1
		for end < limit && !(d.Info[end].Shape == "heading" && d.Info[end].Level == 2) {
			end++
		}
		x := backlogEffEntry{Label: e.Label, Line: e.Start + 1, Lines: d.Lines[e.Start:end]}
		for i := e.Start + 1; i < end; i++ {
			if d.Fenced[i] || i >= e.End {
				if x.Weak == nil {
					x.Weak = make([]bool, end-e.Start)
				}
				x.Weak[i-e.Start] = true
			}
		}
		out = append(out, x)
	}
	return out
}

// backlogEffAdded says which of the entries of now the base does not hold: every entry whose label the base
// does not carry; and, where a label stands more often now than in the base, those of its entries whose text
// the base does not hold, or all of them when that leaves too few.
func backlogEffAdded(now, base []backlogEffEntry) []bool {
	was, has := map[string][]string{}, map[string]int{}
	for _, e := range base {
		was[e.Label] = append(was[e.Label], e.body())
	}
	for _, e := range now {
		has[e.Label]++
	}
	out := make([]bool, len(now))
	fresh := map[string]int{}
	for i, e := range now {
		if has[e.Label] <= len(was[e.Label]) {
			continue
		}
		out[i] = true
		for _, b := range was[e.Label] {
			if b == e.body() {
				out[i] = false
			}
		}
		if out[i] {
			fresh[e.Label]++
		}
	}
	for i, e := range now {
		if n := has[e.Label] - len(was[e.Label]); n > 0 && fresh[e.Label] < n {
			out[i] = true
		}
	}
	return out
}

// backlogEffChange says, for each label of now, what differs from the base's last entry of that label; an
// entry the base does not carry differs in everything.
type backlogEffChange struct {
	Step, Movement, Removal bool
}

func backlogEffChanges(now, base []backlogEffEntry) map[string]backlogEffChange {
	out := map[string]backlogEffChange{}
	last := map[string]int{}
	for i, e := range base {
		last[e.Label] = i
	}
	old := map[string]backlogEffFields{}
	for _, e := range now {
		c := out[e.Label]
		if i, ok := last[e.Label]; !ok {
			c = backlogEffChange{true, true, true}
		} else {
			b, read := old[e.Label]
			if !read {
				b = backlogEffRead(base[i].Lines, nil)
				old[e.Label] = b
			}
			f := backlogEffRead(e.Lines, nil)
			c.Step = c.Step || b.Step == "" || b.Step != f.Step
			c.Movement = c.Movement || b.MoveText != f.MoveText
			c.Removal = c.Removal || b.removalKey() != f.removalKey()
		}
		out[e.Label] = c
	}
	return out
}
