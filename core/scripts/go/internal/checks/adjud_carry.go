package checks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The words a carried row's evidence opens with, on each side of the nonce it is carried from.
const adjudCarriedFrom, adjudCarriedUnchanged = "carried from ", ", subjects unchanged: "

// adjudCarryEvidence opens the evidence of a carried row.
func adjudCarryEvidence(origin string) string {
	return adjudCarriedFrom + origin + adjudCarriedUnchanged
}

// AdjudEvidenceOwn is a row's evidence behind every carried-verdict opening it has: what the adjudicator wrote when it
// judged the check.
func AdjudEvidenceOwn(evidence string) string {
	for {
		rest, carried := strings.CutPrefix(evidence, adjudCarriedFrom)
		_, own, whole := strings.Cut(rest, adjudCarriedUnchanged)
		if !carried || !whole {
			return evidence
		}
		evidence = own
	}
}

// plan is a pass's carry plan; there is false when it has none. One that this program did not write is an error.
func (c *adjudCase) plan(nonce string) (plan record.AdjudCarry, there bool, err error) {
	path := record.AdjudCarryPath(c.state, nonce)
	if there, err = record.AdjudThere(c.state, path); err != nil || !there {
		return nil, false, err
	}
	ok, _, err := c.attested(adjudSealCarry, path)
	if err != nil {
		return nil, true, err
	}
	if !ok {
		return nil, true, checksErrorf("CARRY-UNATTESTED: %s is not the file `check adjudication carry-plan` wrote; delete it and adjudicate every check of this pass", path)
	}
	plan, err = record.AdjudCarryRead(c.state, nonce)
	return plan, true, err
}

// planLeaves is the checks a plan leaves to judge.
func (c *adjudCase) planLeaves(plan record.AdjudCarry) ([]string, error) {
	for _, r := range plan {
		if !slices.Contains(c.expected, r.Check) || adjudNeverCarried(r.Check) {
			return nil, checksErrorf("CARRY-NOT-EXPECTED: the carry plan names check %s, which is not escalated here or is never carried", r.Check)
		}
	}
	var left []string
	for _, id := range c.expected {
		if _, ok := plan.Row(id); !ok {
			left = append(left, id)
		}
	}
	if len(plan) > 0 && len(left) == 0 {
		return nil, errors.New("CARRY-ALL: the carry plan leaves nothing to adjudicate")
	}
	return left, nil
}

// adjudOrigin is what an earlier pass says of its checks. pre holds for every check, post for every check the
// pass did not itself carry.
type adjudOrigin struct {
	pre, post string
	verdict   record.AdjudVerdict
	series    string
	rows      map[string]record.AdjudPartRow
	twice     map[string]bool
}

func (c *adjudCase) origin(nonce string) (adjudOrigin, error) {
	o := adjudOrigin{rows: map[string]record.AdjudPartRow{}, twice: map[string]bool{}}
	path := record.AdjudVerdictPath(c.state, nonce)
	v, err := record.AdjudVerdictRead(c.state, path)
	if err != nil {
		o.pre = "CARRY-PRIOR-NO-VERDICT"
		return o, nil
	}
	o.verdict = v
	if !v.GateType.Is(c.gate) || !v.GateNonce.Is(nonce) {
		o.pre = "CARRY-PRIOR-MISMATCH"
		return o, nil
	}
	if ok, _, err := c.attested(adjudSealVerdict, path); err != nil || !ok {
		o.pre = "CARRY-PRIOR-UNATTESTED"
		return o, err
	}
	files, err := record.AdjudPartFiles(c.state, nonce)
	if err != nil {
		return o, err
	}
	if !record.AdjudPartsWhole(nonce, files) {
		o.post = "CARRY-PRIOR-UNSHARDED"
		return o, nil
	}
	for _, f := range files { // asked before the seals are compared, which opens each part
		if st, err := c.state.FS.Stat(f); err == nil && !st.IsRegular {
			o.post = "CARRY-PART-UNSEALED"
			return o, nil
		}
	}
	sealed, err := seal.Check(c.state, c.stateDir(), files)
	if err != nil {
		return o, err
	}
	for _, f := range sealed {
		if f.Status != seal.StatusMatch || !f.HasRow {
			o.post = "CARRY-PART-UNSEALED"
			return o, nil
		}
	}
	for i, f := range files {
		p, err := record.AdjudPartRead(c.state, f)
		if err != nil {
			return o, err
		}
		for j, r := range p.Rows {
			if i+j == 0 {
				o.series = r.GateSeriesID.Text
			}
			if r.Wrong != nil || !r.GateNonce.Is(nonce) || o.series == "" || !r.GateSeriesID.Is(o.series) || !v.GateSeriesID.Is(o.series) {
				o.post = "CARRY-SERIES-MOVED"
				return o, nil
			}
			id := r.CheckID.Text
			_, has := o.rows[id]
			o.twice[id] = has
			o.rows[id] = r
		}
	}
	if slices.ContainsFunc(v.Verdicts, func(r record.AdjudVerdictRow) bool { return r.CheckID.Kind != record.AdjudText }) {
		o.post = "CARRY-PRIOR-ROW-MISMATCH" // a row of a check that cannot be told may be of any of them
	}
	return o, nil
}

