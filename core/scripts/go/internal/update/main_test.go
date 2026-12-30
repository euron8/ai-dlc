package update

import (
	"flag"
	"fmt"
	"os"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/share"
)

// TestSharesFit asks again what TestMain asks: package testing logs what a test reads, and nothing that is read before the tests begin.
func TestSharesFit(t *testing.T) {
	if out, err := share.Out("."); err != nil || out == 0 {
		t.Errorf("%d tests are left to the shares: %v", out, err)
	}
}

// TestMain leaves the tests of the other shares out of a run of everything: internal/basetest/share says which package runs which. A
// test whose name fits no share runs here. `go test ./internal/update` alone does not show, when it passes, that it left any out:
// update whole is `./internal/update/...`. A run that names its tests, by -run, -skip or -list, gets what it names.
func TestMain(m *testing.M) {
	flag.Parse()
	named := false
	for _, f := range []string{"test.run", "test.skip", "test.list"} {
		named = named || flag.Lookup(f).Value.String() != ""
	}
	if !named {
		out, err := share.Out(".")
		if err == nil {
			err = flag.Set("test.skip", share.Skip())
		}
		if err != nil {
			fmt.Printf("FAIL: package update leaves a part of its tests to other packages, and cannot: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("package update leaves out %d tests, %s; the packages below internal/update run them\n", out, share.Skip())
	}
	code := basetest.RunShared(m)
	settledGone()
	os.Exit(code)
}
