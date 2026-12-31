package checks

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The rules a finding names.
const (
	SuppressRuleInline      = "suppression-inline"        // an inline entry carries a suppression
	SuppressRuleFields      = "suppression-fields"        // suppression fields under another status
	SuppressRuleShape       = "suppression-shape"         // no target, lifetime or authorization time
	SuppressRuleWindow      = "suppression-window"        // a lifetime outside 1..3 gates
	SuppressRuleFuture      = "suppression-future"        // authorized later than the clock
	SuppressRuleUnknown     = "suppression-unknown-check" // the target is no check of the catalog
	SuppressRuleExpired     = "suppression-expired"       // past its lifetime, and the check still fails
	SuppressRuleTerminal    = "terminal-failing-check"    // a closed entry names a check that still fails
	SuppressRuleRemoved     = "suppression-removed"       // a failure let through under an entry that is gone
	SuppressRuleUntimed     = "waived-untimed"            // a row that needs an entry records no gate time
	SuppressRuleNoWaiver    = "waiver-missing"            // a waived failure names no entry
	SuppressRuleUnresolved  = "waiver-unresolved"         // it names an entry no file holds
	SuppressRuleTarget      = "waiver-target"             // the entry it names suppresses something else
	SuppressRuleWaiverState = "waiver-status"             // the entry it names waives nothing
	SuppressRuleArchived    = "waiver-archived"           // it names an archived suppression not in force
	SuppressRuleEdited      = "suppression-edited"        // it was given more life after a gate let a failure through
)

// suppressCounts is what one run was computed over.
type suppressCounts struct {
	Entries, Suppressed, Terminal, Malformed, Waived, Adopted, Gates, Catalog, Superseded int
}

// pairs is the counts by name, in the order they are printed.
func (n suppressCounts) pairs() [][2]string {
	s := strconv.Itoa
	return [][2]string{
		{"entries_scanned", s(n.Entries)}, {"suppressed", s(n.Suppressed)},
		{"terminal_naming_check", s(n.Terminal)}, {"malformed_attempt", s(n.Malformed)},
		{"waived_rows", s(n.Waived)}, {"adopted_fail_rows", s(n.Adopted)},
		{"gates_recorded", s(n.Gates)}, {"catalog", s(n.Catalog)}, {"superseded", s(n.Superseded)},
	}
}

func (n suppressCounts) values() map[string]string {
	out := map[string]string{}
	for _, p := range n.pairs() {
		out[p[0]] = p[1]
	}
	return out
}

func (n suppressCounts) line() string {
	var out []string
	for _, p := range n.pairs() {
		out = append(out, p[0]+"="+p[1])
	}
	return strings.Join(out, " ")
}

// suppressPlaces is the files one judgement speaks of, as its caller named them.
type suppressPlaces struct{ Escalations, Archive, Metrics, Map string }

// suppressReport is one judgement: what is wrong, what was let pass and says so, and the counts.
type suppressReport struct {
	Counts   suppressCounts
	Findings []base.Finding
	Notes    []string        // each opens with WARN or NOTE
	Aside    []SuppressAside // the expired suppressions that were set aside
}

type suppressJudge struct {
	suppressCase
	at      suppressPlaces
	rep     suppressReport
	targets map[[2]string]bool // every catalog and check a SUPPRESSED entry of the escalation file names
	expired []suppressExpired
}

func (j *suppressJudge) note(format string, a ...any) {
	j.rep.Notes = append(j.rep.Notes, fmt.Sprintf(format, a...))
}

// entry reports an entry of the escalation file.
func (j *suppressJudge) entry(rule string, r suppressRow, format string, a ...any) {
	j.rep.Findings = append(j.rep.Findings, base.Finding{Rule: rule, Path: j.at.Escalations, Line: r.Line,
		Text: fmt.Sprintf("entry %q: %s", r.Short, fmt.Sprintf(format, a...))})
}

// gate reports a row of the gate metrics.
func (j *suppressJudge) gate(rule string, g suppressGate, format string, a ...any) {
	story := ""
	if g.Story != "" {
		story = " for story " + base.ShownName(g.Story)
	}
	j.rep.Findings = append(j.rep.Findings, base.Finding{Rule: rule, Path: j.at.Metrics,
		Text: fmt.Sprintf("check %q [%s], recorded %s at %s%s: %s", g.Check, g.Catalog, g.Verdict, g.At, story, fmt.Sprintf(format, a...))})
}

