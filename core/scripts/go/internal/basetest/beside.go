package basetest

import "testing"

// besides is how many tests that called Beside run at a time in one test process. The tests start commands and
// rename files, and the system does both for the whole machine one after another: past a few at once they wait
// for one another and take longer. The number is fixed, so it is the same on every machine.
var besides = make(chan struct{}, 8)

// Beside lets a test run at the same time as others that call it, a few at a time. It is for a test that shares
// nothing: its World is its own, and it changes nothing that belongs to the whole process. The testing package
// starts these tests once every other test of the package has ended, and subtests that call it once the test that
// holds them has returned. That test does not call it itself: it would keep a place while they wait for one.
func Beside(t *testing.T) {
	t.Helper()
	t.Parallel()
	besides <- struct{}{}
	t.Cleanup(func() { <-besides })
}

// Alone is called by whatever changes something that belongs to the whole process: a registered verb, a table, a
// function kept in a variable. It fails a test that runs beside others, now or later: Setenv panics in one, and is
// used here for that alone.
func Alone(t *testing.T) {
	t.Helper()
	t.Setenv("AI_DLC_TEST_ALONE", "1")
}