// row is a check's row at the origin, from the sealed part and never from the merged verdict; why says why it
// cannot be carried.
func (o adjudOrigin) row(check string) (r record.AdjudPartRow, why string) {
	if o.pre != "" {
		return r, o.pre
	}
	if slices.Contains(o.verdict.Carried.Checks, check) || o.verdict.Carried.Kind != record.AdjudAbsent && o.verdict.Carried.Kind != record.AdjudObject {
		return r, "CARRY-CHAINED"
	}
	if o.post != "" {
		return r, o.post
	}
	r, ok := o.rows[check]
	if !ok {
		return r, "CARRY-NOT-IN-PRIOR"
	}
	i := slices.IndexFunc(o.verdict.Verdicts, func(v record.AdjudVerdictRow) bool { return v.CheckID.Is(check) })
	if i < 0 || o.twice[check] || r.WaiverID.Has() || slices.Contains(r.Keys, "carried") || slices.Contains(r.Keys, "carried_from") ||
		r.Verdict.Kind != record.AdjudText || !o.verdict.Verdicts[i].Verdict.Is(r.Verdict.Text) ||
		!adjudHasText(r.Evidence) || !o.verdict.Verdicts[i].Evidence.Is(r.Evidence.Text) {
		return r, "CARRY-PRIOR-ROW-MISMATCH"
	}
	if !r.Verdict.Is(record.AdjudPass) {
		return r, "CARRY-NOT-PASS"
	}
	return r, ""
}

// standing asks again, now, whether every check of a plan may stand: each is declared, its subject hashes as it
// did when the plan was made, and as it did when the origin's parts were merged; and then the derivations the
// gate's files record reproduce. An errAdjudUnrun says those could not be run to an end, so nothing is known of
// the carry.
func (c *adjudCase) standing(nonce string, plan record.AdjudCarry) error {
	if _, err := c.planLeaves(plan); err != nil {
		return err
	}
	run, err := record.AdjudRunRead(c.state, nonce)
	if err != nil {
		return checksErrorf("CARRY-NO-ARMS: the run record of %s cannot be read, so the carried subjects cannot be hashed again: %v", nonce, err)
	}
	if run.GateType != c.gate {
		return checksErrorf("CARRY-NO-ARMS: the run record of %s is of the gate type %q", nonce, run.GateType)
	}
	declared := c.declared()
	subject := c.subject(run.Sprint, false)
	now, err := subject.now()
	if err != nil {
		return err
	}
	for _, r := range plan {
		if !slices.Contains(declared, r.Check) {
			return checksErrorf("CARRY-NOT-DECLARED: check %s declares no subject for %s and is carried", r.Check, c.gate)
		}
		if now.combined != r.SHA {
			return checksErrorf("CARRY-SUBJECT-MOVED: the subject files of check %s are not as they were when the carry was planned; take a fresh nonce and adjudicate the pass again", r.Check)
		}
		path := record.AdjudMergeSubjectsPath(c.state, r.Origin)
		ok, _, err := c.attested(adjudSealMerge, path)
		if err != nil {
			return err
		}
		if !ok {
			return checksErrorf("CARRY-MERGE-RECORD-UNATTESTED: %s is not there, or is not the file the origin's merge wrote", path)
		}
		then, err := record.AdjudSubjectsRead(c.state, path)
		if err != nil {
			return err
		}
		if then.Combined[r.Check] != now.combined {
			return checksErrorf("CARRY-SUBJECT-MOVED: the subject files of check %s are not as they were when %s was merged; take a fresh nonce and adjudicate the pass again", r.Check, r.Origin)
		}
	}
	why, err := subject.derivations()
	switch {
	case err != nil:
		return checksErrorf("%w: %w", errAdjudUnrun, err)
	case why == "CARRY-DERIVATIONS-UNRUN":
		return errAdjudUnrun
	case why != "":
		return checksErrorf("CARRY-DERIVATIONS-MOVED: the derivations recorded in the gate's files did not reproduce when run again (%s); take a fresh nonce and adjudicate the pass again", why)
	}
	return nil
}

