package release

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

const (
	// goHoldEvery is the time from the end of one reading of the processes to the next. It is the least: the loop that reads also reads the volume and
	// starts packages, and a run grows unseen for as long as a slow ps or df takes, each up to its limit and the 2 s of its stop.
	goHoldEvery = time.Second
	goHoldRead  = 2 * time.Second // the limit of one reading; a ps that does not end is stopped after it, which can take 2 s more
)

// goHolds reads how much memory each package that runs holds, and stops the ones that hold too much. The volume in memory is not in the count:
// it is held by a process of the system that is no descendant of the run.
type goHolds struct {
	next time.Time // when the processes are read again; for holds alone

	mu         sync.Mutex // a package's goroutine and the verb's own both come here. It is never held while a command runs
	runs       map[string]*goHoldRun
	most       int // the highest that one package held, in KiB
	read, fail int // how many readings worked, and how many did not
	bad        error
}

// goHoldRun is one package's run. goHoldRoot's root is 0 until base has named it.
type goHoldRun struct {
	goHoldRoot
	started    chan int
	halt       chan []int
	over       bool        // base has answered
	read, fail int         // the readings that began while it ran
	sent       *goHoldRoot // what was known when it was stopped; nil: it was not
	at         time.Time   // and when that was
}

// begin has a package's run looked at from now on, and gives the two channels for its command.
func (h *goHolds) begin(pkg string) *goHoldRun {
	r := &goHoldRun{started: make(chan int, 1), halt: make(chan []int, 1)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.runs == nil {
		h.runs = map[string]*goHoldRun{}
	}
	h.runs[pkg] = r
	return r
}

// ended is called when base has answered: the number is no longer the run's. It gives what was known when the run was told to stop, and when.
func (h *goHolds) ended(r *goHoldRun) (sent goHoldRoot, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r.over = true
	if r.sent != nil {
		sent = *r.sent
	}
	return sent, r.at
}

// unread takes a package's run out, and says whether every reading that began while it ran has failed, and there was one. A package that ended before
// the first reading has none, and nothing is said against it: otherwise the answer would hang on how fast the box is.
func (h *goHolds) unread(pkg string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.runs[pkg]
	delete(h.runs, pkg)
	return r != nil && r.fail > 0 && r.read == 0
}

// holds is one reading, when the last is goHoldEvery ago and a package runs. A reading that failed stops nothing.
func (t *goTester) holds() {
	h := &t.held
	if t.W.Now().Before(h.next) {
		return
	}
	// Which processes are looked for is settled before ps begins: a number that is in the table is then the run's own.
	var now []*goHoldRun
	h.mu.Lock()
	for _, r := range h.runs {
		select {
		case r.root = <-r.started:
		default:
		}
		if r.root != 0 && !r.over {
			now = append(now, r)
		}
	}
	h.mu.Unlock()
	if len(now) == 0 {
		return
	}
	said, err := goMemRunFor(t.W, goHoldRead, nil, goHoldPs...)
	var rows []goHoldRow
	if err == nil {
		rows, err = goHoldTable(said)
	}
	if h.take(now, rows, t.W.Pid, t.W.Now(), err) {
		t.tell("how much memory the tests hold cannot be read, and no package is stopped for it until it can: %v", err)
	}
	h.next = t.W.Now().Add(goHoldEvery)
}

// take puts a reading, or why there is none, down to the runs it was made for, and tells those that hold too much to stop. first: no reading had
// failed before this one.
func (h *goHolds) take(now []*goHoldRun, rows []goHoldRow, verb int, at time.Time, err error) (first bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		for _, r := range now {
			r.fail++
		}
		if h.fail++; h.fail == 1 {
			h.bad = err
		}
		return h.fail == 1
	}
	h.read++
	known := make([]goHoldRoot, len(now))
	for i, r := range now {
		known[i] = r.goHoldRoot
	}
	for i, root := range goHoldNext(known, rows, verb) {
		r := now[i]
		r.read++
		r.goHoldRoot = root
		h.most = max(h.most, root.held)
		if !goHoldOver(root.held) || r.sent != nil || r.over {
			continue
		}
		r.sent, r.at = &root, at
		// The groups go with the stop, so that what this table shows of them is no older than one receive when TERM is sent. Not stopped
		// is a group that a process of the run makes after this table and before that TERM: the package has ended then, and there is no next
		// reading of it. It is left to the test program, which ends the commands of its tests when it gets TERM and has base's grace for that
		// (EndsOwn of base.Cmd); one that it does not end in that time runs on. Nor does a signal to this verb while base ends these groups end them.
		select {
		case r.halt <- slices.Clone(root.stop):
		default:
		}
	}
	return false
}

// sayHeld says what the readings gave, in every run in which a package ran.
func (t *goTester) sayHeld() {
	if t.passed+len(t.failed) == 0 {
		return
	}
	t.held.mu.Lock()
	line := goHoldSays(t.held.most, t.held.read, t.held.fail, t.held.bad)
	t.held.mu.Unlock()
	t.tell("%s", line)
}

var errGoHoldUnread = fmt.Errorf("its memory was not read while it ran: each reading failed")
