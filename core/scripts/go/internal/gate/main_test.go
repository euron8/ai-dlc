package gate

import (
	"fmt"
	"os"
	"testing"
)

// TestMain gives every program a test starts a home and a temporary directory of the test run's own.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "gate-test-")
	if err == nil {
		err = os.Setenv("HOME", dir)
	}
	if err == nil {
		err = os.Setenv("TMPDIR", dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
