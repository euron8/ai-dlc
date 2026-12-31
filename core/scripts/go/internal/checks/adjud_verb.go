package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// AdjudVerb is the words every adjudication verb begins with. It names no verb itself.
const AdjudVerb = "check adjudication"

// adjudForms is the forms of the check, each a verb of its own.
var adjudForms = []struct {
	name, usage string
	run         func(w base.World, args []string) base.Result
}{
	{"verdict", "<gate type> <verdict> [--transcript <file>] [--transcript-dir <dir>]", AdjudVerdict},
	{"expected", "<gate type> [--shard <i>/<N> [--nonce <nonce>]]", AdjudExpected},
	{"subjects", "<gate type> <nonce>", AdjudSubjects},
	{"carry-plan", "<gate type> <nonce>", AdjudCarryPlan},
	{"read-roots", "<gate type> [--sprint <N>]", AdjudReadRoots},
	{"merge", "<gate type> <verdict> <part>...", AdjudMerge},
	{"check-part", "<part>", AdjudCheckPart},
	{"coverage", "<gate type> <verdict>", AdjudCoverage},
	{"series", "[--sprint <N>] <directory or verdict>...", AdjudSeries},
}

func init() {
	for _, f := range adjudForms {
		base.Register(base.Verb{Name: AdjudVerb + " " + f.name, Usage: f.usage, Run: f.run})
	}
}

// Adjud runs the form its first argument names.
func Adjud(w base.World, args []string) base.Result {
	if len(args) > 0 {
		for _, f := range adjudForms {
			if f.name == args[0] {
				return f.run(w, args[1:])
			}
		}
	}
	return checksRefuse(w, "%s: name a form: verdict, expected, subjects, carry-plan, read-roots, merge, check-part, coverage or series", AdjudVerb)
}

func adjudUsage(w base.World, form string) base.Result { return base.Usage(w, AdjudVerb+" "+form) }

// adjudPlain says whether the arguments are there, and none is empty or a flag.
func adjudPlain(args ...string) bool {
	return !slices.ContainsFunc(args, func(a string) bool { return a == "" || a[0] == '-' })
}

// adjudFlags reads flags that take a value, each at most once.
func adjudFlags(args []string, names ...string) (map[string]string, bool) {
	out := map[string]string{}
	for ; len(args) > 0; args = args[2:] {
		if len(args) < 2 || args[1] == "" || !slices.Contains(names, args[0]) || out[args[0]] != "" {
			return nil, false
		}
		out[args[0]] = args[1]
	}
	return out, true
}

func adjudOutcome(r base.Result, outcome string) base.Result {
	r.Values = map[string]string{"outcome": outcome}
	return r
}

var adjudSprintRE = regexp.MustCompile(`^[1-9][0-9]*$`)

