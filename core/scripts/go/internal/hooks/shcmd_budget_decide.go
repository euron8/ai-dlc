package hooks

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// What the foreground-budget check decides from one Bash call. A command is judged twice: over the segments
// the shared reader gives, and over the raw text, heredoc bodies and quoted arguments included, because a
// text another shell will run stands there as data. Either one refuses.

// shcmdCall is the part of a Bash call this check judges.
type shcmdCall struct {
	Command    string
	Timeout    float64 // whole milliseconds, rounded up; meaningful with HasTimeout
	HasTimeout bool
	Background bool // run_in_background is true
	Agent      bool // a subagent issues the call
}

// shcmdVerdict is what the call is, before any budget is read.
type shcmdVerdict int

const (
	shcmdNothing  shcmdVerdict = iota // no objection, whatever the budget
	shcmdWaiter                       // a waiter behind a shell `&`
	shcmdRepair                       // a repair beat in the foreground
	shcmdSnapshot                     // a shell write of the snapshot
	shcmdUnread                       // too deep to read whole, and it names a waiter or the snapshot
	shcmdBudgeted                     // held to the budget
)

// shcmdPush says how a push that is not the bare push stands in the command.
type shcmdPush int

const (
	shcmdNoPush    shcmdPush = iota // the command does not start with a push
	shcmdPushFirst                  // it does
	shcmdPushMoved                  // it does, behind a cd or with git's own -C
)

// shcmdCallOf reads a Bash call's tool input. ok is false when the input is no JSON object. A command that is
// not a string is judged as its JSON text; an absent one is empty.
func shcmdCallOf(p Payload) (c shcmdCall, ok bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal(p.ToolInput, &in) != nil || in == nil {
		return c, false
	}
	if text, isText := shcmdCommand(p); isText {
		c.Command = text
	} else if raw := string(in["command"]); raw != "null" && raw != "false" {
		c.Command = raw
	}
	c.Background = string(in["run_in_background"]) == "true"
	c.Agent = p.AgentID != ""
	if raw := string(in["timeout"]); raw != "" && (raw[0] == '-' || base.IsDigitC(raw[0])) {
		// A number too large for a float reads as infinite, which is over every budget.
		v, _ := strconv.ParseFloat(raw, 64)
		c.Timeout, c.HasTimeout = math.Max(0, math.Ceil(v)), true
	}
	return c, true
}

// shcmdBudgetJudge says what the call is; push and poll are set for shcmdBudgeted only.
func shcmdBudgetJudge(c shcmdCall) (v shcmdVerdict, push shcmdPush, poll bool) {
	cmd, segs, unread := shcmdRead(c.Command)
	scan := newShcmdScan(c.Command)
	switch {
	case shcmdBackgrounded(scan, segs):
		return shcmdWaiter, 0, false
	case !c.Background && shcmdRepairBeat(scan, segs):
		return shcmdRepair, 0, false
	case !shcmdSanctioned(c.Command, cmd, segs, unread) && shcmdSnapshotWrite(scan, segs):
		return shcmdSnapshot, 0, false
	case unread && shcmdNamesSubject(c.Command):
		return shcmdUnread, 0, false
	}
	if c.Background || !c.HasTimeout || steer.BarePush(c.Command) {
		return shcmdNothing, 0, false
	}
	if c.Agent {
		if poll = shcmdPoll(scan, segs) || unread && strings.Contains(c.Command, "sleep"); !poll {
			return shcmdNothing, 0, false
		}
	}
	return shcmdBudgeted, shcmdPushOf(segs), poll
}

// shcmdOver says whether a declared timeout is over a budget in seconds. One at the budget is not.
func shcmdOver(timeout float64, budget int) bool { return timeout > float64(budget)*1000 }

// shcmdNamesSubject says whether the text names a waiter or the snapshot at all.
func shcmdNamesSubject(command string) bool {
	return strings.Contains(command, shcmdOldWait) || strings.Contains(command, shcmdEntry) && strings.Contains(command, "wait") || len(shcmdSnapNames(command)) > 0
}

