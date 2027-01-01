package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// One beat of a wait. It exits 0 when it ran, whether or not everything is delivered, 1 when a path's beats are
// spent, and 2 when it was refused. A call refused before its beat arms no join. A beat whose count cannot be
// read or written is refused too, even where its call has already taken a delivered path: no beat may go on that
// nothing counts. What it charged is taken back, and its joins stay armed: another wait may be on them by then.

// The words of the two refusals that are the beat's alone; the others are the status's.
const (
	waitBeatRefusedProgress = "progress" // a progress path cannot be watched
	waitBeatRefusedState    = "state"    // the counts cannot be read or written, so nothing would end the wait
)

// waitBeatPath is one path of the call.
type waitBeatPath struct {
	Target  string
	Key     string // the name its join is kept under
	Base    string // the count's file; every other record of the join is this and a name
	join    *waitJoined
	last    waitDelivery
	spent   bool
	charged bool // this beat's quantum is in the count, written there by this process
	ended   bool // its delivery was said and its join is over
}

// waitBeat is one call.
type waitBeat struct {
	w     base.World
	o     waitOptions
	ask   waitDeliverAsk
	lim   waitBeatLimits
	eyes  *waitBeatEyes
	lease *waitLease
	paths []*waitBeatPath
	early map[string]bool // the agents this beat ended early for
	given map[string]bool // the agents whose early end could not be recorded: the beat goes on

	wrong   bool // a count could not be put back
	chained bool // another wait was started by this one's shell call
}

// waitRun refuses what the call's own words decide before it writes anything. The lease comes next, and only then
// what may take long: the ledger, the transcripts and the paths. A call refused after that takes away the
// directories it made.
func waitRun(w base.World, args []string) base.Result {
	refuse := func(word, text string) base.Result {
		fmt.Fprintf(w.Stderr, "REFUSED: %s: %s No beat ran, and this call armed no join.\n", WaitVerb, base.ShownName(text))
		return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: word}}
	}
	refuseAs := func(err error) base.Result {
		word := waitStatusRefusedUsage
		var r waitStatusRefusal
		if errors.As(err, &r) {
			word = r.Word
		}
		return refuse(word, err.Error())
	}
	o, why := waitArgs(WaitVerb, args)
	if why != "" {
		return refuse(waitStatusRefusedUsage, why)
	}
	lim, why := waitBeatLimitsRead(w)
	if why != "" {
		return refuse(waitStatusRefusedUsage, why)
	}
	b := &waitBeat{w: w, lim: lim, early: map[string]bool{}, given: map[string]bool{}}
	ask, err := waitDeliverAskWords(w, o)
	if err != nil {
		return refuseAs(err)
	}
	b.ask = ask
	if why := b.name(o); why != "" {
		return refuse(waitStatusRefusedUsage, why)
	}
	if why := waitProgressRefusal(w, o.ProgressPaths); why != "" {
		return refuse(waitBeatRefusedProgress, why)
	}

	absent := append(waitDirsAbsent(w, b.ask.dir), waitDirsAbsent(w, waitLeaseDir(w))...)
	b.lease = waitLeaseOpen(w, b.lim.Poll)
	leave := func() {
		b.lease.Close()
		for _, dir := range absent {
			_ = w.FS.Remove(dir) // one that holds something is another wait's by now, and stays
		}
	}
	common := new(string) // handed to both readers of this wait
	ask, rows, err := waitDeliverAskDispatch(w, o, b.ask, common)
	if err != nil {
		leave()
		return refuseAs(err)
	}
	b.ask = ask
	b.eyes = waitBeatEyesOf(w, b.o, rows, common)
	why = b.unread()
	if why == "" {
		why = b.prepare()
	}
	if why != "" {
		leave()
		return refuse(waitBeatRefusedState, why)
	}
	b.chained = waitChainCheck(w, b.lim.Quantum)
	return b.run()
}

// waitDirsAbsent is what making dir would make: dir and the directories above it that are not there, the
// deepest first.
func waitDirsAbsent(w base.World, dir string) []string {
	var out []string
	for dir != "" {
		if _, err := w.FS.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		out = append(out, dir)
		up, _, found := waitCutLast(dir, "/")
		if !found {
			break
		}
		dir = up
	}
	return out
}

