package extract

import (
	"math"
	"slices"
	"sort"

	"ai-dlc/internal/record"
)

// stepRow is one row of the pipeline's own record of step changes. To is "" when the record could not say.
type stepRow struct {
	T        int64
	Sprint   int
	From, To string
}

// move is where the pipeline stands from T on.
type move struct {
	T      int64
	Step   string // "" when nothing has said yet
	Gate   string // the step whose gate is open, "" when none is
	Source string
}

// gateRun is one gate, from its opening to its end.
type gateRun struct {
	Gate, Nonce, Step string
	Open, End         int64
	How               string // "closed", "given up", "replaced", "left open"
	Source            string
	Minted            int64 // when its nonce says it was minted; 0 when it does not say
	Unseen            bool  // no opening was found: how long it was open is not known
	ByMetrics         bool  // only the gate metrics tell that it closed
}

// timeline is the position of the pipeline through time. There is one pipeline in a project, so the facts of every
// session make one line, and a session that resumes stands where the last one left.
type timeline struct {
	moves    []move
	gates    []gateRun
	steps    []stepRow // every step change, whatever it was read from
	recorded int64     // the first row of the step record; math.MaxInt64 when there is none
	unsaid   int       // step changes in calls that the record, already begun, does not hold
}

// stepRowsOf is the project's own record as rows here, by time; unread counts those with no time.
func stepRowsOf(changes []record.StepChange) (rows []stepRow, unread int) {
	named := func(v string) string {
		if v == record.StepChangeNone {
			return ""
		}
		return stepName(v)
	}
	for _, c := range changes {
		t, ok := stamp(c.Time)
		if !ok {
			unread++
			continue
		}
		rows = append(rows, stepRow{T: t, Sprint: sprintNumber(c.Sprint), From: named(c.From), To: named(c.To)})
	}
	inOrder(rows)
	return rows, unread
}

// gaps counts the rows that do not begin where the row before ended, and those that do not say the new step. None is no
// proof that no row is missing: one lost with a change of the sprint alone, or a pair there and back, leaves no gap.
func gaps(rows []stepRow, sp sprint) (n int) {
	for i, r := range rows {
		if r.T > sp.From && r.T <= sp.To && (r.To == "" || i > 0 && r.From != rows[i-1].To) {
			n++
		}
	}
	return n
}

// inOrder sorts the rows of a step record by time; the functions below take them so.
func inOrder(rows []stepRow) {
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].T < rows[j].T })
}

// recordSlack is how far a row of the step record may stand from the end of the call that wrote it.
const recordSlack = 5 * 60 * 1000

