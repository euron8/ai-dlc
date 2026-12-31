package checks

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// partAuthors is, for each part, the id of the gate adjudicator its seal says wrote it last; "" for a part of a
// gate that began before the tree had a recorder. A part whose bytes changed since its last recorded write, one
// written past the recorder, and one another agent or the session wrote are errors.
func (c *adjudCase) partAuthors(nonce string, parts []string) ([]string, error) {
	sealed, err := seal.Check(c.state, c.stateDir(), parts)
	if err != nil {
		return nil, checksErrorf("the seals of the parts cannot be read: %w", err)
	}
	first, live, err := seal.FirstToolTime(c.state, c.stateDir())
	if err != nil {
		return nil, checksErrorf("the seals of the parts cannot be read: %w", err)
	}
	if _, err := adjudLedgerText(c.state, record.ArtifactLedgerPath(c.state)); err != nil {
		return nil, err
	}
	spawns, _, ledger, err := c.spawns()
	if err != nil {
		return nil, err
	}
	began, _ := adjudNonceTime(nonce)
	out := make([]string, len(parts))
	for i, f := range sealed {
		no := func(format string, a ...any) error {
			return checksErrorf("%s %s; start the adjudicator again for that slice, which writes the part with Write", parts[i], fmt.Sprintf(format, a...))
		}
		if f.Status == seal.StatusMismatch {
			return nil, checksErrorf("%s: %s", parts[i], f.Text)
		}
		if !f.HasRow {
			if t, ok := adjudRowTimeExact(first); live && (!ok || t < began) {
				return nil, no("has no seal row, and this tree's recorder ran before the gate began (%s), so it was not written with Write", first)
			}
			continue
		}
		id := f.Row.AgentID
		if id == "" {
			return nil, no("was last written by %s, with no agent id: a part is an adjudicator's own write", f.Row.Actor)
		}
		if f.Row.TranscriptPath == "" {
			return nil, no("was last written by agent %s, whose seal row names no transcript", id)
		}
		meta, err := record.TranscriptSubagentMeta(c.state, f.Row.TranscriptPath, id)
		if err != nil {
			return nil, no("was last written by agent %s, whose dispatch cannot be read (%v)", id, err)
		}
		if meta.ToolUseID == "" {
			return nil, no("was last written by agent %s, whose meta file names no dispatch", id)
		}
		dispatched := false
		if n := adjudNamedUnread(ledger, spawns, meta.ToolUseID); n > 0 {
			return nil, no("was last written by agent %s, and line %d of the spawn ledger names its dispatch %s and cannot be read", id, n, meta.ToolUseID)
		}
		for _, s := range spawns {
			if s.ToolUseID != meta.ToolUseID {
				continue
			}
			if s.Role != adjudAdjudicatorRole {
				return nil, no("was last written by agent %s, started as %q and not as %s", id, s.Role, adjudAdjudicatorRole)
			}
			dispatched = true
		}
		if !dispatched {
			return nil, no("was last written by agent %s, whose dispatch %s is not in the spawn ledger", id, meta.ToolUseID)
		}
		out[i] = id
	}
	return out, nil
}

