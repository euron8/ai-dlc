package extract

import (
	"slices"
	"sort"
	"strings"
)

// class is what a stretch of a lead's time was spent on. The six add up to the elapsed time.
type class int

const (
	classModel    class = iota // the lead's model was writing, or the client between two records
	classTool                  // the lead waited for its own tool call, at most five minutes
	classAgent                 // its turn was over and agents or background commands ran, at most five minutes
	classIdle                  // its turn was over and nothing ran, at most five minutes
	classOperator              // a question, a pause, or a longer stretch that only the operator could end
	classLong                  // more than five minutes without a record: an agent, a command or a slow model
	classes
)

var classNames = [classes]string{"lead model", "lead tool", "agents under 5 min", "idle under 5 min", "operator wait", "long wait"}

// long is where a stretch without a record stops being the lead at work.
const long = 300 * 1000

// Why a stretch was not charged to a sprint.
const (
	freeCopy    = "a copied record"
	freeTail    = "after the lead's last call"
	freeEdge    = "across a sprint's end"
	freeHandoff = "between a handoff and the resume"
)

// span is a stretch of time in which an agent ran.
type span struct{ From, To int64 }

// place is where a call was made.
type place struct {
	T       int64
	Line    int
	Session string
	Step    string
	Sprint  int
}

// piece is a stretch of one lead's time in one step, sprint and class.
type piece struct {
	Session  string
	Step     string
	Sprint   int
	Class    class
	From, To int64
	MS       int64
	Line     int // the record that ends its first stretch
	Records  int
}

// leadWalk is what a walk over one lead's records gives.
type leadWalk struct {
	Session  string
	Pieces   []piece
	Free     map[int]map[string]int64 // sprint, reason: milliseconds
	Calls    []modelCall
	Spawns   map[string]place
	Asks     []ask
	Tools    []toolCall
	Hooks    []hookCall
	Compacts []place
	Bucket   string
	Prompts  map[int]int
	Reads    map[int]int   // step files read, by sprint
	Back     int           // records much older than the one before
	Inferred map[int]int64 // time whose step was taken from a file read, no step change being known
}

type modelCall struct {
	place
	Model string
	Usage usage
}

type ask struct {
	place
	MS int64
}

type toolCall struct {
	place
	Key   string
	MS    int64
	Bytes int
	Err   bool
}

type hookCall struct {
	place
	hookRun
}

const beforeSteps = "pre-step"

// walker holds one lead's state between two records.
type walker struct {
	line    *timeline
	sprints []sprint
	agents  []span

	entered, updating bool
	over              string // the step of a file read since the last move, "" when the timeline rules
	overAt            int64
	guessed           bool // over was taken because no step was known

	pending map[string]use
	since   map[string]int64
	wasAt   map[string]place
	running map[string]bool // background commands
	ended   bool            // the turn is over
	paused  bool
}

// raisedNear is how far the flow log's row of a pause may stand from the message that raised it.
const raisedNear = 10 * 1000

// step is the label the lead's time carries at t, given all records up to it.
func (w *walker) step(t int64) string {
	if !w.entered {
		return beforeSteps
	}
	at := w.line.at(t)
	switch {
	case w.over != "" && at.T <= w.overAt:
		return w.over
	case at.Gate != "":
		return "gate-validation[" + at.Gate + "]"
	case at.Step != "":
		return at.Step
	}
	return beforeSteps
}

// read takes a step file the lead read. A read moves the label in three cases only: route and handoff, which no
// program writes as the step in force; the step in force itself, which ends either; and any step while none is known. A
// read of a later piece of route or handoff is a look at it: it moves the label only while no step is known.
func (w *walker) read(u use, t int64) {
	if u.Step == "gate-validation" && w.line.at(t).Gate != "" {
		w.over = "" // back in the open gate
	}
	if strings.HasPrefix(u.Step, "_") || u.Step == "gate-validation" {
		return
	}
	known, step := w.line.at(t).Step, u.Step
	if step == "route-fresh-start" {
		step = "route"
	}
	apart := step == "route" || step == "handoff"
	if w.updating && !w.entered && (u.Step != "route" || u.Later) {
		return
	}
	w.entered = true
	switch {
	case apart && !u.Later:
		w.over, w.overAt, w.guessed = step, t, false
	case step == known:
		w.over = ""
	case known == "" && !(apart && w.over != ""):
		w.over, w.overAt, w.guessed = step, t, true
	}
}

