package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/record"
)

// first is how a SUPPRESSED entry read at the earliest gate that recorded a failure of the check let through under
// it; of two rows at one time, the earlier in the file. ok is false when no row holds the heading.
func (t suppressTimeline) first(catalog, check, heading string) (c record.GatelogCover, at string, ok bool) {
	for _, g := range t.Rows {
		if g.Check != check || g.Catalog != suppressCatalog(catalog) || g.At == "" || ok && g.At >= at {
			continue
		}
		for _, had := range g.Covers {
			if had.Heading == heading {
				c, at, ok = had, g.At, true
				break
			}
		}
	}
	return c, at, ok
}

// edited holds every SUPPRESSED entry for the check of a row that needs one to what the first gate recorded of
// it: neither its lifetime nor its authorization time may have grown. An archived entry is held only when it is the
// one the row's waiver names. The waiver may not have become an OVERRIDDEN entry either, which has no lifetime. A row
// from before gates recorded the entry holds nothing to compare.
func (j *suppressJudge) edited(g suppressGate) {
	waiver, waived := suppressRow{}, false
	if g.Verdict == suppressWaived {
		waiver, waived = j.lookup(g.Waiver)
	}
	for _, r := range j.Table {
		isWaiver := waived && waiver.Archived == r.Archived && waiver.Key == r.Key
		overrides := isWaiver && r.Status == suppressOverridden
		if r.Inline || r.Archived && !isWaiver || !overrides && (r.Status != suppressStatus || r.Check != g.Check) {
			continue
		}
		had, at, ok := j.Timeline.first(g.Catalog, g.Check, r.Key)
		if !ok {
			continue
		}
		var grown []string
		if overrides {
			grown = append(grown, fmt.Sprintf("its status was %s (%s gates, authorized %s) and reads %s", suppressStatus, had.Expires, had.Authorized, suppressOverridden))
		}
		was, wasOK := suppressWindow(had.Expires)
		if now, ok := suppressWindow(r.Expires); ok && wasOK && now > was {
			grown = append(grown, fmt.Sprintf("its lifetime was %d gates and reads %d", was, now))
		}
		if r.Auth > had.Authorized && !suppressSameTurn(r.Auth, had.Authorized) {
			grown = append(grown, fmt.Sprintf("its authorization time was %s and reads %s", had.Authorized, r.Auth))
		}
		if grown == nil {
			continue
		}
		file := j.at.Escalations
		if r.Archived {
			file = j.at.Archive
		}
		j.gate(SuppressRuleEdited, g, "the suppression %q in %s was changed after the gate at %s let the failure through under it: %s. Write back what it was; more time is a new entry, under a heading of its own, on fresh operator authorization",
			r.Short, file, at, strings.Join(grown, ", and "))
	}
}
