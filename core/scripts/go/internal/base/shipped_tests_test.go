package base

import (
	"slices"
	"strings"
	"testing"
)

func TestShippedTestNames(t *testing.T) {
	names := ShippedTestNames()
	if len(names) != 256 || !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Fatalf("%d names, or not sorted, or one twice", len(names))
	}
	for _, n := range names {
		if strings.Trim(n, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
			t.Errorf("%q is no directory's name", n)
		}
	}
	// One from the installer's first list, one with no program of its own, and three the uninstaller misses.
	for _, n := range []string{"check-17-bypass", "lib", "check-1c-bypass", "ledger-reverify-d", "reconcile-emit-report-d"} {
		if !slices.Contains(names, n) {
			t.Errorf("%s is missing", n)
		}
	}
	if slices.Contains(names, "no-such-test") {
		t.Error("the list holds a name nothing had")
	}
}