// shcmdPushOf says whether the command's first simple command, after any leading cd, is a git push.
func shcmdPushOf(segs []FrameShellSeg) shcmdPush {
	moved := false
	for _, s := range segs {
		if s.Depth > 0 || s.InC {
			continue
		}
		if s.Prog() == "cd" {
			moved = true
			continue
		}
		sub, global, _, ok := FrameShellGit(s)
		if !ok || sub != "push" {
			return shcmdNoPush
		}
		if moved || shcmdHas(global, "-C") {
			return shcmdPushMoved
		}
		return shcmdPushFirst
	}
	return shcmdNoPush
}

// shcmdBackgrounded says whether a waiter runs behind a lone `&`: the verb when the `&` backgrounds the
// pipeline, the chain or the group it stands in; an old script when its own segment ends in the `&`, or when
// it is piped or closes a group behind one and is no quick call.
func shcmdBackgrounded(scan *shcmdScan, segs []FrameShellSeg) bool {
	for _, s := range segs {
		if _, ok := shcmdVerb(s, round.WaitVerb); ok && s.Bg {
			return true
		}
		if args, ok := shcmdOld(s, shcmdOldWait); ok && (s.After == "&" || s.Bg && (s.After == "|" || s.After == ")") &&
			!shcmdHas(args, shcmdOldFlagDispatch) && !shcmdHas(args, shcmdOldFlagStatus)) {
			return true
		}
	}
	dead := make([]bool, len(scan.src)+1)
	for _, end := range append(scan.runs(scan.oldWait), scan.runs(scan.roundWait)...) {
		if scan.backgrounded(end, dead) {
			return true
		}
	}
	return false
}

// shcmdRepairBeat says whether a waiter is called with the repair flag and is no quick call (help, or an old
// script's status).
func shcmdRepairBeat(scan *shcmdScan, segs []FrameShellSeg) bool {
	for _, s := range segs {
		args, verb := shcmdVerb(s, round.WaitVerb)
		old := false
		if !verb {
			args, old = shcmdOld(s, shcmdOldWait)
		}
		if (verb || old) && shcmdHas(args, round.WaitCompleteRepairFlag) && !shcmdHas(args, "--help") && !shcmdHas(args, "-h") &&
			!(old && shcmdHas(args, shcmdOldFlagStatus)) {
			return true
		}
	}
	return scan.repair(scan.runs(scan.oldWait), "--help", "-h", shcmdOldFlagStatus) || scan.repair(scan.runs(scan.roundWait), "--help", "-h")
}

// shcmdPoll says whether the command is a poll: a loop that sleeps, or a sleep of 30 seconds or more.
func shcmdPoll(scan *shcmdScan, segs []FrameShellSeg) bool {
	for _, s := range segs {
		if s.Prog() == "sleep" && (s.Loops > 0 || shcmdSleepSeconds(s.Words[1:]) >= shcmdLongSleep) {
			return true
		}
	}
	return scan.poll()
}

// shcmdLongSleep is the shortest single sleep, in seconds, that counts as a poll.
const shcmdLongSleep = 30

// shcmdSleepSeconds adds up a sleep's arguments: digits, an optional fraction, an optional s, m, h or d. A
// word of any other form adds nothing.
func shcmdSleepSeconds(args []FrameShellWord) float64 {
	total := 0.0
	for _, a := range args {
		t := a.Text
		if t == "infinity" || t == "inf" {
			return math.Inf(1)
		}
		unit := 1.0
		if t != "" {
			switch t[len(t)-1] {
			case 's':
				t = t[:len(t)-1]
			case 'm':
				t, unit = t[:len(t)-1], 60
			case 'h':
				t, unit = t[:len(t)-1], 3600
			case 'd':
				t, unit = t[:len(t)-1], 86400
			}
		}
		number := t != ""
		for i := 0; i < len(t); i++ {
			number = number && (base.IsDigitC(t[i]) || t[i] == '.')
		}
		if !number {
			continue
		}
		v, _ := strconv.ParseFloat(t, 64)
		total += v * unit
	}
	return total
}

