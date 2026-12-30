package routine

import (
	"sync"
	"testing"
)

func TestWhereARoutineStands(t *testing.T) {
	if !Stops(func() { select {} }) {
		t.Error("one that stops for good was taken for one that ended")
	}
	if Stops(func() {}) {
		t.Error("one that ended was taken for one that stops for good")
	}
	var mu sync.Mutex
	var rw sync.RWMutex
	mu.Lock()
	rw.RLock()
	for what, lock := range map[string]sync.Locker{Mutex: &mu, RWMutex: &rw} {
		id, ended := make(chan ID, 1), make(chan struct{})
		go func() { id <- Self(); waitBelow(lock); close(ended) }()
		one := <-id
		if !one.WaitsBefore(what, ended) || one.Waits(ForGood) {
			t.Errorf("one that waits for a %s was not seen", what)
		}
		if in := "ai-dlc/internal/basetest/routine.waitIn"; !one.WaitsIn(what, in) || one.WaitsIn(ForGood, in) || one.WaitsIn(what, "syscall.Flock") {
			t.Errorf("where one waits for a %s was not told", what)
		}
		if above := "ai-dlc/internal/basetest/routine.waitBelow"; !one.In(above) || one.WaitsIn(what, above) {
			t.Errorf("one that waits for a %s was taken to wait in the function above", what)
		}
		if what == Mutex {
			mu.Unlock()
		} else {
			rw.RUnlock()
		}
		<-ended
		Until(func() bool { return one.trace() == nil })
		if one.WaitsBefore(what, ended) || one.In("sync") || one.WaitsIn(what, "ai-dlc/internal/basetest/routine.waitIn") {
			t.Errorf("one that has ended still waits for a %s", what)
		}
	}
	if id := Self(); id.WaitsIn(Mutex, "ai-dlc/internal/basetest/routine.TestWhereARoutineStands") {
		t.Error("one that runs was taken for one that waits")
	}
	if id := Self(); !id.In("ai-dlc/internal/basetest/routine.TestWhereARoutineStands") || id.In("syscall.Flock") {
		t.Errorf("where this one is: %s", id.trace())
	}
}

//go:noinline
func waitBelow(lock sync.Locker) { waitIn(lock) }

//go:noinline
func waitIn(lock sync.Locker) {
	lock.Lock()
	lock.Unlock()
}

func restIn(f func()) { f() }

// Of three, two are inside the function: one waits and one does not. The third waits elsewhere.
func TestHowManyRest(t *testing.T) {
	const in = "ai-dlc/internal/basetest/routine.restIn"
	gate, stop, spins := make(chan int), make(chan struct{}), make(chan struct{})
	var all sync.WaitGroup
	all.Add(3)
	go func() { defer all.Done(); restIn(func() { <-gate }) }()
	go func() { defer all.Done(); <-gate }()
	go func() {
		defer all.Done()
		restIn(func() {
			close(spins)
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		})
	}()
	<-spins
	Until(func() bool { waiting, others := Resting(Receive, in); return waiting == 1 && others == 1 })
	if waiting, others := Resting(Send, in); waiting != 0 || others != 2 {
		t.Errorf("for a send %d wait and %d do not", waiting, others)
	}
	close(stop)
	Until(func() bool { waiting, others := Resting(Receive, in); return waiting == 1 && others == 0 })
	close(gate)
	all.Wait()
	Until(func() bool { waiting, others := Resting(Receive, in); return waiting == 0 && others == 0 })
}