var errAdjudUnrun = errors.New("CARRY-DERIVATIONS-UNRUN: the derivations recorded in the gate's files could not be run to an end; run this command again; if it says so again, take a fresh nonce and adjudicate the pass again")

// carriedWrong judges the carried half of a verdict; both are nil when it carries nothing or the carry stands. The
// error is a carry that could not be judged, which is no defect of the verdict.
func (c *adjudCase) carriedWrong(v record.AdjudVerdict) (*adjudDefect, error) {
	no := func(format string, a ...any) *adjudDefect { return adjudWrong(adjudRuleCarry, format, a...) }
	if v.Carried.Kind == record.AdjudAbsent {
		return nil, nil
	}
	plan, there, err := c.plan(v.Stem)
	if err != nil {
		return no("%v", err), nil
	}
	if !there {
		return no("CARRY-UNATTESTED: the verdict names carried checks and its pass has no carry plan"), nil
	}
	same := len(plan) == len(v.Carried.Checks)
	for _, r := range plan {
		same = same && v.Carried.Origins[r.Check].Is(r.Origin)
	}
	if !same {
		return no("CARRY-ENVELOPE-MISMATCH: `carried` is not what the pass's carry plan holds"), nil
	}
	if err := c.standing(v.Stem, plan); errors.Is(err, errAdjudUnrun) {
		return nil, err
	} else if err != nil {
		return no("%v", err), nil
	}
	for _, r := range v.Verdicts {
		p, ok := plan.Row(r.CheckID.Text)
		if ok && !(r.Verdict.Is(record.AdjudPass) && strings.HasPrefix(r.Evidence.Text, adjudCarryEvidence(p.Origin))) {
			return no("CARRY-ROW: check %s is carried, and is not a PASS whose evidence opens with the pass it is from", p.Check), nil
		}
	}
	return nil, nil
}

var adjudCarryGates = []string{"planning", "story", "sprint-review"}

// adjudPlan is what a pass carries and why it judges the rest.
type adjudPlan struct {
	none    string // why nothing is carried and no plan is written
	quiet   bool   // none is the ordinary answer of a first pass, and gets no note
	carried record.AdjudCarry
	old     bool // the plan was there already
	reasons map[string]string
}

func adjudNoPlan(format string, a ...any) adjudPlan {
	return adjudPlan{none: fmt.Sprintf(format, a...)}
}

