package base

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

// Exits is what one process must undo before it ends: the functions given to World.AtExit, the locks taken
// through World.Lock and still held, and the commands still running under World.Run.
//
// The runner runs the functions when the verb returns or panics, the last given first, then releases the
// locks. On INT, QUIT, TERM or HUP it first stops the commands the verb started and waits for them (one with
// Cmd.Outlast it only waits for, and what one in this process's own group started lives on), then does the same
// undoing, and the process ends with 128 plus the signal's number (after an INT it may be another's: endStopped).
//
// There are two Worlds. The verb's stops for good once a signal has come: its Run, Lock and Sleep never
// return from then on, and what the verb returns is not the process's exit. An exit function is handed the
// other one, whose Run, Lock and Sleep keep working during the undoing. An exit function that uses the
// verb's World instead panics (errVerbWorld) when it runs after the verb returned, so that a test of it
// fails; after a signal it would wait for ever. The same panic meets a goroutine the verb left running
// that uses the verb's World while an exit function runs, and nothing recovers it there: a verb ends its
// goroutines before it returns. What no World can stop is a verb writing a file directly, between two
// commands, at the moment a signal comes.
type Exits struct {
	mu        sync.Mutex
	fns       []func(w World)
	locks     []func()
	running   []int                 // the process group of every command the verb started and has not waited for; for one in alone, minus its number
	alone     map[int]func(sig int) // signals one command that is in this process's own group, and nothing once it was waited for
	outlast   []int                 // those of running that a TERM or an INT does not stop (Cmd.Outlast)
	endsOwn   []int                 // those of running that get until lateKill to end by themselves (Cmd.EndsOwn)
	holdINT   int                   // the commands that have not ended and whose end decides what an INT to this process does
	ints      int                   // the INTs that came while one did
	watcher   groupWatcher          // of this process's own group
	signalled bool                  // a signal came
	undoing   bool                  // Run is inside an exit function
	idle      chan struct{}         // closed when running becomes empty; nil while nobody waits
	side      World                 // what an exit function is handed
	sideRun   func(c Cmd) Out
	sideLock  func(l LockSpec) (func(), error)
	held      *lockSet                       // the lock directories this process holds, through either World
	end       func(signum int, groups []int) // ends the process as a signal of that number does; nil: nothing does
	deaf      []any                          // the standard streams on which a print was given up after a signal
	came      chan struct{}                  // closed when a signal comes; nil until a print asks for it

	runMu sync.Mutex   // held for the whole of Run: a second caller returns only when the first is done
	crit  sync.RWMutex // read-held across a step that must not be split from its noting (a lock's making)
}

// The numbers of the two signals that awaited is about; only world_os.go may name them as the system does.
const signumINT, signumTERM = 2, 15

// errVerbWorld is what an exit function panics with when it uses the verb's World.
const errVerbWorld = "an exit function used the verb's World: it must use the World it is handed"

// lockSet is the lock directories one process holds, and those its verb's side is asking for.
type lockSet struct {
	mu      sync.Mutex
	held    map[string]bool
	waiting map[string]bool
}

func newLockSet() *lockSet { return &lockSet{held: map[string]bool{}, waiting: map[string]bool{}} }

// NewExits makes an empty Exits.
func NewExits() *Exits { return &Exits{held: newLockSet()} }

// AtExit adds a function. It is what World.AtExit is set to.
func (e *Exits) AtExit(f func(w World)) {
	if f == nil {
		return
	}
	e.mu.Lock()
	e.fns = append(e.fns, f)
	e.mu.Unlock()
}

// addLock notes the release of a lock.
func (e *Exits) addLock(unlock func()) {
	e.mu.Lock()
	e.locks = append(e.locks, unlock)
	e.mu.Unlock()
}

// next takes the next thing to undo off the lists: a function while there is one, the last added first;
// then a lock's release, the last taken first. Both nil when both lists are empty.
func (e *Exits) next() (f func(w World), unlock func(), side World) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.fns); n > 0 {
		f, e.fns = e.fns[n-1], e.fns[:n-1]
		e.undoing = true
		return f, nil, e.side
	}
	if n := len(e.locks); n > 0 {
		unlock, e.locks = e.locks[n-1], e.locks[:n-1]
		return nil, unlock, e.side
	}
	return nil, nil, e.side
}

