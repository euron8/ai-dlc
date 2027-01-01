package base

import (
	"errors"
	"os"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
)

// inGroup runs one of the scripts of ends_own_test.go in a group of its own, and gives its number once it runs. It is collected when it ends.
func inGroup(t *testing.T, script string) int {
	t.Helper()
	dir := t.TempDir()
	w, _, _ := realSides(dir)
	ended := make(chan struct{})
	go func() { w.Run(loopIn(dir, script)); close(ended) }()
	pid := numberIn(t, dir+"/command")
	t.Cleanup(func() {
		select {
		case <-ended:
		default:
			syscall.Kill(pid, syscall.SIGKILL)
			<-ended
		}
	})
	return pid
}

const polite = `echo $$ > "$1/command"; ` + loops

// A Stop ends the command, and with it a group that a child of the command made for itself and in which TERM is not heeded. A group that the stop
// does not name runs on.
func TestStopEndsTheNamedGroups(t *testing.T) {
	graces(t, 10*time.Millisecond, time.Hour)
	dir, bystander := t.TempDir(), inGroup(t, deaf)
	w, _, _ := realSides(dir)
	started, stop := make(chan int, 1), make(chan []int, 1)
	c := loopIn(dir, "set -m; "+childDeaf) // with -m the child leads a group
	c.Started, c.Stop = started, stop
	res := make(chan Out, 1)
	go func() { res <- w.Run(c) }()
	command, child := numberIn(t, dir+"/command"), numberIn(t, dir+"/child")
	if got := <-started; got != command {
		t.Errorf("Started gave %d, and the command is %d", got, command)
	}
	if group, err := syscall.Getpgid(child); err != nil || group != child || group == command {
		t.Fatalf("the child is in group %d, %v: it has none of its own, and nothing is shown", group, err)
	}
	stop <- []int{command, child}
	if out := <-res; !errors.Is(out.Err, ErrStopped) || out.Exit != -1 {
		t.Errorf("want ErrStopped and exit -1, got %+v", out)
	}
	awaitGone(child) // that it was sent KILL is known when Run returns; that it is gone comes after
	if gone(bystander) {
		t.Error("a group that the stop did not name is gone")
	}
}

// A command that dies of TERM at once leaves a child in its group that has things to end: with EndsOwn the child has the grace for it at a stop,
// without it is killed when the command has ended.
func TestStopLeavesTimeToEndItsOwn(t *testing.T) {
	graces(t, time.Hour, time.Hour) // no verdict hangs on something being done in time
	for _, endsOwn := range []bool{true, false} {
		dir, stop, res := t.TempDir(), make(chan []int, 1), make(chan Out, 1)
		w, _, _ := realSides(dir)
		c := loopIn(dir, childEnds)
		c.EndsOwn, c.Stop = endsOwn, stop
		go func() { res <- w.Run(c) }()
		command, child := numberIn(t, dir+"/command"), numberIn(t, dir+"/child")
		stop <- nil
		awaitGone(command)
		var out Out
		if !endsOwn {
			out = <-res
		}
		os.WriteFile(dir+"/go", nil, 0o644)
		if endsOwn {
			out = <-res
		}
		awaitGone(child)
		if _, err := os.Stat(dir + "/done"); !errors.Is(out.Err, ErrStopped) || (err == nil) != endsOwn {
			t.Errorf("EndsOwn %v: %+v, and the child came to its end by itself: %v", endsOwn, out, err == nil)
		}
	}
}

// Of two groups the one that ends on TERM is let go when it is empty and is in no KILL, and the one that stays gets it.
func TestStopLetsAnEmptyGroupGo(t *testing.T) {
	stays, ends := inGroup(t, deaf), inGroup(t, polite)
	g, over, killed := &commandGroups{live: []int{stays, ends}}, make(chan time.Time), make(chan []int, 1)
	go func() { killed <- g.end(over) }()
	for slices.Contains(g.numbers(), ends) { // the grace is over when this test has seen the group go
		time.Sleep(time.Millisecond)
	}
	over <- time.Time{}
	if got := <-killed; !slices.Equal(got, []int{stays}) {
		t.Errorf("KILL went to %v, not to %d alone", got, stays)
	}
	awaitGone(stays)
}

// A number that would reach every process, this process's group or the command's own is not taken, beside two that are.
func TestStopRefusesNumbers(t *testing.T) {
	if got := furtherGroups([]int{0, 700, 1, -700, 50, 60, 701}, []int{50}, 60); !slices.Equal(got, []int{700, 701}) {
		t.Errorf("it would signal %v, not 700 and 701", got)
	}
}

// A command whose end is there when the stop comes was not stopped. Both are ready before Run looks again, so the run is repeated: the system's
// choice between two that are ready is by chance.
func TestStopAfterTheEnd(t *testing.T) {
	old := runWaited
	t.Cleanup(func() { runWaited = old })
	for range 30 {
		dir, stop, waited := t.TempDir(), make(chan []int, 1), make(chan struct{})
		w, _, _ := realSides(dir)
		var once sync.Once
		runWaited = func() { once.Do(func() { close(waited) }) }
		c := loopIn(dir, `until [ -e "$1/go" ]; do sleep 0.01; done; exit 7`)
		c.Stop, c.Idle = stop, time.Millisecond
		asked := false
		c.Alive = func() bool {
			if !asked {
				asked = true
				os.WriteFile(dir+"/go", nil, 0o644)
				<-waited
				stop <- nil
			}
			return true
		}
		if out := w.Run(c); out.Err != nil || out.Exit != 7 || !asked {
			t.Fatalf("want exit 7 and no error, got %+v, asked %v", out, asked)
		}
	}
}

// A closed channel is no stop: the command ends by itself.
func TestStopClosed(t *testing.T) {
	dir, stop := t.TempDir(), make(chan []int)
	close(stop)
	c := loopIn(dir, `until [ -e "$1/go" ]; do sleep 0.01; done; exit 7`)
	c.Stop = stop
	w, _, _ := realSides(dir)
	res := make(chan Out, 1)
	go func() { res <- w.Run(c) }()
	os.WriteFile(dir+"/go", nil, 0o644)
	if out := <-res; out.Err != nil || out.Exit != 7 {
		t.Errorf("want exit 7 and no error, got %+v", out)
	}
}

// A stop that comes when a signal is ending the process does not shorten the time that EndsOwn gives: the command comes to its end by itself.
func TestStopAfterASignal(t *testing.T) {
	graces(t, 10*time.Millisecond, time.Hour)
	dir, stop := t.TempDir(), make(chan []int, 1)
	w, e, _ := realSides(dir)
	c := loopIn(dir, slow)
	c.EndsOwn, c.Stop = true, stop
	go w.Run(c)
	command := numberIn(t, dir+"/command")
	ended := make(chan int, 1)
	go func() { ended <- EndOnSignal(w, "t", 15) }()
	for !e.stopped() {
		time.Sleep(time.Millisecond)
	}
	stop <- nil
	stop <- nil // there is room when the first was taken
	for len(stop) > 0 && !gone(command) {
		time.Sleep(time.Millisecond) // a Run that obeys the first takes no second, and kills the command
	}
	if gone(command) {
		t.Error("the stop ended the command")
	}
	os.WriteFile(dir+"/go", nil, 0o644)
	<-ended
	if _, err := os.Stat(dir + "/done"); err != nil {
		t.Error("it did not come to its end by itself:", err)
	}
}