// AdjudExpected prints the checks an adjudicator must judge at a gate type, one a line: all of them, or one
// shard's, less those the pass carries when its nonce is given. No check is no line.
func AdjudExpected(w base.World, args []string) base.Result {
	if len(args) == 0 || !adjudPlain(args[0]) {
		return adjudUsage(w, "expected")
	}
	flags, ok := adjudFlags(args[1:], "--shard", "--nonce")
	if !ok || flags["--nonce"] != "" && flags["--shard"] == "" {
		return adjudUsage(w, "expected")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	ids := c.expected
	if nonce := flags["--nonce"]; nonce != "" {
		if !adjudNonceOf(c.schema, nonce, c.gate) {
			return checksRefuse(w, "%q is not a nonce of %s", nonce, c.gate)
		}
		plan, _, err := c.plan(nonce)
		if err == nil {
			ids, err = c.planLeaves(plan)
		}
		if err != nil {
			return checksRefuse(w, "%v", err)
		}
	}
	if spec := flags["--shard"]; spec != "" {
		if ids, err = adjudShard(ids, spec); err != nil {
			return checksRefuse(w, "%v", err)
		}
	}
	if len(ids) == 0 {
		fmt.Fprintf(w.Stderr, "NOTE: no check is escalated at %s\n", c.gate)
	}
	for _, id := range ids {
		fmt.Fprintln(w.Stdout, id)
	}
	return base.Result{Values: map[string]string{"checks": strings.Join(ids, "\n")}}
}

// AdjudReadRoots prints the paths an adjudicator reads at a gate type, one a line, with the sprint in when one
// is given.
func AdjudReadRoots(w base.World, args []string) base.Result {
	if len(args) == 0 || !adjudPlain(args[0]) {
		return adjudUsage(w, "read-roots")
	}
	flags, ok := adjudFlags(args[1:], "--sprint")
	sprint := flags["--sprint"]
	if !ok || sprint != "" && !adjudSprintRE.MatchString(sprint) {
		return adjudUsage(w, "read-roots")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	roots, err := c.subject(sprint, true).roots()
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	for _, r := range roots {
		if _, err := adjudFill(r, "0"); err != nil {
			return checksRefuse(w, "%v", err)
		}
	}
	if len(roots) == 0 {
		fmt.Fprintf(w.Stdout, "NONE: %s declares no read_roots; the brief names the artifact roots by the lead's choice\n", c.gate)
	}
	for i, r := range roots {
		if sprint != "" {
			r = strings.ReplaceAll(r, "{sprint}", sprint)
			roots[i] = r
		}
		fmt.Fprintln(w.Stdout, r)
	}
	return base.Result{Values: map[string]string{"roots": strings.Join(roots, "\n")}}
}

// AdjudSubjects records what a pass is judged over, once, before its adjudicator starts.
func AdjudSubjects(w base.World, args []string) base.Result {
	if len(args) != 2 || !adjudPlain(args...) {
		return adjudUsage(w, "subjects")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	path, there, attested, err := c.recordSubjects(args[1])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	outcome, seal := "recorded", "yes"
	if there {
		outcome = "already-recorded"
	}
	if !attested {
		seal = "no"
	}
	checksSay(w.Stdout, "SUBJECTS %s (%s, attested: %s)\n", path, outcome, seal)
	return base.Result{Values: map[string]string{"outcome": outcome, "path": path, "attested": seal}}
}

// AdjudCarryPlan prints, for each check of a pass, whether its PASS at the pass before stands, and records it.
func AdjudCarryPlan(w base.World, args []string) base.Result {
	if len(args) != 2 || !adjudPlain(args...) {
		return adjudUsage(w, "carry-plan")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	p, err := c.carryPlan(args[1])
	if err != nil {
		return checksRefuse(w, "%v; nothing is carried", err)
	}
	var carried []string
	if p.none != "" {
		if !p.quiet {
			checksSay(w.Stderr, "NOTE: %s; nothing is carried and every check is adjudicated.\n", p.none)
		}
		fmt.Fprintln(w.Stdout, "CARRY none")
	} else {
		for _, id := range c.expected {
			if r, ok := p.carried.Row(id); ok {
				carried = append(carried, id)
				fmt.Fprintf(w.Stdout, "CARRY %s %s\n", id, r.Origin)
				continue
			}
			why := p.reasons[id]
			if p.old {
				why = "CARRY-RECORDED"
			}
			fmt.Fprintf(w.Stdout, "ADJUDICATE %s %s\n", id, why)
		}
	}
	n := fmt.Sprint(len(c.expected) - len(carried))
	fmt.Fprintf(w.Stdout, "UNCARRIED-COUNT %s\n", n)
	return base.Result{Values: map[string]string{"carried": strings.Join(carried, "\n"), "uncarried": n}}
}

// AdjudCheckPart judges one part by what needs no other part.
func AdjudCheckPart(w base.World, args []string) base.Result {
	if len(args) != 1 || !adjudPlain(args...) {
		return adjudUsage(w, "check-part")
	}
	s, _, err := adjudOpenMap(w)
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	p, err := record.AdjudPartRead(w, args[0])
	switch {
	case err != nil:
		return checksRefuse(w, "%v", err)
	case !p.NameOK || !s.Nonce.MatchString(p.Name.Nonce):
		return checksRefuse(w, "the part %s is not named <gate nonce>.part-<i>of<N>.jsonl", args[0])
	case len(p.Rows) == 0:
		return checksRefuse(w, "the part %s has no line; no shard is ever given nothing to judge", args[0])
	}
	for _, r := range p.Rows {
		if why := adjudPartWrong(r, s, p.Name.Nonce, false); why != "" {
			return checksRefuse(w, "%s:%d %s", args[0], r.Line, why)
		}
	}
	checksSay(w.Stdout, "PART-OK %s (%d lines; the merge checks the parts against each other)\n", args[0], len(p.Rows))
	return base.Result{Values: map[string]string{"rows": fmt.Sprint(len(p.Rows))}}
}

// AdjudMerge puts the parts of a pass together as its verdict. Everything is judged before the first byte is
// written; a refusal leaves no verdict.
func AdjudMerge(w base.World, args []string) base.Result {
	if len(args) < 3 || !adjudPlain(args...) {
		return adjudUsage(w, "merge")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return checksRefuse(w, "%v", err)
	}
	refuse := func(err error) base.Result { return adjudOutcome(checksRefuse(w, "%v", err), "refused") }
	nonce := record.AdjudVerdictStem(args[1])
	if !strings.HasSuffix(args[1], nonce+record.AdjudVerdictSuffix) || !adjudNonceOf(c.schema, nonce, c.gate) {
		return refuse(checksErrorf("the verdict's path %s is not named <nonce>%s for a nonce of %s", args[1], record.AdjudVerdictSuffix, c.gate))
	}
	path, err := c.place(args[1])
	if err != nil {
		return refuse(err)
	}
	if there, err := record.AdjudThere(c.state, path); err != nil || there {
		if err == nil {
			err = record.ErrAdjudExists
		}
		return refuse(checksErrorf("%s: %w", path, err))
	}
	v, err := c.mergeParts(nonce, args[2:])
	if err != nil {
		return refuse(err)
	}
	if err := c.mergeSubjects(nonce); err != nil {
		return refuse(err)
	}
	if err := c.writeOnce(adjudSealVerdict, path, v.Data); err != nil {
		return refuse(err)
	}
	checksSay(w.Stdout, "MERGED %s (%d parts, %d escalated checks for %s)\n", path, len(args)-2, len(c.expected), c.gate)
	return base.Result{Values: map[string]string{"outcome": "merged", "path": path, "nonce": nonce}}
}

// adjudVerdictOf reads a verdict and judges its envelope. done: r is the answer.
func (c *adjudCase) verdictOf(path string) (v record.AdjudVerdict, r base.Result, done bool) {
	v, err := record.AdjudVerdictRead(c.w, path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return v, adjudOutcome(checksRefuse(c.w, "there is no verdict at %s; one that is missing was not delivered, and is no clean gate", path), "invalid"), true
	case errors.Is(err, record.ErrAdjudNotObject):
		return v, adjudInvalid(path, "", adjudWrong(adjudRuleEnvelope, "it is JSON and not an object")), true
	case err != nil:
		return v, adjudOutcome(checksRefuse(c.w, "the verdict cannot be read: %v", err), "invalid"), true
	}
	if bad := adjudEnvelope(v, c.schema, c.gate); bad != nil {
		return v, adjudInvalid(path, v.GateNonce.Text, bad), true
	}
	return v, r, false
}

func adjudInvalid(path, nonce string, bad *adjudDefect) base.Result {
	return base.Result{Exit: 1, Findings: []base.Finding{{Rule: bad.Rule, Path: path, Text: bad.Text}},
		Values: map[string]string{"outcome": "invalid", "blocking": "", "blocking_reason": "", "nonce": nonce}}
}

// AdjudCoverage is the adjudicator's own check of its verdict: its form, and a row for every check. Whether any
// failed is not asked.
func AdjudCoverage(w base.World, args []string) base.Result {
	if len(args) != 2 || !adjudPlain(args...) {
		return adjudUsage(w, "coverage")
	}
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return adjudOutcome(checksRefuse(w, "%v", err), "invalid")
	}
	v, r, done := c.verdictOf(args[1])
	if done {
		return r
	}
	fails, bad := adjudCoverage(v, c.expected)
	if bad != nil {
		return adjudInvalid(args[1], v.GateNonce.Text, bad)
	}
	checksSay(w.Stdout, "COVERAGE-OK %s (%d escalated checks for %s, %d failed; this form does not adjudicate them)\n", args[1], len(c.expected), c.gate, len(fails))
	return base.Result{Values: map[string]string{"outcome": "covered", "failed": strings.Join(fails, "\n"), "nonce": v.GateNonce.Text}}
}

// bound says whether a dispatch the ledgers hold stands behind a pass.
func (c *adjudCase) bound(stem string) (bad *adjudDefect, err error) {
	text, err := adjudLedgerText(c.state, record.StatefileVerdictPath(c.state))
	if err != nil {
		return nil, err
	}
	writes, skipped := record.StatefileVerdictParse(text)
	spawns, unread, _, err := c.spawns()
	if err != nil {
		return nil, err
	}
	skipped += unread
	status := AdjudBinding(stem, writes, spawns)
	if status.Unbound() {
		return adjudWrong(adjudRuleBinding, "no ledger row binds the pass %s to an adjudicator started, or a write by an agent, at or after its nonce (%s); mint the nonce at gate entry, then start the adjudicator", stem, status), nil
	}
	if (status == AdjudExempt || status == AdjudNoCorpus) && skipped > 0 {
		return adjudWrong(adjudRuleBinding, "the pass %s would be older than every ledger row (%s), but %d ledger lines cannot be read and may be older", stem, status, skipped), nil
	}
	return nil, nil
}

// AdjudVerdict judges whether an adjudicator's verdict stands for its gate, and which failed checks block it.
func AdjudVerdict(w base.World, args []string) base.Result {
	if len(args) < 2 || !adjudPlain(args[:2]...) {
		return adjudUsage(w, "verdict")
	}
	flags, ok := adjudFlags(args[2:], "--transcript", "--transcript-dir")
	if !ok {
		return adjudUsage(w, "verdict")
	}
	cannot := func(err error) base.Result { return adjudOutcome(checksRefuse(w, "%v", err), "invalid") }
	c, err := adjudOpen(w, args[0])
	if err != nil {
		return cannot(err)
	}
	path := args[1]
	v, r, done := c.verdictOf(path)
	if done {
		return r
	}
	nonce := v.GateNonce.Text
	if _, err := c.place(path); err != nil {
		return cannot(err)
	}
	bad, err := c.bound(v.Stem)
	if err != nil {
		return cannot(err)
	}
	if bad == nil {
		if bad, err = c.carriedWrong(v); err != nil {
			return cannot(err)
		}
	}
	var fails []string
	if bad == nil {
		fails, bad = adjudCoverage(v, c.expected)
	}
	if bad != nil {
		return adjudInvalid(path, nonce, bad)
	}

	var (
		j     adjudJudged
		cover adjudCover
	)
	if len(fails) > 0 {
		cover = c.cover(flags["--transcript"], flags["--transcript-dir"])
		j = adjudLift(v, fails, cover)
	}
	for _, id := range j.waived {
		fmt.Fprintf(w.Stderr, "WAIVED: check %s failed, and a waiver whose authorization was found covers it\n", id)
	}
	for _, id := range j.suppressed {
		fmt.Fprintf(w.Stderr, "SUPPRESSED: check %s failed, and an in-force entry whose authorization was found covers it\n", id)
	}
	values := map[string]string{"outcome": "pass", "blocking": strings.Join(j.blocking, "\n"), "blocking_reason": j.reason, "nonce": nonce}
	if len(j.covers) > 0 {
		text, err := record.GatelogCoversText(j.covers)
		if err != nil {
			return cannot(err)
		}
		values[AdjudSuppressedBy] = text
	}
	if len(j.blocking) > 0 {
		values["outcome"] = "blocked"
		text := "the adjudicator failed " + strings.Join(j.blocking, ", ") + "; the lead owns the block, and this verdict is what it adopts"
		if j.reason != "" {
			text += " (" + j.reason + ")"
		}
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: adjudRuleFailed, Path: path, Text: text}}, Values: values}
	}
	switch {
	case len(j.waived) > 0:
		values["outcome"] = "pass-waived"
	case len(j.suppressed) > 0:
		values["outcome"] = "pass-suppressed"
	}
	checksSay(w.Stdout, "PASS %s (%d escalated checks for %s: %d PASS, %d FAIL_WAIVED under a waiver, %d FAIL under a suppression; authorizations found with no time to look around: %d)\n",
		path, len(c.expected), c.gate, len(c.expected)-len(fails), len(j.waived), len(j.suppressed), cover.unbounded)
	return base.Result{Values: values}
}
