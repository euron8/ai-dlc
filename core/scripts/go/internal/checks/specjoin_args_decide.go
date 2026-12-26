package checks

import (
	"fmt"

	"ai-dlc/internal/base"
)

// SpecJoinVerb is the verb's name after the program.
const SpecJoinVerb = "check spec-join"

// SpecJoinUsage is the arguments it takes.
const SpecJoinUsage = "--spec <dir> --prd <file> [--story <file>]... [--spine <file>] [--spine-lint <json>] [--trace-verdict <json>] [--baseline <file>] [--locked-requirements <file>]"

// SpecJoinArgs is a call taken apart; "" is an argument that was not given.
type SpecJoinArgs struct {
	Spec, PRD, Spine, Lint, Trace, Baseline, Locked string
	Stories                                         []string
}

// SpecJoinParse reads the arguments. problem is "" for a whole call, "usage" when the usage line answers it,
// and otherwise what is wrong. A flag given again replaces its value, except --story, which adds one.
func SpecJoinParse(args []string) (a SpecJoinArgs, problem string) {
	one := map[string]*string{
		"--spec": &a.Spec, "--prd": &a.PRD, "--spine": &a.Spine, "--spine-lint": &a.Lint,
		"--trace-verdict": &a.Trace, "--baseline": &a.Baseline, "--locked-requirements": &a.Locked,
	}
	for len(args) > 0 {
		flag := args[0]
		if flag == "-h" || flag == "--help" {
			return a, "usage"
		}
		to := one[flag]
		if to == nil && flag != "--story" {
			return a, fmt.Sprintf("unexpected argument '%s'", base.ShownName(flag))
		}
		if len(args) < 2 {
			return a, "usage"
		}
		value := args[1]
		args = args[2:]
		switch {
		case flag == "--locked-requirements" && value == "":
			return a, "--locked-requirements was given an EMPTY value. That is not the same as omitting it: omitting the flag falls back to scanning the memlog and says so, while an empty value asks for a declared population and supplies none. Pass the sprint's locked-requirements.md, or drop the flag."
		case value == "":
			return a, flag + " was given an EMPTY value. That is not the same as omitting it: name the file, or drop the flag."
		case flag == "--story":
			a.Stories = append(a.Stories, value)
		default:
			*to = value
		}
	}
	return a, ""
}