// name takes the paths, each the only one of its join: a path given twice is refused.
func (b *waitBeat) name(o waitOptions) (refusal string) {
	b.o = o
	seen := map[string]bool{}
	for _, t := range o.Paths {
		key := waitKey(b.ask.prefix, t)
		if seen[key] {
			return fmt.Sprintf("the path '%s' is given twice. Give each path once.", base.ShownName(t))
		}
		seen[key] = true
		b.paths = append(b.paths, &waitBeatPath{Target: t, Key: key, Base: waitJoinedBase(b.ask, t)})
	}
	return ""
}

func (b *waitBeat) say(lines ...string) {
	for _, l := range lines {
		fmt.Fprintln(b.w.Stdout, l)
	}
}

// put writes one record and says whether it is written.
func (b *waitBeat) put(path, text string) bool {
	if err := b.w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		fmt.Fprintf(b.w.Stderr, "WARN: %s: could not write %s: %v\n", WaitVerb, base.ShownName(path), err)
		return false
	}
	return true
}

// count is a path's beats so far, and grants its extensions. An error is a record that cannot be read: it is no 0.
func (b *waitBeat) count(p *waitBeatPath) (int, error) { return waitBeatCounted(b.w, p.Base) }
func (b *waitBeat) grants(p *waitBeatPath) (int, error) {
	return waitBeatCounted(b.w, p.Base+waitBeatGrantsExt)
}

func waitBeatCounted(w base.World, path string) (int, error) {
	was, err := waitBeatWasOf(w, path)
	return waitBeatCount(strings.TrimRight(string(was.data), "\n")), err
}

// waitBeatWas is a record as it was before this process wrote it.
type waitBeatWas struct {
	path  string
	data  []byte
	there bool
}

// waitBeatWasOf reads a record. One that is there and cannot be read, or holds a NUL byte, is an error: what it
// says would be lost.
func waitBeatWasOf(w base.World, path string) (waitBeatWas, error) {
	was, err := waitBeatBytesOf(w, path)
	if err == nil && bytes.IndexByte(was.data, 0) >= 0 {
		err = errors.New(base.ShownName(path) + " holds a NUL byte")
	}
	return was, err
}

// waitBeatBytesOf reads a record whose text does not matter: one that is started again.
func waitBeatBytesOf(w base.World, path string) (waitBeatWas, error) {
	st, err := w.FS.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return waitBeatWas{path: path}, nil
	case err != nil:
		return waitBeatWas{}, err
	case !st.IsRegular:
		return waitBeatWas{}, errors.New(base.ShownName(path) + " is no plain file")
	}
	data, err := w.FS.ReadFile(path)
	return waitBeatWas{path: path, data: data, there: true}, err
}

// waitBeatHolds says whether a record still says what this process wrote: where it does not, another wait has
// written to it since. An error is a record that cannot be read: nobody knows then whose it is.
func waitBeatHolds(w base.World, path, wrote string) (bool, error) {
	now, err := waitBeatBytesOf(w, path)
	return err == nil && now.there && string(now.data) == wrote, err
}

// back puts the record back as it was.
func (r waitBeatWas) back(w base.World) error {
	if !r.there {
		return w.FS.Remove(r.path)
	}
	return w.FS.WriteFile(r.path, r.data, 0o644)
}

// drop removes the records the beat keeps for a join: its count, its bound, and what dropSide removes. No other
// join's record is touched.
func (b *waitBeat) drop(p *waitBeatPath) {
	waitJoinedDrop(b.w, p.Base)
	waitJoinedDrop(b.w, p.Base+waitBeatBoundExt)
	b.dropSide(p)
}

// dropSide removes a join's mark, its extensions, its newest beat and its early ends.
func (b *waitBeat) dropSide(p *waitBeatPath) {
	for _, ext := range []string{waitProgressMarkTail, waitBeatGrantsExt, waitBeatArmExt} {
		waitJoinedDrop(b.w, p.Base+ext)
	}
	names, err := b.w.FS.ReadDir(b.ask.dir)
	if err != nil {
		fmt.Fprintf(b.w.Stderr, "WARN: %s: could not list %s, so the early ends counted for %s stay: %v\n", WaitVerb, base.ShownName(b.ask.dir), base.ShownName(p.Target), err)
	}
	for _, name := range names {
		if waitBeatFailedOf(name, p.Key) {
			waitJoinedDrop(b.w, b.ask.dir+"/"+name)
		}
	}
}

