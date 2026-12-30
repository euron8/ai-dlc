package basetest

import (
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"

	"ai-dlc/internal/base"
)

// A test program that go test started ends the commands of its Worlds before it ends by a signal. They run in groups of their own, so a
// signal to the group of the test program reaches none of them. A copy of itself that a test starts is left to end as it would.
func init() {
	if byGoTest(os.Args[1:]) {
		endOnSignal(&running)
	}
}

// byGoTest is whether a test binary with these arguments was started by go test, which alone gives it this flag.
func byGoTest(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == "-test.paniconexit0" || a == "-test.paniconexit0=true" })
}

// running holds the Worlds that this process's tests have now.
var running worldList

type worldList struct {
	mu     sync.Mutex
	next   int
	worlds map[int]base.World
}

// add lists a World until out is called. Once the process is ending it does not return: the World would start commands that nothing ends.
func (l *worldList) add(w base.World) (out func()) {
	l.mu.Lock() // endOnSignal keeps it
	defer l.mu.Unlock()
	if l.worlds == nil {
		l.worlds = map[int]base.World{}
	}
	n := l.next
	l.next++
	l.worlds[n] = w
	return func() {
		l.mu.Lock()
		delete(l.worlds, n)
		l.mu.Unlock()
	}
}

// endOnSignal makes the first TERM, INT or HUP end the commands of the listed Worlds, then this process with 128 plus the signal's
// number. An INT or a HUP that is ignored stays so. No exit function of a World runs: it is a test's, and may fail one that is over.
func endOnSignal(l *worldList) {
	ends := make(chan os.Signal, 1)
	for _, s := range []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP} {
		if s == syscall.SIGTERM || !signal.Ignored(s) {
			signal.Notify(ends, s)
		}
	}
	go func() {
		s := <-ends
		// The go that read this process's output may be gone: a test that prints must not end the process in the middle of this.
		signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
		l.mu.Lock() // for good
		var worlds []base.World
		for _, w := range l.worlds {
			worlds = append(worlds, w)
		}
		base.StopCommands(worlds)
		os.Exit(128 + int(s.(syscall.Signal)))
	}()
}
