package hooks

import (
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// Every reason the foreground-budget check prints. A command in a reason is built from the constant of the
// unit that owns the verb or the flag, and an argument form from the verb's registered usage.

const (
	// shcmdProgram is how a command is typed from the project's root.
	shcmdProgram = "scripts/" + shcmdEntry + "/go/" + shcmdEntry
	// shcmdWaitBeatEnv sets how long one wait beat polls, in seconds.
	shcmdWaitBeatEnv = "AI_DLC_WAIT_BEAT_SECS"
	// shcmdBarePushText is the push the pipeline prescribes.
	shcmdBarePushText = "git push -u origin HEAD"

	shcmdBackground = "run_in_background: true"
	shcmdLongCall   = "timeout: 600000"
)

// shcmdMillis prints a declared timeout; one past a trillion prints as a trillion.
func shcmdMillis(ms float64) string { return strconv.FormatFloat(min(ms, 1e12), 'f', 0, 64) }

// shcmdUsage is a verb typed whole, with its registered argument form.
func shcmdUsage(verb string) string {
	for _, v := range base.Verbs() {
		if v.Name == verb && v.Usage != "" {
			return shcmdProgram + " " + verb + " " + v.Usage
		}
	}
	return shcmdProgram + " " + verb + " --help"
}

// shcmdShapeReason is the reason for a call refused whatever its timeout, "" for the other verdicts.
func shcmdShapeReason(v shcmdVerdict) string {
	switch v {
	case shcmdWaiter:
		return "AI/DLC: this Bash call backgrounds `" + round.WaitVerb + "` with a shell `&`. The waiter's completion notification then never " +
			"reaches you: the call returns at once and the beat is orphaned. Re-issue the same command WITHOUT the `&` and with " +
			shcmdBackground + ", one waiter per call, and act on its completion notification."
	case shcmdRepair:
		return "AI/DLC: this FOREGROUND Bash call runs `" + round.WaitVerb + " " + round.WaitCompleteRepairFlag + "`. That beat keeps polling past its " +
			"quantum while the dispatched agent's transcript advances, so it outlives any foreground timeout; the harness then moves it to " +
			"the background and the caller loses the verdict (rule-29). Re-issue the same command with " + shcmdBackground + ", one waiter " +
			"per call, and act on its completion notification. `" + round.WaitStatusVerb + "` and a --help call may stay in the foreground."
	case shcmdSnapshot:
		return "AI/DLC: this Bash call writes " + shcmdSnapName + " by shell (sed -i, perl -i, a > or >> redirect, tee, cp/mv/install/ln onto it, " +
			"git checkout/restore of it, or an interpreter open/write_text on it). A shell write skips the stamp judge. Make the change with `" +
			shcmdProgram + " " + record.SnapshotUpdateVerb + "`, which judges the stamps before it writes: one Bash call, nothing chained " +
			"after it, operations applied in order. Its form is `" + shcmdUsage(record.SnapshotUpdateVerb) + "`; `" + shcmdProgram + " " +
			record.SnapshotUpdateVerb + " --help` lists every operation. Reading the snapshot by shell is not refused."
	case shcmdUnread:
		return "AI/DLC: this Bash call nests commands too deep to be read whole, and it names `" + round.WaitVerb + "` or " + shcmdSnapName +
			", so it cannot be told from a backgrounded waiter or a shell write of the snapshot. Re-issue it as separate Bash calls with no " +
			"shell inside a shell."
	}
	return ""
}

// shcmdBudgetReason is the reason for a call over the budget. A push gets neither general remedy: in the
// background it loses the exit code the step reads, and under the budget it outlives its timeout. A
// subagent's poll gets its own: a shorter timeout only cuts it off, and a background job wakes the spawner.
func shcmdBudgetReason(c shcmdCall, push shcmdPush, poll bool, budget int, set bool) string {
	ms := shcmdMillis(c.Timeout)
	where := "the default; " + steer.BudgetEnv + " overrides it"
	if set {
		where = steer.BudgetEnv
	}
	over := ms + " ms, over the " + strconv.Itoa(budget) + "s steering budget (" + where + ")"
	switch {
	case push == shcmdPushMoved:
		return "AI/DLC steering budget: this FOREGROUND Bash call is a git push made from another directory, in a form other than the one push the " +
			"pipeline exempts at timeout " + ms + " ms. Issue `cd <path> && " + shcmdBarePushText + "` with nothing after it (or `" + shcmdBarePushText +
			"` as the whole command when already in that directory), at the same timeout and in the foreground. Read the push's exit code " +
			"from the tool result."
	case push == shcmdPushFirst:
		return "AI/DLC steering budget: this FOREGROUND Bash call starts with a git push and is not the bare push the pipeline exempts at timeout " + ms +
			" ms. Drop the chained commands and whatever wraps the push: the push is the whole command, `" + shcmdBarePushText + "` and nothing " +
			"after it, at the same timeout and in the foreground. Read the push's exit code from the tool result; a `; echo $?`, a " +
			"`| tail` or a redirect-then-read is not needed, and a pipe replaces the push's exit code with the last command's."
	case poll:
		beat := "`" + shcmdWaitBeatEnv + "=540 " + shcmdProgram + " " + round.WaitVerb + " "
		return "AI/DLC steering budget: this subagent's FOREGROUND Bash call is a poll (a loop that sleeps, or a sleep of " +
			strconv.Itoa(shcmdLongSleep) + " s or more) declaring timeout " + over + ". A foreground poll holds the agent idle, and the lead's " +
			"steering-budget count never sees a subagent's call. Run the job whose result you need ITSELF in the foreground with Bash `" +
			shcmdLongCall + "`; never `run_in_background` and never a poll loop. Only a job that can exceed 600 s is started in the background as " +
			"`<cmd> > <log> 2>&1; echo \"rc=$?\" > <sentinel>` (`<epoch>` the `date +%s` you read just before starting it) and waited on with " +
			beat + round.WaitOwnJobFlag + " " + round.WaitSinceFlag + " <epoch> " + round.WaitProgressPathFlag + " <log> <sentinel>` at `" + shcmdLongCall +
			"`, re-called until the sentinel is DELIVERED. A job that changes an environment (a deploy, a migration) is never stopped: if that " +
			"wait exits 1, read the tail of its log, SendMessage BLOCKED with that tail to main, and end the turn. To wait on ANOTHER agent's " +
			"deliverable paths, run " + beat + round.WaitCompleteFlag + " " + round.WaitSinceFlag + " <epoch> <paths>` in the foreground at `" +
			shcmdLongCall + "`, re-called until each is DELIVERED."
	}
	return "AI/DLC steering budget: this FOREGROUND Bash call declares timeout " + over + ". A foreground call blocks the operator from steering " +
		"until it returns, and `" + steer.VerbAudit + "` counts every one that runs past the budget. Re-issue the same call with " +
		shcmdBackground + " and collect its result when it completes, or declare a timeout of at most " + shcmdMillis(float64(budget)*1000) + " ms."
}

// shcmdBudgetMessage tells the operator that the budget cannot be read, so no call is held to it.
func shcmdBudgetMessage(err error) string {
	return "foreground-budget: " + err.Error() + "; this call is not held to the steering budget. Set " + steer.BudgetEnv +
		" to a whole number of seconds, or unset it for the default of " + strconv.Itoa(steer.BudgetDefault) + "."
}
