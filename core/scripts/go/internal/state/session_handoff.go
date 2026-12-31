package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func sessionSay(w base.World, verb, format string, a ...any) {
	fmt.Fprintf(w.Stdout, verb+": "+format+"\n", storyShown(a)...)
}

// sessionRefuse is an exit 1 with its outcome: the reason is on standard error.
func sessionRefuse(w base.World, verb, outcome, format string, a ...any) base.Result {
	fmt.Fprintf(w.Stderr, verb+": REFUSED: "+format+"\n", storyShown(a)...)
	return base.Result{Exit: 1, Values: map[string]string{sessionOutcome: outcome}}
}

// sessionCannot is exit 2 with the reason.
func sessionCannot(w base.World, format string, a ...any) base.Result {
	return base.Refuse(w, format, storyShown(a)...)
}

// sessionGit is a git call whose failure to run, or whose exit other than 0, is an error with git's words.
func sessionGit(w base.World, args ...string) (string, error) {
	out := base.Git(w, w.Root, args...)
	if out.Err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], out.Err)
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	return strings.TrimRight(string(out.Stdout), "\n"), nil
}

// sessionGitReady is nil when git runs and the project is in a work tree.
func sessionGitReady(w base.World) error {
	in, err := sessionGit(w, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return fmt.Errorf("%s is not a git work tree, or git does not run (%v)", w.Root, err)
	}
	if in != "true" {
		return fmt.Errorf("%s is not in a git work tree", w.Root)
	}
	return nil
}

// SessionCommitArm says whether work is still uncommitted: the status line of every path that differs from
// HEAD, untracked ones included, outside the project's state directory, .claude/settings.local.json and
// .claude/worktrees. readable is false when git did not answer. The stop guard and the handoff ask this one
// function; what an unreadable answer means is each caller's to say.
func SessionCommitArm(w base.World) (dirty []string, readable bool) {
	w = base.GitWorld(w)
	out := base.Git(w, w.Root, append([]string{"status", "--porcelain", "--untracked-files=normal", "--"}, sessionWorkSpec()...)...)
	if out.Err != nil || out.Exit != 0 {
		return nil, false
	}
	return sessionLines(out.Stdout), true
}

// SessionPushArm says whether HEAD is published: no remote is configured, or the branch has an upstream that
// HEAD is not ahead of. why is the reason it is not. An answer git did not give is no finding: met is true
// and why says what could not be read.
func SessionPushArm(w base.World) (met bool, why string) {
	p := sessionPushRead(base.GitWorld(w))
	return p.Met, p.Why
}

func sessionPushRead(w base.World) sessionPush {
	remotes, err := sessionGit(w, "remote")
	if err != nil {
		return sessionPush{Met: true, Why: "git did not list the remotes: " + err.Error()}
	}
	up, ahead := "", ""
	if remotes != "" {
		// No upstream is an exit other than 0, and so are a detached HEAD and a git that failed: none of them is
		// published, and git's own words say which it is.
		if up, err = sessionGit(w, "rev-parse", "--abbrev-ref", "@{u}"); err != nil {
			return sessionPush{Why: "a remote exists and git names no upstream of the branch (never pushed, unless git says otherwise here): " + err.Error()}
		}
		if up != "" {
			ahead, _ = sessionGit(w, "rev-list", "--count", "@{u}..HEAD")
		}
	}
	return sessionPushJudge(remotes, up, ahead)
}

