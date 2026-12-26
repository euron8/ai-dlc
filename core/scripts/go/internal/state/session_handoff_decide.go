package state

import (
	"strings"

	"ai-dlc/internal/record"
)

// The two paths a handoff never commits and never counts as work, relative to the project: what Claude Code
// writes per user, and where agents' own checkouts live.
var sessionNotWork = []string{".claude/settings.local.json", ".claude/worktrees"}

// The answers a caller reads in Values["outcome"].
const (
	sessionOutcome           = "outcome"
	sessionCommitted         = "committed"
	sessionNothingToCommit   = "nothing-to-commit"
	sessionDirty             = "dirty"
	sessionGitRefused        = "git-refused"
	sessionFinished          = "finished"
	sessionUnpushed          = "unpushed"
	sessionHookRefused       = "hook-refused"
	sessionPausedOutcome     = "paused"
	sessionRemedied          = "remedied"
	sessionPushAgain         = "push-again"
	sessionNotRefused        = "not-refused"
	sessionUntouched         = "untouched"
	sessionPausedNotRestored = "paused-restore-failed"
	sessionRecoveryFailed    = "recovery-failed"
)

// sessionAddSpec is what `git add -A --` is given: the whole repository, less each path that is not work.
// ignored says of each such path whether git ignores it: git add fails on an exclusion that names an ignored
// path, and adds nothing under one anyway.
func sessionAddSpec(ignored []bool) []string {
	spec := []string{":/"}
	for i, p := range sessionNotWork {
		if !ignored[i] {
			spec = append(spec, ":(exclude)"+p)
		}
	}
	return spec
}

// sessionWorkSpec is the pathspec of work a handoff must commit: the whole repository less the project's own
// state directory and the paths that are not work.
func sessionWorkSpec() []string {
	spec := []string{":/", ":(exclude)" + record.OutputName}
	for _, p := range sessionNotWork {
		spec = append(spec, ":(exclude)"+p)
	}
	return spec
}

// sessionLines is a command's output as lines, without an empty one at the end.
func sessionLines(out []byte) []string {
	s := strings.TrimRight(string(out), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// sessionPush is what git says about whether HEAD is published.
type sessionPush struct {
	NoRemote bool
	Met      bool
	Why      string // why it is not met; or, with Met, what could not be read
}

// sessionPushJudge judges the push arm. remotes is what `git remote` printed, upstream the name of the
// branch's upstream, ahead the count of commits upstream lacks; an empty upstream is a branch that has none.
// A count that is not a number is no finding: nothing is invented from an answer git did not give.
func sessionPushJudge(remotes, upstream, ahead string) sessionPush {
	if remotes == "" {
		return sessionPush{NoRemote: true, Met: true}
	}
	if upstream == "" {
		return sessionPush{Why: "a remote exists and the branch has no upstream (never pushed)"}
	}
	digits := ahead != ""
	for i := 0; i < len(ahead); i++ {
		digits = digits && ahead[i] >= '0' && ahead[i] <= '9'
	}
	switch {
	case !digits:
		return sessionPush{Met: true, Why: "git did not say how many commits HEAD is ahead of " + upstream}
	case ahead == "0":
		return sessionPush{Met: true}
	}
	return sessionPush{Why: "HEAD is " + ahead + " commit(s) ahead of " + upstream}
}

// sessionReason reads the finish verb's arguments: "" with none, else one of the three causes.
func sessionReason(args []string) (reason string, ok bool) {
	if len(args) == 0 {
		return "", true
	}
	if len(args) != 2 || args[0] != "--unpublished" {
		return "", false
	}
	switch args[1] {
	case "no-remote", "offline", "protected":
		return args[1], true
	}
	return "", false
}

// sessionFinishJudge says whether a handoff over a clean tree may finish: "" when it may, else the outcome.
// refused is whether the push hook's record says it refused HEAD; an unreadable record is not a refusal, and
// leaves the waiver as given.
func sessionFinishJudge(p sessionPush, reason string, refused bool) string {
	switch {
	case p.Met:
		return ""
	case reason == "":
		return sessionUnpushed
	case refused:
		return sessionHookRefused
	}
	return ""
}
