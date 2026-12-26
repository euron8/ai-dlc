package state

import "ai-dlc/internal/base"

// The rows of unit T2: the four scripts whose work is the session verbs. The admission probe alone has no
// verb: only programs asked it, and they call SessionProbe.
func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	for _, r := range []struct{ old, form, verb string }{
		{"handoff-run", "commit", SessionHandoffCommitVerb},
		{"handoff-run", "finish", SessionHandoffFinishVerb},
		{"handoff-run", "blocked", SessionHandoffBlockedVerb},
		{"handoff-run", "clear-pause", SessionClearPauseVerb},
		{"resume-preflight", "", SessionPreflightVerb},
		{"step-resume-ranges", "", SessionResumeRangesVerb},
		{"suite-admission", "", SessionAdmitVerb},
		{"suite-admission", "--probe" + "-only", ""},
	} {
		row := base.Replacement{Old: scripts + r.old + ".sh", Form: r.form}
		if r.verb != "" {
			row.Verb = prog + r.verb
		} else {
			row.Note = "no command of its own: a program asks state.SessionProbe"
		}
		base.AddReplaced(row)
	}
}
