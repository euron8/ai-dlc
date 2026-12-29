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
	for what, lock := range map[string]func(){Mutex: func() { mu.Lock(); mu.Unlock() }, RWMutex: func() { rw.Lock(); rw.Unlock() }} {
		id, ended := make(chan ID, 1), make(chan struct{})
		go func() { id <- Self(); waitIn(lock); close(ended) }()
		one := <-id
		if !one.WaitsBefore(what, ended) || one.Waits(ForGood) {
			t.Errorf("one that waits for a %s was not seen", what)
		}
		if in := "ai-dlc/internal/basetest/routine.waitIn"; !one.WaitsIn(what, in) || one.WaitsIn(ForGood, in) || one.WaitsIn(what, "syscall.Flock") {
			t.Errorf("where one waits for a %s was not told", what)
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

func waitIn(lock func()) { lock() }
