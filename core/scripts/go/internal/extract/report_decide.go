package extract

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/record"
)

// study is everything one run has read and worked out.
type study struct {
	Sprints  []sprint
	Line     *timeline
	Rows     []stepRow // the project's own step record
	Leads    []*leadWalk
	Agents   []*agentWork
	Consults []consultRow
	StandIn  string
	Stories  map[int]int
	Ledger   []record.SpawnRow
	Metrics  []record.GatelogMetric
	Closed   map[int]string // the close date in the audit anchors
	Steps    string         // where step changes were read from
	Notes    []string       // what could not be told, and what was read
	Unread   []string       // what is there and could not be read: the run ends with exit 1
	Doubts   []doubt
	Until    int64
}

type consultRow struct {
	consult
	Seat, Session, Agent string
	Sprint               int
}

// rowKey is one row of the step table.
type rowKey struct {
	Sprint int
	Bucket string
	Step   string
}

type row struct {
	Class                [classes]int64
	LeadCalls, Compacts  int
	Spawns               int
	Agent                int64
	Lead, Agents         cost
	Unpriced             int
	Local                int
	In, Write, Read, Out int64
}

func (r *row) elapsed() (ms int64) {
	for _, c := range r.Class {
		ms += c
	}
	return ms
}

func (r *row) addRow(o *row) {
	for i := range r.Class {
		r.Class[i] += o.Class[i]
	}
	r.LeadCalls += o.LeadCalls
	r.Compacts += o.Compacts
	r.Spawns += o.Spawns
	r.Agent += o.Agent
	r.Lead.add(o.Lead)
	r.Agents.add(o.Agents)
	r.Unpriced += o.Unpriced
	r.Local += o.Local
	r.In, r.Write, r.Read, r.Out = r.In+o.In, r.Write+o.Write, r.Read+o.Read, r.Out+o.Out
}

// answer is what a run prints and writes: files by name, the lines for the reader, and what makes the run fail.
type answer struct {
	Files map[string][]byte
	Said  []string
	Wrong []string
}

var gateLabelRE = regexp.MustCompile(`^gate-validation\[(.*)\]$`)