// Run runs every function added and not yet run, the last added first, each once, each handed the exit
// side's World; then it releases every lock still noted, so that a function works under the locks the verb
// held. A function added while Run is under way runs too. A function that panics does not stop the others;
// what each panicked with comes back. Two callers at once never run a function twice, and neither returns
// before every function has ended.
func (e *Exits) Run() (panics []string) {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	for {
		e.crit.Lock() // nothing is half-way through a step that notes its own undoing
		e.crit.Unlock()
		f, unlock, side := e.next()
		if f == nil && unlock == nil {
			return panics
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					panics = append(panics, fmt.Sprint(p))
				}
				e.mu.Lock()
				e.undoing = false
				e.mu.Unlock()
			}()
			if f != nil {
				f(side)
			} else {
				unlock()
			}
		}()
	}
}

// whole runs step with the promise that Run does not look at the lists in the middle of it. step must not
// wait on anything Run does.
func (e *Exits) whole(step func()) {
	e.crit.RLock()
	defer e.crit.RUnlock()
	step()
}

// start runs a command's start for the verb and notes its process group, as one step against a signal: a
// signal either sees the command and stops it, or came first, and then the command is never started and
// start does not return.
func (e *Exits) start(begin func() (pgid int, err error)) error {
	e.mu.Lock()
	if e.signalled {
		e.mu.Unlock()
		select {}
	}
	if e.undoing {
		e.mu.Unlock()
		panic(errVerbWorld)
	}
	defer e.mu.Unlock()
	pgid, err := begin()
	if err == nil {
		e.note(pgid)
	}
	return err
}

// note lists a group, once. A signal goes to the groups in the order they were listed. The caller holds mu.
func (e *Exits) note(group int) {
	if !slices.Contains(e.running, group) {
		e.running = append(e.running, group)
	}
}

// finish is called when a command of the verb's has been waited for. With no signal it takes its groups out
// and returns false. After a signal it returns true and leaves the groups listed: the caller removes what is
// left of each, then calls ended. The look and the taking out are one step, so for a command that was
// still running when the signal came the signal's side never finds the list empty while something of it is
// alive. (What a command that ended before the signal left behind is not looked for.)
func (e *Exits) finish(groups ...int) (signalled bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.signalled {
		return true
	}
	for _, g := range groups {
		e.drop(g)
	}
	return false
}

// late is whether a listed command gets until lateKill.
func (e *Exits) late(listed int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.endsOwn, listed)
}

// ended takes a command's process group out: nothing of it is left.
func (e *Exits) ended(pgid int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.drop(pgid)
}

// drop takes a group out of the list. The caller holds mu.
func (e *Exits) drop(pgid int) {
	e.running = slices.DeleteFunc(e.running, func(g int) bool { return g == pgid })
	delete(e.alone, pgid)
	e.outlast = slices.DeleteFunc(e.outlast, func(g int) bool { return g == pgid })
	e.endsOwn = slices.DeleteFunc(e.endsOwn, func(g int) bool { return g == pgid })
	if len(e.running) == 0 && e.idle != nil {
		close(e.idle)
		e.idle = nil
	}
}

// signal sends a listed command a signal: its group, or it alone where it is in this process's own group.
func (e *Exits) signal(listed, sig int) {
	e.mu.Lock()
	alone := e.alone[listed]
	e.mu.Unlock()
	if alone != nil {
		alone(sig)
	} else if listed > 0 { // one below was waited for: it is nobody's number now
		signalGroup(listed, sig)
	}
}

// keepINT is called for an INT to this process. True: a command decides what comes of it, and it is counted.
func (e *Exits) keepINT() bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.holdINT > 0 {
		e.ints++
	}
	return e.holdINT > 0
}

// freeINT ends what holdINT counted for one command. True: an INT was kept after seen of them were, which nobody has judged.
func (e *Exits) freeINT(seen int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.holdINT--
	return e.ints > seen
}

// keptINTs is the number of INTs kept so far.
func (e *Exits) keptINTs() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ints
}

// awaited is the running commands whose own end a signal of that number waits for, instead of stopping them.
func (e *Exits) awaited(signum int) (numbers []int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if signum == signumINT || signum == signumTERM {
		for _, n := range e.outlast {
			if slices.Contains(e.running, n) {
				numbers = append(numbers, n)
			}
		}
	}
	return numbers
}

// stopped says whether a signal has come.
func (e *Exits) stopped() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.signalled
}