// prepare starts a join again when it was told to, and drops a count that was counted against another bound:
// that count says nothing about this one. The join's instant stays. The bound of every path is
// written first, so that a directory that takes no writes is refused: there no wait would end. A count that stands
// is not written here: another wait may count its beat between a read and a write. A refusal puts back what was
// written, and nothing else has been removed by then.
func (b *waitBeat) prepare() (refusal string) {
	if err := b.w.FS.Mkdir(b.ask.dir, 0o755); err != nil {
		return fmt.Sprintf("the counts cannot be kept in %s, so nothing would end this wait: %v.", base.ShownName(b.ask.dir), err)
	}
	type put struct {
		old   waitBeatWas
		wrote string
	}
	var was []put
	var gone []string // records started again whose text could not be read
	var keep func(p *waitBeatPath, err error) (refusal string)
	write := func(p *waitBeatPath, path string, n int) (refusal string) {
		read := waitBeatWasOf
		if b.o.Reset {
			read = waitBeatBytesOf
		}
		old, err := read(b.w, path)
		lost := err != nil && b.o.Reset // what it held is not wanted, and cannot be put back
		if err == nil || lost {
			text := strconv.Itoa(n)
			if err = b.w.FS.WriteFile(path, []byte(text), 0o644); err == nil {
				if lost {
					gone = append(gone, path)
				} else {
					was = append(was, put{old, text})
				}
				return ""
			}
		}
		return keep(p, err)
	}
	keep = func(p *waitBeatPath, err error) (refusal string) {
		refusal = fmt.Sprintf("the count of %s cannot be kept, so nothing would end this wait: %v.", base.ShownName(p.Target), err)
		for i := len(was) - 1; i >= 0; i-- {
			ok, err := waitBeatHolds(b.w, was[i].old.path, was[i].wrote)
			if ok {
				err = was[i].old.back(b.w)
			}
			if err != nil {
				refusal += fmt.Sprintf(" %s could not be put back as it was: %v.", base.ShownName(was[i].old.path), err)
			}
		}
		for _, path := range gone {
			refusal += fmt.Sprintf(" What %s held could not be read, and it is started again.", base.ShownName(path))
		}
		return refusal
	}
	moved := map[*waitBeatPath]bool{}
	for _, p := range b.paths {
		bound := p.Base + waitBeatBoundExt
		if !b.o.Reset {
			stored, err := waitBeatWasOf(b.w, bound)
			if err == nil && !stored.there {
				// one record for every join: read when a join has none, never written
				stored, err = waitBeatWasOf(b.w, b.ask.dir+"/"+waitBeatBoundExt)
			}
			if err == nil {
				moved[p] = waitBeatBoundMoved(strings.TrimRight(string(stored.data), "\n"), b.lim.Max)
				_, err = b.count(p)
			}
			if err != nil {
				return keep(p, err)
			}
		}
		if why := write(p, bound, b.lim.Max); why != "" {
			return why
		}
		if !b.o.Reset && !moved[p] {
			continue // another wait may count its beat at any moment
		}
		if why := write(p, p.Base, 0); why != "" {
			return why
		}
	}
	for _, p := range b.paths {
		switch {
		case b.o.Reset:
			waitJoinedReset(b.w, b.ask, p.Target)
			b.dropSide(p)
		case moved[p]:
			for _, ext := range []string{waitProgressMarkTail, waitBeatGrantsExt, waitJoinedSettleExt} {
				waitJoinedDrop(b.w, p.Base+ext)
			}
		}
	}
	return ""
}

// deliver says that a path is delivered and ends its join.
func (b *waitBeat) deliver(p *waitBeatPath) {
	p.ended = true
	b.say(waitDeliverLine(b.ask, p.Target, p.last))
	waitBeatFlip(b.eyes, p.Target)
	if line := waitDeliverRevisedLine(b.w, b.ask, p.join); line != "" {
		b.say(line)
	}
	waitJoinedConsume(b.w, p.join, p.last)
	b.drop(p)
}

func (b *waitBeat) poll(p *waitBeatPath) bool {
	p.last = waitDeliverPoll(b.w, b.ask, p.join)
	return p.last.Class == WaitClassDelivered
}