func (s *study) report() *answer {
	a := &answer{Files: map[string][]byte{}}
	withheld := s.checkGates(a)
	shown := func(n int, step string) string {
		if m := gateLabelRE.FindStringSubmatch(step); m != nil && withheld[n] {
			return m[1]
		}
		return step
	}
	asked := map[int]bool{}
	for _, sp := range s.Sprints {
		asked[sp.N] = true
	}

	table := map[rowKey]*row{}
	at := func(n int, bucket, step string) *row {
		k := rowKey{n, bucket, shown(n, step)}
		if table[k] == nil {
			table[k] = &row{}
		}
		return table[k]
	}
	unknown := map[string]int{}
	var advisorCache, searches int64
	loose := 0.0
	book := func(r *row, c *cost, m modelCall) {
		d, no := priceOf(m.Model, m.Usage, s.StandIn)
		c.add(d)
		for _, id := range no {
			if asked[m.Sprint] {
				unknown[id]++
			}
			r.Unpriced++
		}
		if models[m.Model].Local {
			r.Local++
		}
		if asked[m.Sprint] {
			if len(no) == 0 {
				loose += models[m.Model].tooHigh(m.Usage)
			}
			advisorCache, searches = advisorCache+m.Usage.Unpriced, searches+m.Usage.Searches
		}
		r.In, r.Write, r.Read, r.Out = r.In+m.Usage.In, r.Write+m.Usage.Write, r.Read+m.Usage.Read, r.Out+m.Usage.Out
	}

	places, buckets := map[string]place{}, map[string]string{}
	free := map[int]map[string]int64{}
	reads, prompts, inferred := map[int]int{}, map[int]int{}, map[int]int64{}
	var pieces, compacts, asks, tools, hooks jsonLines
	toolSum, hookSum := map[string]*tally{}, map[string]*tally{}
	for _, l := range s.Leads {
		for _, p := range l.Pieces {
			if !asked[p.Sprint] {
				continue
			}
			at(p.Sprint, l.Bucket, p.Step).Class[p.Class] += p.MS
			pieces.add(map[string]any{"sprint": p.Sprint, "bucket": l.Bucket, "session": p.Session, "line": p.Line, "step": shown(p.Sprint, p.Step),
				"class": classNames[p.Class], "from": isoTime(p.From), "to": isoTime(p.To), "seconds": float64(p.MS) / 1000, "records": p.Records})
		}
		for n, by := range l.Free {
			for why, ms := range by {
				if asked[n] && l.Bucket == "pipeline" {
					if free[n] == nil {
						free[n] = map[string]int64{}
					}
					free[n][why] += ms
				}
			}
		}
		for _, c := range l.Calls {
			if asked[c.Sprint] {
				r := at(c.Sprint, l.Bucket, c.Step)
				if !models[c.Model].Harness {
					r.LeadCalls++
				}
				book(r, &r.Lead, c)
			}
		}
		for id, p := range l.Spawns {
			places[id] = p
		}
		for _, p := range l.Compacts {
			if asked[p.Sprint] {
				at(p.Sprint, l.Bucket, p.Step).Compacts++
				compacts.add(map[string]any{"sprint": p.Sprint, "session": p.Session, "line": p.Line, "seat": "lead", "step": shown(p.Sprint, p.Step), "time": isoTime(p.T)})
			}
		}
		for _, q := range l.Asks {
			if asked[q.Sprint] {
				asks.add(map[string]any{"sprint": q.Sprint, "session": q.Session, "line": q.Line, "step": shown(q.Sprint, q.Step), "time": isoTime(q.T), "seconds": float64(q.MS) / 1000})
			}
		}
		s.uses(&tools, &hooks, toolSum, hookSum, asked, "lead", "", func(p place) string { return shown(p.Sprint, p.Step) }, l.Tools, l.Hooks)
		if l.Bucket == "pipeline" {
			for n, c := range l.Reads {
				reads[n] += c
			}
			for n, c := range l.Prompts {
				prompts[n] += c
			}
			for n, ms := range l.Inferred {
				inferred[n] += ms
			}
		}
	}
	for _, l := range s.Leads {
		buckets[l.Session] = l.Bucket
	}

	// An agent stands in the step of the lead's call that started it, or that started the agent that did.
	var spawns jsonLines
	roles := map[string]*row{}
	seen := map[string]bool{}
	for _, w := range s.Agents {
		seen[w.By] = true
		home, found := places[w.Root]
		step, bucket := home.Step, buckets[home.Session]
		if !found {
			step, bucket = "unknown", buckets[w.Session]
		}
		n := sprintAt(s.Sprints, w.From)
		if bucket == "" {
			bucket = "other"
		}
		role := func(n int) *row {
			key := strings.Join([]string{itoa(n), bucket, shown(n, step), orDash(w.Role)}, "\t")
			if roles[key] == nil {
				roles[key] = &row{}
			}
			return roles[key]
		}
		var sum row // the whole agent, on both sides of a sprint's end
		by := map[string]int{}
		for _, c := range w.Calls {
			one := &row{}
			book(one, &one.Agents, c)
			sum.addRow(one)
			by[c.Model]++
			if asked[c.Sprint] {
				at(c.Sprint, bucket, step).addRow(one)
				role(c.Sprint).addRow(one)
			}
		}
		var active int64
		compactions, before := 0, !asked[n]
		for _, ms := range w.Active {
			active += ms
		}
		for _, c := range w.Compacts {
			compactions += c
		}
		for _, sp := range s.Sprints {
			if ms, c := w.Active[sp.N], w.Compacts[sp.N]; ms > 0 || c > 0 {
				at(sp.N, bucket, step).Agent += ms
				mine := role(sp.N)
				mine.Agent, mine.Compacts = mine.Agent+ms, mine.Compacts+c
				if !asked[n] {
					n = sp.N // it began before the sprints asked for: its row stands in the first it worked in
				}
			}
		}
		s.uses(&tools, &hooks, toolSum, hookSum, asked, "agent", w.Agent, func(p place) string { return shown(p.Sprint, step) }, w.Tools, w.Hooks)
		if !asked[n] {
			continue
		}
		if !before {
			at(n, bucket, step).Spawns++
			role(n).Spawns++
		}
		line := map[string]any{"sprint": n, "bucket": bucket, "session": w.Session, "agent": w.Agent, "tool_use_id": w.By, "step": shown(n, step),
			"role": w.Role, "description": w.Desc, "from": isoTime(w.From), "to": isoTime(w.To), "active_seconds": float64(active) / 1000, "began_before": before,
			"compactions": compactions, "calls": by, "input": sum.In, "cache_write": sum.Write, "cache_read": sum.Read, "output": sum.Out,
			"dollars": nil, "dollars_5m": nil, "dollars_1h": nil, "dollars_advisor": nil, "unpriced_messages": sum.Unpriced}
		if sum.Unpriced == 0 {
			line["dollars"], line["dollars_5m"], line["dollars_1h"], line["dollars_advisor"] = sum.Agents.Tiered, sum.Agents.All5, sum.Agents.All1, sum.Agents.Advisor
		}
		spawns.add(line)
	}

	s.tables(a, table, roles, prompts, free)
	a.Files["tools.tsv"] = tallies("sprint\tseat\ttool\tcalls\terrors\tseconds\tbytes\n", toolSum)
	a.Files["hooks.tsv"] = tallies("sprint\tseat\tkind\tevent\thook\truns\t-\tseconds\tbytes\n", hookSum)
	a.Files["intervals.jsonl"], a.Files["compactions.jsonl"], a.Files["asks.jsonl"] = pieces.b, compacts.b, asks.b
	a.Files["tool-calls.jsonl"], a.Files["hook-runs.jsonl"], a.Files["spawns.jsonl"] = tools.b, hooks.b, spawns.b
	s.consultFiles(a)
	s.stepFiles(a, withheld)

	for _, sp := range s.Sprints {
		if n := gaps(s.Rows, sp); n > 0 {
			a.Said = append(a.Said, fmt.Sprintf("sprint %d: %d rows of the step record do not follow from the row before or do not name the step: rows are missing", sp.N, n))
		}
		if reads[sp.N] > 0 && !s.moved(sp) {
			a.Wrong = append(a.Wrong, fmt.Sprintf("sprint %d: its leads read %d step files and no step change was found: its split by step is not to be used", sp.N, reads[sp.N]))
		}
		if inferred[sp.N] > 0 {
			a.Said = append(a.Said, fmt.Sprintf("sprint %d: %.2f h carry a step taken from a file the lead read, no step change being known yet", sp.N, hours(inferred[sp.N])))
		}
		in, there := 0, 0
		outside := 0
		for _, r := range s.Ledger {
			if r.Sprint == nil || int(*r.Sprint) != sp.N {
				continue
			}
			in++
			if seen[r.ToolUseID] {
				there++
			}
			if t, ok := stamp(r.TS); ok && sprintAt(s.Sprints, t) != sp.N {
				outside++
			}
		}
		a.Said = append(a.Said, fmt.Sprintf("sprint %d: %d dispatches in the spawn ledger, %d with a transcript here, %d outside the sprint's time as found; close date in the audit anchors: %s",
			sp.N, in, there, outside, orDash(s.Closed[sp.N])))
	}
	for _, d := range s.Doubts {
		n := sprintAt(s.Sprints, d.T)
		if n == 0 && d.Kind != factStart && d.Kind != factEnd { // those two may be why it is in no sprint
			continue
		}
		where := fmt.Sprintf("sprint %d", n)
		if n == 0 {
			where = "outside the sprints as found"
		}
		line := fmt.Sprintf("%s: whether the call of %s did %s cannot be told, and it counts for nothing", where, isoTime(d.T), d.What)
		if d.Kind == factPause || d.Kind == factUnpause {
			a.Said = append(a.Said, line)
		} else {
			a.Wrong = append(a.Wrong, line)
		}
	}
	for _, id := range sortedKeys(unknown) {
		a.Wrong = append(a.Wrong, fmt.Sprintf("no price for model %q (%d messages): add its row to price_decide.go; the dollars of every row it is in are withheld", id, unknown[id]))
	}
	if advisorCache > 0 {
		a.Said = append(a.Said, fmt.Sprintf("%d cache tokens of advisor turns are in no figure: the messages' own counts may hold them", advisorCache))
	}
	if loose > 0 {
		a.Said = append(a.Said, fmt.Sprintf("some cache writes have no lifetime in their record and are priced at one hour: the dollars are at most %.2f too high for it", loose))
	}
	if searches > 0 {
		a.Said = append(a.Said, fmt.Sprintf("%d web searches are in no figure", searches))
	}
	a.Said = append(a.Said, s.Notes...)
	return a
}

