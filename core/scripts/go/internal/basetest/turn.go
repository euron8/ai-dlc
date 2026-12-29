package basetest

import (
	"fmt"
	"os"
	"slices"
)

// A run of `go test` that the push hook or `release go-test` did not start runs beside a push gate, and nothing stops it.
// Both of those set AI_DLC_GO_CACHE. go test alone gives a test binary the flag looked for here: a copy of itself that a test
// starts, and a binary built with -c and started by hand, have none.
func init() {
	if why := outOfTurn(os.Args[1:], os.Getenv("AI_DLC_GO_CACHE")); why != "" {
		fmt.Fprintln(os.Stderr, why)
		os.Exit(2)
	}
}

// outOfTurn is why a test binary with these arguments and that cache does not run, or "".
func outOfTurn(args []string, cache string) string {
	if cache != "" || !slices.ContainsFunc(args, func(a string) bool { return a == "-test.paniconexit0" || a == "-test.paniconexit0=true" }) {
		return ""
	}
	return "these tests are not started with go test itself: a push goes first, and that run would not give way to it.\n" +
		"From the root of the repository: core/scripts/go/ai-dlc-release release go-test [-run=<pattern>] ./internal/<package>"
}
