package steer

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The three limits of the audit and the variables that set them.
const (
	BudgetEnv       = "AI_DLC_STEERING_BUDGET" // the longest a foreground call may block, in seconds
	BudgetDefault   = 120
	GraceEnv        = "AI_DLC_STEERING_GRACE" // the allowance on top of the budget, in seconds
	GraceDefault    = 30
	MaxBeatsEnv     = "AI_DLC_MAX_WAIT_BEATS" // the most wait beats in a row with no re-dispatch
	MaxBeatsDefault = 6
)

// Limits are the audit's three limits.
type Limits struct {
	Budget, Grace, MaxBeats int
}

// LimitsOf reads the three limits from their variables' values; an empty value takes the default. A value
// that is not a whole number written in digits is an error naming the variable: a limit that cannot be read
// turns no check off.
func LimitsOf(budget, grace, beats string) (Limits, error) {
	read := func(name, v string, def int) (int, error) {
		if v == "" {
			return def, nil
		}
		for _, c := range []byte(v) {
			if c < '0' || c > '9' {
				return 0, errors.New(name + " is \"" + v + "\", not a whole number of digits")
			}
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, errors.New(name + " is \"" + v + "\", too large to read")
		}
		return n, nil
	}
	var l Limits
	var err error
	if l.Budget, err = read(BudgetEnv, budget, BudgetDefault); err != nil {
		return Limits{}, err
	}
	if l.Grace, err = read(GraceEnv, grace, GraceDefault); err != nil {
		return Limits{}, err
	}
	if l.MaxBeats, err = read(MaxBeatsEnv, beats, MaxBeatsDefault); err != nil {
		return Limits{}, err
	}
	return l, nil
}

// The audit's four checks, as the rule word of a finding.
const (
	RuleStarvation    = "steering-A"
	RuleSteamroll     = "steering-B"
	RuleUnboundedWait = "steering-C"
	RuleWrongJoin     = "steering-D"
)

// HookHoldPattern is how the audit knows a hook's hold in the hook's standard error: the sentence the gates
// write when the incoming call's own transcript line did not land inside their safety net.
const HookHoldPattern = `did not land within the [0-9]+s safety net`

var (
	hookHoldRe = regexp.MustCompile(HookHoldPattern)
	noTaskRe   = regexp.MustCompile(`No task found with ID:` + "[" + spaceSet + "]*" + `([^<\n"]+)`)
	useKindRe  = regexp.MustCompile(`^(server_)?tool_use$`)
	resKindRe  = regexp.MustCompile(`^([a-z_]+_)?tool_result$`)
)

// exemptTool: a call the budget never charges by its name: the question to the operator is the operator's
// own time, the advisor is the one named exception, and the idle wait ends the moment anything arrives.
func exemptTool(name string) bool {
	return name == "AskUserQuestion" || name == "advisor" || name == "Yield"
}

// Violation is one thing the audit found.
type Violation struct {
	Rule string // RuleStarvation and the others
	File string // the transcript's file name
	Line int    // the line of the record that holds the call
	Text string
}

// tally is what the audit found over the members read so far.
type tally struct {
	starved, steamrolled, unbounded, wrongJoin []Violation
	heldCalls                                  int   // calls charged only after a hook's hold
	heldMs                                     int64 // the holds discounted, in milliseconds
}

func (t tally) count() int {
	return len(t.starved) + len(t.steamrolled) + len(t.unbounded) + len(t.wrongJoin)
}

func (t tally) all() []Violation {
	out := append([]Violation{}, t.starved...)
	out = append(out, t.steamrolled...)
	out = append(out, t.unbounded...)
	return append(out, t.wrongJoin...)
}

type callUse struct {
	name  string
	line  int
	ms    int64
	timed bool
	bg    bool
	msg   string
	cmd   string
}

type callResult struct {
	ms    int64
	timed bool
}

// cut is the first n UTF-16 code units of s.
func cut(s string, n int) string {
	u := utf16.Encode([]rune(s))
	if len(u) <= n {
		return s
	}
	return string(utf16.Decode(u[:n]))
}

