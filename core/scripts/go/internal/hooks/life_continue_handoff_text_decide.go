package hooks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// What the handoff guard says: the reason for the earliest step owed, and its part of the flow log.

const (
	lifeGuardOpens = "HANDOFF GUARD: the operator requested a handoff"
	lifeGuardEnds  = " Do not resume pipeline work."
	lifeGuardShown = 10 // the paths that are not committed, at most
)

// lifeHandoffReason tells the lead of the earliest step owed, in the procedure's order.
func lifeHandoffReason(s lifeStopSaid) string {
	g := s.Guard
	f, resume := g.Facts, "/"+steer.SkillPipeline+" resume"
	switch lifeStageOwed {
	case f.Teammates:
		return lifeGuardOpens + ", but the pipeline snapshot's `## In-Flight Teammates` section still carries a row whose status reads `in-flight`. " +
			"Per steps/handoff.md step 1, stop every in-flight teammate, wait for each to return, and set its row's status to `stopped` with " +
			lifeRun(record.SnapshotUpdateVerb+" --row-status <agent> stopped") + " -- do NOT delete the row. A deleted row is a lost record: the successor " +
			"session cannot tell it from a teammate that never existed.\n\nThen finalize the snapshot (step 2) and end the turn again. A handoff whose " +
			"teammate sweep is not recorded looks identical to one that had no teammates."
	case f.Table:
		return lifeGuardOpens + ", but the pipeline snapshot's `## In-Flight Teammates` table has NO data rows while " + fmt.Sprint(len(g.Open)) +
			" role-bound dispatch(es) from this session have no stop record:\n" + strings.Join(g.Open, "\n") +
			"\n\nPer steps/handoff.md step 1, WRITE a row for each into the In-Flight Teammates table before ending the turn with " +
			lifeRun(record.SnapshotUpdateVerb+" --row-add '<agent> | <role> | <deliverable> | <dispatched-at> | <status>'") + ", then `--row-status " +
			"<agent> stopped` if you stopped it, or `--row-status <agent> delivered-reachable` if its deliverable landed. Do NOT call `TaskStop` to " +
			"satisfy this: the missing stop record is not evidence the teammate is running. A teammate that FINISHED cleanly can leave no record at " +
			"all, and the successor session reads the ROW, not the tool call.\n\nAn empty table with dispatches outstanding is the one state no later " +
			"step can reconstruct: it is indistinguishable from a session that dispatched nothing. Write the rows, finalize the snapshot (step 2), " +
			"and end the turn again." + lifeGuardEnds
	case f.Commit:
		var paths []string
		for _, p := range g.Dirty[:min(len(g.Dirty), lifeGuardShown)] {
			paths = append(paths, lifeStopField(p))
		}
		return lifeGuardOpens + " and the teammate sweep is recorded, but step 2's commit has NOT landed -- the working tree carries uncommitted work " +
			"outside " + g.Output + "/:\n" + strings.Join(paths, "\n") + "\n\nPer steps/handoff.md step 2, `git add` and `git commit` that work, " +
			"including anything teammates left in the working tree, then push (step 3, `git push -u origin HEAD`) and end the turn again. A push " +
			"cannot carry work that was never committed, so a clean push of the earlier commits does not satisfy this. Emit no resume prompt until " +
			"the commit and the push have landed." + lifeGuardEnds
	case f.Push:
		late := ""
		if g.Push.ID != "" {
			late = fmt.Sprintf(" The backgrounded push (task %s) has overrun its ceiling: it was backgrounded %ds ago, past the %ds allowed for the "+
				"longest recorded gate. Check its output file or its notification now. If it has exited without landing, push again as above; if the "+
				"remote branch now carries this commit, the push landed and this arm clears on the next Stop.", lifeStopField(g.Push.ID), g.Push.Age, lifePushFar)
		}
		return lifeGuardOpens + " and the teammate sweep is recorded, but step 3's push has NOT landed -- this branch is either unpublished or still " +
			"ahead of its upstream, so the commits this handoff just made exist only on this machine. Per steps/handoff.md step 3, run `git push -u " +
			"origin HEAD` in the foreground with `timeout: 600000`, as the whole command -- nothing chained, piped or redirected after it; its exit " +
			"code is in the tool result. `-u origin HEAD`, never a bare `git push`: a bare push cannot succeed on a branch that has never been " +
			"pushed, which is every sprint's FIRST handoff wherever a branch is cut per sprint." + late + " Emit no resume prompt until the push has " +
			"landed.\n\nIf the push exited non-zero, run " + lifeRun(state.SessionHandoffBlockedVerb) + " with Bash in the foreground, as the whole command too: an answer given beside another command is not counted here. It reads the pre-push hook's own refusal " +
			"record: where it says that the hook refused this commit, or that this one goes by a refused commit directly below it, it pauses the pipeline, prints the one-line operator report, and you end the turn, except " +
			"where the artifact-path gate refused it and that gate's own printed remedy was applied: it then names " +
			lifeRun(state.SessionHandoffCommitVerb) + " and one more push, and you follow it; otherwise it refuses and names the remedy -- after one " +
			"REFUSED, push once more; where the hook did not refuse, re-push, or, where the verb prints the --unpublished command, and for no remote configured, offline, or a protected branch alone, report " +
			"that to the operator in ONE line, then finish steps 4 and 5 in this same turn with " +
			lifeRun(state.SessionHandoffFinishVerb+" --unpublished <no-remote|offline|protected>") + " and end it. A branch that merely has no " +
			"upstream yet is NOT one of those three." + lifeGuardEnds
	case f.Resume:
		if f.Shut {
			return lifeGuardOpens + ", and whether this turn printed the resume prompt is not known: the session's transcript is there and cannot be " +
				"read (" + s.Shut + "). Make that file readable for this user, then end the turn on the resume prompt of steps/handoff.md step 4, " +
				"printed again if you had printed it: `" + resume + "` alone between two lines of four or more hyphens. If you cannot make it readable, " +
				"tell the operator so in one line and end the turn again: this guard lets go after " + fmt.Sprint(f.Most) + " blocks in a row." + lifeGuardEnds
		}
		return lifeGuardOpens + ", but this turn ends WITHOUT a copy-pasteable resume prompt. Per steps/handoff.md step 4, emit exactly this, and " +
			"nothing else -- no narrated body:\n\n```\n----\n" + resume + "\n----\n```\n\nThe `" + resume + "` line MUST sit BETWEEN two delimiter lines " +
			"(four or more hyphens, each on its own line). A blockquote is not a delimiter, and a bare mention in prose is not copy-pasteable. " +
			"Finalize the pipeline snapshot first (step 2) if you have not -- state lives in the snapshot, not the resume line."
	case f.Driver:
		read := "the resume prompt is well-formed"
		if f.Resume == lifeStageUnread {
			read = "the resume prompt could not be read"
		}
		return "HANDOFF GUARD: the teammate sweep is recorded, the push has landed and " + read + ", but step 4's driver signal was NOT touched -- `" +
			g.Driver + "` is absent, or is older than the snapshot this handoff finalized and so belongs to an earlier handoff. Per steps/handoff.md " +
			"step 4, run `mkdir -p " + strings.TrimSuffix(g.Driver, "/"+lifeBase(g.Driver)) + " && touch " + g.Driver + "` and end the turn again. The " +
			"touch is unconditional: a session cannot tell from inside itself whether a driver is attached, and with none attached the marker is " +
			"inert. Then step 5: `touch " + s.PauseFlag + "` and `rm -f " + g.Marker + "`." + lifeGuardEnds
	}
	return "HANDOFF GUARD: steps 1 through 4 are recorded, but step 5's entry marker is still present -- `" + g.Marker + "` exists, which tells the " +
		"next compaction that this session is still INSIDE the handoff procedure. Per steps/handoff.md step 5, run `rm -f " + g.Marker + "` with the " +
		"pause flag " + s.PauseFlag + " raised, and end the turn again." + lifeGuardEnds
}