func buildTimeline(facts []fact, rows []stepRow) *timeline {
	l := &timeline{recorded: math.MaxInt64}
	if len(rows) > 0 {
		l.recorded = rows[0].T
	}
	var all []fact
	for _, f := range facts {
		if f.Kind == factStep && f.Step != "" && f.T >= l.recorded {
			// The record moves the step once it has begun. It can lack a row: then the call that made the change stands.
			if recordHolds(rows, f) {
				continue
			}
			l.unsaid++
		}
		if f.Kind == factOpen {
			f.T = f.Began // the rows of a gate run before its nonce is minted
		}
		all = append(all, f)
	}
	for _, r := range rows {
		all = append(all, fact{T: r.T, Kind: factStep, Step: r.To, Sprint: r.Sprint, Source: "record"})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].T < all[j].T })

	var at move
	open := -1
	end := func(t int64, how string) {
		if open >= 0 {
			l.gates[open].End, l.gates[open].How = t, how
		}
		open, at.Gate = -1, ""
	}
	for _, f := range all {
		at.T, at.Source = f.T, f.Source
		switch f.Kind {
		case factStep:
			if f.Step == "" {
				continue
			}
			if f.Step != at.Step {
				l.steps = append(l.steps, stepRow{T: f.T, Sprint: f.Sprint, From: at.Step, To: f.Step})
				if open >= 0 && f.Step != l.gates[open].Step {
					end(f.T, "left open")
				}
			}
			at.Step = f.Step
		case factOpen:
			end(f.T, "replaced")
			g := gateRun{Gate: f.Gate, Nonce: f.Nonce, Step: f.Step, Open: f.T, Source: f.Source}
			if g.Step == "" {
				g.Step = at.Step
			}
			g.Minted, _ = nonceTime(f.Nonce)
			l.gates = append(l.gates, g)
			open, at.Gate = len(l.gates)-1, g.Step
			if at.Gate == "" {
				at.Gate = "unknown"
			}
		case factClose, factDropGate:
			how := "closed"
			if f.Kind == factDropGate {
				how = "given up"
			}
			if open >= 0 && (f.Nonce == "" || l.gates[open].Nonce == "" || f.Nonce == l.gates[open].Nonce) {
				if g := &l.gates[open]; g.Nonce == "" {
					g.Nonce = f.Nonce
					g.Minted, _ = nonceTime(f.Nonce)
				}
				l.gates[open].ByMetrics = f.Source == byMetrics
				end(f.T, how)
			} else if i := l.gateOf(f.Nonce); i >= 0 {
				l.gates[i].ByMetrics = f.Source == byMetrics
				l.gates[i].How = how // another gate had opened since: its time ended there
			} else if f.Kind == factClose {
				// Its opening was not seen: it is a gate all the same, and none of its time is known to be a gate's.
				g := gateRun{Gate: f.Gate, Nonce: f.Nonce, Step: f.Step, Open: f.T, End: f.T, How: how, Source: f.Source, Unseen: true, ByMetrics: f.Source == byMetrics}
				g.Minted, _ = nonceTime(f.Nonce)
				l.gates = append(l.gates, g)
			}
			if f.Kind == factClose && f.Step != "" && f.T < l.recorded { // the close writes the gate's own step
				if f.Step != at.Step {
					l.steps = append(l.steps, stepRow{T: f.T, From: at.Step, To: f.Step})
				}
				at.Step = f.Step
			}
		default:
			continue
		}
		l.moves = append(l.moves, at)
	}
	if open >= 0 {
		l.gates[open].How = "left open"
	}
	return l
}

// gateOf is the place of the gate with this nonce, -1 for none.
func (l *timeline) gateOf(nonce string) int {
	for i := len(l.gates) - 1; i >= 0 && nonce != ""; i-- {
		if l.gates[i].Nonce == nonce {
			return i
		}
	}
	return -1
}

func recordHolds(rows []stepRow, f fact) bool {
	step := "" // where the record stands when the call ends: a restated step writes no row
	for _, r := range rows {
		if r.To == f.Step && r.T >= f.Began-recordSlack && r.T <= f.T+recordSlack {
			return true
		}
		if r.T <= f.T {
			step = r.To
		}
	}
	return step == f.Step
}

// at is the position at a time, what happened in that millisecond included.
func (l *timeline) at(t int64) move {
	i := sort.Search(len(l.moves), func(i int) bool { return l.moves[i].T > t })
	if i == 0 {
		return move{}
	}
	return l.moves[i-1]
}

// sprint is one sprint's time: after From, up to and with To.
type sprint struct {
	N        int
	From, To int64
	Rule     string // what To was read from
}

// quiet is how long a lead's silence after the close of a sprint ends that sprint's time.
const quiet = 30 * 60 * 1000

// ledgerSpan is the first and last dispatch of a sprint in the spawn ledger.
type ledgerSpan struct{ First, Last int64 }

