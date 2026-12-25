package release

import "ai-dlc/internal/base"

// The plan verbs of `ai-dlc-release`.
const (
	planVerbShape    = "plan shape"
	planVerbCoverage = "plan coverage"
	planVerbRotate   = "plan rotate"
	planVerbApply    = "plan rotate-apply"
)

const planRotateUsage = "<plan> [--ceiling <n>] [--archive <p>]"

func init() {
	base.Register(base.Verb{Name: planVerbShape, Usage: "[<file>...]", Run: planShape, Group: base.GroupReleasePush})
	base.Register(base.Verb{Name: planVerbCoverage, Run: planCoverage, Group: base.GroupReleasePush})
	base.Register(base.Verb{Name: planVerbRotate, Usage: planRotateUsage, Run: planRotateAs(planReport)})
	base.Register(base.Verb{Name: planVerbApply, Usage: planRotateUsage, Run: planRotateAs(planApply)})
}

func planRotateAs(word string) func(w base.World, args []string) base.Result {
	return func(w base.World, args []string) base.Result {
		return PlanRotate(w, append([]string{word}, args...))
	}
}
