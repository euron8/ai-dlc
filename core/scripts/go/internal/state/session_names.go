package state

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/steer"
)

// The session verbs. A hook, a push check or a step that names one of them takes the name from here.
const (
	SessionHandoffCommitVerb  = "session handoff-commit"
	SessionHandoffFinishVerb  = "session handoff-finish"
	SessionHandoffBlockedVerb = "session handoff-blocked"
	SessionClearPauseVerb     = steer.VerbSessionClearPause // the steering audit counts this command in transcripts
	SessionPreflightVerb      = "session preflight"
	SessionResumeRangesVerb   = "session resume-ranges"
	SessionAdmitVerb          = "session admit"
)

// SessionHandoffSubject is the subject of the one commit a handoff makes. The recovery of a stopped remedy
// knows the commit by it.
const SessionHandoffSubject = "handoff: in-flight work and finalized snapshot"

// SessionResumeBlock is the three lines a handoff's final text ends with; the stop guard looks for them.
const SessionResumeBlock = "----\n/ai-dlc resume\n----\n"

// SessionMaxRefusals is how many slices one ticket may end refused before it escalates.
const SessionMaxRefusals = 6

// sessionProgram opens every command a message tells the reader to run.
const sessionProgram = base.ProgramPath + " "

const (
	sessionUnpublishedUsage = "[--unpublished no-remote|offline|protected]"
	sessionPushCommand      = "git push -u origin HEAD  (foreground, timeout 600000)"
)

func init() {
	for _, v := range []base.Verb{
		{Name: SessionHandoffCommitVerb, Run: SessionHandoffCommit},
		{Name: SessionHandoffFinishVerb, Usage: sessionUnpublishedUsage, Run: SessionHandoffFinish},
		{Name: SessionHandoffBlockedVerb, Run: SessionHandoffBlocked},
		{Name: SessionClearPauseVerb, Run: SessionClearPause},
		{Name: SessionPreflightVerb, Usage: "[--root <dir>] [--today <YYYY-MM-DD>]", Run: SessionPreflight},
		{Name: SessionResumeRangesVerb, Usage: "<file>.md#<value> <step file> [--headings]", Run: SessionResumeRangesRun},
		{Name: SessionAdmitVerb, Usage: "[--ticket <id>] [--sprint <n>] [--capture <file>] -- <command> [<argument> ...]", Run: SessionAdmit},
	} {
		base.Register(v)
	}
}
