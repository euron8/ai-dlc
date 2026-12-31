package base

import (
	"errors"
	"testing"
	"time"
)

// Out says what processor time the command used and the processes under it that were waited for, also after a stop.
func TestOutHoldsTheProcessorTime(t *testing.T) {
	t.Parallel()
	run := OSRun(t.TempDir())
	of := func(c Cmd) time.Duration {
		t.Helper()
		out := run(c)
		if out.Err != nil && !errors.Is(out.Err, ErrTimeout) {
			t.Fatalf("%+v", out)
		}
		return out.User + out.System
	}
	// The command after the parentheses keeps the shell from running the inner one in its own place.
	none := of(Cmd{Argv: []string{"/bin/sh", "-c", "(:); :"}})
	burnt := of(Cmd{Argv: []string{"/bin/sh", "-c", "(i=0; while [ $i -lt 200000 ]; do i=$((i+1)); done); :"}})
	if none <= 0 || burnt <= none {
		t.Errorf("a child that works: %v, one that does nothing: %v", burnt, none)
	}
	out := run(Cmd{Argv: []string{"/bin/sh", "-c", "while kill -0 $PPID 2>/dev/null; do :; done"}, Timeout: 300 * time.Millisecond})
	if !errors.Is(out.Err, ErrTimeout) || out.Exit != -1 || out.User+out.System <= 0 {
		t.Errorf("a command past its limit: %+v", out)
	}
	if out := run(Cmd{Argv: []string{"/no/such/program"}}); out.Err == nil || out.User != 0 || out.System != 0 {
		t.Errorf("a command that did not start: %+v", out)
	}
}
