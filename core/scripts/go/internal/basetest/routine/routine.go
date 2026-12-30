// Package routine says where another goroutine of a test stands, so that a test which wants to see that something does not go on
// waits for the goroutine to stop and not for a clock. It imports nothing of ours: package base's own tests use it too.
package routine

import (
	"bytes"
	"runtime"
	"time"
)

// What a goroutine waits for, in the words of Go's own trace.
const (
	ForGood = "select (no cases)" // nothing can wake it
	Select  = "select"
	Receive = "chan receive"
	Send    = "chan send"
	Mutex   = "sync.Mutex.Lock"
	RWMutex = "sync.RWMutex.Lock"
)

// ID names a goroutine.
type ID string

// Self is the goroutine that calls it.
func Self() ID {
	b := make([]byte, 64)
	b = b[:runtime.Stack(b, false)]
	return ID(bytes.Split(b, []byte(" "))[1]) // goroutine 12 [running]:
}

// traces is Go's trace of all goroutines, one part for each.
func traces() [][]byte {
	for b := make([]byte, 1<<20); ; b = make([]byte, 2*len(b)) {
		if n := runtime.Stack(b, true); n < len(b) { // else it was cut short
			return bytes.Split(b[:n], []byte("\n\n"))
		}
	}
}

// trace is the goroutine's part of Go's trace of them all; empty once it has ended.
func (id ID) trace() []byte {
	for _, one := range traces() {
		if bytes.HasPrefix(one, []byte("goroutine "+string(id)+" ")) {
			return one
		}
	}
	return nil
}

func waitsFor(trace []byte, what string) bool {
	head, _, _ := bytes.Cut(trace, []byte("\n"))
	return bytes.Contains(head, []byte("["+what+"]")) || bytes.Contains(head, []byte("["+what+", "))
}

func inside(trace []byte, function string) bool {
	return bytes.Contains(trace, []byte("\n"+function+"("))
}

// Waits says whether the goroutine is waiting for what.
func (id ID) Waits(what string) bool { return waitsFor(id.trace(), what) }

// In says whether the goroutine is inside the named function, such as syscall.Flock.
func (id ID) In(function string) bool { return inside(id.trace(), function) }

// WaitsIn says whether the goroutine is waiting for what inside the named function: both are read from one trace, so that a goroutine
// which waits here and is there a moment later is no such answer.
func (id ID) WaitsIn(what, function string) bool {
	trace := id.trace()
	return waitsFor(trace, what) && inside(trace, function)
}

// Resting counts the goroutines of the whole process that are inside the named function: those that wait for what, and the others. All
// are read from one trace. It is for goroutines that the tested code started, whose names a test does not have.
func Resting(what, function string) (waiting, others int) {
	for _, one := range traces() {
		switch {
		case !inside(one, function):
		case waitsFor(one, what):
			waiting++
		default:
			others++
		}
	}
	return waiting, others
}

// Until returns once one of the conditions holds. No clock ends it: Go's limit on the package ends a test that hangs, and names it.
func Until(conditions ...func() bool) {
	for {
		for _, holds := range conditions {
			if holds() {
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
}

// Stops runs f on a goroutine of its own and says whether it stopped for good inside f; false: f came to an end.
func Stops(f func()) bool {
	id, ended := make(chan ID, 1), make(chan struct{})
	go func() {
		defer close(ended)
		id <- Self()
		f()
	}()
	return (<-id).StopsBefore(ended)
}

// StopsBefore says whether the goroutine stopped for good; false: ended was closed first.
func (id ID) StopsBefore(ended <-chan struct{}) bool { return id.WaitsBefore(ForGood, ended) }

// WaitsBefore says whether the goroutine came to wait for what; false: ended was closed first.
func (id ID) WaitsBefore(what string, ended <-chan struct{}) bool {
	over := func() bool {
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}
	waits := false
	Until(over, func() bool { waits = id.Waits(what); return waits })
	return waits
}
