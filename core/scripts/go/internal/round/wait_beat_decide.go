package round

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The rules of one beat of a wait. A beat is one call: it looks, sleeps between looks for at most its quantum,
// and says what it found. The beats of one join are counted across calls, so that a wait always ends. Every
// threshold of the loop, of the count and of the extensions is in this file.

// The defaults, in seconds, and the variables that change them.
const (
	waitBeatQuantumSecs = 600
	waitBeatPollSecs    = 10
	waitBeatMarginSecs  = 10

	waitBeatQuantumEnv     = "AI_DLC_WAIT_BEAT_SECS"
	waitBeatPollEnv        = "AI_DLC_WAIT_POLL_SECS"
	waitBeatMarginEnv      = "AI_DLC_WAIT_MARGIN_SECS"
	waitBeatIdleEnv        = "AI_DLC_TEAMMATE_IDLE_SECS"
	waitBeatOpenRequestEnv = "AI_DLC_OPEN_REQUEST_SECS"
	waitBeatHungToolEnv    = "AI_DLC_HUNG_TOOL_SECS"
)

// The names of the records a join keeps for its count, each after the join's key. The count itself is a file
// named by the key alone.
const (
	waitBeatGrantsExt  = ".grants" // how many extensions the join has used
	waitBeatBoundExt   = ".bound"  // the most beats the count was counted against
	waitBeatArmExt     = ".arm"    // `<pid> <second>` of the newest beat that may extend itself
	waitBeatFailedHead = "failed-" // `failed-<agent>-<key>`: a beat of the join ended early for that agent
)

// waitBeatLimits is the numbers one beat runs under. Quantum is more than Poll and more than Reserve, and Poll
// and Max are at least 1, so every beat that is let into the loop sleeps at least once, and every wait ends: a
// call whose settings give anything else is refused.
type waitBeatLimits struct {
	Quantum int64 // seconds a beat may last
	Poll    int64 // seconds between two looks
	Reserve int64 // seconds before the quantum's end from which no new sleep begins
	Max     int   // beats before a join is spent; also the most extensions it can get
}

// waitBeatSeconds is a setting in seconds: def when it is empty, and otherwise one to nine digits, no 0 before
// them, and at least least. ok is false for anything else, and the number is then def.
func waitBeatSeconds(setting string, def, least int64) (n int64, ok bool) {
	if setting == "" {
		return def, true
	}
	if !waitDigits(setting) || len(setting) > 9 || len(setting) > 1 && setting[0] == '0' {
		return def, false
	}
	n, err := strconv.ParseInt(setting, 10, 64)
	if err != nil || n < least {
		return def, false
	}
	return n, true
}

// waitBeatMax is the most beats a setting gives: one to nine digits, at least 1. What is no whole number, or one
// too large to be meant, sets no bound, and the default stands. ok is false for every other spelling of a number
// below the default, and for 0 and less: the default would wait longer than the setting asks for.
func waitBeatMax(setting string) (max int, ok bool) {
	number := strings.TrimLeft(strings.TrimRight(setting, " \t"), " \t\n\v\f\r")
	less := waitHasPrefix(number, "-")
	if less || waitHasPrefix(number, "+") {
		number = number[1:]
	}
	if !waitDigits(number) {
		return steer.MaxBeatsDefault, true
	}
	for len(number) > 1 && number[0] == '0' {
		number = number[1:]
	}
	if less || number == "0" {
		return steer.MaxBeatsDefault, false
	}
	if len(number) > 9 {
		return steer.MaxBeatsDefault, true
	}
	n, err := strconv.Atoi(number)
	if err == nil && waitDigits(setting) && len(setting) <= 9 {
		return n, true
	}
	return steer.MaxBeatsDefault, err == nil && n >= steer.MaxBeatsDefault
}