// carryPlan decides what stands of the pass before this one. Whatever it cannot settle is judged again.
func (c *adjudCase) carryPlan(nonce string) (adjudPlan, error) {
	if !slices.Contains(adjudCarryGates, c.gate) {
		return adjudNoPlan("CARRY-GATE: %s is not one of %v", c.gate, adjudCarryGates), nil
	}
	roots, err := c.subject("0", true).roots()
	if err != nil {
		return adjudPlan{}, err
	}
	if len(roots) == 0 {
		return adjudNoPlan("CARRY-NO-ROOTS: %s declares no read_roots", c.gate), nil
	}
	if !adjudNonceOf(c.schema, nonce, c.gate) {
		return adjudNoPlan("CARRY-NONCE: %q is not a nonce of %s", nonce, c.gate), nil
	}
	run, err := record.AdjudRunRead(c.state, nonce)
	if err != nil || run.GateType != c.gate {
		return adjudNoPlan("CARRY-NO-ARMS: the run record of %s is not there, cannot be read or is of another gate type", nonce), nil
	}
	if plan, there, err := c.plan(nonce); err != nil {
		return adjudPlan{}, err
	} else if there {
		_, err := c.planLeaves(plan)
		return adjudPlan{carried: plan, old: true}, err
	}
	late, err := record.AdjudThere(c.state, record.AdjudVerdictPath(c.state, nonce))
	if err != nil {
		return adjudPlan{}, err
	}
	parts, err := record.AdjudPartFiles(c.state, nonce)
	if err != nil {
		return adjudPlan{}, err
	}
	if late || len(parts) > 0 {
		return adjudNoPlan("CARRY-LATE: the pass %s has a verdict or a part and no carry plan, so none can be written now", nonce), nil
	}
	prior, err := c.prior(run)
	if err != nil {
		return adjudPlan{}, err
	}
	if prior != "" {
		if ok, err := record.AdjudThere(c.state, record.AdjudVerdictPath(c.state, prior)); err != nil {
			return adjudPlan{}, err
		} else if !ok {
			prior = ""
		}
	}
	if prior == "" {
		return adjudPlan{none: "no earlier pass of this gate has a verdict", quiet: true}, nil
	}
	return c.carryFrom(nonce, prior, run)
}

// prior is the newest earlier pass of the same gate, type, sprint and stories; "" for none. A run record newer
// than it that cannot be read may be that pass, so it is answered with none.
func (c *adjudCase) prior(run record.AdjudRun) (string, error) {
	nonces, err := record.AdjudRunNonces(c.state)
	if err != nil {
		return "", err
	}
	best := ""
	for _, n := range nonces { // one gate type's nonces are in time order
		if !adjudNonceOf(c.schema, n, c.gate) || n >= run.Nonce {
			continue
		}
		r, err := record.AdjudRunRead(c.state, n)
		if err != nil {
			best = ""
			continue
		}
		if r.GateType == c.gate && r.Gate == run.Gate && r.Sprint == run.Sprint && slices.Equal(r.Stories, run.Stories) {
			best = n
		}
	}
	return best, nil
}

func (c *adjudCase) carryFrom(nonce, prior string, run record.AdjudRun) (adjudPlan, error) {
	p := adjudPlan{reasons: map[string]string{}}
	repaired, err := adjudNamedRepaired(run)
	if err != nil {
		return adjudPlan{}, err
	}
	declared := c.declared()
	var may []string
	for _, id := range c.expected {
		switch {
		case adjudNeverCarried(id):
			p.reasons[id] = "CARRY-REFUSED-CHECK"
		case slices.Contains(repaired, id):
			p.reasons[id] = "CARRY-REPAIRED"
		case !slices.Contains(declared, id):
			p.reasons[id] = "NOT-DECLARED"
		default:
			may = append(may, id)
		}
	}
	if len(may) == 0 {
		return p, nil
	}
	all := func(why string) (adjudPlan, error) {
		for _, id := range may {
			p.reasons[id] = why
		}
		return p, nil
	}
	before, merged, why, err := c.priorSubjects(prior)
	if err != nil {
		return p, err
	}
	if why != "" {
		return all(why)
	}
	subject := c.subject(run.Sprint, true)
	if why, err = subject.derivations(); err != nil {
		return p, err
	} else if why != "" {
		return all(why)
	}
	now, err := subject.now()
	if err != nil {
		return p, err
	}
	o, err := c.origin(prior)
	if err != nil {
		return p, err
	}
	written, err := c.writtenIn(prior, o.verdict.GeneratedAt.Text, now.files)
	if err != nil {
		return p, err
	}
	for _, id := range may {
		_, why := o.row(id)
		switch {
		case why != "":
		case now.combined == record.AdjudEmptySubject:
			why = "CARRY-EMPTY-SUBJECT"
		case before.Combined[id] != now.combined || merged.Combined[id] != now.combined:
			why = "CARRY-SUBJECT-MOVED"
		case written:
			why = "CARRY-WRITTEN-IN-WINDOW"
		}
		if why != "" {
			p.reasons[id] = why
			continue
		}
		p.carried = append(p.carried, record.AdjudCarryRow{Check: id, Origin: prior, SHA: now.combined})
	}
	switch len(p.carried) {
	case 0:
		return p, nil
	case len(c.expected):
		return adjudNoPlan("CARRY-ALL: every check of this pass could be carried, which leaves nothing to adjudicate"), nil
	}
	data, err := record.AdjudCarryEncode(p.carried)
	if err != nil {
		return p, err
	}
	if err := c.writeOnce(adjudSealCarry, record.AdjudCarryPath(c.state, nonce), data); err != nil {
		return p, checksErrorf("CARRY-EXISTS: the plan cannot be written: %w", err)
	}
	return p, nil
}

