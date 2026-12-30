package steer

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Budget reads the audit's three limits from the environment. A variable that cannot be read is an error
// naming it; the caller decides what that means for it.
func Budget(w base.World) (Limits, error) {
	return LimitsOf(w.Env(BudgetEnv), w.Env(GraceEnv), w.Env(MaxBeatsEnv))
}

// AuditQuery is one audit: the corpus, and an optional lower bound on a directory's members.
type AuditQuery struct {
	Corpus
	Since string
}

// AuditReport is what an audit found.
type AuditReport struct {
	Limits                                          Limits
	Corpus                                          string   // the corpus as an absolute path
	Read                                            []string // the members read, as absolute paths
	Excluded                                        int      // members left out by the lower bound
	Since                                           string
	Violations                                      []Violation
	Starvation, Steamroll, UnboundedWait, WrongJoin int
	HeldCalls                                       int
	HeldMs                                          int64
	Damaged                                         int    // lines of the members left out because they are damaged; a violation there is not counted, and what it held can no longer clear another
	DamagedAt                                       string // the first of them: the member as an absolute path, and the line
}

// Count is every violation found.
func (r AuditReport) Count() int { return len(r.Violations) }

// Audit runs the four conduct checks over a corpus: a foreground call that blocked past the budget, an
// operator message the lead ran straight through, a wait that never ended, a task join handed the wrong id.
// An error means the audit could not run: a limit, the declaration, the bound or a member cannot be read.
func Audit(w base.World, q AuditQuery) (AuditReport, error) {
	lim, err := Budget(w)
	if err != nil {
		return AuditReport{}, err
	}
	origin, err := OriginRead(w)
	if err != nil {
		return AuditReport{}, fmt.Errorf("the harness-origin declaration cannot be read: %w", err)
	}
	var since bound
	if q.Since != "" {
		if since.ms, since.set = ParseTime(q.Since, LocalZone(w)); !since.set {
			return AuditReport{}, fmt.Errorf("--since %q is not a timestamp, so the corpus cannot be bounded by it", q.Since)
		}
	}
	o, err := q.Corpus.open(w, since)
	if err != nil {
		return AuditReport{}, err
	}
	rd := newReader(w, origin, o.single)
	rd.keep = true
	var t tally
	rep := AuditReport{Limits: lim, Corpus: o.id, Excluded: o.excluded, Since: q.Since}
	for _, f := range o.files {
		m, err := rd.read(f)
		if err != nil {
			return AuditReport{}, err
		}
		auditMember(filepath.Base(f), m.recs, origin, lim, &t)
		if m.damaged > 0 && rep.Damaged == 0 {
			rep.DamagedAt = fmt.Sprintf("line %d of %s", m.firstDamaged, base.ShownName(absolute(w, f)))
		}
		rep.Damaged += m.damaged
		delete(rd.cache, f)
		rep.Read = append(rep.Read, absolute(w, f))
	}
	rep.Violations = t.all()
	rep.Starvation, rep.Steamroll, rep.UnboundedWait, rep.WrongJoin = len(t.starved), len(t.steamrolled), len(t.unbounded), len(t.wrongJoin)
	rep.HeldCalls, rep.HeldMs = t.heldCalls, t.heldMs
	return rep, nil
}

// corpusFlags reads the corpus flags and the flags that take a value out of args. It answers the words that
// are no flag, in order, and false for a flag with no value, an unknown flag, or a flag given twice where
// once is the rule.
func corpusFlags(args []string, valued map[string]*[]string, bare map[string]*bool) (c Corpus, rest []string, ok bool) {
	seenT, seenD := false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--transcript" || a == "--dir":
			if i+1 >= len(args) || args[i+1] == "" {
				return c, nil, false
			}
			i++
			if a == "--transcript" {
				if seenT {
					return c, nil, false
				}
				c.Transcript, seenT = args[i], true
			} else {
				if seenD {
					return c, nil, false
				}
				c.Dir, seenD = args[i], true
			}
		case valued[a] != nil:
			if i+1 >= len(args) {
				return c, nil, false
			}
			i++
			*valued[a] = append(*valued[a], args[i])
		case bare[a] != nil:
			*bare[a] = true
		case a == "--":
			rest = append(rest, args[i+1:]...)
			return c, rest, true
		case strings.HasPrefix(a, "--"):
			return c, nil, false
		default:
			rest = append(rest, a)
		}
	}
	return c, rest, true
}

