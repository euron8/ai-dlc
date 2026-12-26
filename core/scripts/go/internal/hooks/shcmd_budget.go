package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/steer"
)

func init() { Attach("foreground-budget", evPre, 1, shcmdBudgetRow) }

// shcmdBudgetRow refuses a backgrounded waiter, a foreground repair beat and a shell write of the snapshot,
// whatever the budget says; then a lead's foreground call, or a subagent's foreground poll, that declares a
// timeout over the steering budget. The budget is read only for a call that is held to it.
func shcmdBudgetRow(w base.World, p Payload) Answer {
	if p.ToolName != "Bash" {
		return Answer{}
	}
	ans := shcmdBudgetAnswer(w, p)
	if ans.Deny == "" && shcmdLoneSurrogate(p.Raw) {
		ans.Deny = shcmdSurrogateReason // after the refusals that name what the command does
	}
	return ans
}

func shcmdBudgetAnswer(w base.World, p Payload) Answer {
	call, ok := shcmdCallOf(p)
	if !ok {
		return Answer{}
	}
	verdict, push, poll := shcmdBudgetJudge(call)
	if verdict != shcmdBudgeted {
		return Answer{Deny: shcmdShapeReason(verdict)}
	}
	value := w.Env(steer.BudgetEnv)
	limits, err := steer.LimitsOf(value, "", "")
	if err != nil {
		return Answer{Message: shcmdBudgetMessage(err)}
	}
	if !shcmdOver(call.Timeout, limits.Budget) {
		return Answer{}
	}
	return Answer{Deny: shcmdBudgetReason(call, push, poll, limits.Budget, value != "")}
}