// uses books tool calls and hook runs of one seat.
func (s *study) uses(tools, hooks *jsonLines, toolSum, hookSum map[string]*tally, asked map[int]bool, seat, agent string, step func(place) string, ts []toolCall, hs []hookCall) {
	for _, t := range ts {
		if !asked[t.Sprint] {
			continue
		}
		count(toolSum, []string{itoa(t.Sprint), seat, t.Key}, float64(t.MS)/1000, t.Bytes, t.Err)
		tools.add(map[string]any{"sprint": t.Sprint, "seat": seat, "session": t.Session, "line": t.Line, "agent": agent, "step": step(t.place), "tool": t.Key,
			"time": isoTime(t.T), "seconds": float64(t.MS) / 1000, "bytes": t.Bytes, "error": t.Err})
	}
	for _, h := range hs {
		if !asked[h.Sprint] {
			continue
		}
		count(hookSum, []string{itoa(h.Sprint), seat, h.Kind, h.Event, h.Name}, h.MS/1000, h.Bytes, false)
		hooks.add(map[string]any{"sprint": h.Sprint, "seat": seat, "session": h.Session, "line": h.Line, "agent": agent, "step": step(h.place), "hook": h.Name,
			"event": h.Event, "kind": h.Kind, "time": isoTime(h.T), "seconds": h.MS / 1000, "bytes": h.Bytes})
	}
}

