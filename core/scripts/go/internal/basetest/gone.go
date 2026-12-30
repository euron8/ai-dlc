package basetest

import (
	"errors"
	"syscall"
	"testing"
	"time"
)

// Gone waits until a process that was stopped is gone: one that was killed is there until the system has collected it, however long
// that takes. One that was not stopped has to run for as long as the test's process does, so that the test is stopped for its silence, which shows it.
func Gone(t testing.TB, pid int) {
	t.Helper()
	if pid <= 1 {
		t.Fatalf("no process to look for: %d", pid)
	}
	for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		time.Sleep(5 * time.Millisecond)
	}
}