// lifeHandoffUnread is the steps that could not be read.
func lifeHandoffUnread(g lifeHandoffSaid) string {
	unread := g.Unread
	if !g.Facts.Transcript && !g.Facts.Shut {
		unread = append([]string{"no transcript, so the resume block and the dispatch set were not read"}, unread...)
	}
	return strings.Join(unread, "; ")
}

// lifeHandoffWhy is the steps owed on one line, with what asked for the handoff and what was not read.
func lifeHandoffWhy(g lifeHandoffSaid) string {
	why := strings.Join(g.Owed, "; ")
	if g.Facts.Table == lifeStageOwed {
		why += fmt.Sprintf(" [%d dispatched with no stop record]", len(g.Open))
	}
	if g.Facts.Commit == lifeStageOwed {
		why += fmt.Sprintf(" [%d uncommitted path(s) outside %s]", len(g.Dirty), g.Output)
	}
	if g.By != "" {
		why += " [" + g.By + "]"
	}
	if unread := lifeHandoffUnread(g); unread != "" {
		why += " [" + unread + "]"
	}
	return why
}

// lifeHandoffDeferredRow is the row of a guard that let a running wait or push go first; "" when it did not.
func lifeHandoffDeferredRow(row func(event string, lines ...string) string, s lifeStopSaid) string {
	g := s.Guard
	switch {
	case s.Facts.Handoff != lifeHandoffDeferred:
		return ""
	case g.Facts.Waiting:
		return row("HANDOFF_GUARD_DEFERRED_BY_LIVE_BEAT", fmt.Sprintf("Wait-beat lease live until epoch %d (now %d); guard deferred, not cleared", s.Lease.Until, s.Now),
			"Unsatisfied: "+lifeHandoffWhy(g))
	}
	return row("HANDOFF_GUARD_DEFERRED_BY_PUSH", fmt.Sprintf("Background push task %s has no exit record; backgrounded %ds ago (ceiling %ds); guard deferred, not cleared",
		g.Push.ID, g.Push.Age, lifePushFar), "Unsatisfied: "+lifeHandoffWhy(g))
}