// moved looks for work on a path's join, since its mark.
func (b *waitBeat) moved(p *waitBeatPath) bool {
	switch {
	case b.ask.Token != "":
		seen := waitProgressTarget(b.w, p.Target, p.Key)
		b.eyes.miss(seen.Unread...)
		return seen.Moved
	case len(b.o.ProgressPaths) > 0:
		seen := waitProgressSample(b.w, b.o.ProgressPaths, p.Key)
		b.eyes.miss(seen.Unread...)
		return seen.Moved
	}
	return false
}

// stamp puts a path's mark to now, as soon as its work has been looked for: work that was seen once extends no
// later beat. A wait chained to another in its shell call leaves the mark: it takes no time in which work is done.
func (b *waitBeat) stamp(p *waitBeatPath) {
	if b.ask.Token != "" || len(b.o.ProgressPaths) > 0 {
		waitProgressStamp(b.w, p.Key)
	}
}

// extend gives a spent wait one more beat: the extension is counted, and the count goes one below its bound.
// Where either cannot be written it is false, and no extension is given.
func (b *waitBeat) extend(p *waitBeatPath, grants int) bool {
	was, err := waitBeatWasOf(b.w, p.Base+waitBeatGrantsExt)
	if err != nil {
		fmt.Fprintf(b.w.Stderr, "WARN: %s: could not read %s: %v\n", WaitVerb, base.ShownName(p.Base+waitBeatGrantsExt), err)
	} else if b.put(was.path, strconv.Itoa(grants+1)) {
		if b.put(p.Base, strconv.Itoa(b.lim.Max-1)) {
			return true
		}
		if err := was.back(b.w); err != nil {
			fmt.Fprintf(b.w.Stderr, "WARN: %s: could not put %s back: %v\n", WaitVerb, base.ShownName(was.path), err)
		}
	}
	fmt.Fprintf(b.w.Stderr, "WARN: %s: work was seen for %s, and its wait is NOT extended: the extension cannot be recorded.\n", WaitVerb, base.ShownName(p.Target))
	return false
}

func waitBeatTargets(paths []*waitBeatPath) []string {
	var out []string
	for _, p := range paths {
		out = append(out, p.Target)
	}
	return out
}