// owing is the newest row of every check and each row that holds a story, where that row needs an entry behind
// it: a waived failure, or a failure let through under a suppression.
func (t suppressTimeline) owing() []suppressGate {
	seen := map[[2]string]bool{}
	var keys [][2]string
	for _, g := range t.Rows {
		k := [2]string{g.Catalog, g.Check}
		if g.Check != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return cmp.Or(strings.Compare(a[0], b[0]), strings.Compare(a[1], b[1])) })
	var out []suppressGate
	for _, k := range keys {
		for _, g := range t.judged(k[0], k[1]) {
			if g.Verdict == suppressWaived || g.Adopted {
				out = append(out, g)
			}
		}
	}
	return out
}

// lookup is the entry a waiver id names: the first whose key is the id, the escalation file before the archive.
func (c suppressCase) lookup(id string) (suppressRow, bool) {
	if suppressJoinable(id) {
		for _, r := range c.Table {
			if r.Key == id {
				return r, true
			}
		}
	}
	return suppressRow{}, false
}

// suppressSameTurn says whether two authorization times are one operator turn. A time written to the minute, cut or
// rounded, is less than a minute from its turn, so it is one with a time to the second less than a minute away, and
// with another time to the minute that is the same or the next one.
func suppressSameTurn(a, b string) bool {
	const minute, second = "2006-01-02T15:04", "2006-01-02T15:04:05"
	if len(a) > len(b) {
		a, b = b, a
	}
	if a == b {
		return true
	}
	short, err := time.Parse(minute, a)
	if err != nil {
		return false
	}
	if other, err := time.Parse(minute, b); err == nil {
		return other.Sub(short).Abs() <= time.Minute
	}
	long, err := time.Parse(second, b)
	return err == nil && long.Sub(short).Abs() < time.Minute
}

func (r suppressRow) covers(catalog, check string) bool {
	return r.Status == suppressStatus && r.Check == check && suppressCatalog(r.Catalog) == suppressCatalog(catalog)
}

// superseder is a fresh authorization that stands an old entry down: another SUPPRESSED entry of the escalation
// file for the same check of the same catalog, in force, authorized at another time. An archived entry
// authorizes nothing new, and an entry citing the same operator turn is no fresh authorization. Two headings of
// which one ends in a wide blank are not told apart, so neither stands the other down.
func (c suppressCase) superseder(catalog, check string, old suppressRow) (suppressRow, bool) {
	for _, r := range c.Table {
		if r.Archived || suppressWideEnd(r.Key) || suppressWideEnd(old.Key) || !r.covers(catalog, check) || r.Key == old.Key || suppressSameTurn(r.Auth, old.Auth) {
			continue
		}
		if _, ok := c.inForce(r); ok {
			return r, true
		}
	}
	return suppressRow{}, false
}

// suppressJudgeAll judges every entry of the escalation file, then every gate row that needs an entry.
func suppressJudgeAll(c suppressCase, at suppressPlaces) suppressReport {
	j := &suppressJudge{suppressCase: c, at: at, targets: map[[2]string]bool{}}
	j.rep.Counts.Gates, j.rep.Counts.Catalog = c.Timeline.Gates, len(c.Catalog)
	for _, r := range c.Table {
		if r.Archived {
			continue
		}
		j.rep.Counts.Entries++
		if r.Inline && len(r.Malformed) > 0 {
			j.rep.Counts.Malformed++
			j.entry(SuppressRuleInline, r, "its span carries %s; a suppression is a headed entry, and an inline one is joined to nothing. Move it to an entry of its own",
				strings.Join(r.Malformed, " "))
			continue
		}
		if r.Status != suppressStatus && (r.Check != "" || r.Expires != "") {
			j.rep.Counts.Malformed++
			j.entry(SuppressRuleFields, r, "it carries suppression fields (target %q, lifetime %q) and its status reads %q, so they are never examined. Set the status to %s, or remove the fields",
				r.Check, r.Expires, r.Status, suppressStatus)
		}
		switch r.Status {
		case suppressStatus:
			j.suppressed(r)
		case suppressResolved, suppressOverridden:
			j.terminal(r)
		}
	}
	j.wayOuts()
	for _, g := range c.Timeline.owing() {
		j.owed(g)
	}
	return j.rep
}

