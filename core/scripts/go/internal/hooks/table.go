package hooks

import (
	"encoding/json"
	"time"
)

// What the harness does, observed by the hook frame's builder in headless sessions (harness 2.1.358, one
// throwaway hook per event registered as `<project>/.claude/hooks/<file> <Event>`), before the frame was
// written. No code in this repository shows any of it; the frame's exits and limits rest on these lines.
//
//  1. Exit 2 against another non-zero exit, per event.
//     PreToolUse: 2 refuses the call; 1 and 3 let it run.
//     PostToolUse: 2 shows the model a blocking error holding the hook's stderr; 1 shows nothing.
//     UserPromptSubmit: 2 drops the prompt; 1 nothing.
//     Stop: 2 keeps the session going one more turn, and the next Stop payload has stop_hook_active true;
//     1 nothing.
//     SubagentStop: 2 holds the subagent's stop; 1 nothing.
//     PostToolBatch: 2 ENDS the loop (empty result, no Stop hook); 1 nothing.
//     PreCompact: 2 blocks the compaction, and the session goes on uncompacted; 1 nothing.
//     SessionStart, PostCompact: 2 and 1 alike block nothing.
//     Notification: not reached headless; documented as ignoring the exit.
//  2. A hook past its limit gets TERM at the limit (a child ignoring TERM is stopped too) and its output is
//     dropped. On a registration with no onFailure field the PreToolUse call then RUNS, and on Stop the stop
//     goes through: a guard that is cut off is a guard that was skipped. The frame answers before the limit
//     (frameClockMargin), so that the rows' own answers are the ones the harness reads.
//  3. A registered command whose file is missing: the shell's status 127, and on a registration with no
//     onFailure field the PreToolUse call RUNS.
//  4. A process a hook leaves in the background lives on after the hook returns and after the session ends.
//
// Beside the four:
//   - The registration's argument reaches the hook; CLAUDE_PROJECT_DIR is expanded in the command and
//     exported; the working directory is the project.
//   - `"onFailure": "block"` on a PreToolUse registration (documented from harness 2.1.295): a cut-off, a
//     missing file and exit 1 each REFUSE the call; without it each lets the call run. Harness 2.1.294
//     ignores the field without a message. The prepared registrations carry it on PreToolUse and on no
//     other event (the operator's decision): once they are installed, a tool call is refused when the hook
//     program is cut off at its limit, is missing or exits 1. Guards that are slow do not reach that: the
//     frame itself refuses the call five seconds before the limit, with or without the field.
//   - On PostToolUse one JSON object with exit 0 holding decision "block" and a reason, beside
//     hookSpecificOutput.additionalContext and systemMessage, shows the model both the reason (as a blocking
//     error) and the context; the systemMessage is a line for the operator. That is the form of Feedback.
//   - additionalContext of 10,000 characters arrives whole; 10,001 arrive as a file path and a short
//     preview (FrameContextCap).
//   - PreCompact's plain standard output reaches the compaction's summary; PostCompact's plain line is
//     shown beside the summary. Both events are reached headless with /compact on a resumed session.
//
// With the frame itself, built and started through the entry file in a scratch project (same harness):
//   - A JSON object on PreCompact's standard output is NOT read as an answer: it is handed to the compaction
//     as "Additional Instructions" and its text is in the summary afterwards. So on PreCompact only the
//     rows' context is printed there, as plain text.
//   - An empty object is taken as "nothing to say": PostToolBatch, SubagentStop and UserPromptSubmit are
//     logged as a success with it, and no hook error is logged for SessionStart, PreToolUse or PostToolUse.
//     additionalContext on UserPromptSubmit reaches the model; a systemMessage on Stop is a success.
//   - On PreToolUse an updatedInput with NO permissionDecision is applied: the rewritten command ran, as it
//     did with "allow" beside it. So a Rewrite needs no Allow.
//   - A row that never answers on UserPromptSubmit (limit 30 s): the frame answers at 25.0 s, the harness
//     reads the answer as a success, and the prompt goes on. The clock runs from the program's start.
//   - A hook that exits 0, prints one JSON object on standard output and writes a line on standard error
//     (PreToolUse, PostToolUse, Stop; a throwaway hook): the session's transcript gets one record of type
//     "attachment" whose attachment has type "hook_success" and the fields hookName, hookEvent, toolUseID,
//     stdout, stderr, exitCode, command and durationMs. The standard-error line is in its stderr field, whole;
//     whether the model is shown it was not established. So what a row writes on standard error can be read
//     back from the transcript, and durationMs there is the whole hook process's.
//   - The first SessionStart on a machine with an empty Go build cache built the program and answered in
//     2 s (go 1.27.5, darwin/arm64); the build runs before the program and so before the frame's clock.