func (s *study) moved(sp sprint) bool {
	for _, r := range s.Line.steps {
		if r.T > sp.From && r.T <= sp.To && r.To != retroStep { // the sprint's close sets that one by itself
			return true
		}
	}
	return false
}

// checkGates compares the closed gates with the project's own gate metrics. A sprint in which the two disagree has its
// gates' time put back into their steps.
func (s *study) checkGates(a *answer) (withheld map[int]bool) {
	withheld = map[int]bool{}
	type pass struct {
		sprint int
		gate   string
		t      int64
	}
	groups := map[pass]bool{}
	for _, m := range s.Metrics {
		if t, ok := stamp(m.TS); ok {
			groups[pass{m.Sprint, m.Gate, t}] = false
		}
	}
	var keys []pass
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].t < keys[j].t || keys[i].t == keys[j].t && keys[i].gate < keys[j].gate
	})
	open := map[int]int{}
	closed, alone := map[int]int{}, map[int]int{}
	for _, g := range s.Line.gates {
		n := sprintAt(s.Sprints, g.Open)
		if n == 0 {
			continue
		}
		if g.How != "closed" {
			open[n]++
			continue
		}
		closed[n]++
		if g.ByMetrics {
			alone[n]++
		}
		if g.Unseen {
			withheld[n] = true
			a.Said = append(a.Said, fmt.Sprintf("sprint %d: the gate %s closed at %s and no call that opened it was found", n, orDash(g.Gate+" "+g.Nonce), isoTime(g.End)))
		}
		hit := false
		for _, k := range keys {
			if g.Minted != 0 && k.t == g.Minted && (k.gate == "" || k.gate == nonceTimeRE.ReplaceAllString(g.Nonce, "")) {
				groups[k], hit = true, true
			}
		}
		if !hit {
			withheld[n] = true
			a.Said = append(a.Said, fmt.Sprintf("sprint %d: the gate %s of %s closed in the transcript and has no row in the gate metrics", n, orDash(g.Gate+" "+g.Nonce), isoTime(g.Open)))
		}
	}
	rows := map[int]int{}
	for _, k := range keys {
		n, own := sprintAt(s.Sprints, k.t), false
		for _, sp := range s.Sprints {
			own = own || sp.N == k.sprint
		}
		if k.sprint != 0 && k.sprint != n && k.t <= s.Until && (n != 0 || own) {
			a.Wrong = append(a.Wrong, fmt.Sprintf("the gate metrics put %s of %s in sprint %d, and by the edges found it is in sprint %d (0: none asked for)", k.gate, isoTime(k.t), k.sprint, n))
		}
		if n != 0 {
			rows[n]++
			if !groups[k] {
				withheld[n] = true
				a.Said = append(a.Said, fmt.Sprintf("sprint %d: the gate metrics hold %s at %s, and no such gate closed in the transcripts", n, k.gate, isoTime(k.t)))
			}
		}
	}
	for _, sp := range s.Sprints {
		word := "agree"
		if withheld[sp.N] {
			word = "DISAGREE or were not seen whole, and their time is shown in their steps"
			a.Wrong = append(a.Wrong, fmt.Sprintf("sprint %d: its gates cannot be told apart from their steps, as said above: it has no split by gate", sp.N))
		}
		a.Said = append(a.Said, fmt.Sprintf("sprint %d: %d gates closed in the transcripts (%d of them known from the gate metrics alone), %d in the gate metrics, %d opened and never closed: they %s",
			sp.N, closed[sp.N], alone[sp.N], rows[sp.N], open[sp.N], word))
	}
	return withheld
}