// SessionHandoffCommit commits the whole work tree, the state directory included, in one commit under the
// fixed subject, with the project's own commit hooks run. Neither path that is not work is ever committed: a
// tracked one keeps what HEAD holds. Values: outcome (committed, nothing-to-commit; exit 1: dirty,
// git-refused).
func SessionHandoffCommit(w base.World, args []string) base.Result {
	const verb = SessionHandoffCommitVerb
	if len(args) != 0 {
		return base.Usage(w, verb)
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was done", verb, err)
	}
	if err := sessionGitReady(w); err != nil {
		return sessionCannot(w, "%s: %v; nothing was done", verb, err)
	}
	ignored := make([]bool, len(sessionNotWork))
	for i, p := range sessionNotWork {
		switch out := base.Git(w, w.Root, "check-ignore", "-q", "--", p); {
		case out.Err == nil && out.Exit == 0:
			ignored[i] = true
		case out.Err != nil || out.Exit != 1:
			return sessionCannot(w, "%s: git check-ignore did not answer for %s; nothing was committed: %s", verb, p, base.TrimSpaceC(string(out.Stderr)))
		}
	}
	again := "nothing was committed. Fix the cause and run " + sessionProgram + verb + " again"
	if _, err := sessionGit(w, append([]string{"add", "-A", "--"}, sessionAddSpec(ignored)...)...); err != nil {
		return sessionRefuse(w, verb, sessionGitRefused, "%v; %s", err, again)
	}
	if _, err := sessionGit(w, append([]string{"reset", "-q", "--"}, sessionNotWork...)...); err != nil {
		return sessionRefuse(w, verb, sessionGitRefused, "%v; %s", err, again)
	}
	outcome := sessionNothingToCommit
	switch out := base.Git(w, w.Root, "diff", "--cached", "--quiet"); {
	case out.Err != nil || out.Exit > 1:
		return sessionCannot(w, "%s: git diff did not say what is staged; nothing was committed: %s", verb, base.TrimSpaceC(string(out.Stderr)))
	case out.Exit == 0:
		sessionSay(w, verb, "nothing to commit")
	default:
		// What a commit hook prints goes to the caller as it comes.
		over := whenCut(w, func(w base.World) {
			sessionRefuse(w, verb, sessionGitRefused, "ended by a signal during git commit. If the commit was not made, run %s again; never --no-verify", sessionProgram+verb)
		})
		c := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "commit", "-q", "-m", SessionHandoffSubject}, Stderr: w.Stderr})
		over()
		if c.Err != nil {
			return sessionRefuse(w, verb, sessionGitRefused, "git commit was not run%s. Run %s again; never --no-verify", base.ShownName(base.GitSaid(c)), sessionProgram+verb)
		}
		if c.Exit != 0 {
			return sessionRefuse(w, verb, sessionGitRefused, "git commit failed (a pre-commit hook may have refused it). Fix what it names and run %s again; never --no-verify", sessionProgram+verb)
		}
		short, err := sessionGit(w, "rev-parse", "--short", "HEAD")
		if err != nil {
			return sessionCannot(w, "%s: the commit was made and cannot be read back: %v", verb, err)
		}
		sessionSay(w, verb, "%s %s", short, SessionHandoffSubject)
		outcome = sessionCommitted
	}
	dirty, readable := SessionCommitArm(w)
	if !readable {
		return sessionCannot(w, "%s: git status is unreadable in %s, so whether all work is committed is unknown", verb, w.Root)
	}
	if len(dirty) > 0 {
		return sessionRefuse(w, verb, sessionDirty, "the tree is still dirty outside the pipeline root after the commit; the Stop guard blocks on these paths:\n%s", sessionShownLines(dirty))
	}
	fmt.Fprintf(w.Stdout, "NEXT: %s, nothing chained\n", sessionPushCommand)
	return base.Result{Values: map[string]string{sessionOutcome: outcome}}
}

