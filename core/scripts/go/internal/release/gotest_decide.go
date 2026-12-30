package release

import "fmt"

// goTestAsk divides the words of `release go-test`: the flags, handed to every `go test`, the packages, and -all, which is the verb's own.
// No package named is every package of the module.
func goTestAsk(args []string) (flags, packages []string, all bool, err error) {
	for _, a := range args {
		switch {
		case a == "":
			return nil, nil, false, fmt.Errorf("an argument is empty")
		case a == "-args" || a == "--args":
			return nil, nil, false, fmt.Errorf("%s is not taken: no test of this module reads a word of its own", a)
		case a == "-all" || a == "--all":
			all = true
		case a[0] == '-':
			flags = append(flags, a)
		default:
			packages = append(packages, a)
		}
	}
	if len(packages) == 0 && len(flags) > 0 {
		return nil, nil, false, fmt.Errorf("a flag of go test needs a package, for example ./internal/base")
	}
	if len(packages) == 0 {
		packages = []string{"./..."}
	}
	return flags, packages, all, nil
}

// goTestWords begin every go test the verbs start, after the program itself. No clock ends a package: -timeout=0 takes away the ten minutes
// that go gives one by default, and -json makes go hand on what a test program says as it comes, so that goTester.goTest sees a silent one.
// With -count=1 no result comes from go's own cache, which does not know what a program read that a test started. What need not run again is
// goPasses' to say.
var goTestWords = []string{"test", "-count=1", "-p", "1", "-timeout=0", "-json"}