func (s *study) tables(a *answer, table map[rowKey]*row, roles map[string]*row, prompts map[int]int, free map[int]map[string]int64) {
	keys := make([]rowKey, 0, len(table))
	for k := range table {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.Sprint != b.Sprint {
			return a.Sprint < b.Sprint
		}
		if a.Bucket != b.Bucket {
			return a.Bucket < b.Bucket
		}
		return a.Step < b.Step
	})
	head := "elapsed_h\t"
	for _, c := range classNames {
		head += strings.ReplaceAll(c, " ", "_") + "_h\t"
	}
	head += "spawns\tagent_h\tlead_calls\tlocal_calls\tcompactions\tlead_usd\tagent_usd\tagent_usd_5m\tagent_usd_1h\tadvisor_usd\tstand_in_usd\tunpriced\n"
	cells := func(r *row) string {
		out := fmt.Sprintf("%.3f\t", hours(r.elapsed()))
		for _, c := range r.Class {
			out += fmt.Sprintf("%.3f\t", hours(c))
		}
		out += fmt.Sprintf("%d\t%.3f\t%d\t%d\t%d\t", r.Spawns, hours(r.Agent), r.LeadCalls, r.Local, r.Compacts)
		if r.Unpriced > 0 {
			return out + strings.Repeat("-\t", 6) + itoa(r.Unpriced)
		}
		stand := "-"
		if s.StandIn != "" {
			stand = fmt.Sprintf("%.2f", r.Lead.Stand+r.Agents.Stand)
		}
		return out + fmt.Sprintf("%.2f\t%.2f\t%.2f\t%.2f\t%.2f\t%s\t0", r.Lead.Tiered, r.Agents.Tiered, r.Agents.All5, r.Agents.All1,
			r.Lead.Advisor+r.Agents.Advisor, stand)
	}
	var steps strings.Builder
	steps.WriteString("sprint\tbucket\tstep\t" + head)
	total := map[[2]string]*row{}
	for _, k := range keys {
		steps.WriteString(itoa(k.Sprint) + "\t" + k.Bucket + "\t" + k.Step + "\t" + cells(table[k]) + "\n")
		t := [2]string{itoa(k.Sprint), k.Bucket}
		if total[t] == nil {
			total[t] = &row{}
		}
		total[t].addRow(table[k])
	}
	a.Files["steps.tsv"] = []byte(steps.String())

	var sprints strings.Builder
	sprints.WriteString("sprint\tbucket\tfrom\tto\tend_read_from\tstories\tclock_h\th_per_story\th_per_story_without_waits\tprompts\tcopied_h\tafter_last_call_h\tacross_end_h\thandoff_h\t" + head)
	for _, sp := range s.Sprints {
		for _, bucket := range []string{"pipeline", "update", "other"} {
			r := total[[2]string{itoa(sp.N), bucket}]
			if r == nil {
				continue
			}
			line := []string{itoa(sp.N), bucket, isoTime(sp.From), isoTime(sp.To), sp.Rule, "-", "-", "-", "-", "-", "-", "-", "-", "-"}
			if bucket == "pipeline" {
				clock, worked := s.clock(sp.N)
				line[6], line[9] = fmt.Sprintf("%.3f", hours(clock)), itoa(prompts[sp.N])
				if twice := r.elapsed() - clock; twice > 0 {
					a.Said = append(a.Said, fmt.Sprintf("sprint %d: more than one lead was at work or waiting at once for a part of it: elapsed_h and its classes count %.2f h more than clock_h, and the hours per story are taken from clock_h", sp.N, hours(twice)))
				}
				for i, why := range []string{freeCopy, freeTail, freeEdge, freeHandoff} {
					line[10+i] = fmt.Sprintf("%.3f", hours(free[sp.N][why]))
				}
				if n := s.Stories[sp.N]; n > 0 {
					line[5] = itoa(n)
					line[7] = fmt.Sprintf("%.3f", hours(clock)/float64(n))
					line[8] = fmt.Sprintf("%.3f", hours(worked)/float64(n))
				}
			}
			sprints.WriteString(strings.Join(line, "\t") + "\t" + cells(r) + "\n")
		}
	}
	a.Files["sprints.tsv"] = []byte(sprints.String())

	var by strings.Builder
	by.WriteString("sprint\tbucket\tstep\trole\tspawns\tagent_h\tcompactions\tinput\tcache_write\tcache_read\toutput\tusd\tusd_5m\tusd_1h\tadvisor_usd\tunpriced\n")
	for _, k := range sortedKeys(roles) {
		r := roles[k]
		usd := "-\t-\t-\t-"
		if r.Unpriced == 0 {
			usd = fmt.Sprintf("%.2f\t%.2f\t%.2f\t%.2f", r.Agents.Tiered, r.Agents.All5, r.Agents.All1, r.Agents.Advisor)
		}
		fmt.Fprintf(&by, "%s\t%d\t%.3f\t%d\t%d\t%d\t%d\t%d\t%s\t%d\n", k, r.Spawns, hours(r.Agent), r.Compacts, r.In, r.Write, r.Read, r.Out, usd, r.Unpriced)
	}
	a.Files["roles.tsv"] = []byte(by.String())
}