// walkLead charges every stretch between two records of a lead. copied says a record is in an earlier session's file;
// counted says a message's tokens are already in another file's figures. raised is when a message of the operator's
// raised the pause flag.
func walkLead(t *transcript, line *timeline, sprints []sprint, agents []span, raised []int64, copied func(uuid string) bool, counted func(msg string) bool) *leadWalk {
	out := &leadWalk{Session: t.Session, Free: map[int]map[string]int64{}, Spawns: map[string]place{}, Prompts: map[int]int{}, Reads: map[int]int{},
		Inferred: map[int]int64{}}
	w := &walker{line: line, sprints: sprints, agents: agents, pending: map[string]use{}, since: map[string]int64{}, wasAt: map[string]place{},
		running: map[string]bool{}}

	ev := t.Events
	lastCall, lastUsage := -1, map[string]int{}
	prompt := make([]int, len(ev)+1) // the next record the operator typed, from each place on
	prompt[len(ev)] = -1
	for i := len(ev) - 1; i >= 0; i-- {
		prompt[i] = prompt[i+1]
		if ev[i].Human && !ev[i].Settings {
			prompt[i] = i
		}
	}
	done := map[string]bool{} // calls that came back without an error: a refused Read has read nothing
	ends := map[string]bool{} // background commands whose end is in the file: one with none is not waited for
	for i, e := range ev {
		if len(e.Uses) > 0 {
			lastCall = i
		}
		for _, r := range e.Results {
			done[r.ID] = done[r.ID] || !r.Err
		}
		ends[e.NoticeID] = true
		for _, id := range e.Stopped {
			ends[id] = true
		}
		if e.Usage != nil {
			lastUsage[e.Msg] = i
		}
	}
	own := append([]fact(nil), t.Facts...)
	sort.SliceStable(own, func(i, j int) bool { return own[i].T < own[j].T })
	entry := int64(-1)
	for _, f := range own {
		if entry < 0 || f.Began < entry {
			entry = f.Began
		}
	}
	nextFact, updates := 0, 0

	var clock int64
	wasCopy := false
	for i, e := range ev {
		dup := e.UUID != "" && copied(e.UUID)
		label, inSprint := beforeSteps, sprintAt(sprints, e.T)
		if i > 0 {
			label = w.step(clock)
			if d := e.T - clock; d > 0 {
				w.charge(out, t.Session, e, d, clock, label, inSprint, chargeAt{dup: dup || wasCopy, tail: i > lastCall, prompt: prompt[i], events: ev, at: i})
			}
		}
		if i > 0 && clock-e.T > long && !dup {
			out.Back++
		}
		clock, wasCopy = max(clock, e.T), dup
		here := place{T: e.T, Line: e.Line, Session: t.Session, Step: label, Sprint: inSprint}

		if e.Update {
			w.updating = true
			updates++
		}
		if entry >= 0 && e.T >= entry {
			w.entered = true
		}
		if !dup {
			if e.Compact {
				out.Compacts = append(out.Compacts, here)
			}
			if e.Human {
				out.Prompts[inSprint]++
			}
			if e.Hook != nil {
				out.Hooks = append(out.Hooks, hookCall{here, *e.Hook})
			}
			if e.Usage != nil && lastUsage[e.Msg] == i && !counted(e.Msg) {
				out.Calls = append(out.Calls, modelCall{here, e.Model, *e.Usage})
			}
		}
		for _, u := range e.Uses {
			if _, again := w.since[u.ID]; again {
				continue
			}
			w.since[u.ID], w.wasAt[u.ID] = e.T, here
			w.pending[u.ID] = u
			if u.Name == "Agent" || u.Name == "Task" {
				if !dup {
					out.Spawns[u.ID] = here
				}
			}
			if u.Step != "" && done[u.ID] {
				w.read(u, e.T)
				if !dup {
					out.Reads[inSprint]++
				}
			}
		}
		for _, r := range e.Results {
			u, ok := w.pending[r.ID]
			if !ok {
				continue
			}
			delete(w.pending, r.ID)
			if dup {
				continue
			}
			from := w.wasAt[r.ID]
			took := max(0, e.T-w.since[r.ID])
			out.Tools = append(out.Tools, toolCall{from, u.Key, took, r.Bytes, r.Err})
			if u.Name == "AskUserQuestion" {
				out.Asks = append(out.Asks, ask{from, took})
			}
		}
		if e.Started != "" && ends[e.Started] {
			w.running[e.Started] = true
		}
		delete(w.running, e.NoticeID)
		for _, id := range e.Stopped {
			delete(w.running, id)
		}
		if e.Human && !e.Settings {
			w.paused = false
			for _, at := range raised {
				w.paused = w.paused || at >= e.T-raisedNear && at <= e.T+raisedNear
			}
			if e.Type == "user" {
				clear(w.pending) // a call with no result by now never gets one
			}
		}
		for ; nextFact < len(own) && own[nextFact].T <= clock; nextFact++ {
			switch own[nextFact].Kind {
			case factPause:
				w.paused = true
			case factUnpause:
				w.paused = false
			}
		}
		switch {
		case e.Type == "system" && (e.Sub == "stop_hook_summary" || e.Sub == "turn_duration"):
			w.ended = true
			clear(w.pending)
		case e.Settings: // the turn that was over still is
		case e.Compact: // so it is after a compaction, but when the model goes on by itself
			w.ended = w.ended && turnAfter(ev[i+1:]).Type != "assistant"
		case e.Type == "user", e.Type == "assistant":
			w.ended = false
		}
	}
	switch {
	case w.entered:
		out.Bucket = "pipeline"
	case updates > 0:
		out.Bucket = "update"
	default:
		out.Bucket = "other"
	}
	return out
}