// mergeParts puts the parts together as one verdict, in memory, and judges it. An error is a refusal, and nothing
// was written.
func (c *adjudCase) mergeParts(nonce string, paths []string) (record.AdjudVerdict, error) {
	none := record.AdjudVerdict{}
	plan, _, err := c.plan(nonce)
	if err != nil {
		return none, err
	}
	left, err := c.planLeaves(plan)
	if err != nil {
		return none, err
	}
	for _, p := range paths {
		if n, ok := record.AdjudPartNameOf(p); !ok || n.Nonce != nonce {
			return none, checksErrorf("the part %s is not named %s.part-<i>of<N>.jsonl", p, nonce)
		}
	}
	if !record.AdjudPartsWhole(nonce, paths) {
		return none, checksErrorf("the parts given are not each of 1 to N, once, of one N")
	}
	paths = slices.Clone(paths)
	slices.SortFunc(paths, func(a, b string) int {
		x, _ := record.AdjudPartNameOf(a)
		y, _ := record.AdjudPartNameOf(b)
		return x.Index - y.Index
	})
	authors, err := c.partAuthors(nonce, paths)
	if err != nil {
		return none, err
	}

	v := record.AdjudVerdict{SchemaID: record.AdjudTextValue(c.schema.Marker), GateType: record.AdjudTextValue(c.gate),
		GateNonce: record.AdjudTextValue(nonce), GeneratedAt: record.AdjudTextValue(c.w.Now().UTC().Format(time.RFC3339)[:19] + "Z")}
	rows := map[string]record.AdjudVerdictRow{}
	var agents, got []string
	for i, path := range paths {
		part, err := record.AdjudPartRead(c.w, path)
		if err != nil {
			return none, err
		}
		for _, r := range part.Rows {
			at := fmt.Sprintf("%s:%d", path, r.Line)
			if why := adjudPartWrong(r, c.schema, nonce, authors[i] != ""); why != "" {
				return none, checksErrorf("%s %s", at, why)
			}
			if !v.GateSeriesID.Has() {
				v.GateSeriesID, v.Catalog = r.GateSeriesID, r.Catalog
			}
			if !v.GateSeriesID.Is(r.GateSeriesID.Text) || !v.Catalog.Is(r.Catalog.Text) {
				return none, checksErrorf("%s is of the series %q and the catalog %q, and an earlier line of %q and %q: the parts are not one pass",
					at, r.GateSeriesID.Text, r.Catalog.Text, v.GateSeriesID.Text, v.Catalog.Text)
			}
			agent := r.AdjudicatorAgentID.Text
			if authors[i] != "" {
				if seal.AgentID(strings.TrimSuffix(agent, "\n")) && agent != authors[i] { // an id with a line end is one still
					return none, checksErrorf("%s names the adjudicator %s, and the part's seal says %s wrote it", at, agent, authors[i])
				}
				agent = authors[i]
			}
			if !slices.Contains(agents, agent) {
				agents = append(agents, agent)
			}
			id := r.CheckID.Text
			if _, twice := rows[id]; twice {
				return none, checksErrorf("%s: check %s is judged twice", at, id)
			}
			rows[id] = record.AdjudVerdictRow{IsObject: true, CheckID: r.CheckID, Verdict: r.Verdict, WaiverID: r.WaiverID, Evidence: r.Evidence}
			got = append(got, id)
		}
	}
	if missing, extra := adjudDiffer(c.expected, got); len(plan) > 0 && len(missing)+len(extra) == 0 {
		plan, left = nil, c.expected // every check was judged, so the plan is not acted on
	}
	if len(paths) > len(left) {
		return none, checksErrorf("%d parts for %d checks to judge at %s", len(paths), len(left), c.gate)
	}
	if missing, extra := adjudDiffer(left, got); len(missing)+len(extra) > 0 {
		return none, checksErrorf("the parts do not hold the checks to judge at %s: missing %v, unexpected %v", c.gate, missing, extra)
	}
	if err := c.addCarried(&v, plan, rows); err != nil {
		return none, err
	}
	v.AdjudicatorAgentID = record.AdjudTextValue(strings.Join(agents, ", "))
	for _, id := range c.expected {
		v.Verdicts = append(v.Verdicts, rows[id])
	}

	v, err = record.AdjudVerdictParse(record.AdjudVerdictEncode(v)) // judged as it will be read
	if err != nil {
		return none, err
	}
	v.Stem = nonce
	bad := adjudEnvelope(v, c.schema, c.gate)
	if bad == nil {
		_, bad = adjudCoverage(v, c.expected)
	}
	if bad == nil {
		if bad, err = c.carriedWrong(v); err != nil {
			return none, err
		}
	}
	if bad != nil {
		return none, checksErrorf("the merged verdict would not stand: %s", bad.Text)
	}
	return v, nil
}

// addCarried adds the rows a plan carries.
func (c *adjudCase) addCarried(v *record.AdjudVerdict, plan record.AdjudCarry, rows map[string]record.AdjudVerdictRow) error {
	if len(plan) == 0 {
		return nil
	}
	v.Carried = record.AdjudCarried{Kind: record.AdjudObject, Origins: map[string]record.AdjudValue{}}
	origins := map[string]adjudOrigin{}
	for _, p := range plan {
		o, ok := origins[p.Origin]
		if !ok {
			var err error
			if o, err = c.origin(p.Origin); err != nil {
				return err
			}
			origins[p.Origin] = o
		}
		r, why := o.row(p.Check)
		switch {
		case why != "":
		case !r.GateSeriesID.Is(v.GateSeriesID.Text):
			why = "CARRY-SERIES-MOVED"
		case !r.Catalog.Is(v.Catalog.Text):
			why = "CARRY-CATALOG-MOVED"
		}
		if why != "" {
			return checksErrorf("%s: check %s cannot be carried from %s", why, p.Check, p.Origin)
		}
		rows[p.Check] = record.AdjudVerdictRow{IsObject: true, CheckID: r.CheckID, Verdict: r.Verdict,
			Evidence: record.AdjudTextValue(adjudCarryEvidence(p.Origin) + r.Evidence.Text)}
		v.Carried.Checks = append(v.Carried.Checks, p.Check)
		v.Carried.Origins[p.Check] = record.AdjudTextValue(p.Origin)
	}
	record.AdjudSortIDs(v.Carried.Checks)
	return nil
}