func (b *waitBeat) run() base.Result {
	now := b.w.Now().Unix()
	var pending, old []*waitBeatPath
	var over []waitBeatOver
	var spent []*waitBeatPath
	var progress []string
	live := waitLiveDispatch{Class: waitLiveNone}
	read, warned := false, false
	for _, p := range b.paths {
		p.join = waitJoinedArm(b.w, b.ask, p.Target)
		if p.join.First && b.o.Since != "" && len(b.o.Dispatch) == 0 && !b.o.OwnJob && !warned {
			warned = true
			fmt.Fprintf(b.w.Stderr, "WARN: %s: %s without %s: nothing checks the instant against the dispatch, and one later than it misses the teammate's early writes. For a new dispatch, pass %s <the id the Agent result returned>. For a seat sent back by message, %s stands: its id is the first dispatch's.\n",
				WaitVerb, WaitSinceFlag, WaitDispatchFlag, WaitDispatchFlag, WaitSinceFlag)
		}
		if b.poll(p) {
			b.deliver(p)
			continue
		}
		if p.join.First {
			if p.last.Reason == waitDeliverUnchanged {
				old = append(old, p)
			}
			b.sayWrongMark(p)
		}
		moved := b.moved(p)
		if !b.chained {
			b.stamp(p)
		}
		count, err := b.count(p)
		grants, gerr := b.grants(p)
		if err == nil {
			err = gerr
		}
		if err != nil {
			return b.broken(fmt.Sprintf("the count of %s cannot be read, so nothing would end this wait: %v.", base.ShownName(p.Target), err))
		}
		if count >= b.lim.Max && !read {
			read, live = true, b.eyes.dispatch(b.eyes.look(now, false), now)
		}
		turns := b.o.CompleteRepair && live.Class == waitLiveLive
		act, byLive := waitBeatSweep(count, grants, b.lim.Max, moved, turns)
		unrecorded := act == waitBeatGrant && !b.extend(p, grants)
		if unrecorded {
			act = waitBeatSpent
		}
		switch act {
		case waitBeatGrant:
			seen := "something was written where its work is looked for"
			if byLive {
				seen = "agent-" + live.Agent + " took a turn in its own transcript"
			}
			progress = append(progress,
				fmt.Sprintf("%s  %s -- work observed: %s. Its wait is extended by one beat (grant %d/%d).", waitBeatWordProgress, base.ShownName(p.Target), seen, grants+1, b.lim.Max),
				"  The teammate is working, so this is NOT Rule 20 non-delivery. Do NOT re-dispatch; beat again.")
			pending = append(pending, p)
		case waitBeatSpent:
			p.spent = true
			spent = append(spent, p)
			over = append(over, waitBeatOver{Target: p.Target, Delivery: p.last, Working: (moved || turns) && !unrecorded, Unrecorded: unrecorded})
		default:
			pending = append(pending, p)
		}
	}
	b.say(progress...)

	if len(spent) > 0 {
		out := waitBeatTargets(append(append([]*waitBeatPath{}, pending...), spent...))
		scan := b.eyes.look(now, false)
		b.say(waitBeatOverLines(b.ask, b.o, over, live, b.eyes.finishedOpen(scan, out), b.lim.Max)...)
		b.sayEnd(scan, out, now)
		return b.result(1)
	}
	b.sayOld(old, now)
	if len(pending) == 0 {
		return b.complete()
	}
	if b.chained {
		for _, p := range pending {
			b.sayWaiting(p, now, " (no beat charged)")
		}
		b.sayEnd(b.eyes.look(now, false), waitBeatTargets(pending), now)
		b.say("  NOTE: another wait already ran in this same shell call, so this one did NOT sleep and did NOT cost a beat: two",
			fmt.Sprintf("  waits in one call sleep one after the other, 2 x %ds, for what ONE call watches at once. Do not loop or chain", b.lim.Quantum),
			"  waits; give every path to one call, and beat again in the next:",
			"    "+WaitCommand(WaitVerb, "<path>", "<path>", "..."))
		return b.result(0)
	}

	if why := b.loop(pending); why != "" {
		return b.broken(why)
	}

	// every verdict is taken, and the agents are read, before a row is written
	var out []*waitBeatPath
	for _, p := range pending {
		if !b.poll(p) {
			out = append(out, p)
		}
	}
	now = b.w.Now().Unix()
	var scan waitLiveScan
	if len(out) > 0 {
		scan = b.eyes.look(now, true)
	}
	for _, p := range pending {
		if p.last.Class == WaitClassDelivered {
			b.deliver(p)
		} else {
			b.sayWaiting(p, now, "")
		}
	}
	if len(out) > 0 {
		b.sayEnd(scan, waitBeatTargets(out), now)
	}
	return b.complete()
}

// unread refuses a join, before anything of it is written, that has a record which is there and cannot be read. One
// that is started again keeps none.
func (b *waitBeat) unread() (refusal string) {
	if b.o.Reset {
		return ""
	}
	for _, p := range b.paths {
		if why := waitJoinedUnread(b.w, p.Base, p.Target, "", waitBeatBoundExt, waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedRevisedExt,
			waitJoinedDeliveredExt, waitBeatGrantsExt, waitBeatArmExt, waitProgressMarkTail); why != "" {
			return why
		}
		if own, err := waitBeatWasOf(b.w, p.Base+waitBeatBoundExt); err == nil && !own.there {
			if why := waitJoinedUnread(b.w, b.ask.dir+"/", p.Target, waitBeatBoundExt); why != "" {
				return why
			}
		}
	}
	return ""
}

// broken ends a beat whose count cannot be read or written. What it charged is taken back by then, or b.wrong says
// that it could not be. Its joins stay armed, with the instants they have. One that has not slept leaves no marker
// for its shell: the next wait there is no second one, and is refused as this one is until the count can be kept.
func (b *waitBeat) broken(why string) base.Result {
	if b.wrong {
		why += fmt.Sprintf(" This beat ends here, and its joins stay armed. Make that file writable, then start the wait again with %s.", WaitResetFlag)
	} else {
		why += " No beat is counted, and the joins stay armed. Make that file readable and writable, then wait again."
		if !b.chained {
			waitJoinedDrop(b.w, waitCounterDir(b.w)+"/"+waitChainName(b.w.Ppid))
		}
	}
	fmt.Fprintf(b.w.Stderr, "REFUSED: %s: %s\n", WaitVerb, base.ShownName(why))
	for _, p := range b.paths {
		if p.last.Class == WaitClassDelivered && !p.ended {
			p.last.Class = WaitClassWaiting // seen, and not taken: the next beat says so
		}
	}
	r := b.result(2)
	r.Values[WaitValueRefused] = waitBeatRefusedState
	return r
}