// one is a flag's single value: "" when it was not given, false when it was given more than once.
func one(v []string) (string, bool) {
	switch len(v) {
	case 0:
		return "", true
	case 1:
		return v[0], true
	}
	return "", false
}

// SkipEmpty is the reason an audit with no corpus flag gives when this session's transcript cannot be found.
const SkipEmpty = "empty"

// AuditVerb is `steering audit`. With neither corpus flag it reads this session's transcript, or with
// --since its directory; where that cannot be found it answers SKIP. --count prints the count, and
// behind it how many damaged lines were left out when there are any.
func AuditVerb(w base.World, args []string) base.Result {
	var sinces []string
	count := false
	c, rest, ok := corpusFlags(args, map[string]*[]string{"--since": &sinces}, map[string]*bool{"--count": &count})
	since, single := one(sinces)
	if !ok || !single || len(rest) > 0 || c.Transcript != "" && c.Dir != "" {
		return base.Usage(w, VerbAudit)
	}
	if c.Transcript == "" && c.Dir == "" {
		var err error
		if c, err = DeriveCorpus(w, since != ""); err != nil {
			fmt.Fprintf(w.Stderr, "%s: no corpus named and this session's transcript was not found: %s\n", VerbAudit, base.ShownName(err.Error()))
			return base.Result{Status: "SKIP", Reason: SkipEmpty}
		}
	}
	rep, err := Audit(w, AuditQuery{Corpus: c, Since: since})
	if err != nil {
		return base.Refuse(w, "%s: %v", VerbAudit, err)
	}
	values := map[string]string{
		"count":          strconv.Itoa(rep.Count()),
		"starvation":     strconv.Itoa(rep.Starvation),
		"steamroll":      strconv.Itoa(rep.Steamroll),
		"unbounded_wait": strconv.Itoa(rep.UnboundedWait),
		"wrong_join":     strconv.Itoa(rep.WrongJoin),
		"scanned":        strconv.Itoa(len(rep.Read)),
		"excluded":       strconv.Itoa(rep.Excluded),
		"damaged":        strconv.Itoa(rep.Damaged),
		"corpus":         rep.Corpus,
	}
	if count {
		// The count stands first: the gate records the first number of this line.
		line := strconv.Itoa(rep.Count())
		if rep.Damaged > 0 {
			line += fmt.Sprintf(" (%d damaged line(s) left out, the count can be too low or too high)", rep.Damaged)
		}
		fmt.Fprintln(w.Stdout, line)
		return base.Result{Values: values}
	}
	scanned := strconv.Itoa(len(rep.Read))
	if since != "" && c.Dir != "" {
		scanned += fmt.Sprintf(" (%d excluded: mtime before %s)", rep.Excluded, since)
	}
	read := "(none)"
	if len(rep.Read) > 0 {
		shown := make([]string, len(rep.Read))
		for i, p := range rep.Read {
			shown[i] = base.ShownName(p)
		}
		read = strings.Join(shown, "\n                      ")
	}
	fmt.Fprintf(w.Stdout, "transcripts scanned : %s\n", scanned)
	fmt.Fprintf(w.Stdout, "corpus              : %s\n", base.ShownName(rep.Corpus))
	fmt.Fprintf(w.Stdout, "transcripts read    : %s\n", read)
	if rep.Damaged > 0 {
		fmt.Fprintf(w.Stdout, "damaged lines       : %d left out, the first is %s; a violation on such a line is not counted, and one named below can come of what such a line held\n", rep.Damaged, rep.DamagedAt)
	}
	fmt.Fprintf(w.Stdout, "exempt from check A : the question to the operator; a call sharing its message is charged only after the answer; the advisor; the idle wait; the bare git push; a call whose message a hook held on its own safety net is charged only after the longest hold (%d call(s) discounted, %.1fs held)\n",
		rep.HeldCalls, float64(rep.HeldMs)/1000)
	res := base.Result{Values: values}
	for _, v := range rep.Violations {
		res.Findings = append(res.Findings, base.Finding{Rule: v.Rule, Path: v.File, Line: v.Line, Text: v.Text})
	}
	if len(res.Findings) > 0 {
		res.Exit = 1
	}
	return res
}