// Row is one check on one event in one phase.
type Row struct {
	Check, Event string        // "core-guard", "PreToolUse"
	Match        string        // the template's matcher text, unchanged; "" and "*" match all
	Phase        int           // 1: runs with the other phase-1 rows, on the call as sent. 2: one at a time, on the call as rewritten so far
	Order        int           // the check's place among its event's first-phase rows: the template's order, but for the one pair stated at the rows
	CanDeny      bool          // a failure to run counts as a deny
	Wait         time.Duration // the longest this row may take, from its check's own bound; 0 for a check with none
}

// Payload is what one row is given.
type Payload struct {
	Event, MatchField string
	Raw               json.RawMessage // the payload; after a rewrite, with the new tool input in place
	ContextLeft       int             // characters left under FrameContextCap for this event, after the rows before this one
	Deadline          time.Time       // the frame's latest time for this row's answer

	SessionID, TranscriptPath, Cwd, PermissionMode string
	AgentID, AgentType                             string
	ToolName, ToolUseID                            string
	ToolInput, ToolResponse                        json.RawMessage
	Prompt                                         string
	StopHookActive                                 bool
	LastAssistantMessage                           string
	Source, Trigger                                string
	CustomInstructions, CompactSummary             string
	NotificationType, Message, Title               string
}

// Answer is what one row says.
type Answer struct {
	Deny     string          // a reason; "" for no objection (on Stop: the reason to keep going)
	Allow    string          // the reason for an explicit permission decision of "allow"; "" for none
	Context  string          // text for the model
	Message  string          // text for the operator
	Terminal string          // printed as the top-level terminalSequence, the rows' values joined in order
	Feedback string          // PostToolUse only: feedback for the model; on any other event it goes into Message
	Rewrite  json.RawMessage // phase 2 only: the tool input to use instead
}

const (
	evPre    = "PreToolUse"
	evPost   = "PostToolUse"
	evPrompt = "UserPromptSubmit"
	evStop   = "Stop"
	evSub    = "SubagentStop"
	evBatch  = "PostToolBatch"
	evPreC   = "PreCompact"
	evStart  = "SessionStart"
	evPostC  = "PostCompact"
	evNotify = "Notification"
)

// The matchers that are long or used twice.
const (
	matchProtect = "mcp__plugin_context-mode_context-mode__ctx_execute|mcp__plugin_context-mode_context-mode__ctx_execute_file|" +
		"mcp__plugin_context-mode_context-mode__ctx_index|mcp__plugin_context-mode_context-mode__ctx_batch|" +
		"mcp__plugin_context-mode_context-mode__ctx_batch_execute|mcp__context-mode__ctx_execute|" +
		"mcp__context-mode__ctx_execute_file|mcp__context-mode__ctx_index|mcp__context-mode__ctx_batch|" +
		"mcp__context-mode__ctx_batch_execute"
	matchEdits   = "Edit|Write|MultiEdit"
	matchAdvisor = "Bash|Edit|Write|MultiEdit|NotebookEdit|mcp__.*__merge_pull_request"
	matchCompact = "auto|manual"
)