// priorSubjects is the two records of an earlier pass's subject, when this program wrote both and the first was
// written before the pass's adjudicator started.
func (c *adjudCase) priorSubjects(prior string) (before, merged record.AdjudSubjects, why string, err error) {
	path, mpath := record.AdjudSubjectsPath(c.state, prior), record.AdjudMergeSubjectsPath(c.state, prior)
	ok, at, err := c.attested(adjudSealSubjects, path)
	if err != nil || !ok {
		return before, merged, "CARRY-SUBJECTS-UNATTESTED", err
	}
	if ok, _, err = c.attested(adjudSealMerge, mpath); err != nil || !ok {
		return before, merged, "CARRY-MERGE-RECORD-UNATTESTED", err
	}
	spawns, unread, _, err := c.spawns()
	if err != nil {
		return before, merged, "", err
	}
	start, dated := adjudNonceTime(prior)
	written, wrote := adjudRowTimeExact(at)
	first, exact := int64(-1), false // exact: a dispatch in the window has its time in the form the ledger's writer gives it
	for _, r := range spawns {
		if r.Role != adjudAdjudicatorRole {
			continue
		}
		t, ok := adjudRowTime(r.TS)
		if !ok {
			unread++
		}
		if ok && t >= start && t <= start+int64(AdjudDispatchWindow.Seconds()) {
			if first < 0 || t < first {
				first = t
			}
			_, ok = adjudRowTimeExact(r.TS)
			exact = exact || ok
		}
	}
	switch {
	case !dated || !wrote || !exact || unread > 0: // a line that cannot be read or dated may be the first dispatch
		return before, merged, "CARRY-NO-DISPATCH-WINDOW", nil
	case written > first:
		return before, merged, "CARRY-SUBJECTS-LATE", nil
	}
	if before, err = record.AdjudSubjectsRead(c.state, path); err != nil {
		return before, merged, "", err
	}
	merged, err = record.AdjudSubjectsRead(c.state, mpath)
	return before, merged, "", err
}

// writtenIn says whether an agent wrote one of the files while the earlier pass was being judged, by whatever name
// the row gives the file. A row or an end that cannot be dated counts as inside, and so do a line that cannot be
// read and a row whose file cannot be looked at.
func (c *adjudCase) writtenIn(prior, generated string, files []record.AdjudSubjectFile) (bool, error) {
	text, err := adjudLedgerText(c.state, record.ArtifactLedgerPath(c.state))
	if err != nil {
		return true, err
	}
	rows, unread, _ := record.ArtifactParse(text)
	if unread > 0 {
		return true, nil
	}
	from, _ := adjudNonceTime(prior)
	to, ends := adjudRowTimeExact(generated)
	for _, r := range rows {
		if r.Kind != record.ArtifactKindWrite || !adjudByAgent(r) {
			continue
		}
		if t, ok := adjudRowTimeExact(r.TS()); ok && (t < from || ends && t > to) {
			continue
		}
		if c.names(r, files) {
			return true, nil
		}
	}
	return false, nil
}

