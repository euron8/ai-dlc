package hooks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// Every sentence the advisor gate says.

const shcmdAdvName = "ai-dlc-advisor-gate"

const shcmdAdvEntryName = "gate entry (" + shcmdGateArms + " or Check 12 gate-log append)"

func shcmdAdvWhat(kind string) string {
	switch kind {
	case shcmdAdvPush:
		return "git push"
	case shcmdAdvMerge:
		return "PR merge"
	case shcmdAdvClose:
		return "gate close"
	case shcmdAdvGatelog:
		return shcmdAdvEntryName
	case shcmdAdvRecord:
		return "verdict or repair-record write"
	}
	return kind
}

func shcmdAdvSkipText() string {
	return shcmdAdvName + ": DENIED -- this git push skips the pre-push hook (--no-verify). A pipeline push runs the hook, always: " +
		"no judgement that a change is artifact-only, and no advisor call, licenses skipping it. Run the prescribed push without the flag " +
		"(steps/handoff.md step 3: git push -u origin HEAD, the whole command). If that push exits non-zero (pre-push: BLOCKED. included), " +
		"follow handoff.md step 3: run " + shcmdProgram + " " + state.SessionHandoffBlockedVerb + ", which reads the pre-push hook's own refusal record " +
		"and either pauses the pipeline (report the failing gate to the operator in ONE line and stop there; the operator decides whether the " +
		"hook is fixed or bypassed), or, for the artifact-path gate alone, applies that gate's own printed remedy and names " +
		shcmdProgram + " " + state.SessionHandoffCommitVerb + " and one more push, or refuses and names the remedy."
}

func shcmdAdvTranscriptText(projects string) string {
	return shcmdAdvName + ": DENIED -- this call writes a harness transcript (*" + shcmdAdvTranscriptExt + ") under " + projects +
		". The advisor gate decides from those files, so an agent must never edit, move, truncate or delete them. Reading one is allowed. " +
		"Write your output somewhere else."
}

// shcmdAdvOwedText is the refusal of an owed call. It names the one tool whose call clears it.
func shcmdAdvOwedText(j shcmdAdvJudged, lead, anchored bool) string {
	what := shcmdAdvWhat(j.Owed[0])
	kinds := "(push, PR merge, gate close, " + shcmdAdvEntryName + ", verdict or repair-record write)"
	var b strings.Builder
	b.WriteString(shcmdAdvName + ": DENIED -- call ")
	if j.State.Grant == record.AdvisorGrantOn {
		b.WriteString("the advisor in a message of its own, read its answer, then retry the same command. This " + what +
			" is a SKILL.md Rule 32 touchpoint, and this agent holds the advisor tool with no advisor attempt since its last " + what +
			". Each kind " + kinds + " owes its own call; one call covers the next action of every kind. Any attempt clears this, including one " +
			"that errors; if the advisor answers 'unavailable' the gate drops to a warning. This is not a push or merge failure: do not record " +
			"it as one. This agent holds the built-in advisor tool, so call the built-in advisor tool itself; a call to " +
			record.AdvisorConsultTool + " does not clear this gate.")
	} else {
		b.WriteString(record.AdvisorConsultTool + " in a message of its own, read its answer, then retry the same command. This " + what +
			" is a SKILL.md Rule 32 touchpoint, and this agent has no built-in advisor grant but holds " + record.AdvisorConsultTool +
			", with no consult since its last " + what + ". Each kind " + kinds + " owes its own consult; one consult covers the next action of " +
			"every kind. Any consult clears this, including one that errors. This is not a push or merge failure: do not record it as one.")
	}
	if !lead {
		b.WriteString(" For a teammate the consult is owed once per deliverable, before the write or mark that completes it, and this call is that one.")
		if anchored {
			b.WriteString(" Consult now, put what it changes into the file, then make this call again. A consult made before your first edit since your last completed deliverable does not count.")
		}
	}
	return b.String()
}

func shcmdAdvWarnText(kind string) string {
	return shcmdAdvName + ": this " + shcmdAdvWhat(kind) + " is owed an advisor call (SKILL.md Rule 32), and this agent's most recent advisor " +
		"result is an 'unavailable' error, so the harness has withdrawn the tool and the call is NOT blocked. A later successful advisor " +
		"result re-arms the gate."
}

// The lines for standard error. shcmdAdvLine puts the gate's name before one and ends it.
func shcmdAdvLine(text string) string { return shcmdAdvName + ": " + text + "\n" }

// shcmdAdvExpiryText is the wait's end with the call's line never seen.
func shcmdAdvExpiryText(seconds int, overlap bool, judged string) string {
	return FrameHoldSentence(seconds, overlap) + " (" + base.ShownName(judged) + "); its message may still hold an advisor attempt, so the gate is silent"
}

const shcmdAdvNoPathText = "no transcript_path in the hook input; gate skipped"

func shcmdAdvNoFileText(judged string) string {
	return "no readable transcript for this agent (" + base.ShownName(judged) + "); gate skipped"
}

func shcmdAdvNoIDText(judged string) string {
	return "the hook input carries no tool_use_id, so the incoming call's own transcript line can never be seen (" + base.ShownName(judged) +
		"); its message may still hold an advisor attempt, so the gate is silent"
}

func shcmdAdvUnheldText(judged string) string {
	return "this agent holds neither the built-in advisor nor " + record.AdvisorConsultTool + " (" + base.ShownName(judged) + "), so no call of its could clear a refusal; gate skipped"
}

func shcmdAdvGitText(what, dir string) string {
	return "git could not say " + what + " in " + base.ShownName(dir) + "; the push is judged as any other"
}