// clock is the time a sprint's leads took by the clock, hours of two at once counted once: all of it, and the part in
// which one of them was at work and not in a long wait or one on the operator.
func (s *study) clock(n int) (whole, worked int64) {
	var all, work []span
	for _, l := range s.Leads {
		for _, p := range l.Pieces {
			if p.Sprint != n || l.Bucket != "pipeline" {
				continue
			}
			all = append(all, span{p.From, p.To})
			if p.Class != classOperator && p.Class != classLong {
				work = append(work, span{p.From, p.To})
			}
		}
	}
	return covered(all), covered(work)
}

func covered(all []span) (ms int64) {
	sort.Slice(all, func(i, j int) bool { return all[i].From < all[j].From })
	var end int64
	for _, s := range all {
		ms += max(0, s.To-max(s.From, end))
		end = max(end, s.To)
	}
	return ms
}

func (s *study) consultFiles(a *answer) {
	type sums struct{ asked, ok, failed, lined, caught, adjusted, confirmed, ignored int }
	by := map[string]*sums{}
	var lines jsonLines
	for _, c := range s.Consults {
		if c.Sprint == 0 {
			continue
		}
		lines.add(map[string]any{"sprint": c.Sprint, "seat": c.Seat, "session": c.Session, "agent": c.Agent, "line": c.Line, "time": isoTime(c.T), "seconds": float64(max(0, c.Done-c.T)) / 1000, "answer": c.Answer, "outcome": c.Outcome})
		for _, seat := range []string{"ALL", c.Seat} {
			k := itoa(c.Sprint) + "\t" + seat
			if by[k] == nil {
				by[k] = &sums{}
			}
			v := by[k]
			v.asked++
			switch c.Answer {
			case "success":
				v.ok++
			case "error":
				v.failed++
			}
			if c.Outcome != "" {
				v.lined++
			}
			switch c.Outcome {
			case "caught":
				v.caught++
			case "adjusted":
				v.adjusted++
			case "confirmed":
				v.confirmed++
			case "ignored":
				v.ignored++
			}
		}
	}
	var out strings.Builder
	out.WriteString("sprint\tseat\tconsults\tanswered\terrors\twith_outcome\tcaught\tadjusted\tconfirmed\tignored\n")
	for _, k := range sortedKeys(by) {
		v := by[k]
		fmt.Fprintf(&out, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\n", k, v.asked, v.ok, v.failed, v.lined, v.caught, v.adjusted, v.confirmed, v.ignored)
	}
	a.Files["consults.tsv"], a.Files["consults.jsonl"] = []byte(out.String()), lines.b
}

func (s *study) stepFiles(a *answer, withheld map[int]bool) {
	var steps, gates jsonLines
	for _, r := range s.Line.steps {
		if n := sprintAt(s.Sprints, r.T); n != 0 {
			steps.add(map[string]any{"sprint": n, "time": isoTime(r.T), "from": r.From, "to": r.To})
		}
	}
	for _, g := range s.Line.gates {
		n := sprintAt(s.Sprints, g.Open)
		if n == 0 {
			continue
		}
		one := map[string]any{"sprint": n, "gate": g.Gate, "nonce": g.Nonce, "step": g.Step, "open": isoTime(g.Open), "how": g.How, "read_from": g.Source, "agrees": !withheld[n]}
		if g.End != 0 {
			one["end"], one["seconds"] = isoTime(g.End), float64(g.End-g.Open)/1000
		}
		gates.add(one)
	}
	a.Files["steps.jsonl"], a.Files["gates.jsonl"] = steps.b, gates.b
	a.Said = append(a.Said, "step changes read from: "+s.Steps)
	if s.Line.unsaid > 0 {
		a.Said = append(a.Said, fmt.Sprintf("%d step changes in calls are not in the step record, which had begun by then: they were taken from the calls", s.Line.unsaid))
	}
}

// jsonLines is rows, one JSON object a line, keys in order.
type jsonLines struct{ b []byte }

func (j *jsonLines) add(row map[string]any) {
	line, err := json.Marshal(row)
	if err != nil {
		line = []byte(`{"error":"a row that cannot be written"}`)
	}
	j.b = append(append(j.b, line...), '\n')
}

type tally struct {
	n, bad, bytes int
	seconds       float64
}

func count(m map[string]*tally, key []string, seconds float64, bytes int, bad bool) {
	for i := range key {
		key[i] = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ").Replace(orDash(key[i]))
	}
	k := strings.Join(key, "\t")
	if m[k] == nil {
		m[k] = &tally{}
	}
	t := m[k]
	t.n, t.bytes, t.seconds = t.n+1, t.bytes+bytes, t.seconds+seconds
	if bad {
		t.bad++
	}
}

func tallies(head string, m map[string]*tally) []byte {
	var b strings.Builder
	b.WriteString(head)
	for _, k := range sortedKeys(m) {
		t := m[k]
		fmt.Fprintf(&b, "%s\t%d\t%d\t%.1f\t%d\n", k, t.n, t.bad, t.seconds, t.bytes)
	}
	return []byte(b.String())
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func orDash(s string) string {
	if strings.Trim(s, " ") == "" {
		return "-"
	}
	return s
}
