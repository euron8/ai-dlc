package state

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
)

// landSayWriter runs a step before each print of what was put back.
type landSayWriter struct {
	io.Writer
	step func()
}

func (l landSayWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "LAND-HOOK-DIRT: set aside in ") {
		l.step()
	}
	return l.Writer.Write(p)
}

// A signal that ends the process when the verb is about to print what was put back: it is said all the same, and
// so is a file that was not put back, with the place of its copy.
func TestRetroLandSaysAtASignal(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, hook, holds string // hook: what a hook makes of the file while it is set aside
		says              []string
	}{
		{"every file is back", "", "one\ntrunk\nmine\n", []string{landLog + " appended\n"}},
		{"one is not", "whole\n", "whole\n", []string{"LAND-HOOK-DIRT: NOT RESTORED " + landLog, "the working copy is saved at ", landLog + " kept-current\n"}},
	} {
		x := landNew(t)
		x.put(landLog, "one\nmine\n")
		plain, fetches := *x.retroKit, 0
		if c.hook != "" {
			x.hook(func(args []string) {
				if args[0] == "fetch" {
					if fetches++; fetches == 2 {
						plain.put(landLog, c.hook)
					}
				}
			})
		}
		landEnd(t, x, func(end func(), _ <-chan struct{}) base.World {
			w := x.w
			w.Stdout = landSayWriter{w.Stdout, func() {
				end()
				select {} // the process is gone: the verb's print never comes
			}}
			return w
		})
		x.retroKit = &plain
		x.holds(landLog, c.holds)
		out := x.c.Stdout()
		if n := strings.Count(out, "LAND-HOOK-DIRT: set aside in "); n != 1 {
			t.Errorf("%s: said %d times: %s", c.name, n, out)
		}
		for _, s := range c.says {
			if !strings.Contains(out, s) {
				t.Errorf("%s: %q is not said: %s", c.name, s, out)
			}
		}
	}
}

// A signal while a file is being put back: the exit function says what was put back, and the verb, which has
// the same text before it, does not say it again.
func TestRetroLandSaysOnceAfterASignal(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	said, came := make(chan bool), make(chan string, 2) // the exit function is at its print; what the verb came to
	landEnd(t, x, func(end func(), over <-chan struct{}) base.World {
		w, writes, signalled := x.w, 0, false // both are the verb's own
		var verb routine.ID
		atExit, sleep := w.AtExit, w.Sleep
		w.AtExit = func(f func(base.World)) {
			atExit(func(side base.World) {
				side.Stdout = landSayWriter{side.Stdout, func() {
					close(said)
					got := "" // what the verb came to first
					read := func() bool {
						if got == "" {
							select {
							case got = <-came:
							default:
							}
						}
						return got != ""
					}
					// A verb that is over, or stopped for good, sends nothing more.
					routine.Until(read, func() bool {
						select {
						case <-over:
							return true
						default:
							return verb.Waits(routine.ForGood)
						}
					})
					read() // it may have sent just before
					if got != "its stop" {
						t.Errorf("after the signal the verb came to %q", got)
					}
				}}
				f(side)
			})
		}
		w.Sleep = func(d time.Duration) {
			if signalled {
				came <- "its stop"
			}
			sleep(d)
		}
		w.Stdout = landSayWriter{w.Stdout, func() {
			if signalled { // one before the signal passes: the verb then ends, and landEnd fails the test
				came <- "its print"
				<-said
			}
		}}
		w.FS = landFS{w.FS, func() {
			if writes++; writes == 2 { // the first is the reset
				verb = routine.Self()
				started := make(chan bool)
				x.w.AtExit(func(base.World) { close(started) }) // the last registered runs first
				go end()
				<-started
				signalled = true
			}
		}}
		return w
	})
	x.holds(landLog, "one\ntrunk\nmine\n")
	if out := x.c.Stdout(); strings.Count(out, "LAND-HOOK-DIRT: set aside in ") != 1 {
		t.Error(out)
	}
}

// landDeafWriter is an output that takes nothing of what was put back.
type landDeafWriter struct{ io.Writer }

func (l landDeafWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "LAND-HOOK-DIRT: set aside in ") {
		return 0, errors.New("given up")
	}
	return l.Writer.Write(p)
}

// The verb's print of what was put back failed, as one does that is given up at a signal: the exit function says it.
func TestRetroLandSaysWhatAPrintDidNot(t *testing.T) {
	basetest.Beside(t)
	x := landNew(t)
	x.put(landLog, "one\nmine\n")
	w := x.w
	w.Stdout = landDeafWriter{w.Stdout}
	if r := RetroLand(w, nil); r.Exit != 0 {
		t.Fatalf("exit %d", r.Exit)
	}
	x.holds(landLog, "one\ntrunk\nmine\n")
	base.EndOnSignal(x.w, "ai-dlc", 15)
	if out := x.c.Stdout(); strings.Count(out, "LAND-HOOK-DIRT: set aside in ") != 1 {
		t.Error(out)
	}
}