// waitBeatLimitsOf reads the four settings. why says which of them no beat can run under, in one sentence; ""
// when one can. The default then stands for a setting that could not be read.
func waitBeatLimitsOf(quantum, poll, margin, max string) (l waitBeatLimits, why string) {
	bad := func(name, value, wants string) {
		if why == "" {
			why = name + " is '" + value + "', and it must be " + wants + "."
		}
	}
	var ok bool
	if l.Quantum, ok = waitBeatSeconds(quantum, waitBeatQuantumSecs, 2); !ok {
		bad(waitBeatQuantumEnv, quantum, "a number of seconds from 2 on")
	}
	if l.Poll, ok = waitBeatSeconds(poll, waitBeatPollSecs, 1); !ok {
		bad(waitBeatPollEnv, poll, "a number of seconds from 1 on")
	}
	if l.Reserve, ok = waitBeatSeconds(margin, waitBeatMarginSecs, 0); !ok {
		bad(waitBeatMarginEnv, margin, "a number of seconds")
	}
	if l.Max, ok = waitBeatMax(max); !ok {
		bad(steer.MaxBeatsEnv, max, "a number of beats from 1 on, in digits alone: a wait of no beat never waits")
	}
	if l.Reserve < l.Poll {
		l.Reserve = l.Poll
	}
	if l.Reserve >= l.Quantum && why == "" {
		why = "a beat of " + strconv.FormatInt(l.Quantum, 10) + " s (" + waitBeatQuantumEnv + ") holds no sleep: it must be longer than the time between two looks (" +
			waitBeatPollEnv + ") and than the margin (" + waitBeatMarginEnv + "), here " + strconv.FormatInt(l.Reserve, 10) + " s."
	}
	return l, why
}

// waitBeatCount reads a count: digits, and 0 for anything else. One too large to hold is past every bound.
func waitBeatCount(text string) int {
	if !waitDigits(text) {
		return 0
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return math.MaxInt
	}
	return n
}

// waitBeatBoundMoved says whether the join's count was counted against another bound than max. stored is the
// record's text, "" for none; its first line counts, blanks around it aside.
func waitBeatBoundMoved(stored string, max int) bool {
	if i := waitIndex(stored, "\n"); i >= 0 {
		stored = stored[:i]
	}
	word := ""
	for _, s := range waitWords(stored) {
		if s == "" {
			continue
		}
		if word != "" {
			return true
		}
		word = s
	}
	return word != "" && word != strconv.Itoa(max)
}

// waitBeatFailedName is the record of an early end for one agent and one join.
func waitBeatFailedName(agent, key string) string { return waitBeatFailedHead + agent + "-" + key }

// waitBeatFailedOf says whether name is such a record of the join under key, whatever the agent.
func waitBeatFailedOf(name, key string) bool {
	return len(name) > len(waitBeatFailedName("", key)) && waitHasPrefix(name, waitBeatFailedHead) && waitHasSuffix(name, "-"+key)
}

// What a beat does with a path that is not delivered before it sleeps.
const (
	waitBeatPending = "pending" // wait for it
	waitBeatGrant   = "grant"   // its beats are spent, and one more is given because work was seen
	waitBeatSpent   = "spent"   // its beats are spent
)

// waitBeatSweep decides that. count and grants are the join's own, moved says that something was written where
// its work is looked for, and live that the one joined agent took a turn inside the last beat, in a wait where
// that extends. byLive says the grant stands on the agent's turn alone.
func waitBeatSweep(count, grants, max int, moved, live bool) (act string, byLive bool) {
	switch {
	case count < max:
		return waitBeatPending, false
	case (moved || live) && grants < max:
		return waitBeatGrant, !moved
	}
	return waitBeatSpent, false
}

// waitBeatState is what the loop knows of its own beat.
type waitBeatState struct {
	Limits   waitBeatLimits
	Extends  bool  // a wait for one serial repair record: its agent's turns can extend this call
	Start    int64 // when the running quantum began
	Deadline int64 // from here on no new sleep begins
	Charged  bool  // the beat has been counted
	Unslept  bool  // the running quantum is an extension, and has held no sleep yet
}

// waitBeatSeen is what one look found.
type waitBeatSeen struct {
	Delivered bool // every path waited for is delivered
	Ended     bool // a dispatched agent ended, and no beat of its join has ended early for it yet

	// Read only when the step asks for it with waitBeatLook.
	Looked   bool
	Newest   bool             // no later beat of this join may extend itself
	Dispatch waitLiveDispatch // the one joined agent, read afresh
	Counted  bool             // the join's count is on record as a number
	Count    int              // that count
}

// What the loop does next.
const (
	waitBeatLook   = "look"   // read the agent, the newest beat and the count, and ask again
	waitBeatExtend = "extend" // count one more beat, and go on inside this call for one more quantum
	waitBeatEarly  = "early"  // end now, record for whom, and take this beat's charge back
	waitBeatStop   = "stop"   // end now
	waitBeatCharge = "charge" // count this beat, then sleep
	waitBeatSleep  = "sleep"
)