// shcmdScan reads the raw command text: what stands at a command position, in a heredoc body or a quoted
// argument as well. Every walk visits a place at most once for one question, so the work is linear in the
// text; steps counts it for the test that holds that.
type shcmdScan struct {
	src   string
	steps int
	plain []int // the first place at or after i that holds a blank, a newline or one of ;&|()<>"'
	value []int // the first place at or after i that holds a blank, a newline or one of ;&|
	blank []int // the first place at or after i that holds no blank
	at    []shcmdAt
}

// shcmdAt is a command position: from is what opened it, word where its first word starts.
type shcmdAt struct{ from, word int }

func newShcmdScan(src string) *shcmdScan {
	n := len(src)
	s := &shcmdScan{src: src, plain: make([]int, n+1), value: make([]int, n+1), blank: make([]int, n+1)}
	s.plain[n], s.value[n], s.blank[n] = n, n, n
	for i := n - 1; i >= 0; i-- {
		s.steps++
		s.plain[i], s.value[i], s.blank[i] = s.plain[i+1], s.value[i+1], i
		switch src[i] {
		case ' ', '\t':
			s.plain[i], s.value[i], s.blank[i] = i, i, s.blank[i+1]
		case '\n', ';', '&', '|':
			s.plain[i], s.value[i] = i, i
		case '(', ')', '<', '>', '"', '\'':
			s.plain[i] = i
		}
	}
	// A command position is the start, or what follows ; & | ( a newline, or the word then, do or else.
	ready, from := true, 0
	for i := 0; i < n; i++ {
		s.steps++
		switch c := src[i]; {
		case c == ';' || c == '&' || c == '|' || c == '\n' || c == '(':
			ready, from = true, i
		case base.IsBlank(c):
		default:
			if i == 0 || strings.IndexByte(" \t;\n", src[i-1]) >= 0 {
				if w := s.word(i, "then", "do", "else"); w > 0 && i+w < n && strings.IndexByte(" \t\n", src[i+w]) >= 0 {
					ready, from = true, max(i-1, 0)
					i += w - 1
					continue
				}
			}
			if ready {
				s.at, ready = append(s.at, shcmdAt{from, i}), false
			}
		}
	}
	return s
}

// word is the length of the first of the words the text has at i, 0 for none.
func (s *shcmdScan) word(i int, words ...string) int {
	for _, w := range words {
		if strings.HasPrefix(s.src[i:], w) {
			return len(w)
		}
	}
	return 0
}

// in says whether i holds one of the bytes; the end of the text is no byte.
func (s *shcmdScan) in(i int, set string) bool {
	return i >= 0 && i < len(s.src) && strings.IndexByte(set, s.src[i]) >= 0
}

// closing is where the quote opened at i closes on its own line, -1 when it does not.
func (s *shcmdScan) closing(i int) int {
	for k := i + 1; k < len(s.src) && s.src[k] != '\n'; k++ {
		s.steps++
		if s.src[k] == s.src[i] {
			return k
		}
	}
	return -1
}

func shcmdIdent(b byte) bool { return base.IsAlphaC(b) || base.IsDigitC(b) || b == '_' }

// runs lists the places right after each program at a command position, or behind nohup, env, exec, bash, sh
// and assignments, that match takes.
func (s *shcmdScan) runs(match func(i int) int) []int {
	var out []int
	seen := make([]bool, len(s.src)+1)
	for _, at := range s.at {
		for i := at.word; i < len(s.src) && !seen[i]; {
			s.steps++
			seen[i] = true
			if end := match(i); end > 0 {
				out = append(out, end)
			}
			next := -1
			if w := s.word(i, "nohup", "env", "exec", "bash", "sh"); w > 0 && s.in(i+w, " \t") {
				next = s.blank[i+w]
			} else if !base.IsDigitC(s.src[i]) {
				k := i
				for k < len(s.src) && shcmdIdent(s.src[k]) {
					s.steps++
					k++
				}
				if k > i && s.in(k, "=") && s.in(s.value[k+1], " \t") {
					next = s.blank[s.value[k+1]]
				}
			}
			if next < 0 {
				break
			}
			i = next
		}
	}
	return out
}