// turnAfter is the first record that a turn or a restart begins with: neither a notice in the queue, which can also reach
// a turn that runs, nor one that the client wrote for itself, a compaction's among them, nor a command of its own. Empty
// when there is none.
func turnAfter(ev []event) event {
	for _, e := range ev {
		turn := e.Type == "user" || e.Type == "assistant" || e.Human
		if e.Restart || turn && !e.Settings && !e.Compact {
			return e
		}
	}
	return event{}
}

// chargeAt is what the charge of a stretch needs from outside the state.
type chargeAt struct {
	dup, tail bool
	prompt    int
	events    []event
	at        int // e's place in them
}

// charge books the stretch of d milliseconds from clock that e ends.
func (w *walker) charge(out *leadWalk, session string, e event, d, clock int64, label string, inSprint int, c chargeAt) {
	asking := false
	for _, u := range w.pending {
		asking = asking || u.Name == "AskUserQuestion"
	}
	apart := d > long && !asking
	mine := w.running[e.NoticeID]
	alive := func() bool {
		for _, a := range w.agents {
			if a.From < e.T && a.To > clock {
				return true
			}
		}
		return false
	}
	busy := func() bool { return len(w.pending) > 0 || len(w.running) > 0 || alive() }
	free := ""
	switch {
	case c.dup:
		free = freeCopy
	case apart && c.tail:
		free = freeTail
	case apart && sprintAt(w.sprints, clock) != inSprint:
		free = freeEdge
	// A pause that a bare resume ends is the time between two sessions, also while an agent still works. The end of a
	// background command is something the lead waited for.
	case apart && w.paused && w.ended && !mine && c.prompt >= 0 && c.events[c.prompt].Resume:
		free = freeHandoff
	case apart && label == "handoff" && w.ended && !busy() && turnAfter(c.events[c.at:]).Restart:
		free = freeHandoff
	}
	if free != "" {
		if out.Free[inSprint] == nil {
			out.Free[inSprint] = map[string]int64{}
		}
		out.Free[inSprint][free] += d
		return
	}
	k := classModel
	switch {
	case asking:
		k = classOperator
	case d > long:
		k = classLong
		// A wait on a command or an agent is no wait on the operator, whoever ends it.
		if !busy() && (e.Human || w.ended && (w.paused || !e.Notice)) {
			k = classOperator
		}
	case w.ended:
		k = classIdle
		if len(w.running) > 0 || alive() {
			k = classAgent
		}
	case len(e.Results) > 0:
		k = classTool
		if u, ok := w.pending[e.Results[0].ID]; ok && (u.Name == "Agent" || u.Name == "Task") {
			k = classAgent
		}
	case e.Type == "assistant":
	case len(w.pending) > 0:
		k = classTool
	}
	if w.guessed && label == w.over {
		out.Inferred[inSprint] += d
	}
	if n := len(out.Pieces); n > 0 {
		p := &out.Pieces[n-1]
		if p.Step == label && p.Sprint == inSprint && p.Class == k && p.To == clock {
			p.To, p.MS, p.Records = e.T, p.MS+d, p.Records+1
			return
		}
	}
	out.Pieces = append(out.Pieces, piece{Session: session, Step: label, Sprint: inSprint, Class: k, From: clock, To: e.T, MS: d, Line: e.Line, Records: 1})
}