// waitBeatBegin is the state of a beat whose loop starts at now.
func waitBeatBegin(l waitBeatLimits, extends bool, now int64) waitBeatState {
	return waitBeatState{Limits: l, Extends: extends, Start: now, Deadline: now + l.Quantum - l.Reserve}
}

// waitBeatStep is the loop's one decision. A beat is counted with its first sleep: one that never sleeps costs
// nothing, and one whose first look took its whole length is counted and sleeps once all the same: without that
// it would end uncounted, and so would the next. An extension is a beat too, and sleeps before the next one. It is
// extended only when its agent took a turn after the running quantum began, only by the newest
// beat of the join, and never once the count has reached its bound or cannot be read.
func waitBeatStep(s waitBeatState, seen waitBeatSeen, now int64) (waitBeatState, string) {
	switch {
	case seen.Delivered:
		return s, waitBeatStop
	case !s.Charged && seen.Ended:
		return s, waitBeatEarly
	case !s.Charged:
		s.Charged = true
		return s, waitBeatCharge
	case s.Unslept && (now >= s.Deadline || !seen.Ended):
		s.Unslept = false
		return s, waitBeatSleep
	case now >= s.Deadline:
		switch {
		case !s.Extends:
			return s, waitBeatStop
		case !seen.Looked:
			return s, waitBeatLook
		case !seen.Newest || !seen.Counted || seen.Count >= s.Limits.Max || !waitLiveAdvanced(seen.Dispatch, s.Start):
			return s, waitBeatStop
		}
		s.Start, s.Deadline, s.Unslept = now, s.Deadline+s.Limits.Quantum, true
		return s, waitBeatExtend
	case seen.Ended:
		return s, waitBeatEarly
	}
	return s, waitBeatSleep
}

// waitBeatPlace is where a path stands, as text: an absolute one as it is, any other under root. prefix is
// what the wait puts before a relative target in its key.
func waitBeatPlace(root, prefix, path string) string {
	if !waitHasPrefix(path, "/") {
		path = prefix + path
	}
	if !waitHasPrefix(path, "/") {
		path = root + "/" + path
	}
	return path
}

// waitBeatNoTicks is a table cell without its backquotes.
func waitBeatNoTicks(cell string) string {
	var out []byte
	for i := 0; i < len(cell); i++ {
		if cell[i] != '`' {
			out = append(out, cell[i])
		}
	}
	return string(out)
}

// waitBeatRowNames says whether the agent's In-Flight row is open and names the delivered place. The first of
// its rows that is in flight is the one that counts.
func waitBeatRowNames(t record.InflightTable, agent, root, place string) bool {
	for _, r := range t.Rows {
		if !r.AfterHead || len(r.Cells) == 0 || waitWords(r.Cells[0])[0] != agent {
			continue
		}
		if status, ok := t.Cell(r, record.InflightStatusCell); !ok || status != record.InflightToken {
			continue
		}
		cell, _ := t.Cell(r, record.InflightDeliverableCell)
		cell = waitBeatNoTicks(cell)
		return cell != "" && waitBeatPlace(root, "", cell) == place
	}
	return false
}