// program is the end of the program word at i, a quote around it included, when it ends in name; whole asks
// that name be the last part of the path.
func (s *shcmdScan) program(i int, name string, whole bool) int {
	if s.in(i, `"'`) {
		i++
	}
	end := s.plain[i]
	word := s.src[i:end]
	if !strings.HasSuffix(word, name) || (whole && word != name && word[len(word)-len(name)-1] != '/') {
		return 0
	}
	if s.in(end, `"'`) {
		end++
	}
	return end
}

// ends says whether a word may end at i.
func (s *shcmdScan) ends(i int) bool { return i == len(s.src) || s.in(i, " \t\n;&|)<>") }

func (s *shcmdScan) oldWait(i int) int {
	if end := s.program(i, shcmdOldWait, false); end > 0 && s.ends(end) {
		return end
	}
	return 0
}

func (s *shcmdScan) roundWait(i int) int {
	end := s.program(i, shcmdEntry, true)
	if end == 0 {
		return 0
	}
	for _, w := range base.FieldsBlank(round.WaitVerb) {
		if !s.in(end, " \t") || s.word(s.blank[end], w) == 0 {
			return 0
		}
		end = s.blank[end] + len(w)
	}
	if !s.ends(end) {
		return 0
	}
	return end
}

// backgrounded says whether the segment that goes on at j ends in a lone `&`. Quoted words, `$( )` with no
// parenthesis inside, redirections and a `|` are passed over, and so is what closes the groups around it.
// dead marks the places already found to lead to none.
func (s *shcmdScan) backgrounded(j int, dead []bool) bool {
	n := len(s.src)
	for j < n && !dead[j] {
		s.steps++
		dead[j] = true
		switch c := s.src[j]; {
		case c == '"' || c == '\'':
			k := s.closing(j)
			if k < 0 {
				return false
			}
			j = k + 1
		case c == '$' && s.in(j+1, "("):
			k := j + 2
			for k < n && !s.in(k, "()\n") {
				s.steps++
				k++
			}
			if !s.in(k, ")") {
				return false
			}
			j = k + 1
		case c == '<' || c == '>':
			for s.in(j, "<>") {
				s.steps++
				j++
			}
			if s.in(j, "&") {
				for j++; s.in(j, "0123456789-"); j++ {
					s.steps++
				}
			}
		case c == '&' && s.in(j+1, ">"):
			j += 2
			if s.in(j, ">") {
				j++
			}
		case c == '&':
			return !s.in(j+1, "&")
		case c == '|':
			if s.in(j+1, "|&") {
				return false
			}
			j++
		case c == ')':
			for s.in(j, " \t)") {
				s.steps++
				j++
			}
			return s.in(j, "&") && !s.in(j+1, "&>")
		case c == ';' || c == '\n' || c == '(':
			return false
		default:
			j++
		}
	}
	return false
}