// suppressed judges one SUPPRESSED entry: its shape, its target, its lifetime against the newest verdict.
func (j *suppressJudge) suppressed(r suppressRow) {
	j.rep.Counts.Suppressed++
	j.targets[[2]string{suppressCatalog(r.Catalog), r.Check}] = true
	var missing []string
	for _, f := range [][2]string{{r.Check, "a target"}, {r.Expires, "a lifetime"}, {r.Auth, "an operator authorization with its time"}} {
		if f[0] == "" {
			missing = append(missing, f[1])
		}
	}
	if missing != nil {
		j.entry(SuppressRuleShape, r, "a suppression without %s", strings.Join(missing, ", "))
		return
	}
	allowed, ok := suppressWindow(r.Expires)
	switch {
	case !ok:
		j.entry(SuppressRuleWindow, r, "it lasts %s gates; %d to %d are permitted", r.Expires, suppressMinGates, suppressMaxGates)
		return
	case r.Auth > j.Limit:
		j.entry(SuppressRuleFuture, r, "it is authorized at %s, later than the clock: its lifetime would never run out. Write the time of the operator turn", r.Auth)
		return
	case !j.Catalog[r.Check]:
		j.entry(SuppressRuleUnknown, r, "it suppresses %q, which is no check in %s", r.Check, j.at.Map)
		return
	case j.Timeline.Gates == 0:
		j.note("NOTE entry %q: no gate is recorded, so its lifetime was not counted; its shape was checked", r.Short)
		return
	}
	elapsed := j.Timeline.since(r.Auth, r.Catalog, r.Check)
	// A row waived by another entry is that entry's failure, judged with the gate rows.
	var red []suppressGate
	for _, g := range j.Timeline.judged(r.Catalog, r.Check) {
		if g.Verdict == suppressFail || g.Verdict == suppressWaived && g.Waiver == r.Key {
			red = append(red, g)
		}
	}
	if elapsed <= allowed || red == nil {
		return
	}
	// The row the finding speaks of: the newest of the failing ones.
	last := red[0]
	for _, g := range red[1:] {
		if g.At >= last.At {
			last = g
		}
	}
	if s, ok := j.superseder(r.Catalog, r.Check, r); ok {
		j.rep.Counts.Superseded++
		j.note("WARN superseded: check %q [%s]: the expired entry %q (%d gates, %s allowed; %s at %s) is stood down by the entry in force %q",
			r.Check, suppressCatalog(r.Catalog), r.Short, elapsed, r.Expires, last.Verdict, last.At, s.Short)
		return
	}
	// Kept before the two returns below: a printed command names a check that is set aside or passed over too.
	j.expired = append(j.expired, suppressExpired{finding: -1, check: r.Check, core: suppressCatalog(r.Catalog) == suppressCore, red: red})
	if suppressCatalog(r.Catalog) == suppressCore && slices.Contains(j.Repaired, r.Check) {
		for _, g := range red {
			a := SuppressAside{Check: r.Check, At: g.At, Gate: g.Gate, Story: g.Story}
			if g.Story != "" {
				a.Sprint = g.Sprint
			}
			j.rep.Aside = append(j.rep.Aside, a)
		}
		return
	}
	if j.Own.others(red) {
		j.note("NOTE check %q [%s]: the expired entry %q stands over %s, which this gate does not judge", r.Check, suppressCatalog(r.Catalog), r.Short, suppressStories(red))
		return
	}
	j.expired[len(j.expired)-1].finding = len(j.rep.Findings)
	if held := suppressStories(red); held != "" {
		j.entry(SuppressRuleExpired, r, "the suppression of check %q, authorized %s for %s gates, is past its lifetime (%d gates) and the check still fails for %s, recorded in %s. Obtain fresh operator authorization as a new entry, or fix the failure",
			r.Check, r.Auth, r.Expires, elapsed, held, j.at.Metrics)
		return
	}
	j.entry(SuppressRuleExpired, r, "the suppression of check %q, authorized %s for %s gates, is past its lifetime (%d gates) and the check still fails: %s at %s, the previous gate's record in %s. Obtain fresh operator authorization as a new entry, or fix the failure",
		r.Check, r.Auth, r.Expires, elapsed, last.Verdict, last.At, j.at.Metrics)
}

// terminal judges a closed entry: it may not name a check whose newest verdict is still a failure.
func (j *suppressJudge) terminal(r suppressRow) {
	var hit []string
	for _, id := range r.Named {
		if j.Catalog[id] && j.redBehind(r, id) {
			hit = append(hit, id)
		}
	}
	if hit == nil {
		return
	}
	j.rep.Counts.Terminal++
	var held []string
	for _, id := range hit {
		if _, holds := j.Timeline.state(suppressCore, id); len(holds) > 0 {
			held = append(held, "check "+id+" is held for "+suppressStories(holds))
		}
	}
	also := ""
	if held != nil {
		also = " (" + strings.Join(held, "; ") + ")"
	}
	j.entry(SuppressRuleTerminal, r, "a %s entry names check %s, recorded failing%s. It closes a question, not a check: use a suppression with a target, a lifetime and an operator authorization, or fix the failure",
		r.Status, strings.Join(hit, ", "), also)
}

// redBehind says whether a check of the catalog is failing with nothing but this closed entry before it.
func (j *suppressJudge) redBehind(r suppressRow, id string) bool {
	return slices.ContainsFunc(j.Timeline.judged(suppressCore, id), func(g suppressGate) bool { return j.redRow(r, id, g) })
}

