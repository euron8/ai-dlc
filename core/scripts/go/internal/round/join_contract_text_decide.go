package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

// joinContractReport is what a scan's rows say, in words. Refusals carry no leading `REFUSED: `; every other
// line is whole. The report is built whether or not anything is refused.
type joinContractReport struct {
	Refusals   []string
	Escalated  []string // ESCALATED: lines, one per open escalation that is counted
	Closed     []string // ESCALATED-CLOSED: lines
	Superseded []string // ESCALATED-SUPERSEDED: lines
	Settled    []string // Closed and Superseded together, in the order of their entries: the order printed
	Chains     []string // CHAIN: and CHAIN-OPEN: lines
	Gaps       []string // GAPFILL: lines
	EscN, EscX int      // the open escalations counted; the closed ones
	Entries    int
	Rulings    []joinRulingCite // still to be resolved
}

// joinContractTell turns rows into the report. where is the text a gap fill's line ends with, for the cite of
// its edit ("" for none).
func joinContractTell(c joinContractRows, recordMode bool, where func(cite string) string) joinContractReport {
	r := joinContractReport{Entries: c.Entries}
	refuse := func(format string, a ...any) { r.Refusals = append(r.Refusals, fmt.Sprintf(format, a...)) }
	for _, w := range c.Rows {
		name := w.Part + " " + w.Entry
		switch w.Kind {
		case joinContractOpen:
			if w.Sup {
				r.Superseded = append(r.Superseded, "ESCALATED-SUPERSEDED: "+name)
				r.Settled = append(r.Settled, "ESCALATED-SUPERSEDED: "+name)
				continue
			}
			r.EscN++
			r.Escalated = append(r.Escalated, "ESCALATED: "+name)
		case joinContractClosed:
			r.EscX++
			r.Closed = append(r.Closed, "ESCALATED-CLOSED: "+name)
			r.Settled = append(r.Settled, "ESCALATED-CLOSED: "+name)
		case joinContractChain:
			r.Chains = append(r.Chains, "CHAIN: "+w.Entry+" supersedes "+w.Value)
		case joinContractChOpen:
			r.Chains = append(r.Chains, "CHAIN-OPEN: closes: named "+w.Entry+" and left "+w.Value+" open; one closes: line per chain member (team-roles/remediator.md)")
		case joinContractDangling:
			refuse("%s: the %s entry's 'supersedes: %s' names no earlier escalation in this record; copy it from the tail of that escalation's ESCALATED: line, which must precede it", w.File, w.Entry, w.Value)
		case joinContractAside:
			refuse("%s:%d: the %s entry is dispositioned repaired while its claim sets part of the fix aside as outside the shard or not required, and names no hand-off; a fix that lies outside your files is a second entry, disposition escalated, carrying the same source: token", w.File, w.Line, w.Entry)
		case joinContractNoDisp:
			refuse("%s: the %s entry carries an 'edit:' line and no 'disposition:' line, so no check reads it; every entry that edits is dispositioned (team-roles/remediator.md), and a renamed key ('outcome:', 'status:') is not the field", w.File, w.Entry)
		case joinContractBadDisp:
			refuse("%s: the %s entry is dispositioned '%s', which is none of repaired|escalated|skipped|not-reproduced|operator-ruling; any other value is read by no check", w.File, w.Entry, w.Value)
		case joinContractRuling:
			r.Rulings = append(r.Rulings, joinRulingCite{File: w.File, Part: w.Part, Entry: w.Entry, Cite: w.Value, ID: w.ID, Other: w.Other, Record: recordMode})
		case joinContractGapFill:
			r.Gaps = append(r.Gaps, "GAPFILL: "+base.ShownName(w.File)+" "+base.ShownName(w.Entry)+" -- repaired while its claim calls the fix a gap fill or offers it for veto; a rule the decision's own words do not state is the operator's, so this entry should be escalated with options and the artifact keep the decision's words (team-roles/remediator.md, \"Applying such a decision\")"+where(w.Value))
		}
	}
	return r
}