// repair says whether the segment after one of the places holds the repair flag, inside a quoted word as well,
// and none of the quick flags as a word of its own.
func (s *shcmdScan) repair(ends []int, quick ...string) bool {
	if len(ends) == 0 {
		return false
	}
	var flags []int // where the repair flag stands, behind a blank
	for i := 0; i < len(s.src); {
		s.steps++
		k := strings.Index(s.src[i:], round.WaitCompleteRepairFlag)
		if k < 0 {
			break
		}
		i += k
		end := i + len(round.WaitCompleteRepairFlag)
		if s.in(i-1, " \t") && (end == len(s.src) || s.in(end, " \t\n;&|()\"'")) {
			flags = append(flags, i)
		}
		i = end
	}
	const known, has, quiet = 1, 2, 4
	memo := make([]uint8, len(s.src)+1)
	n := len(s.src)
	for _, end := range ends {
		type step struct {
			at   int
			bits uint8
		}
		var path []step
		j, bits := end, uint8(0)
		for {
			if j >= n || s.in(j, ";&|\n()") && !(j > 0 && s.src[j-1] == '$' && s.src[j] == '(') {
				break
			}
			if memo[j]&known != 0 {
				bits = memo[j]
				break
			}
			s.steps++
			next := j + 1
			var here uint8
			switch {
			case s.in(j, `"'`):
				k := s.closing(j)
				if k < 0 {
					next = -1
				} else {
					next = k + 1
				}
			case s.in(j, "$") && s.in(j+1, "("):
				k := j + 2
				for k < n && !s.in(k, "()\n") {
					s.steps++
					k++
				}
				if s.in(k, ")") {
					next = k + 1
				} else {
					next = -1
				}
			case s.in(j, "-") && s.in(j-1, " \t"):
				if w := s.flagAt(j, quick); w {
					here |= quiet
				}
			}
			if next < 0 {
				break
			}
			if f := sort.SearchInts(flags, j); f < len(flags) && flags[f] < next {
				here |= has
			}
			path = append(path, step{j, here})
			j = next
		}
		for i := len(path) - 1; i >= 0; i-- {
			bits |= path[i].bits
			memo[path[i].at] = bits | known
		}
		if bits&has != 0 && bits&quiet == 0 {
			return true
		}
	}
	return false
}

// flagAt says whether one of the flags stands at i as a whole word.
func (s *shcmdScan) flagAt(i int, flags []string) bool {
	for _, f := range flags {
		if strings.HasPrefix(s.src[i:], f) && (i+len(f) == len(s.src) || s.in(i+len(f), " \t\n;&|)")) {
			return true
		}
	}
	return false
}

// poll says whether a sleep of shcmdLongSleep seconds or more, or a sleep inside a loop, stands at a
// command position. A loop ends at the word done after a separator, never at a done inside its condition.
func (s *shcmdScan) poll() bool {
	var ends []int
	for i := 0; i < len(s.src); i++ {
		s.steps++
		if s.in(i, ";&|\n") {
			k := s.blank[i+1]
			if s.word(k, "done") > 0 && (k+4 == len(s.src) || s.in(k+4, " \t;&|)<>\n")) {
				ends = append(ends, i)
			}
		}
	}
	var bodies []int // where the text of each loop starts
	loop, lastEnd := -1, -1
	for _, at := range s.at {
		s.steps++
		if w := s.word(at.word, "until", "while", "for"); w > 0 && s.in(at.word+w, " \t") {
			bodies = append(bodies, at.word+w+1)
			continue
		}
		if s.word(at.word, "sleep") == 0 {
			continue
		}
		k := at.word + len("sleep")
		if k < len(s.src) && !s.in(k, " \t\n") {
			continue
		}
		for len(bodies) > 0 && bodies[0] <= at.from {
			s.steps++
			loop, bodies = bodies[0], bodies[1:]
		}
		for len(ends) > 0 && ends[0] < at.from {
			s.steps++
			lastEnd, ends = ends[0], ends[1:]
		}
		if loop >= 0 && lastEnd < loop {
			return true
		}
		if k == len(s.src) {
			continue
		}
		// The digits, leading zeros off: three or more, or two from the threshold up.
		k = s.blank[k]
		for s.in(k, "0") {
			s.steps++
			k++
		}
		d := k
		for k < len(s.src) && base.IsDigitC(s.src[k]) {
			s.steps++
			k++
		}
		if seconds, _ := strconv.ParseFloat(s.src[d:k], 64); seconds >= shcmdLongSleep {
			return true
		}
	}
	return false
}