// agentWork is one agent's whole transcript in figures.
type agentWork struct {
	Agent, Session string
	Role, Desc     string
	By             string        // the call that started it
	span                         // from its first record to its last
	Spans          []span        // when it ran: it rests between the end of a turn and the next message to it
	Root           string        // the lead's call at the start of the chain, "" when it is not found
	Active         map[int]int64 // by sprint, 0 for none asked
	Compacts       map[int]int
	Calls          []modelCall
	Tools          []toolCall
	Hooks          []hookCall
	Spawns         map[string]bool
	Consults       []consult
}

// starters is, for a session and an agent of it, the calls in the session's files whose result names the agent as the one
// that they started. A teammate's name can come again in another session: a call there tells nothing of this one.
type starters map[[2]string][]string

func startersOf(all []*transcript) starters {
	s := starters{}
	for _, t := range all {
		for _, e := range t.Events {
			for _, r := range e.Results {
				if k := [2]string{t.Session, r.Agent}; r.Agent != "" && !slices.Contains(s[k], r.ID) {
					s[k] = append(s[k], r.ID)
				}
			}
		}
	}
	return s
}

// of is the call that started an agent of a session, "" when none names it. several: more than one does, and which it was
// cannot be told.
func (s starters) of(agent, session string) (call string, several bool) {
	calls := s[[2]string{session, agent}]
	if len(calls) != 1 {
		return "", len(calls) > 1
	}
	return calls[0], false
}