// edges finds where each asked sprint ends and the first begins. No git is asked: the close is read from the call that
// closed the sprint, then from the start of the next. A sprint without either is open and ends at end.
func edges(asked []int, facts []fact, rows []stepRow, ledger map[int]ledgerSpan, leads []*transcript, end int64) (out []sprint, wrong []string) {
	starts := startsOf(facts, rows, ledger)
	from, follows := int64(0), false // whether the sprint before was found, and ends where this one begins
	for i, n := range asked {
		if !follows || n != asked[i-1]+1 {
			follows = false
			before, rule := sprintEnd(n-1, facts, rows, ledger, leads, end)
			if rule == "open" || rule == "none" {
				span, ok := ledger[n]
				if !ok {
					wrong = append(wrong, "sprint "+itoa(n)+": no dispatch in the spawn ledger, and the sprint before it has no close: its start is not known")
					continue
				}
				before = leadStart(span.First, leads) - 1
			} else if i == 0 || asked[i-1] != n-1 { // this one begins there, and would hold what the one before did after it
				wrong = append(wrong, tooEarly(n-1, rule, starts, lastSign(n-1, facts, rows, ledger))...)
			}
			if before < from {
				wrong = append(wrong, "sprint "+itoa(n)+": the sprint before it is left out and ends at "+isoTime(before)+": this one is counted from "+isoTime(from)+" and may hold time of that one")
			}
			from = max(from, before)
		}
		to, rule := sprintEnd(n, facts, rows, ledger, leads, end)
		_, named := starts[n]
		if !named && !slices.ContainsFunc(facts, func(f fact) bool { return f.Kind == factEnd && f.Sprint == n }) {
			wrong = append(wrong, "sprint "+itoa(n)+": nothing in the ledger, the step record or the calls names it")
			follows = false
			continue
		}
		wrong = append(wrong, tooEarly(n, rule, starts, lastSign(n, facts, rows, ledger))...)
		if to <= from {
			wrong = append(wrong, "sprint "+itoa(n)+": it ends at "+isoTime(to)+", not after its start at "+isoTime(from))
			follows = false
			continue
		}
		out = append(out, sprint{N: n, From: from, To: to, Rule: rule})
		from, follows = to, true
	}
	return out, wrong
}

// startsOf is the first time that a start, the step record or the spawn ledger names each sprint.
func startsOf(facts []fact, rows []stepRow, ledger map[int]ledgerSpan) map[int]int64 {
	starts := map[int]int64{}
	take := func(n int, t int64) {
		if first, ok := starts[n]; !ok || t < first {
			starts[n] = t
		}
	}
	for _, f := range facts {
		if f.Kind == factStart {
			take(f.Sprint, f.Began)
		}
	}
	for _, r := range rows {
		take(r.Sprint, r.T)
	}
	for n, span := range ledger {
		take(n, span.First)
	}
	return starts
}

// lastSign is the last time that a dispatch, the step record, a start or a close names the sprint, 0 for never.
func lastSign(n int, facts []fact, rows []stepRow, ledger map[int]ledgerSpan) int64 {
	last := ledger[n].Last
	for _, f := range facts {
		if f.Sprint == n && (f.Kind == factStart || f.Kind == factEnd) {
			last = max(last, f.T)
		}
	}
	for _, r := range rows {
		if r.Sprint == n {
			last = max(last, r.T)
		}
	}
	return last
}

// tooEarly says which later sprints are named while sprint n still ran: a mistyped number, or work that overlaps. It is
// asked for every sprint whose end is used, an asked one or the one before.
func tooEarly(n int, rule string, starts map[int]int64, last int64) (wrong []string) {
	if t, begun := starts[n+1]; begun {
		if rule == ruleLate {
			wrong = append(wrong, "sprint "+itoa(n)+": its close was found after the next sprint had begun: its end is the next one's start")
		}
		if rule == ruleNext && t <= last {
			wrong = append(wrong, "sprint "+itoa(n+1)+" is named at "+isoTime(t)+", before the last sign of sprint "+itoa(n)+" at "+isoTime(last)+": what sprint "+itoa(n)+" did after that is not in its time")
		}
		return wrong
	}
	for later, t := range starts {
		if later > n && t <= last {
			wrong = append(wrong, "sprint "+itoa(later)+" is named at "+isoTime(t)+", before the last sign of sprint "+itoa(n)+" at "+isoTime(last)+": it does not end sprint "+itoa(n))
		}
	}
	slices.Sort(wrong)
	return wrong
}