// SessionHandoffFinish ends a handoff whose work is committed and whose push has landed: the driver's
// signal, the pause flag, then the entry marker, in that order, and the block the final text ends with.
// --unpublished waives the push alone, and never a push the project's hook refused. Values: outcome
// (finished; exit 1: dirty, unpushed, hook-refused).
func SessionHandoffFinish(w base.World, args []string) base.Result {
	const verb = SessionHandoffFinishVerb
	reason, ok := sessionReason(args)
	if !ok {
		fmt.Fprintln(w.Stderr, "--unpublished takes no-remote, offline or protected, the three environmental causes; a branch that cannot be published for another reason is not one")
		return base.Usage(w, verb)
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return base.Refuse(w, "%s: %v; nothing was touched", verb, err)
	}
	if err := sessionGitReady(w); err != nil {
		return sessionCannot(w, "%s: %v; nothing was touched", verb, err)
	}
	dirty, readable := SessionCommitArm(w)
	if !readable {
		return sessionCannot(w, "%s: git status is unreadable in %s, so whether all work is committed is unknown. Nothing was touched", verb, w.Root)
	}
	if len(dirty) > 0 {
		return sessionRefuse(w, verb, sessionDirty, "the tree is dirty outside the pipeline root, and the Stop guard blocks on these paths. Run %s (then the push) first. Nothing was touched. Paths:\n%s",
			sessionProgram+SessionHandoffCommitVerb, sessionShownLines(dirty))
	}
	push := sessionPushRead(w)
	var hook record.PrepushAnswer
	waive := "" // offered only where this verb takes it
	if !push.Met {
		var unknown error
		hook = record.PrepushStateFor(w, w.Root, "")
		if !hook.Refused() && !hook.Unreadable() {
			below, why, err := sessionRefusedBelow(w, hook)
			unknown = err
			if err != nil && reason != "" {
				return sessionCannot(w, "%s: whether HEAD stands on a commit the pre-push hook refused is unknown: %v. Nothing was touched", verb, err)
			}
			if why != "" {
				hook = below
				if below.Refused() && reason != "" {
					sessionSay(w, verb, "%s.", why)
				}
			}
		}
		if unknown == nil && !hook.Refused() {
			waive = "  - the push failed for no remote configured, offline, or a protected branch, and for nothing else:\n    " +
				sessionProgram + verb + " --unpublished <no-remote|offline|protected>\n"
		}
	}
	switch sessionFinishJudge(push, reason, hook.Refused()) {
	case sessionHookRefused:
		return sessionRefuse(w, verb, sessionHookRefused, "--unpublished %s names an environmental cause, but the pre-push hook refused this work (its record reads %s for %s). Nothing was touched. Run %s",
			reason, hook.State, hook.Head, sessionProgram+SessionHandoffBlockedVerb)
	case sessionUnpushed:
		return sessionRefuse(w, verb, sessionUnpushed, "the push has not landed: %s. Nothing was touched. Take exactly one:\n"+
			"  - run the push again: %s, then %s\n%s"+
			"  - the push exited non-zero: %s (it reads the pre-push hook's refusal record)",
			push.Why, sessionPushCommand, sessionProgram+verb, waive, sessionProgram+SessionHandoffBlockedVerb)
	}
	if push.Met && push.Why != "" {
		fmt.Fprintf(w.Stderr, "%s: the push was not checked: %s\n", verb, base.ShownName(push.Why))
	}
	for _, step := range []struct {
		what string
		do   func() error
	}{
		{"the session driver's signal could not be written", func() error { return record.HandoffDriverSignal(w, record.HandoffDriverHandoff) }},
		{"the driver's signal is written, and the pause flag could not be set", func() error { return record.HandoffPauseRaise(w) }},
		{"the driver's signal and the pause flag are set, and the entry marker could not be removed", func() error { return record.HandoffEntryClear(w) }},
	} {
		if err := step.do(); err != nil {
			return sessionCannot(w, "%s: %s: %v. The handoff is not finished", verb, step.what, err)
		}
	}
	sessionSay(w, verb, "driver signal touched, pause flag set, entry marker cleared.")
	if reason != "" && (!push.Met || push.NoRemote) {
		sessionSay(w, verb, "the push did not land (%s). Name that in one line of the final text, before the block (in an auto-handoff, in the distinguishing auto-handoff line).", reason)
	}
	fmt.Fprintln(w.Stdout, "END THIS TURN with this block as the end of your final text, and nothing after it. In an auto-handoff the distinguishing auto-handoff line goes before it:")
	fmt.Fprint(w.Stdout, SessionResumeBlock)
	return base.Result{Values: map[string]string{sessionOutcome: sessionFinished}}
}

// SessionClearPause takes the pause flag down and proves it gone. It needs no git and touches nothing else.
func SessionClearPause(w base.World, args []string) base.Result {
	const verb = SessionClearPauseVerb
	if len(args) != 0 {
		return base.Usage(w, verb)
	}
	flag := record.HandoffPauseFlagPath(w)
	why := ""
	if err := record.HandoffPauseClear(w); err != nil {
		why = " (" + err.Error() + ")"
	}
	_, err := w.FS.Lstat(flag)
	switch {
	case err == nil:
		return sessionRefuse(w, verb, "present", "the pause flag is still present: %s%s. Fix that and run %s again", flag, why, sessionProgram+verb)
	case !base.NothingThere(err):
		return sessionCannot(w, "%s: whether the pause flag is gone cannot be read: %v", verb, err)
	}
	sessionSay(w, verb, "the pause flag is absent: %s", flag)
	return base.Result{}
}