// names says whether a write row is about one of the files: it gives the file's path, or another name of that file.
func (c *adjudCase) names(r record.ArtifactRow, files []record.AdjudSubjectFile) bool {
	if slices.ContainsFunc(files, func(f record.AdjudSubjectFile) bool { return f.Path == r.Path() }) {
		return true
	}
	at := r.Path()
	if !strings.HasPrefix(at, "/") {
		root := r.Root()
		if root == "" {
			root = c.w.Root
		}
		at = strings.TrimRight(root, "/") + "/" + at
	}
	if _, there, err := checksStat(c.w, at); err != nil || !there {
		return err != nil
	}
	return slices.ContainsFunc(files, func(f record.AdjudSubjectFile) bool {
		p := f.Path
		if !strings.HasPrefix(p, "/") {
			p = strings.TrimRight(c.w.Root, "/") + "/" + p
		}
		same, err := c.w.FS.SameFile(at, p)
		return err != nil || same
	})
}

// adjudByAgent says whether a write row names an agent: any text but the empty one, and any other JSON value that
// does not stand for nothing.
func adjudByAgent(r record.ArtifactRow) bool {
	raw := string(r.Fields["agent_id"])
	if raw == "" || raw == "null" || raw[0] == '"' {
		return r.AgentID() != ""
	}
	return adjudNamesAgent(raw)
}

// recordSubjects writes the subject record of a pass, and says whether it was there already.
func (c *adjudCase) recordSubjects(nonce string) (path string, there, attested bool, err error) {
	if c.gate == "implementation" {
		return "", false, false, errors.New("SUBJECTS-IMPLEMENTATION: an implementation gate's subject moves with every repair, and nothing of it is carried")
	}
	if !adjudNonceOf(c.schema, nonce, c.gate) {
		return "", false, false, checksErrorf("SUBJECTS-NONCE: %q is not a nonce of %s", nonce, c.gate)
	}
	run, err := record.AdjudRunRead(c.state, nonce)
	if err != nil {
		return "", false, false, checksErrorf("SUBJECTS-NO-ARMS: the pass has no run record that can be read: %w", err)
	}
	if run.GateType != c.gate {
		return "", false, false, checksErrorf("SUBJECTS-NO-ARMS: the run record of %s is of the gate type %q", nonce, run.GateType)
	}
	path = record.AdjudSubjectsPath(c.state, nonce)
	if there, err = record.AdjudThere(c.state, path); err != nil {
		return path, false, false, err
	}
	if !there {
		data, err := c.subject(run.Sprint, true).record(c.declared())
		if err != nil {
			return path, false, false, err
		}
		if err := c.state.FS.Mkdir(record.AdjudDir(c.state), 0o755); err != nil {
			return path, false, false, err
		}
		if err := c.writeOnce(adjudSealSubjects, path, data); errors.Is(err, record.ErrAdjudExists) {
			there = true // another run of this form wrote it meanwhile
		} else if err != nil {
			return path, false, false, err
		}
	}
	attested, _, err = c.attested(adjudSealSubjects, path)
	return path, there, attested, err
}

// mergeSubjects writes the subject record the merge leaves; one that is there stands.
func (c *adjudCase) mergeSubjects(nonce string) error {
	declared := c.declared()
	if c.gate == "implementation" || len(declared) == 0 {
		return nil
	}
	run, err := record.AdjudRunRead(c.state, nonce)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	path := record.AdjudMergeSubjectsPath(c.state, nonce)
	if err == nil {
		var there bool
		if there, err = record.AdjudThere(c.state, path); err == nil && !there {
			var data []byte
			if data, err = c.subject(run.Sprint, false).record(declared); err == nil {
				err = c.writeOnce(adjudSealMerge, path, data)
			}
		}
	}
	if err != nil {
		return checksErrorf("MERGE-SUBJECTS-UNWRITTEN: %s cannot be written, so no verdict is: %w", path, err)
	}
	return nil
}

// adjudNamedRepaired is the checks `gate arms --repaired` named for the pass; a repair they were named for is judged
// at this pass, so none of them is carried. A value that is no list of checks is an error, never no check.
func adjudNamedRepaired(run record.AdjudRun) ([]string, error) {
	raw, held := run.Fields["repaired"]
	if !held {
		return nil, nil
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil || ids == nil || slices.Contains(ids, "") {
		return nil, checksErrorf("CARRY-REPAIRED-UNREADABLE: the run record of pass %s holds `repaired` as %s, which is no list of checks", run.Nonce, raw)
	}
	return ids, nil
}