// cameToPrint is asked by a print. came is closed once a signal has come; ending says that one has, or that an exit
// function runs.
func (e *Exits) cameToPrint() (came <-chan struct{}, ending bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.came == nil {
		e.came = make(chan struct{})
		if e.signalled {
			close(e.came)
		}
	}
	return e.came, e.signalled || e.undoing
}

// unread says whether a print on the stream was given up; with now it is from here on.
func (e *Exits) unread(stream any, now bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if now {
		e.deaf = append(e.deaf, stream)
	}
	return slices.Contains(e.deaf, stream)
}

// stop marks that a signal came and returns the groups of the verb's commands running now. first is false
// when one came before.
func (e *Exits) stop() (groups []int, first bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.signalled {
		return nil, false
	}
	e.signalled = true
	if e.came != nil {
		close(e.came)
	}
	return slices.Clone(e.running), true
}

// onEnd gives what ends the process when the verb's side finds that it must end as by a signal.
func (e *Exits) onEnd(end func(signum int, groups []int)) {
	e.mu.Lock()
	e.end = end
	e.mu.Unlock()
}

// endAs stops the verb's World, as a signal of that number does, before it returns: the verb cannot start a
// command after it, nor its return be the process's exit. It is called when a standard stream's reader has gone, by
// the write that found it so, and when the terminal's own signal ended the command that had the terminal. The end
// itself is another goroutine's work, so that an exit function or a command's copier may be the one that wrote. After a
// signal, or a second time, it does nothing.
func (e *Exits) endAs(signum int) {
	e.mu.Lock()
	end := e.end
	e.mu.Unlock()
	if end == nil {
		return
	}
	if groups, first := e.stop(); first {
		go end(signum, groups)
	}
}

// waiting returns the groups of the verb's commands not yet waited for, and a channel closed when there is
// none; a nil channel when there is none already.
func (e *Exits) waiting() (groups []int, idle <-chan struct{}) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.running) == 0 {
		return nil, nil
	}
	groups = slices.Clone(e.running)
	if e.idle == nil {
		e.idle = make(chan struct{})
	}
	return groups, e.idle
}

// hold is called wherever the verb's side would go on: before a lock, after a sleep, before the next verb
// of a group, and before the runner would undo and exit on the verb's return (a command has its own look,
// in start and finish). When a signal came it never returns: the
// signal's side ends the process. When an exit function is running it panics: the caller is one, using the
// verb's World. Otherwise it returns at once.
func (e *Exits) hold() {
	if e == nil {
		return
	}
	e.mu.Lock()
	signalled, undoing := e.signalled, e.undoing
	e.mu.Unlock()
	if signalled {
		select {}
	}
	if undoing {
		panic(errVerbWorld)
	}
}

// WithExits is w as the verb's World of a process whose undoing e keeps: its AtExit is e's, and its Sleep
// stops for good once a signal has come (its Run and Lock do when they were made with OSRunExits and
// OSLockExits for e). What an exit function is handed is fixed here too: w as it was given, with the Run
// and the Lock that keep working during the undoing when e has them, and the Sleep w came with.
func (w World) WithExits(e *Exits) World {
	side := w
	side.exits, side.AtExit = e, e.AtExit
	e.mu.Lock()
	if e.sideRun != nil {
		side.Run = e.sideRun
	}
	if e.sideLock != nil {
		side.Lock = e.sideLock
	}
	e.side = side
	e.mu.Unlock()
	w.exits, w.AtExit = e, e.AtExit
	if sleep := w.Sleep; sleep != nil {
		w.Sleep = func(d time.Duration) {
			sleep(d)
			e.hold() // a signal came before or during the sleep: it does not end
		}
	}
	return w
}

// ensureExits is w itself when it has an Exits, else w with a new one. made says which.
func ensureExits(w World) (out World, made bool) {
	if w.exits != nil {
		return w, false
	}
	return w.WithExits(NewExits()), true
}

// atExit runs the World's exit functions and releases its locks, and prints what any function panicked
// with. It reports whether every one ended cleanly. When a signal came it never returns: the signal's side
// does the undoing and ends the process.
func atExit(w World, program string) bool {
	w.exits.hold()
	panics := w.exits.Run()
	for _, p := range panics {
		fmt.Fprintf(w.Stderr, "%s: panic at exit: %s\n", program, p)
	}
	return len(panics) == 0
}
