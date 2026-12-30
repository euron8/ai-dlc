package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// goTestAsk divides the words of `release go-test`: the flags, handed to every `go test`, and the packages.
func goTestAsk(args []string) (flags, packages []string, err error) {
	for _, a := range args {
		switch {
		case a == "":
			return nil, nil, fmt.Errorf("an argument is empty")
		case a == "-args" || a == "--args":
			return nil, nil, fmt.Errorf("%s is not taken: no test of this module reads a word of its own", a)
		case a[0] == '-':
			flags = append(flags, a)
		default:
			packages = append(packages, a)
		}
	}
	if len(packages) == 0 {
		return nil, nil, fmt.Errorf("no package is named, for example ./internal/base")
	}
	return flags, packages, nil
}

// goTestFlags is GOFLAGS for a go started here: the caller's, then -trimpath. Without it the directory of a package is in the key of its
// compiled form, so each worktree would compile the module again and keep all of it in the shared cache. .githooks/pre-push gives its go
// the same. Both set the variable, so a value kept by `go env -w GOFLAGS` is overridden here and there.
func goTestFlags(caller string) string {
	there := false
	for _, f := range base.FieldsAwk(caller) {
		if f = strings.TrimLeft(f, "-"); f == "trimpath" || strings.HasPrefix(f, "trimpath=") {
			there = f == "trimpath" // the last one counts
		}
	}
	switch {
	case caller == "":
		return "-trimpath"
	case there && !strings.ContainsAny(caller, `'"`): // inside quotes it may be part of another flag's value
		return caller
	}
	return caller + " -trimpath"
}

// goTestWords begin every go test the verbs start, after the program itself. With -count=1 no result comes from the cache: what the join
// tests read lies outside the module, where go sees no change.
var goTestWords = []string{"test", "-count=1", "-p", "1"}