// loop looks at the pending paths and sleeps between two looks, as waitBeatStep says. Every look is at every
// path: a marker's window opens, and a change after a marker is counted, whatever the other paths do. A refusal
// says which count is wrong and could not be put right.
func (b *waitBeat) loop(pending []*waitBeatPath) (refusal string) {
	now := b.w.Now().Unix()
	extends := b.o.CompleteRepair && len(pending) == 1
	arm, mine := pending[0].Base+waitBeatArmExt, strconv.Itoa(b.w.Pid)+" "+strconv.FormatInt(now, 10)
	if extends {
		extends = b.put(arm, mine)
	}
	s := waitBeatBegin(b.lim, extends, now)
	b.lease.Stamp()
	for {
		seen := waitBeatSeen{Delivered: true}
		for _, p := range pending {
			if !b.poll(p) {
				seen.Delivered = false
			}
		}
		now = b.w.Now().Unix()
		var ends []waitBeatEnd
		if !seen.Delivered {
			ends = b.ends(b.eyes.look(now, false), pending)
			seen.Ended = len(ends) > 0
		}
		next, act := waitBeatStep(s, seen, now)
		if act == waitBeatLook {
			seen.Looked = true
			seen.Newest = waitJoinedRead(b.w, arm) == mine
			seen.Dispatch = b.eyes.dispatch(b.eyes.look(now, true), now)
			count := waitJoinedRead(b.w, pending[0].Base)
			seen.Counted, seen.Count = waitDigits(count), waitBeatCount(count)
			next, act = waitBeatStep(s, seen, now)
		}
		switch act {
		case waitBeatExtend:
			if !b.put(pending[0].Base, strconv.Itoa(seen.Count+1)) {
				return ""
			}
			s = next
			continue
		case waitBeatEarly:
			ended, why := b.endEarly(ends, pending, now)
			if ended || why != "" {
				return why
			}
			continue
		case waitBeatCharge:
			counted, why := b.charge(pending)
			if !counted {
				return why
			}
		case waitBeatSleep:
		default:
			return ""
		}
		s = next
		b.w.Sleep(time.Duration(b.lim.Poll) * time.Second)
		b.lease.Stamp()
	}
}

// waitBeatPaid is a path, the count it had before this process changed it, and the one written.
type waitBeatPaid struct {
	path     *waitBeatPath
	was, now int
}

// repay puts counts back, but for one another wait has changed since. The refusal names every path whose count
// could not be: "" when all are.
func (b *waitBeat) repay(paid []waitBeatPaid) (refusal string) {
	for _, c := range paid {
		if ok, err := waitBeatHolds(b.w, c.path.Base, strconv.Itoa(c.now)); err != nil || ok && !b.put(c.path.Base, strconv.Itoa(c.was)) {
			if refusal != "" {
				refusal += " "
			}
			refusal += fmt.Sprintf("the count of %s is wrong and could not be put back to %d (%s).", base.ShownName(c.path.Target), c.was, base.ShownName(c.path.Base))
			b.wrong = true
		}
	}
	return refusal
}

// charge counts the beat on every path whose count is below the bound. Where one count cannot be written it is
// false, the ones written before it are put back, and the refusal names it: a beat that does not sleep charges no
// path, and one that charged none and was let go on would be run again without end.
func (b *waitBeat) charge(pending []*waitBeatPath) (counted bool, refusal string) {
	var paid []waitBeatPaid
	for _, p := range pending {
		n, err := b.count(p)
		if err == nil && n >= b.lim.Max {
			continue
		}
		why := "written"
		if err != nil {
			why = "read"
			fmt.Fprintf(b.w.Stderr, "WARN: %s: could not read %s: %v\n", WaitVerb, base.ShownName(p.Base), err)
		}
		if err != nil || !b.put(p.Base, strconv.Itoa(n+1)) {
			refusal = fmt.Sprintf("the count of %s cannot be %s (%s), so nothing would end this wait.", base.ShownName(p.Target), why, base.ShownName(p.Base))
			if wrong := b.repay(paid); wrong != "" {
				refusal = wrong + " " + refusal
			}
			return false, refusal
		}
		paid = append(paid, waitBeatPaid{p, n, n + 1})
	}
	for _, c := range paid {
		c.path.charged = true
	}
	return true, ""
}