func sprintEnd(n int, facts []fact, rows []stepRow, ledger map[int]ledgerSpan, leads []*transcript, end int64) (int64, string) {
	_, known := ledger[n]
	starts, last := startsOf(facts, rows, ledger), lastSign(n, facts, rows, ledger)
	next, begun := starts[n+1]
	if !begun { // no record names the next one: any later one that begins after this one's last sign ends it too
		for later, t := range starts {
			if later > n && t > last && (next == 0 || t < next) {
				next = t
			}
		}
	}
	// The newest close before the next sprint begins; one after it is a call for a sprint already past.
	var close fact
	late := false
	for _, f := range facts {
		if f.Kind != factEnd || f.Sprint != n {
			continue
		}
		if next != 0 && f.T >= next {
			late = true
		} else if f.T > close.T {
			close = f
		}
	}
	switch {
	case close.T > 0:
		to := closeQuiet(close, leads)
		if next != 0 {
			to = min(to, next-1)
		}
		return to, "close"
	case next > 0 && late:
		return next - 1, ruleLate
	case next > 0:
		start := leadStart(next, leads) - 1
		if start < last {
			start = next - 1
		}
		return start, ruleNext
	case known:
		return end, "open"
	}
	return 0, "none"
}

// ruleNext: the sprint has no close.
const ruleNext = "next sprint's start"

// ruleLate: the sprint's close was found after the next one had begun.
const ruleLate = "next sprint's start, before the close"

// closeQuiet is the last record of the lead that closed the sprint before it falls silent, and never later than the
// next lead's first record.
func closeQuiet(end fact, leads []*transcript) int64 {
	var active *transcript
	var next int64 = math.MaxInt64
	close := end.T
	for _, l := range leads {
		if l.Session == end.Session {
			active = l
		}
		if first := l.first(); first > close {
			next = min(next, first)
		}
	}
	if active == nil {
		return close
	}
	times := make([]int64, 0, len(active.Events))
	for _, e := range active.Events {
		times = append(times, e.T)
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	i := max(0, sort.Search(len(times), func(i int) bool { return times[i] > close })-1)
	for i+1 < len(times) && times[i+1]-times[i] <= quiet {
		i++
	}
	if next <= times[i] {
		return next - 1
	}
	return times[i]
}

// ordered puts the leads, or the agents, in the order they began. A forked session's file begins with the original's records: of two files
// with the same first record, the one that wrote on first after the last record they share is the original, and one that
// wrote no more is before both.
func ordered(leads []*transcript) []*transcript {
	holds := map[*transcript]map[string]bool{}
	for _, l := range leads {
		holds[l] = map[string]bool{}
		for _, e := range l.Events {
			holds[l][e.UUID] = true
		}
	}
	on := func(a, b *transcript) int64 { // when a wrote its first record that b lacks
		first := int64(math.MaxInt64)
		for _, e := range a.Events {
			if !holds[b][e.UUID] {
				first = min(first, e.T)
			}
		}
		if first == math.MaxInt64 {
			return 0
		}
		return first
	}
	sort.SliceStable(leads, func(i, j int) bool {
		a, b := leads[i], leads[j]
		return a.first() < b.first() || a.first() == b.first() && on(a, b) < on(b, a)
	})
	return leads
}

// leadStart is the first record of the lead that was at work at t: the newest one to have begun by then.
func leadStart(t int64, leads []*transcript) int64 {
	start := int64(0)
	for _, l := range leads {
		if first := l.first(); first <= t && t <= l.last() {
			start = max(start, first)
		}
	}
	if start == 0 {
		return t
	}
	return start
}

func sprintAt(sprints []sprint, t int64) int {
	for _, s := range sprints {
		if t > s.From && t <= s.To {
			return s.N
		}
	}
	return 0
}