// agentsOf is, for each lead, when the agents ran that a call in its file started, or that belong to its session. A
// forked session's file holds the original's calls: an agent of the original's ran for it until its own first record.
// writer is the lead that wrote a record first. It fills in each agent's Root.
func agentsOf(leads []*transcript, agents []*agentWork, writer map[string]int) [][]span {
	holds := map[string][]int{} // the leads whose file holds a call
	for i, l := range leads {
		for _, e := range l.Events {
			for _, u := range e.Uses {
				if (u.Name == "Agent" || u.Name == "Task") && !slices.Contains(holds[u.ID], i) {
					holds[u.ID] = append(holds[u.ID], i)
				}
			}
		}
	}
	own := make([]int64, len(leads)) // each lead's first record that no earlier lead has
	for i, l := range leads {
		own[i] = l.last()
		for _, e := range l.Events {
			if w, ok := writer[e.UUID]; !ok || w == i {
				own[i] = min(own[i], e.T)
			}
		}
	}
	starter := map[string]*agentWork{}
	for _, a := range agents {
		for id := range a.Spawns {
			starter[id] = a
		}
	}
	out := make([][]span, len(leads))
	for _, a := range agents {
		by := a.By
		for up, hops := starter[by], 0; holds[by] == nil && up != nil && hops < 16; up, hops = starter[by], hops+1 {
			by = up.By
		}
		if holds[by] != nil {
			a.Root = by
		}
		for i, l := range leads {
			whole := l.Session == a.Session || len(holds[by]) > 0 && holds[by][0] == i
			for _, ran := range a.Spans {
				switch {
				case whole:
					out[i] = append(out[i], ran)
				case slices.Contains(holds[by], i) && ran.From < own[i]:
					out[i] = append(out[i], span{ran.From, min(ran.To, own[i])})
				}
			}
		}
	}
	return out
}

// workOf adds up one agent's transcript, nil when each of its records is a copy: an agent that starts with its starter's
// context has those records in its own file too.
func workOf(all *transcript, sprints []sprint, copied func(uuid string) bool, counted func(msg string) bool) *agentWork {
	t := *all
	t.Events = nil
	for _, e := range all.Events {
		if e.UUID == "" || !copied(e.UUID) {
			t.Events = append(t.Events, e)
		}
	}
	if len(t.Events) == 0 {
		return nil
	}
	a := &agentWork{Agent: t.Agent, Session: t.Session, span: span{t.first(), t.last()}, Spawns: map[string]bool{}, Consults: t.Consults,
		Active: map[int]int64{}, Compacts: map[int]int{}}
	lastUsage := map[string]int{}
	for i, e := range t.Events {
		if e.Usage != nil {
			lastUsage[e.Msg] = i
		}
	}
	pending, since := map[string]use{}, map[string]int64{}
	clock, start, rests := t.Events[0].T, t.Events[0].T, false
	var rest int64 // when its turn ended
	for i, e := range t.Events {
		if d := e.T - clock; d > 0 && d <= long {
			left := d
			for _, s := range sprints {
				if in := min(e.T, s.To) - max(clock, s.From); in > 0 {
					a.Active[s.N] += in
					left -= in
				}
			}
			a.Active[0] += left
		}
		// The end of a command of its own is no new message: it was waiting for it.
		if rests && (e.Type == "user" || e.Human || e.Notice) && len(e.Results) == 0 && e.NoticeID == "" && e.T > rest {
			a.Spans = append(a.Spans, span{start, rest})
			start = e.T
		}
		if e.Type == "assistant" || e.Type == "user" {
			rests, rest = e.Type == "assistant" && len(e.Uses) == 0, max(clock, e.T)
		}
		clock = max(clock, e.T)
		here := place{T: e.T, Line: e.Line, Session: t.Session, Sprint: sprintAt(sprints, e.T)}
		if e.Compact {
			a.Compacts[here.Sprint]++
		}
		if e.Hook != nil {
			a.Hooks = append(a.Hooks, hookCall{here, *e.Hook})
		}
		if e.Usage != nil && lastUsage[e.Msg] == i && !counted(e.Msg) {
			a.Calls = append(a.Calls, modelCall{here, e.Model, *e.Usage})
		}
		for _, u := range e.Uses {
			if _, again := since[u.ID]; again {
				continue
			}
			pending[u.ID], since[u.ID] = u, e.T
			if u.Name == "Agent" || u.Name == "Task" {
				a.Spawns[u.ID] = true
			}
		}
		for _, r := range e.Results {
			if u, ok := pending[r.ID]; ok {
				delete(pending, r.ID)
				a.Tools = append(a.Tools, toolCall{here, u.Key, max(0, e.T-since[r.ID]), r.Bytes, r.Err})
			}
		}
	}
	a.Spans = append(a.Spans, span{start, clock})
	return a
}
