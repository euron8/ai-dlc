package basetest

import (
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"time"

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

// endOnSignal makes the first TERM, INT, HUP or QUIT end the commands of the listed Worlds, then this process with 128 plus the signal's
// number. An INT or a HUP that is ignored stays so. A QUIT first says where every goroutine stands, as Go's own answer to it does: by it
// `release go-test` stops a program that is silent. No exit function of a World runs: it is a test's, and may fail one that is over.
func endOnSignal(l *worldList) {
	ends := make(chan os.Signal, 1)
	for _, s := range []os.Signal{syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGINT, syscall.SIGHUP} {
		if s == syscall.SIGTERM || s == syscall.SIGQUIT || !signal.Ignored(s) {
			signal.Notify(ends, s)
		}
	}
	go func() {
		s := <-ends
		// The go that read this process's output may be gone: a test that prints must not end the process in the middle of this.
		signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
		if s == syscall.SIGQUIT {
			sayStacks(os.Stderr, stacksWait)
		}
		l.mu.Lock() // for good
		var worlds []base.World
		for _, w := range l.worlds {
			worlds = append(worlds, w)
		}
		base.StopCommands(worlds)
		os.Exit(128 + int(s.(syscall.Signal)))
	}()
}

// stacksWait is how long the clean-up waits for the stacks to be written: nobody may be reading them.
const stacksWait = 5 * time.Second

// sayStacks writes the stack of every goroutine, and returns when that is done or the time has passed.
func sayStacks(to io.Writer, most time.Duration) {
	text := make([]byte, 1<<20)
	for n := runtime.Stack(text, true); ; n = runtime.Stack(text, true) {
		if n < len(text) {
			text = text[:n]
			break
		}
		text = make([]byte, 2*len(text))
	}
	done := make(chan struct{})
	go func() {
		io.WriteString(to, "SIGQUIT: quit\n\n"+string(text)+"\n")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(most):
	}
}
