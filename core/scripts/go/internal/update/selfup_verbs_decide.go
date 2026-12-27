package update

import "strings"

// selfupArgs reads `[--dist <repo>]` and then exactly n arguments. An argument that is empty, or that git would
// take for an option, is refused.
func selfupArgs(args []string, n int) (dist string, rest []string, ok bool) {
	if len(args) >= 2 && args[0] == "--dist" {
		if dist, args = args[1], args[2:]; dist == "" {
			return "", nil, false
		}
	}
	if len(args) != n {
		return "", nil, false
	}
	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			return "", nil, false
		}
	}
	return dist, args, true
}

// selfupExit is the exit of each of the gate's outcomes.
func selfupExit(outcome string) int {
	switch outcome {
	case SelfupOK:
		return 0
	case SelfupDefer:
		return 1
	}
	return 2
}