// redRow is redBehind for one row.
func (j *suppressJudge) redRow(r suppressRow, id string, last suppressGate) bool {
	if last.Verdict != suppressWaived {
		return last.Verdict == suppressFail
	}
	if suppressJoinable(last.Waiver) && last.Waiver == r.Key {
		return false // this entry is the waiver
	}
	if r.Status != suppressOverridden {
		return true
	}
	w, ok := j.lookup(last.Waiver)
	if !ok {
		return true
	}
	if w.Status == suppressOverridden {
		return false
	}
	if !w.covers(suppressCore, id) {
		return true
	}
	if _, ok := j.inForce(w); ok {
		return false
	}
	s, ok := j.superseder(suppressCore, id, w)
	if ok {
		j.rep.Counts.Superseded++
		j.note("WARN superseded: check %q [%s]: the %s entry %q names it, waived at %s under the expired %q; stood down by the entry in force %q",
			id, suppressCore, r.Status, r.Short, last.At, suppressCut(last.Waiver), s.Short)
	}
	return !ok
}

// owed judges one gate row that needs an entry behind it.
func (j *suppressJudge) owed(g suppressGate) {
	if g.Adopted {
		j.rep.Counts.Adopted++
	} else {
		j.rep.Counts.Waived++
	}
	switch {
	case g.At == "":
		j.gate(SuppressRuleUntimed, g, "the row carries no gate time, so nothing can be counted from it")
	case g.Adopted:
		j.removed(g)
		j.edited(g)
	case g.Waiver == "":
		j.gate(SuppressRuleNoWaiver, g, "it names no waiver, so no operator authority can be joined to it")
	default:
		j.waived(g)
		j.edited(g)
	}
}

// removed judges a plain failure a gate let through under a suppression: the escalation file must still hold
// a SUPPRESSED entry for it, which is judged as an entry.
func (j *suppressJudge) removed(g suppressGate) {
	if j.targets[[2]string{g.Catalog, g.Check}] {
		return
	}
	if !j.Catalog[g.Check] {
		j.note("NOTE check %q [%s], recorded %s at %s under a suppression that is gone, is no longer in %s; not judged",
			g.Check, g.Catalog, g.Verdict, g.At, j.at.Map)
		return
	}
	held := ""
	for _, r := range j.Table {
		if r.Archived && r.covers(g.Catalog, g.Check) {
			held = fmt.Sprintf(" The archive %s holds its entry %q: the lead moves it back.", j.at.Archive, r.Short)
		}
	}
	j.gate(SuppressRuleRemoved, g, "it was let through under a suppression that is gone: no %s entry in %s names it.%s Restore the entry while it is within its lifetime; past it, a new entry on fresh operator authorization is owed until a gate records the check not failing",
		suppressStatus, j.at.Escalations, held)
}

// waived judges a waived failure: the entry it names must be there, and must be one that waives this check.
func (j *suppressJudge) waived(g suppressGate) {
	id := suppressCut(g.Waiver)
	w, ok := j.lookup(g.Waiver)
	if !ok {
		j.gate(SuppressRuleUnresolved, g, "its waiver %q names no entry in %s; one that resolves to nothing waives nothing", id, j.at.Escalations)
		return
	}
	if w.Archived {
		j.note("NOTE check %q [%s], recorded %s at %s: its waiver %q is archived in %s", g.Check, g.Catalog, g.Verdict, g.At, id, j.at.Archive)
		if w.Status != suppressStatus {
			return // the row is the previous gate's, from before a closed entry was moved
		}
	}
	switch {
	case w.Status == suppressOverridden:
	case w.Status != suppressStatus:
		j.gate(SuppressRuleWaiverState, g, "its waiver %q has the status %q; only %s or %s waives a failure", id, w.Status, suppressOverridden, suppressStatus)
	case !w.covers(g.Catalog, g.Check):
		j.gate(SuppressRuleTarget, g, "its waiver %q suppresses check %q [%s] and nothing else", id, w.Check, suppressCatalog(w.Catalog))
	case w.Archived:
		if s, ok := j.superseder(g.Catalog, g.Check, w); ok {
			j.rep.Counts.Superseded++
			j.note("WARN superseded: check %q [%s]: the archived waiver %q (%s at %s) is stood down by the entry in force %q",
				g.Check, g.Catalog, id, g.Verdict, g.At, s.Short)
			return
		}
		if _, ok := j.inForce(w); !ok {
			j.gate(SuppressRuleArchived, g, "its waiver %q is an archived suppression that is not in force (lifetime %q, authorized %q). Moving it to the archive does not renew it: obtain fresh operator authorization as a new entry, or fix the failure",
				id, w.Expires, w.Auth)
		}
	}
}