// auditMember runs the four checks over one transcript's records, the lead's only, in file order.
func auditMember(file string, recs []rec, o Origin, lim Limits, t *tally) {
	use := map[string]*callUse{}
	var order []string
	res := map[string]*callResult{}
	denied, hookDenied, errored := map[string]bool{}, map[string]bool{}, map[string]bool{}

	// One record per id: the first that carries a time. The harness can write a block twice under one id,
	// and a copy with no time must not hide the one that has it.
	for _, r := range recs {
		for _, b := range r.blocks {
			if useKindRe.MatchString(b.kind) {
				if u := use[b.id]; u == nil || !u.timed && r.timed {
					if u == nil {
						order = append(order, b.id)
					}
					cmd, _ := jsString(b.input["command"])
					use[b.id] = &callUse{name: b.name, line: r.n, ms: r.ms, timed: r.timed,
						bg: jsTrue(b.input["run_in_background"]), msg: r.msgID, cmd: cmd}
				}
			}
			if !resKindRe.MatchString(b.kind) {
				continue
			}
			if e := res[b.useID]; e == nil || !e.timed {
				res[b.useID] = &callResult{ms: r.ms, timed: r.timed}
			}
			if b.pauseDenied() {
				denied[b.useID] = true
			}
			if b.hookDenied() {
				hookDenied[b.useID] = true
			}
			if b.isErr {
				errored[b.useID] = true
			}
			// Check D: a task join handed an id that is no task's.
			if u := use[b.useID]; u != nil && u.name == "TaskOutput" {
				if m := noTaskRe.FindStringSubmatch(b.resultText()); m != nil {
					t.wrongJoin = append(t.wrongJoin, Violation{Rule: RuleWrongJoin, File: file, Line: r.n,
						Text: "TaskOutput was handed " + cut(trimSpace(m[1]), 48) + ", which is no task id: a task join takes only an id TaskCreate gave. Join a teammate on its deliverable, in bounded wait beats."})
				}
			}
		}
	}
	answered := func(id string) (int64, bool) {
		e := res[id]
		if e == nil || !e.timed || e.ms == 0 {
			return 0, false
		}
		return e.ms, true
	}

	// Check A. A call issued beside a question to the operator is charged only for what it blocks after
	// the answer: the join is the message id, never nearness in time.
	answeredAt := map[string]int64{}
	for _, id := range order {
		u := use[id]
		at, ok := answered(id)
		if u.name != "AskUserQuestion" || u.msg == "" || !ok {
			continue
		}
		if prev, has := answeredAt[u.msg]; !has || prev < at {
			answeredAt[u.msg] = at
		}
	}
	// A call whose message a hook held on its own safety net is charged only after the LONGEST hold
	// recorded in that message: two gates can hold one message at once, so never the sum.
	held := map[string]float64{}
	for _, r := range recs {
		if r.kind != "attachment" || r.attach == nil {
			continue
		}
		a := r.attach
		if k, _ := jsString(a["type"]); k != "hook_success" {
			continue
		}
		if ev, _ := jsString(a["hookEvent"]); ev != "PreToolUse" {
			continue
		}
		if errText, ok := jsString(a["stderr"]); !ok || !hookHoldRe.MatchString(errText) {
			continue
		}
		dur, err := strconv.ParseFloat(base.TrimSpaceC(string(a["durationMs"])), 64)
		if err != nil || !(dur > 0) {
			continue
		}
		id, _ := jsString(a["toolUseID"])
		u := use[id]
		if u == nil || u.msg == "" {
			continue
		}
		if prev, has := held[u.msg]; !has || prev < dur {
			held[u.msg] = dur
		}
	}
	heldUsed := map[string]bool{}
	threshold := float64(lim.Budget + lim.Grace)
	for _, id := range order {
		u := use[id]
		end, ok := answered(id)
		if u.bg || exemptTool(u.name) || u.name == "Bash" && BarePush(u.cmd) || !ok {
			continue
		}
		start := float64(u.ms)
		if u.msg != "" {
			if h, has := held[u.msg]; has {
				start += h
				t.heldCalls++
				heldUsed[u.msg] = true
			}
			if at, has := answeredAt[u.msg]; has && float64(at) > start {
				start = float64(at)
			}
		}
		if !u.timed {
			continue
		}
		if s := (float64(end) - start) / 1000; s > threshold {
			t.starved = append(t.starved, Violation{Rule: RuleStarvation, File: file, Line: u.line,
				Text: u.name + " blocked " + strconv.FormatFloat(s, 'f', 1, 64) + "s in the foreground, past the " +
					strconv.Itoa(lim.Budget) + "s steering budget and its " + strconv.Itoa(lim.Grace) +
					"s grace; no operator message could be delivered while it ran. Start it in the background and join on its deliverable in bounded wait beats."})
		}
	}
	for msg := range heldUsed {
		t.heldMs += int64(held[msg])
	}

	// Check B. An operator message, then a call that moves the pipeline on before the pause is cleared.
	for i, r := range recs {
		said := r.typed(o)
		if said == "" {
			continue
		}
	walk:
		for _, next := range recs[i+1:] {
			if next.kind == "user" {
				if !next.hasResult() {
					break // the next message a person typed
				}
				continue
			}
			if next.kind != "assistant" || !next.isList {
				continue
			}
			cleared := false
			var adv *block
			for k := range next.blocks {
				b := &next.blocks[k]
				if b.kind != "tool_use" {
					continue
				}
				// A clear counts only in a call no hook refused. The one-command form counts only when
				// its result is there and is no error: it ends well only when the flag is gone.
				if b.name == "Bash" && !hookDenied[b.id] {
					c := b.inputString("command")
					if _, done := res[b.id]; removesPauseFlag(c) || ClearsPauseAlone(c) && done && !errored[b.id] {
						cleared = true
					}
				}
				// A refused call is no steamroll, nor is one the pause check allows: an updater
				// session's call, the built-in Explore.
				if adv == nil && b.advancing() && !denied[b.id] && !b.exploreAllowed() &&
					SessionKindOverride(b.name, b.inputString("skill"), next.before) != MarkerUpdater {
					adv = b
				}
			}
			if adv != nil && !cleared {
				t.steamrolled = append(t.steamrolled, Violation{Rule: RuleSteamroll, File: file, Line: next.n,
					Text: adv.name + " moved the pipeline on after the operator wrote \"" + strings.ReplaceAll(cut(said, 60), "\n", " ") +
						"\" and before the pause was cleared. Answer the operator, then clear the pause as its own call, with nothing chained to it, before anything advances."})
				break walk
			}
			if cleared {
				break
			}
		}
	}

	// Check C. A run of wait beats with no re-dispatch between them.
	run, first, firstLine := 0, "", 0
	var open *Violation
	for _, r := range recs {
		if r.kind != "assistant" {
			continue
		}
		for _, b := range r.blocks {
			if b.kind != "tool_use" {
				continue
			}
			switch {
			case b.waitBeat():
				if run == 0 {
					first, firstLine = cut(spaceRunRe.ReplaceAllString(b.inputString("command"), " "), 64), r.n
				}
				run++
				if run == lim.MaxBeats+1 {
					t.unbounded = append(t.unbounded, Violation{Rule: RuleUnboundedWait, File: file, Line: firstLine})
					open = &t.unbounded[len(t.unbounded)-1]
				}
				if run > lim.MaxBeats && open != nil {
					open.Text = strconv.Itoa(run) + " wait beats in a row with no re-dispatch, past the ceiling of " +
						strconv.Itoa(lim.MaxBeats) + ", from \"" + first + "\". A wait that ran out means the deliverable is absent: re-dispatch, then stop."
				}
			case b.advancing():
				run, open = 0, nil
			}
		}
	}
}