// frameTable is every row, written from the settings template in its order (but for content-seal, below). A check registered on two
// events has two rows; a check that both judges the call as sent and may hold or rewrite it has a phase-1
// row and a phase-2 row. Wait is set only where the check's own unit stated a bound: the two gates that hold
// a call (the advisor gate 315 s, which leaves the gate's own wait of 300 s time to end and answer for
// itself; the recover gate 300 s), the ListAgents poll
// (10 s), the in-flight rows (45 s), precompact (60 s) and rules-floor (70 s).
var frameTable = []Row{
	{Check: "protect", Event: evPre, Match: matchProtect, Phase: 1, Order: 1, CanDeny: true},
	{Check: "core-guard", Event: evPre, Match: matchEdits, Phase: 1, Order: 2, CanDeny: true},
	{Check: "gate-remediation-guard", Event: evPre, Match: matchEdits, Phase: 1, Order: 3, CanDeny: true},
	{Check: "snapshot-edit-deny", Event: evPre, Match: "Edit|Write|MultiEdit|NotebookEdit", Phase: 1, Order: 4, CanDeny: true},
	{Check: "artifact-path-guard", Event: evPre, Match: "Write", Phase: 1, Order: 5, CanDeny: true},
	{Check: "dispatch-guard", Event: evPre, Match: "Agent|Task", Phase: 1, Order: 6, CanDeny: true},
	{Check: "standing-rulings", Event: evPre, Match: "AskUserQuestion", Phase: 1, Order: 7, CanDeny: true},
	{Check: "ask-shape", Event: evPre, Match: "AskUserQuestion", Phase: 1, Order: 8, CanDeny: true},
	{Check: "listagents-poll", Event: evPre, Match: "ListAgents", Phase: 1, Order: 9, CanDeny: true, Wait: 10 * time.Second},
	{Check: "foreground-budget", Event: evPre, Match: "Bash", Phase: 1, Order: 10, CanDeny: true},
	{Check: "commit-inflight-guard", Event: evPre, Match: "Bash", Phase: 1, Order: 11, CanDeny: true},
	{Check: "advisor-gate", Event: evPre, Match: matchAdvisor, Phase: 1, Order: 12, CanDeny: true},
	{Check: "acknowledge", Event: evPre, Match: "Agent|Task|Skill|TaskCreate|Write|Edit|MultiEdit|NotebookEdit", Phase: 1, Order: 13, CanDeny: true},
	{Check: "recover-gate", Event: evPre, Match: "*", Phase: 1, Order: 14, CanDeny: true},
	{Check: "dispatch-guard", Event: evPre, Match: "Agent|Task", Phase: 2, Order: 6, CanDeny: true},
	{Check: "advisor-gate", Event: evPre, Match: matchAdvisor, Phase: 2, Order: 12, CanDeny: true, Wait: 315 * time.Second},
	{Check: "recover-gate", Event: evPre, Match: "*", Phase: 2, Order: 14, CanDeny: true, Wait: 300 * time.Second},

	{Check: "inflight-row", Event: evPost, Match: "Agent|Task", Phase: 1, Order: 1, Wait: 45 * time.Second},
	{Check: "escalation-delivery", Event: evPost, Match: "SendMessage", Phase: 1, Order: 2},
	{Check: "answer-capture", Event: evPost, Match: "AskUserQuestion", Phase: 1, Order: 3},
	// The one place the table leaves the template's order: the seal row runs before the derivation row. The
	// rows of one event run one after another on one clock, so a long derivation must not leave a write unsealed.
	{Check: "content-seal", Event: evPost, Match: "Write|Edit|MultiEdit", Phase: 1, Order: 4},
	{Check: "derivation-capture", Event: evPost, Match: "Write|Edit|MultiEdit", Phase: 1, Order: 5},
	{Check: "handoff-entry", Event: evPost, Match: "Read", Phase: 1, Order: 6},
	{Check: "artifact-path-guard", Event: evPost, Match: "Bash", Phase: 1, Order: 7},

	{Check: "pause", Event: evPrompt, Phase: 1, Order: 1},

	{Check: "continue", Event: evStop, Phase: 1, Order: 1, CanDeny: true},
	{Check: "driver-signal", Event: evStop, Phase: 1, Order: 2},
	{Check: "context-sensor", Event: evStop, Phase: 1, Order: 3},

	{Check: "subagent-probe", Event: evSub, Phase: 1, Order: 1},
	{Check: "inflight-row", Event: evSub, Phase: 1, Order: 2, Wait: 45 * time.Second},

	{Check: "context-sensor", Event: evBatch, Phase: 1, Order: 1},

	{Check: "precompact", Event: evPreC, Match: matchCompact, Phase: 1, Order: 1, Wait: 60 * time.Second},

	{Check: "recover", Event: evStart, Match: "compact", Phase: 1, Order: 1},
	{Check: "rules-floor", Event: evStart, Phase: 1, Order: 2, Wait: 70 * time.Second},

	{Check: "postcompact", Event: evPostC, Match: matchCompact, Phase: 1, Order: 1},

	{Check: "notify", Event: evNotify, Match: "permission_prompt|idle_prompt|elicitation_dialog|agent_needs_input", Phase: 1, Order: 1},
}

// frameFloor is the least time limit an event's registration carries, where the checks on it run work with
// no bound of their own (Stop, SubagentStop, PostToolUse: what the harness gives them today), build the
// program in the foreground (SessionStart) or allow themselves a minute (PreCompact).
var frameFloor = map[string]time.Duration{
	evStop:  600 * time.Second,
	evSub:   600 * time.Second,
	evPost:  600 * time.Second,
	evStart: 300 * time.Second,
	evPreC:  90 * time.Second,
}
