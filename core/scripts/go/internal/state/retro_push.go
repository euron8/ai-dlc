package state

import (
	"fmt"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The verb that closes the sprint's envelope, and the one that decides after a failed push.
const (
	RetroSprintCloseVerb = "retro sprint-close"
	RetroBlockedVerb     = "retro blocked"
)

func init() {
	base.Register(base.Verb{Name: RetroSprintCloseVerb, Usage: "<N> <evidence>", Run: RetroSprintClose})
	base.Register(base.Verb{Name: RetroBlockedVerb, Usage: "(no arguments)", Run: RetroBlocked})
}

// retroDocRel is a sprint's retro document, from the root.
func retroDocRel(n string) string { return "docs/retro/s" + n + "/retro" + ".md" }

// RetroSprintClose closes the envelope of exactly that sprint.
func RetroSprintClose(w base.World, args []string) base.Result {
	if len(args) != 2 || !retroSprintOK(args[0]) || base.TrimSpaceC(args[1]) == "" {
		return base.Usage(w, RetroSprintCloseVerb)
	}
	w, no := retroOwn(w, RetroSprintCloseVerb)
	if no != nil {
		return *no
	}
	r := retroCall(w, record.SprintClose, "--evidence", args[1], "--sprint", args[0], "--retro-doc", retroDocRel(args[0]), "--root", w.Root)
	retroShow(w, r)
	if r.Exit != 0 {
		fmt.Fprintf(w.Stdout, "SPRINT-CLOSE: HARD_BLOCK the envelope of sprint %s was not closed\n", args[0])
		return retroAnswer(r.Exit, "refused")
	}
	fmt.Fprintf(w.Stdout, "SPRINT-CLOSE: sprint %s envelope closed\n", args[0])
	return retroAnswer(0, "closed")
}

// The outcomes of the decision after a failed push.
const (
	retroPushAgain     = "repush"            // the hook refused once: push once more
	retroPushRefused   = "paused-refused"    // the hook refused for good: the pipeline is paused
	retroPushNoVerdict = "paused-no-verdict" // the hook said nothing about this commit: the pipeline is paused
)

// retroPushDecide judges the hook's record for HEAD. answered is the refusal a push was already repeated for, ""
// for none.
func retroPushDecide(a record.PrepushAnswer, answered string) (outcome, why string) {
	switch a.State {
	case record.PrepushBlocked:
		return retroPushRefused, "its record's newest line for HEAD reads BLOCKED"
	case record.PrepushRefusedTwice:
		return retroPushRefused, "its record's newest two lines for HEAD read REFUSED"
	case record.PrepushRefusedOnce:
		if a.Line != "" && answered == a.Line {
			return retroPushNoVerdict, "no new verdict recorded for HEAD: the newest line in " + base.ShownName(a.Record) +
				" is the one REFUSED already answered with a re-push, so the re-push failed before the hook ran"
		}
		return retroPushAgain, "the pre-push hook refused HEAD once"
	case record.PrepushGreen:
		return retroPushNoVerdict, "the newest line for HEAD in " + base.ShownName(a.Record) +
			" is GREEN: the pre-push hook passed HEAD, so the push failed for another reason (network, remote, protected branch)"
	case record.PrepushNone:
		return retroPushNoVerdict, "no verdict recorded for HEAD: " + base.ShownName(a.Record) +
			" is absent or holds no line for it (the hook did not run, or ended before it recorded)"
	}
	where := base.ShownName(a.Record)
	if where == "" {
		where = "under the git common dir"
	}
	return retroPushNoVerdict, "no verdict recorded for HEAD: the record " + where + " or HEAD is unreadable"
}

// RetroPushDecide says what to do after a push of HEAD failed, from the hook's record and never from what the
// push printed. head is the commit that was pushed, "" for the one checked out now. It prints the decision under
// prefix. Values["outcome"] is one of the three words with Exit 1; a decision that could not be recorded is Exit 2.
// The caller has asked base.OwnGitDir: this function reads the project's own record whatever GIT_DIR names.
func RetroPushDecide(w base.World, prefix, head, retry string) base.Result {
	w = retroWorld(w)
	a := record.PrepushStateFor(w, w.Root, head)
	seen, answered := "", ""
	if a.State == record.PrepushRefusedOnce {
		seen = filepath.Join(filepath.Dir(a.Record), "ai-dlc-retro-repush")
		data, _, err := retroRead(w, seen)
		if err != nil {
			return retroPushPause(w, prefix, retroPushNoVerdict, fmt.Sprintf("the earlier decision in %s cannot be read (%v), so a second refusal cannot be told from a re-push that never reached the hook", base.ShownName(seen), retroSaid(err)))
		}
		answered = strings.TrimRight(string(data), "\n")
	}
	outcome, why := retroPushDecide(a, answered)
	if outcome != retroPushAgain {
		return retroPushPause(w, prefix, outcome, why)
	}
	if err := retroWrite(w, seen, []byte(a.Line+"\n")); err != nil {
		return retroPushPause(w, prefix, retroPushNoVerdict, fmt.Sprintf("no repush decision could be recorded at %s (%v), so a second refusal could not be told from a re-push that never reached the hook", base.ShownName(seen), retroSaid(err)))
	}
	fmt.Fprintf(w.Stdout, "%s: REPUSH the pre-push hook refused HEAD once (REFUSED in %s: a fixture unit made no progress and was killed). The pause flag is not set. %s Never --no-verify.\n", prefix, base.ShownName(a.Record), retry)
	return retroAnswer(1, retroPushAgain)
}

// retroPushPause raises the pause flag. The operator is told first, so that a flag that cannot be raised does not
// silence it.
func retroPushPause(w base.World, prefix, outcome, why string) base.Result {
	report, block := "Retro push failed with no pre-push refusal on record for HEAD (<the error the push printed>)", "push failed and the pre-push hook recorded no refusal"
	if outcome == retroPushRefused {
		report, block = "Retro push refused by the pre-push hook at <failing gate slot>", "push refused by the pre-push hook"
	}
	fmt.Fprintf(w.Stdout, "REPORT to the operator in ONE line, then stop: \"%s; work is committed locally, not pushed.\"\n", report)
	flag := base.ShownName(record.HandoffPauseFlagPath(w))
	if err := record.HandoffPauseRaise(w); err != nil {
		fmt.Fprintf(w.Stdout, "%s: HARD_BLOCK could not touch %s after a failed push (%s); never --no-verify\n", prefix, flag, why)
		return base.Refuse(w, "%s: the pause flag: %v", prefix, retroSaid(err))
	}
	fmt.Fprintf(w.Stdout, "%s: HARD_BLOCK %s (%s); pause flag set at %s; never --no-verify\n", prefix, block, why, flag)
	return retroAnswer(1, outcome)
}

// RetroBlocked is run after the retro's push failed. A refusal that stands is reported and is no failure of
// this verb. A caller whose GIT_DIR is not the project's is paused, not only refused: which record tells of its
// push cannot be known.
func RetroBlocked(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, RetroBlockedVerb)
	}
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return retroPushPause(retroWorld(w), "PUSH", retroPushNoVerdict, "no verdict recorded for HEAD: "+retroSaid(err))
	}
	// The push was another command's: which commit it sent is not known here, so the one checked out is asked about.
	r := RetroPushDecide(w, "PUSH", "", "Push once more: git push -u origin HEAD (foreground, timeout 600000, nothing chained); if it exits non-zero, run `"+base.Command(RetroBlockedVerb)+"` again.")
	if r.Values["outcome"] == retroPushRefused {
		r.Exit = 0
	}
	return r
}