// waitBeatNorm is a path as a mark file and a target are compared: from the root where it stands under one of
// roots. "" matches nothing: a path with a placeholder, a backslash or a `..` in it.
func waitBeatNorm(path, prefix string, roots []string) string {
	if waitHasPrefix(path, "./") {
		path = path[2:]
	}
	if !waitHasPrefix(path, "/") {
		path = prefix + path
	}
	for _, r := range roots {
		if waitHasPrefix(path, r+"/") {
			path = path[len(r)+1:]
			break
		}
	}
	if waitIndex(path, "<") >= 0 || waitIndex(path, `\`) >= 0 || waitIndex("/"+path+"/", "/../") >= 0 {
		return ""
	}
	return path
}

// waitBeatSeatBriefed says whether a dispatch is on record as a remediator's that was briefed to close target
// with a seat's mark.
func waitBeatSeatBriefed(row *record.SpawnRow, target, prefix string, roots []string) bool {
	if row == nil || row.Role != "remediator" || row.Mark != "rendered" || row.MarkFile == "" {
		return false
	}
	file := waitBeatNorm(row.MarkFile, "", roots)
	return file != "" && file == waitBeatNorm(target, prefix, roots)
}

// waitBeatNoShard says whether the row names no shard: no key, null, or a word that opens with none.
func waitBeatNoShard(row *record.SpawnRow) bool {
	raw := string(row.Fields["shard"])
	return raw == "" || raw == "null" || waitHasPrefix(raw, `"none`)
}

// waitBeatSerialRecord says whether target is a serial repair record by its name, `<x>-repair-p<digits>.md`
// outside every directory named shards.
func waitBeatSerialRecord(target, prefix string) bool {
	_, after, found := waitCutLast(waitBaseName(target), "-repair-p")
	const md = ".md"
	if !found || !waitHasSuffix(after, md) || !waitDigits(after[:len(after)-len(md)]) {
		return false
	}
	if !waitHasPrefix(target, "/") {
		target = "/" + prefix + target
	}
	return waitIndex(target, "/shards/") < 0
}

// waitBeatWord is a word of a command line as a shell reads it back.
// A word with a byte a terminal could act on is written in the form a shell opens with a dollar and a quote, each such
// byte by its number.
func waitBeatWord(s string) string {
	if base.ShownName(s) != s {
		out := "$'"
		for i := 0; i < len(s); i++ {
			switch c := s[i]; {
			case c < 0x20 || c >= 0x7f:
				out += fmt.Sprintf("\\%03o", c)
			case c == '\'' || c == '\\':
				out += "\\" + string(rune(c))
			default:
				out += string(rune(c))
			}
		}
		return out + "'"
	}
	safe := s != ""
	out := "'"
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || waitIndex("_-./:@%+=,", string(rune(c))) >= 0 && c < 0x80) {
			safe = false
		}
		if c == '\'' {
			out += `'\''`
			continue
		}
		out += s[i : i+1]
	}
	if safe {
		return s
	}
	return out + "'"
}

// waitBeatAgain is the caller's own wait started again from no count. dispatch, when it is not empty, stands
// for the dispatches and the instant the caller gave; more are words added at the end.
func waitBeatAgain(o waitOptions, dispatch string, more ...string) string {
	var words []string
	for _, p := range o.Paths {
		words = append(words, waitBeatWord(p))
	}
	words = append(words, WaitResetFlag)
	if dispatch != "" {
		words = append(words, WaitDispatchFlag, dispatch)
	} else {
		if o.Since != "" {
			words = append(words, WaitSinceFlag, o.Since)
		}
		for _, id := range o.Dispatch {
			words = append(words, WaitDispatchFlag, waitBeatWord(id))
		}
	}
	for _, p := range o.ProgressPaths {
		words = append(words, WaitProgressPathFlag, waitBeatWord(p))
	}
	for _, f := range []struct {
		on   bool
		flag string
	}{{o.OwnJob, WaitOwnJobFlag}, {o.Complete, WaitCompleteFlag}, {o.CompleteRepair, WaitCompleteRepairFlag}} {
		if f.on {
			words = append(words, f.flag)
		}
	}
	if o.ShardHeader != "" {
		words = append(words, WaitShardHeaderFlag, o.ShardHeader)
	}
	return WaitCommand(WaitVerb, append(words, more...)...)
}

// The words the beat's own lines open with.
const (
	waitBeatWordNonDelivery = "NON-DELIVERY"
	waitBeatWordProgress    = "PROGRESS"
	waitBeatWordComplete    = "BEAT COMPLETE"
)

// waitBeatOver is one path whose beats are spent.
type waitBeatOver struct {
	Target   string
	Delivery waitDelivery
	Working  bool // work was seen, and no extension is left

	Unrecorded bool // work was seen, and its extension could not be recorded, so none was given
}

