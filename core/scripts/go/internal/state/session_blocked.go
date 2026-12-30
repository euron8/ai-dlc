package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SessionHandoffBlocked is run after a push that ended other than 0. It reads the push hook's own record for
// HEAD and does one of three things: it pauses the pipeline, it applies the artifact-path gate's own remedy,
// or it names what to do instead and touches nothing. Values: outcome (exit 0: paused, with remedy none or
// failed-restored; exit 1: remedied, push-again, not-refused; exit 2: untouched, recovery-failed,
// paused-restore-failed).
func SessionHandoffBlocked(w base.World, args []string) base.Result {
	const verb = SessionHandoffBlockedVerb
	if len(args) != 0 {
		return base.Usage(w, verb)
	}
	untouched := func(format string, a ...any) base.Result {
		res := sessionCannot(w, verb+": REFUSED: "+format, a...)
		res.Values = map[string]string{sessionOutcome: sessionUntouched}
		return res
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return untouched("%v; nothing was done", err)
	}
	if err := sessionGitReady(w); err != nil {
		return untouched("%v; nothing was done", err)
	}
	unread := "the pre-push refusal record or HEAD is unreadable; nothing was touched"
	hook := record.PrepushStateFor(w, w.Root, "")
	if hook.State == record.PrepushUnreadable {
		return untouched("%s", unread)
	}
	r, err := sessionRemedyFor(w, hook)
	if err != nil {
		return untouched("%v; nothing was touched", err)
	}
	// Once a recovery has begun to change the tree, no answer says that nothing was touched.
	halfway := func(format string, a ...any) base.Result {
		res := sessionCannot(w, verb+": REFUSED: "+format, a...)
		res.Values = map[string]string{sessionOutcome: sessionRecoveryFailed}
		return res
	}
	if err := r.recover(); err != nil {
		if r.touched {
			return halfway("the recovery of the remedy marker %s failed partway: %v. The tree is not as it was. Restore it to the sha the marker names, then run %s again", r.marker, err, sessionProgram+verb)
		}
		return untouched("the recovery of the remedy marker %s failed: %v. The marker stays. Restore the tree to the sha it names, then run %s again", r.marker, err, sessionProgram+verb)
	}
	nothing := "Nothing was touched."
	if r.restored != "" {
		nothing = "Nothing was touched beyond the remedy marker's recovery above."
	}
	if r.touched || r.rewound { // the writes of the recovery ended what was known of HEAD and of the record's place
		if hook = record.PrepushStateFor(w, w.Root, ""); hook.State == record.PrepushUnreadable {
			return halfway("the pre-push refusal record or HEAD is unreadable after the recovery above; nothing more was touched")
		}
		r.head = hook.Head
	}
	waive := "; or, for no remote configured, offline, or a protected branch, and for nothing else: " + sessionProgram + SessionHandoffFinishVerb +
		" --unpublished <no-remote|offline|protected>"
	if !hook.Refused() {
		below, why, err := sessionRefusedBelow(w, hook)
		if err != nil {
			sessionSay(w, verb, "whether HEAD stands on a commit the pre-push hook refused is unknown, and until it is known the push cannot be waived: %v. Repair that, then run %s again", err, sessionProgram+verb)
			waive = "" // the finish does not take it
		}
		if why != "" && below.Refused() {
			sessionSay(w, verb, "%s.", why)
			hook, r.kept = below, true
		}
	}
	if !hook.Refused() {
		if hook.State == record.PrepushRefusedOnce {
			return sessionRefuse(w, verb, sessionPushAgain, "the pre-push hook refused HEAD once (REFUSED): a unit made no progress and was killed. %s Push once more: %s; if it exits non-zero, run %s again.",
				nothing, sessionPushCommand, sessionProgram+verb)
		}
		has := "no line"
		if hook.State == record.PrepushGreen {
			has = "a newest GREEN line"
		}
		return sessionRefuse(w, verb, sessionNotRefused, "the pre-push hook did not refuse HEAD (its record has %s for it), so the push failed for another reason. %s Push again: %s%s.",
			has, nothing, sessionPushCommand, waive)
	}

	end := sessionRemedyNone
	if hook.State == record.PrepushBlocked {
		end = r.run()
	}
	if end != sessionRemedyNone {
		for _, l := range r.legs {
			sessionSay(w, verb, "%s", l)
		}
	}
	remedy := "none"
	switch end {
	case sessionRemedyApplied:
		sessionSay(w, verb, "full output in %s. No pause flag was set.", r.log)
		return sessionRefuse(w, verb, sessionRemedied, "the pre-push hook blocked HEAD at the artifact-path gate, and that gate's own printed remedy was applied: the files are moved and staged, and the rule passes. Next: %s, then push once more: %s; if that push exits non-zero, run %s again.",
			sessionProgram+SessionHandoffCommitVerb, sessionPushCommand, sessionProgram+verb)
	case sessionRemedyRestored:
		remedy = "failed-restored"
		sessionSay(w, verb, "the artifact-path gate's remedy failed at %s; the tree was restored to HEAD. Full output in %s.", r.failed, r.log)
	case sessionRemedyStuck:
		remedy = "failed"
		sessionSay(w, verb, "the artifact-path gate's remedy failed at %s, and so did the way back; the marker %s stays for the next run to look at. Full output in %s.", r.failed, r.marker, r.log)
	}
	if err := record.HandoffPauseRaise(w); err != nil {
		return sessionCannot(w, "%s: the pause flag could not be set: %v", verb, err)
	}
	sessionSay(w, verb, "pause flag set; the entry marker stays and the driver's signal is untouched, so steps 4 and 5 stay undone for the next session.")
	fmt.Fprintln(w.Stdout, `REPORT to the operator in ONE line, then stop: "Handoff push refused by the pre-push hook at <failing gate slot>; work is committed locally, not pushed; steps 4 and 5 are left undone."`)
	res := base.Result{Values: map[string]string{sessionOutcome: sessionPausedOutcome, "remedy": remedy}}
	if end == sessionRemedyStuck {
		res.Exit, res.Values[sessionOutcome] = 2, sessionPausedNotRestored
	}
	return res
}
