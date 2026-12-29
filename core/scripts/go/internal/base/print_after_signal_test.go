package base

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fullPipe is a pipe that takes nothing more until it is read, and how much it holds.
func fullPipe(t *testing.T) (r, w *os.File, held int) {
	t.Helper()
	var fd [2]int
	if err := syscall.Pipe(fd[:]); err != nil {
		t.Fatal(err)
	}
	if err := syscall.SetNonblock(fd[1], true); err != nil {
		t.Fatal(err)
	}
	for size := 4096; size > 0; {
		n, err := syscall.Write(fd[1], []byte(strings.Repeat(".", size)))
		if err != nil {
			size /= 2
			continue
		}
		held += n
	}
	if err := syscall.SetNonblock(fd[1], false); err != nil {
		t.Fatal(err)
	}
	r, w = os.NewFile(uintptr(fd[0]), "r"), os.NewFile(uintptr(fd[1]), "w")
	t.Cleanup(func() { r.Close() }) // which ends a print that still waits
	return r, w, held
}

// printTimer stands in for the timer of a print: asked is told when one is set, and fire ends it.
func printTimer(t *testing.T) (asked chan time.Duration, fire chan time.Time) {
	asked, fire = make(chan time.Duration, 8), make(chan time.Time, 8)
	old := printAfter
	printAfter = func(d time.Duration) <-chan time.Time { asked <- d; return fire }
	t.Cleanup(func() { printAfter = old })
	return asked, fire
}

type printAnswer struct {
	n   int
	err error
}

func printOn(o outStream, text string) chan printAnswer {
	c := make(chan printAnswer, 1)
	go func() {
		n, err := o.Write([]byte(text))
		c <- printAnswer{n, err}
	}()
	return c
}

// After a signal a print that nobody reads is given up at its time, and the next twelve on that stream at once; the
// other stream is still printed on.
func TestPrintAfterASignalIsGivenUp(t *testing.T) {
	_, w, _ := fullPipe(t)
	asked, fire := printTimer(t)
	e := NewExits()
	e.stop()
	first := printOn(outStream{w, e}, "a line\n")
	if d := <-asked; d != termGrace() {
		t.Errorf("it waits %v, want %v", d, termGrace())
	}
	fire <- time.Time{}
	if a := <-first; a.n != 0 || !errors.Is(a.err, errUnread) {
		t.Errorf("given up: %+v", a)
	}
	for i := 2; i <= 13; i++ {
		if a := <-printOn(outStream{w, e}, "more\n"); a.n != 0 || !errors.Is(a.err, errUnread) || len(asked) != 0 {
			t.Errorf("print %d: %+v, timers %d", i, a, len(asked))
		}
	}
	r2, w2, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()
	if a := <-printOn(outStream{w2, e}, "heard\n"); a.n != 6 || a.err != nil {
		t.Errorf("the other stream: %+v", a)
	}
	w2.Close()
	if b, _ := io.ReadAll(r2); string(b) != "heard\n" {
		t.Errorf("the other stream's reader has %q", b)
	}
}

// A print whose reader comes back is whole: after a signal when it comes before the time is up, and with no
// signal however late it comes, for no time is set then.
func TestPrintWaitsForItsReader(t *testing.T) {
	for _, signalled := range []bool{false, true} {
		r, w, held := fullPipe(t)
		asked, _ := printTimer(t)
		e := NewExits()
		if signalled {
			e.stop()
		}
		text := strings.Repeat("0123456789abcde\n", 3*held/16) // more than the pipe holds
		c := printOn(outStream{w, e}, text)
		if signalled {
			<-asked
		}
		got := make([]byte, held+len(text))
		if _, err := io.ReadFull(r, got); err != nil {
			t.Fatal(err)
		}
		if a := <-c; a.n != len(text) || a.err != nil {
			t.Errorf("signalled %v: %+v", signalled, a)
		}
		if string(got[held:]) != text {
			t.Errorf("signalled %v: the reader has another text", signalled)
		}
		if len(asked) != 0 {
			t.Errorf("signalled %v: %d more timers", signalled, len(asked))
		}
		w.Close()
	}
}

// The verb has returned, and an exit function's print waits for its reader when the signal comes: it is given up
// too, for the signal's side waits until that function has ended.
func TestPrintThatWaitsInAnExitFunctionIsGivenUp(t *testing.T) {
	r, w, held := fullPipe(t)
	asked, fire := printTimer(t)
	e, gone := NewExits(), make(chan printAnswer, 1)
	e.AtExit(func(World) {
		n, err := outStream{w, e}.Write([]byte(strings.Repeat("x", 3*held)))
		gone <- printAnswer{n, err}
	})
	go e.Run()
	// Its first byte is read, and what is left is more than the pipe holds: the print is under way and waits.
	if _, err := io.ReadFull(r, make([]byte, held+1)); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 0 {
		t.Error("a time was set before the signal")
	}
	e.stop()
	<-asked
	fire <- time.Time{}
	if a := <-gone; a.n != 0 || !errors.Is(a.err, errUnread) {
		t.Errorf("given up: %+v", a)
	}
	ended := make(chan bool)
	go func() { e.Run(); close(ended) }()
	<-ended
}

// The verb's print waits when the signal comes, and the verb holds what the exit function needs: the print is given
// up, and the exit function's own print on that stream is still made.
func TestPrintUnderALockIsGivenUp(t *testing.T) {
	r, w, held := fullPipe(t)
	asked, fire := printTimer(t)
	e := NewExits()
	var mu sync.Mutex
	said, gone := make(chan printAnswer, 1), make(chan printAnswer, 1)
	e.AtExit(func(World) {
		mu.Lock()
		defer mu.Unlock()
		n, err := outStream{w, e}.Write([]byte("undone\n"))
		said <- printAnswer{n, err}
	})
	go func() {
		mu.Lock()
		defer mu.Unlock()
		n, err := outStream{w, e}.Write([]byte(strings.Repeat("x", 3*held)))
		gone <- printAnswer{n, err}
	}()
	// Its first byte is read, and what is left is more than the pipe holds: the print is under way and waits.
	if _, err := io.ReadFull(r, make([]byte, held+1)); err != nil {
		t.Fatal(err)
	}
	exit := make(chan int, 1)
	go func() { exit <- EndOnSignal(World{}.WithExits(e), "p", 15) }()
	<-asked
	fire <- time.Time{}
	if a := <-gone; a.n != 0 || !errors.Is(a.err, errUnread) {
		t.Errorf("the verb's: %+v", a)
	}
	<-asked
	rest := make([]byte, 3*held-1+len("undone\n"))
	if _, err := io.ReadFull(r, rest); err != nil {
		t.Fatal(err)
	}
	if a := <-said; a.err != nil || !strings.HasSuffix(string(rest), "xundone\n") {
		t.Errorf("the exit function's: %+v", a)
	}
	if n := <-exit; n != 143 {
		t.Errorf("exit %d", n)
	}
}