// waitBeatOverLines is what a spent wait tells its caller. live is the reading of the one joined agent, and
// finished says that an agent's DISPATCH FINISHED block is printed under these lines. A file that is there is
// never called absent, and the bare advice to dispatch again is given only when no reading speaks against it.
func waitBeatOverLines(ask waitDeliverAsk, o waitOptions, over []waitBeatOver, live waitLiveDispatch, finished bool, max int) []string {
	var out []string
	o.Paths = nil // a command printed here starts the spent joins again, and no other path of the call
	for _, s := range over {
		o.Paths = append(o.Paths, s.Target)
	}
	closing := ask.Token != ""
	beats := " after " + strconv.Itoa(max) + " beats."
	absent, unchanged := false, false
	remake := o // the paths a new dispatch is to write: under a closing line, only those with no file
	if closing {
		remake.Paths = nil
	}
	for _, s := range over {
		head := waitBeatWordNonDelivery + " " + base.ShownName(s.Target) + " --"
		switch s.Delivery.Reason {
		case waitDeliverAbsent, waitDeliverUnarmed:
			absent = true
			if closing {
				remake.Paths = append(remake.Paths, s.Target)
			}
			out = append(out, head+" absent"+beats)
		case waitDeliverUnchanged:
			unchanged = true
			out = append(out, head+beats, WaitWordUnchanged+" "+base.ShownName(s.Target)+" -- present, not modified since the join armed")
		case waitDeliverUnreadable:
			out = append(out, head+beats, WaitWordUnfinished+" "+base.ShownName(s.Target)+" -- present, and it cannot be read: "+s.Delivery.Why)
		default:
			out = append(out, head+beats, waitDeliverLine(ask, s.Target, s.Delivery))
		}
	}
	if closing {
		out = append(out,
			"  UNFINISHED or UNSETTLED is NOT absence: a file was written. Read it before you decide: its findings are",
			"  real whether or not it was closed, and a re-dispatch over it discards them.")
	}
	if unchanged {
		out = append(out,
			"  UNCHANGED is NOT absence either: the file is on disk and was not written during this join. A record that is",
			"  appended to only at the end looks like this while its writer still works, and so does a file left by earlier",
			"  work. Read it, and the teammate's own last turns, before you decide.")
	}
	for _, s := range over {
		if s.Unrecorded {
			out = append(out, "  NOTE: "+base.ShownName(s.Target)+" still shows work, and its wait was not extended only because the extension could not be",
				"  recorded. Its writer may still be working: read its work before you decide, and make the counts writable.")
		}
	}
	if live.Class == waitLiveNone || live.Class == waitLiveStopped {
		for _, s := range over {
			if !s.Working {
				continue
			}
			line := "  Decide: re-dispatch, or start the wait again once you have read the work and judged it close."
			if o.OwnJob {
				line = "  It is your own job: do what the OWN JOB lines below say."
			}
			out = append(out, "  NOTE: "+base.ShownName(s.Target)+" still shows work, but all "+strconv.Itoa(max)+" extensions are spent. A teammate that keeps",
				"  writing and does not deliver is a hang, and a wait must end.", line)
		}
	}
	missing := absent || !closing
	switch {
	case live.Class == waitLiveLive || live.Class == waitLiveRecent || live.Class == waitLiveWedged,
		live.Class == waitLiveStopped && missing:
		out = append(out, waitLiveDispatchLines(live, o.CompleteRepair, waitBeatAgain(o, ""))...)
	case o.OwnJob:
		log := "the log it writes"
		for i, p := range o.ProgressPaths {
			if i == 0 {
				log = base.ShownName(p)
			} else {
				log += ", " + base.ShownName(p)
			}
		}
		out = append(out,
			"  OWN JOB: this file is your own background job's. Never re-dispatch or re-run the job, and do not wait again.",
			"  A job that changes an environment (a deploy, a migration) is never stopped: read the tail of its log, send",
			"  BLOCKED with that tail to main (SendMessage), and end the turn. Any other own job: stop it by its own",
			"  background task id, never by pattern, read the tail of its log ("+log+"), send",
			"  BLOCKED with that tail to main (SendMessage), and end the turn.")
	case missing && !finished:
		out = append(out,
			"  A deliverable that was not written is Rule 20 non-delivery. Re-dispatch the teammate ONCE, then wait with",
			"    "+waitBeatAgain(remake, "<the new dispatch's id>"),
			"  and if it fails again, HARD_BLOCK.")
	}
	if o.OwnJob {
		return out
	}
	out = append(out, "  Do NOT keep beating on a spent wait: a wait never runs forever (Rule 29).")
	if len(o.ProgressPaths) == 0 && !closing && live.Class != waitLiveWedged {
		out = append(out,
			"  Before you re-dispatch: a spent count is no evidence of death. If the teammate may still be working, start the",
			"  wait again with the place it writes in, and it is extended while something is written there:",
			"    "+waitBeatAgain(o, "", WaitProgressPathFlag, "<its worktree>"))
	}
	return out
}