// waitBeatEnd is an agent that ended, and a path of its join that no beat has ended early for on its account.
type waitBeatEnd struct {
	agent string
	path  *waitBeatPath
}

// failed is the record of an early end for an agent and a path; there says that it may be on disk.
func (b *waitBeat) failed(agent string, p *waitBeatPath) (file string, there bool) {
	file = b.ask.dir + "/" + waitBeatFailedName(agent, p.Key)
	_, err := b.w.FS.Lstat(file)
	return file, !errors.Is(err, fs.ErrNotExist)
}

// ends is what a beat may end early for. Ending takes back what every path was charged, and an agent's end does that
// once for each path: where a path that is charged has had it for this agent, the beat runs its length.
func (b *waitBeat) ends(s waitLiveScan, pending []*waitBeatPath) []waitBeatEnd {
	var out []waitBeatEnd
	for _, a := range s.Agents {
		if b.given[a.ID] {
			continue
		}
		open := map[string]bool{}
		for _, t := range b.eyes.ended(s, a, waitBeatTargets(pending)) {
			open[t] = true
		}
		var mine []waitBeatEnd
		for _, p := range pending {
			_, there := b.failed(a.ID, p)
			if there && p.charged {
				mine = nil
				break
			}
			if open[p.Target] && !there {
				mine = append(mine, waitBeatEnd{a.ID, p})
			}
		}
		out = append(out, mine...)
	}
	return out
}

// endEarly records for whom this beat ends early and takes its charge back from every path that has it. For each
// agent the paths it ended for are recorded, and every path that gets its charge back. An agent whose records
// cannot all be written does not end the beat: the next one would end for it again. ended is false when the
// beat goes on, charged as it was.
func (b *waitBeat) endEarly(ends []waitBeatEnd, pending []*waitBeatPath, now int64) (ended bool, refusal string) {
	var files, agents []string
	for i, e := range ends {
		if i > 0 && ends[i-1].agent == e.agent {
			continue
		}
		mine := map[*waitBeatPath]bool{}
		for _, other := range ends {
			if other.agent == e.agent {
				mine[other.path] = true
			}
		}
		var wrote []string
		whole := true
		for _, p := range pending {
			if !mine[p] && !p.charged {
				continue
			}
			file, _ := b.failed(e.agent, p)
			if whole = b.put(file, strconv.FormatInt(now, 10)); !whole {
				break
			}
			wrote = append(wrote, file)
		}
		if !whole {
			b.given[e.agent] = true
			b.unrecord(wrote)
			continue
		}
		files, agents = append(files, wrote...), append(agents, e.agent)
	}
	if len(agents) == 0 {
		return false, ""
	}
	var paid []waitBeatPaid
	for _, p := range pending {
		n, err := b.count(p)
		if !p.charged || err == nil && n == 0 {
			continue
		}
		if err != nil || !b.put(p.Base, strconv.Itoa(n-1)) {
			b.unrecord(files)
			for _, id := range agents {
				b.given[id] = true
			}
			return false, b.repay(paid)
		}
		paid = append(paid, waitBeatPaid{p, n, n - 1})
	}
	for _, id := range agents {
		b.early[id] = true
	}
	return true, ""
}

func (b *waitBeat) unrecord(files []string) {
	for _, f := range files {
		waitJoinedDrop(b.w, f)
	}
}

// sayWaiting says that a path is still out, how many beats its join has had and how long ago it was armed.
func (b *waitBeat) sayWaiting(p *waitBeatPath, now int64, free string) {
	why, again := "not yet delivered", " Beat again."
	if p.last.Reason == waitDeliverUnreadable {
		why = "and it cannot be read: " + p.last.Why
	}
	if free != "" {
		again = ""
	}
	beats := "?"
	if n, err := b.count(p); err == nil {
		beats = strconv.Itoa(n)
	}
	b.say(fmt.Sprintf("%s   %s -- beat %s/%d%s, %s since this join armed, %s.%s", WaitWordWaiting, base.ShownName(p.Target), beats, b.lim.Max, free,
		waitHumanAge(waitLiveAge(now, p.join.Instant.At)), why, again))
	if p.last.Class == WaitClassUnfinished {
		b.say(waitDeliverLine(b.ask, p.Target, p.last))
	}
}

