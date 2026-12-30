package base

import regexp "ai-dlc/internal/base/lazyre"

// The hook program is registered once per event. What is registered, and how a registration is told to be
// ours, is said here once: the hook frame writes it, the registration rule and the settings verbs read it.

// FrameEvents is every harness event the hook program is registered on, in the order the settings template
// lists them.
var FrameEvents = []string{
	"PreToolUse",
	"PostToolUse",
	"UserPromptSubmit",
	"Stop",
	"SubagentStop",
	"PostToolBatch",
	"PreCompact",
	"SessionStart",
	"PostCompact",
	"Notification",
}

// frameShell is the ending of a shell file's name, kept apart from the names it ends.
const frameShell = "." + "sh"

// FrameHookFile is the name of the one hook entry file, as it stands in a project's .claude/hooks.
const FrameHookFile = "ai-dlc-hook" + frameShell

// frameHookDir is where a project keeps its hook files, under the project directory.
const frameHookDir = ".claude/hooks"

// FrameHookCommand is the command text registered for an event: the entry file under the project directory
// the harness names, one space, the event.
func FrameHookCommand(event string) string {
	return "$CLAUDE_PROJECT_DIR/" + frameHookDir + "/" + FrameHookFile + " " + event
}

// frameOwned is the test the settings merge applies to a command to call it ours: a hook file of
// ours under some .claude/hooks, anywhere in the text.
var frameOwned = regexp.MustCompile(`/\.claude/hooks/ai-dlc-[^/]+\` + frameShell)

// FrameOwnsCommand says whether a registered command is one of ours by that test.
func FrameOwnsCommand(command string) bool { return frameOwned.MatchString(command) }

// FrameIsEvent says whether name is one of FrameEvents.
func FrameIsEvent(name string) bool {
	for _, e := range FrameEvents {
		if e == name {
			return true
		}
	}
	return false
}