// sayOld says which files were there before their join armed: a caller that knows better can still act on it.
func (b *waitBeat) sayOld(old []*waitBeatPath, now int64) {
	if len(old) == 0 {
		return
	}
	for _, p := range old {
		at, _, err := waitDeliverMtime(b.w, p.Target)
		if err != nil {
			continue
		}
		b.say(fmt.Sprintf("NOTE      %s already had content when this join armed (%s old).", base.ShownName(p.Target), waitHumanAge(waitLiveAge(now, at))))
	}
	b.say("  It is not taken: nothing shows that a file older than the join is THIS dispatch's answer. If your teammate may",
		"  have delivered BEFORE this join armed, wait again with the dispatch's id, or with its time:",
		"    "+WaitCommand(WaitVerb, WaitDispatchFlag, "<id>", "<path>", "..."),
		"    "+WaitCommand(WaitVerb, WaitSinceFlag, "<seconds or 2006-01-02T15:04:05Z>", "<path>", "..."),
		"  For a seat sent back by message, never pass its first dispatch's id: give "+WaitSinceFlag+" the time read just before the",
		"  message. Where this join was given that "+WaitSinceFlag+", the file is the one it was sent back with: go on waiting.")
}

// sayWrongMark warns, when a join on a serial repair record is armed for a seat's marker, that the record's
// remediator was briefed to close it with one.
func (b *waitBeat) sayWrongMark(p *waitBeatPath) {
	if !b.o.Complete || !b.eyes.join.Whole || !waitBeatSerialRecord(p.Target, b.ask.prefix) {
		return
	}
	for _, agent := range b.eyes.join.Agents {
		row := b.eyes.row(agent)
		if !waitBeatSeatBriefed(row, p.Target, b.ask.prefix, b.eyes.roots) || !waitBeatNoShard(row) {
			continue
		}
		b.say(fmt.Sprintf("WARN: %s: the brief of agent-%s closes %s, a serial repair record, with a seat's mark, and %s takes that mark.", WaitVerb, agent, base.ShownName(p.Target), WaitCompleteFlag),
			"  A serial record closes with the first line below: resume that agent with it, and wait with the second.",
			"    "+base.EngineCommand(record.EngineDir(b.w), WaitMarkRepairVerb, waitBeatWord(p.Target), "<pass>"),
			"    "+WaitCommand(WaitVerb, waitBeatWord(p.Target), WaitCompleteRepairFlag, WaitDispatchFlag, agent))
	}
}

// sayEnd is said wherever a beat ends with something still out; out is those paths.
func (b *waitBeat) sayEnd(s waitLiveScan, out []string, now int64) {
	b.say(b.eyes.sessionLines(s, now)...)
	b.say(b.eyes.agentLines(s, out, b.early)...)
	if b.o.Complete {
		b.say(b.eyes.seatLines(out, now)...)
	}
}

// complete closes a beat that ran.
func (b *waitBeat) complete() base.Result {
	done := 0
	for _, p := range b.paths {
		if p.last.Class == WaitClassDelivered {
			done++
		}
	}
	if left := len(b.paths) - done; left > 0 {
		b.say(fmt.Sprintf("%s -- %d delivered, %d still out. Consume only the DELIVERED paths, then beat again.", waitBeatWordComplete, done, left))
	} else {
		b.say(fmt.Sprintf("%s -- all %d delivered. Consume them.", waitBeatWordComplete, done))
	}
	return b.result(0)
}

// result names every path once: under WaitValueSpent when its beats are spent, and otherwise under its class.
func (b *waitBeat) result(exit int) base.Result {
	by := map[string][]string{WaitValueDelivered: nil, WaitValueWaiting: nil, WaitValueUnfinished: nil, WaitValueUnsettled: nil, WaitValueSpent: nil}
	for _, p := range b.paths {
		class := p.last.Class
		if p.spent {
			class = WaitValueSpent
		}
		by[class] = append(by[class], p.Target)
	}
	values := map[string]string{}
	for class, paths := range by {
		values[class] = strings.Join(paths, "\n")
	}
	return base.Result{Exit: exit, Values: values}
}
