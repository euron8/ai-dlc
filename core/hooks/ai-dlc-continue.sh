#!/bin/bash
#
# AI/DLC Pipeline Continuation Hook
#
# PURPOSE
# Enforces Rule 3 (Never stall the pipeline) when the pipeline is in
# autonomous mode. Respects user-initiated pauses via a flag file
# written by the UserPromptSubmit hook (ai-dlc-pause.sh).
#
# DECISION ORDER (first match wins)
# 1. pause flag exists               -> allow stop (user is driving)
# 2. no snapshot exists              -> allow stop (no active pipeline)
# 3. stall run exceeds EFF_MAX       -> allow stop (stall confirmed)
# 4. default                         -> block stop (force Rule 3 continue)
#
# RAPID-FIRE DETECTION (tool call AND time, replaces stop_hook_active check)
# Tracks the timestamp of each block, a counter of consecutive blocks in
# the same stall run, and a TOOL MARK -- the session id plus the id of the
# last assistant `tool_use` in the transcript. A block CONTINUES the run
# when there has been no new tool call since the previous block, OR when
# it lands within 30 seconds of it. Only a new tool call AND 30 seconds
# together start a new run. Once the run passes EFF_MAX (3, or the
# harness cap when that is lower), the hook backs off and allows the stop.
#
# THE TOOL CALL IS THE SIGNAL BECAUSE IT IS THE HARNESS'S OWN SIGNAL.
# Measured on the Claude Code 2.1.282 binary: the harness keeps its own
# count of consecutive Stop-hook blocks and ends the turn when it passes
# CLAUDE_CODE_STOP_HOOK_BLOCK_CAP (default 8, so the 9th block), and it
# resets that count ONLY on a tool-use recursion -- never on elapsed time.
# The time-only counter this replaced reset on any 30s gap, so a lead
# retrying a stop every 45s was blocked forever by the hook and released
# by the harness instead, and the log recorded the override as `BLOCKED`.
# Measured on the reference consumer: 21 blocks 22-89s apart in one
# session, `rapid-fire 3/3` reached twice and reset twice, BACKOFF 0.
# With the tool test, the run only resets where the harness's does, so
# the hook always releases first.
#
# THE OR-DELTA ARM EXISTS BECAUSE ARMING A WAIT-BEAT IS ITSELF A TOOL CALL.
# A tool-only rule reset the run on every beat re-arm and reintroduced the
# join-wait stall Check 2b's comment documents (sprint 305: BLOCKED 15,
# BACKOFF 0). A beat that returned instantly consumes no time, so the
# 30s arm still counts it; a beat that genuinely slept is a tool call
# AND elapsed time, which is progress under both tests.
#
# A STATE FILE WITH NO THIRD LINE, OR NO READABLE TRANSCRIPT, FALLS BACK
# TO THE TIME TEST UNCHANGED -- an older hook's two-line file is read, not
# refused. Check 0's handoff guard counts through the same helper and the
# same EFF_MAX, because the harness counts blocks from both sites as one.
#
# Why time-based instead of stop_hook_active? When the pipeline
# invokes multiple bmad skills in sequence (common in Discovery
# phase: brainstorming, advanced-elicit, adversarial-review),
# each skill's turn ends with a Stop event and Claude Code sets
# stop_hook_active=true on the next turn. The stop_hook_active
# signal cannot distinguish "genuine loop" from "legitimate
# multi-skill progression." A 30-second threshold cleanly
# separates the two: a real bmad skill takes far longer than
# 30 seconds, while a tight stall-and-retry happens in seconds.
#
# PAUSE CONTRACT
# The pause flag is created by:
#   1. ai-dlc-pause.sh on any user message during an active pipeline, OR
#   2. The lead itself when it has a legitimate intentional pause that
#      ENDS THE TURN -- handoff per Rule 2, gate failure, Production
#      Validation Checkpoint.
#      NOT a Rule 11(a) ambiguity question. That one is put with
#      AskUserQuestion and sets NO flag: the tool holds the turn open, so
#      this hook never runs and a flag left there is a pause nobody
#      clears. Rule 11's HARD_BLOCK severity is about how hard the
#      ambiguity blocks, never about which mechanism asks.
# The lead interprets user intent and deletes the flag when the user
# wants to resume autonomous execution. This hook never creates or
# deletes the flag; it only reads it.
#
# DESIGN PRINCIPLE
# This hook prevents UNINTENTIONAL stalls. It does not prevent
# INTENTIONAL pauses. The lead has authority to pause when it knows
# it should pause (per AI/DLC rules). The flag file is the lead's
# mechanism to express that intent. The hook respects the flag
# regardless of who created it.
#
# OUTPUT
# - State: _bmad-output/pipeline-block-state.txt and
#   _bmad-output/handoff-guard-state.txt (3 lines each: last-block epoch
#   timestamp, consecutive stall-run count, tool mark
#   `<session_id>:<last tool_use id|none>`, empty when unreadable)
# - Appends to: _bmad-output/pipeline-continuation-log.md
# - JSON to stdout on block: decision + reason
# - Exit 0 in all cases (block is in the JSON body)
#
# INSTALL
# 1. Place at .claude/hooks/ai-dlc-continue.sh
# 2. chmod +x .claude/hooks/ai-dlc-continue.sh
# 3. Add to .claude/settings.json hooks:
#      "Stop": [
#        {
#          "hooks": [{
#            "type": "command",
#            "command": "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-continue.sh"
#          }]
#        }
#      ]
# 4. Restart Claude Code
# 5. Verify with /hooks

hkcont_main() {
set -u

# -----------------------------------------------------------------------------
# Configuration
# -----------------------------------------------------------------------------
PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
SNAPSHOT_FILE="${PROJECT_DIR}/_bmad-output/pipeline-snapshot.md"
LOG_DIR="${PROJECT_DIR}/_bmad-output"
LOG_FILE="${LOG_DIR}/pipeline-continuation-log.md"
PAUSE_FLAG="${LOG_DIR}/pipeline-paused.flag"
STATE_FILE="${LOG_DIR}/pipeline-block-state.txt"
# Beat-liveness marker written by scripts/ai-dlc/wait-for-deliverable.sh while a
# backgrounded wait-beat is genuinely sleeping (Check 2b, v0.81.0). Always at
# the project root's _bmad-output, where that script keeps it whatever AI_DLC_STATE_DIR says.
BEAT_MARKER="${LOG_DIR}/.beat-inflight"

# Rapid-fire thresholds
#
# RAPID_WINDOW_SECONDS (30) BOUNDS ONE PROPERTY: HOW CLOSE TOGETHER TWO STOP BLOCKS MUST FALL
# FOR THE SECOND TO COUNT AS "THE SAME STALLED TURN LOOP, RETRIED". The event it infers is a
# session that is not making progress, and that is observable directly only when the
# transcript can answer "was there a tool call since the last block" (RUN_TOOL, see
# stall_run). The window is the fallback for when it cannot (RUN_TOOL=unknown: no
# transcript, no jq, an older two-line state file) and a second continue-signal when it can.
# A stalled session re-blocks within one model turn; a session doing real work takes longer
# than 30s between Stop attempts, so the number is a turn-length separator, not a derived
# value.
# WHEN HIT (delta under the window and no tool call proven): the run counter climbs, and
# past EFF_MAX the hook ALLOWS the stop (Check 3, BACKOFF). WHEN NOT HIT and a tool call is
# not disproven: the counter resets to 1 and the hook keeps blocking.
# LOAD: the gap is a model turn plus the hook, so a loaded box (or a slow local model)
# LENGTHENS it, which moves the outcome only in the BLOCKING direction -- a correct
# subject is never released early by load. The cost lands on a genuinely stalled subject
# on the RUN_TOOL=unknown path: a gap stretched past 30s resets the run, the hook never
# reaches EFF_MAX, and release falls to the harness's own cap, which is the override this
# hook exists to precede. The tool-call test is not time-based and is unaffected.
RAPID_WINDOW_SECONDS=30
MAX_RAPID_BLOCKS=3

# EFF_MAX IS MAX_RAPID_BLOCKS CLAMPED TO THE HARNESS CAP, NEVER TO CAP-1. The hook allows on
# invocation EFF_MAX+1 and the harness overrides on invocation CAP+1, so EFF_MAX <= CAP is
# exactly enough; CAP-1 is off by one and turns CAP=1 into a hook that never blocks. CAP <= 0
# disables the harness cap, so it leaves the default alone; a non-numeric value is read as the
# harness's own default of 8. Computed without a fork: every Stop pays for this line.
EFF_MAX="$MAX_RAPID_BLOCKS"
_stop_cap="${CLAUDE_CODE_STOP_HOOK_BLOCK_CAP:-8}"
[[ "$_stop_cap" =~ ^-?[0-9]{1,9}$ ]] || _stop_cap=8   # bounded: a 20-digit value overflows `[`
if [ "$_stop_cap" -gt 0 ] && [ "$_stop_cap" -lt "$EFF_MAX" ]; then EFF_MAX="$_stop_cap"; fi

# -----------------------------------------------------------------------------
# Read hook input
# -----------------------------------------------------------------------------
INPUT=$(cat)
SESSION_ID=$(echo "$INPUT" | jq -r '.session_id // empty')
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
NOW=$(date +%s)

# THE ONE READER OF THE WAIT-BEAT LEASE, shared by Check 0's deferral and Check 2b's allow. A
# second copy of this test beside Check 0 is two readers of one file that drift, the cost the
# stall-run helper below already records. Sets BEAT_DEADLINE for the caller's log row. Every
# non-live state -- missing, a directory, empty, non-numeric, expired -- returns 1.
# The marker is `<epoch> <pid>` (the pid names the one beat that may remove it); only the first
# field is the lease. A bare `<epoch>`, written by a beat from before that format, reads the same.
beat_lease_live() {
  BEAT_DEADLINE=""
  [ -f "$BEAT_MARKER" ] || return 1
  BEAT_DEADLINE=$(cat "$BEAT_MARKER" 2>/dev/null || echo "")
  BEAT_DEADLINE="${BEAT_DEADLINE%% *}"
  [[ "$BEAT_DEADLINE" =~ ^[0-9]+$ ]] && [ "$BEAT_DEADLINE" -gt "$NOW" ]
}

# THE ONE READER OF "A BACKGROUNDED PUSH IS STILL RUNNING", used only by Check 0's push deferral.
# Sets PUSH_BG_ID (the harness task id) and PUSH_BG_AGE (whole seconds since the harness moved
# the push to the background), both empty when there is no such push. Always returns 0: the
# caller's `[ -n "$PUSH_BG_ID" ]` is the gate, so a failed read is "no push in flight".
#
# THE SIGNAL, AND IT IS AN ABSENCE PAIRED WITH A PRESENCE. A Bash `tool_use` whose command runs
# `git push`, whose tool-result record carries `toolUseResult.backgroundTaskId` (the harness moved
# it to the background -- at the 600000 ms timeout, or on `run_in_background`), and NO later
# `queue-operation` `enqueue` record naming that task id. The enqueue predicate is the one
# ai-dlc-dispatch-guard.sh keys on for an exiting agent (`.type == "queue-operation" and
# .operation? == "enqueue"`), read here for a `<task-id>` instead of an Agent summary. The
# harness writes the enqueue the moment the task exits. Measured on the reference consumer
# session that motivated this (BL-698): 16 of 16 background tasks enqueue, the push among them,
# and the push enqueue lands with the push itself. Without the id there is no deferral at all.
#
# NOT A PROCESS-TABLE PROBE, deliberately: a `ps`/`pgrep` grep scores a subject that was never
# started as running (tool-hazards.md). Every input here is a record the harness wrote.
#
# LIMITS, STATED:
#  - Transcript-only. With no readable transcript there is no signal and no deferral.
#  - The record shape is HARNESS-INTERNAL. If the harness renames `backgroundTaskId`, the
#    queue-operation record or its `<task-id>` element, this reads nothing, the deferral never
#    fires, and the PUSH text returns -- the safe side.
#  - A task the lead TaskStops: whether the harness enqueues a killed task is UNMEASURED. If it
#    does not, the ceiling below bounds the deferral.
#  - THE COMMAND MATCH IS `git push` AS THE PROGRAM, never as text. Quoted spans are blanked
#    first, so `until grep -q 'git push' log`, `echo "git push"` and a watcher pattern such as
#    `grep -E 'pre-push|git push -u'` carry no match. What remains must open a command: start
#    of string, or after `;`, `&`, `|`, `(` or a newline, then optional `env` and VAR=value
#    prefixes, then `git`, an optional `-C <dir>` (a lead working from another directory
#    plausibly writes it), then `push`. Not matched: `git -c k=v push`, a push inside
#    `bash -c '...'` (its quotes are blanked), and a push hidden in a script file. A heredoc
#    body line that begins `git push` WOULD match -- a backgrounded command carrying one is
#    deferred until its own enqueue, bounded by the ceiling.
# THE COMMAND GRAMMAR, ONE COPY, read by push_bg_read and agent_bg_read: quoted spans blanked,
# then a program at command position as described above. The single quote reaches jq as $q: it
# cannot be spelled inside this single-quoted program.
# bounded_cmd: the background Bash commands Check 2c counts as in flight. A command qualifies
# when it runs, at command position, an engine program that ends by itself and no `until` or
# `while` loop opens a command (an unbounded watcher is stopped by the lead, and a stopped
# task writes no notification). The set: every engine script (core/scripts/ or the
# ai-dlc-update reconcile/ directory) whose first program a graph lead backgrounded
# (backgroundTaskId results over all graph lead transcripts, by first command-position program),
# plus gate-checkpoint.sh and `git push`. A command outside the set is not counted. LIMITS: a
# loop opened after `do`, `then` or `{` is not at command position and is not seen; a listed
# script name matches at any path, so a consumer script of the same name counts; a loop inside a
# quoted `--suite '...'` of sprint-integration-check.sh is blanked with its quotes and is not
# seen, so only the age ceiling bounds it.
HK_CMD_JQ='
    def blank_quotes:
      gsub($q + "[^" + $q + "]*" + $q; $q + $q) | gsub("\"([^\"\\\\]|\\\\.)*\""; "\"\"");
    def at_command(p):
      test("(^|[;&|(\n])[ \t]*(env[ \t]+)?([A-Za-z_][A-Za-z0-9_]*=[^ \t;&|]*[ \t]+)*(" + p + ")([ \t;&|)]|$)");
    def push_cmd: blank_quotes | at_command("git([ \t]+-C[ \t]+[^ \t;&|]+)?[ \t]+push");
    def bounded_cmd:
      blank_quotes
      | (at_command("until|while") | not)
        and at_command("((bash|sh)[ \t]+)?([^ \t;&|()]*/)?(wait-for-deliverable|gate-run|gate-checkpoint|gate-transition|snapshot-update|round-run|join-remediator-shards|pull|apply|emit-report|preclassify|self-update-gate|self-update-fixtures|self-update-push|post-write-gates|derivation-differential|dist-clone|hard-blockers|push-drain|layer-drift|retro-close|sprint-integration-check)\\.sh|git([ \t]+-C[ \t]+[^ \t;&|]+)?[ \t]+push");
'
push_bg_read() {
  PUSH_BG_ID=""; PUSH_BG_AGE=""
  [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] || return 0
  command -v jq >/dev/null 2>&1 || return 0
  local _o
  _o="$(jq -Rrn --argjson now "$NOW" --arg q "'" "$HK_CMD_JQ"'
    reduce (inputs | fromjson? | select(type == "object" and .isSidechain != true)) as $r
      ({push: {}, bg: [], enq: {}};
       ($r.message | if type == "object" then .content else null end) as $c
       | if ($c | type) == "array" then
           reduce ($c[] | select(type == "object" and .type == "tool_use" and .name == "Bash"
                                 and ((.input.command // "") | type == "string")
                                 and ((.input.command // "") | push_cmd))) as $u
             (.; if (($u.id // "") | type) == "string" and ($u.id // "") != "" then .push[$u.id] = true else . end)
         else . end
       | if ($r.toolUseResult | type) == "object"
            and (($r.toolUseResult.backgroundTaskId // "") | type == "string")
            and ($r.toolUseResult.backgroundTaskId // "") != "" and ($c | type) == "array" then
           reduce ($c[] | select(type == "object" and .type == "tool_result") | (.tool_use_id // "")
                   | select(type == "string" and . != "")) as $t
             (.; .bg += [{t: $t, id: $r.toolUseResult.backgroundTaskId, ts: ($r.timestamp // "")}])
         else . end
       | if $r.type == "queue-operation" and $r.operation? == "enqueue" then
           reduce ($r.content? | select(type == "string") | scan("<task-id>([^<]+)</task-id>") | .[0]) as $k
             (.; .enq[$k] = true)
         else . end)
    | . as $s
    | [ $s.bg[] | select(($s.push[.t] // false) and (($s.enq[.id] // false) | not)) ] | last // empty
    | ((.ts | tostring) | try (sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601) catch null) as $e
    | select($e != null and $now >= $e)
    | "\(.id) \(($now - $e) | floor)"
  ' < "$TRANSCRIPT" 2>/dev/null)" || _o=""
  case "$_o" in
    *" "*) PUSH_BG_ID="${_o%% *}"; PUSH_BG_AGE="${_o##* }" ;;
  esac
  case "$PUSH_BG_AGE" in ''|*[!0-9]*) PUSH_BG_ID=""; PUSH_BG_AGE="" ;; esac
  return 0
}
# THE CEILING, ONE QUANTITY WITH ONE ORIGIN: from the tool-result record, 3604 - 600 = 3004 s.
# 3604 s is the LONGEST push wall clock recorded in the reference consumer's transcripts (333
# paired pushes across 190 sessions, tool_use to exit): graph session 94702274, push tool_use at
# line 2150 (2026-10-05T19:42:58.799Z) to its enqueue at line 2323 (20:43:03.241Z). Age is counted
# from the tool-result record, which the harness writes 600 s (the `timeout: 600000` step 3
# prescribes) after a foreground push starts, so the record-relative ceiling is 3604 - 600. Past
# it the guard answers with the PUSH text, never with silence; too long costs only a later
# prompt, too short is the second concurrent suite this exists to prevent. A push started with
# `run_in_background` (step 3 forbids it) has its record at push START, so its window is 3004 s.
PUSH_BG_CEIL=3004
PUSH_BG_ID=""; PUSH_BG_AGE=""

# -----------------------------------------------------------------------------
# agent_bg_read: the newest background Agent|Task launch of this session that is still OPEN.
# OPEN = the launch acknowledgement is in the transcript (a tool_result whose toolUseResult is
# `isAsync` / `async_launched`; the harness writes it at once, so "no tool_result" would never
# hold) AND no other tool_result for that id AND no task-notification for that id (a
# queue-operation enqueue carrying `<tool-use-id>ID</tool-use-id>`, or `<task-id>` equal to the
# ack's `toolUseResult.agentId`: some notifications carry no tool-use-id). Sets AGENT_BG_ID and
# AGENT_BG_AGE (seconds since the launch record); both empty when none is open. Sidechain
# records are not the lead's. Fails open to "none open": no jq, no transcript, no timestamp.
# An `api-request-blob` record is an untimestamped copy of earlier message blocks with no
# toolUseResult, and is skipped: read as a real record it closes the launch it copies.
# The launch counts whatever its input's `run_in_background`: the ack decides. Two more items
# are OPEN, each in record order: a tool result whose toolUseResult carries `resumedAgentId`
# (a SendMessage resume) until a LATER enqueue names it as `<task-id>` (the original launch's
# notification precedes the resume and must not close it); a tool result carrying
# `toolUseResult.backgroundTaskId` for a Bash command that is bounded_cmd (above) until an
# enqueue names it as `<task-id>` or a TaskStop/KillShell tool_use names it as `input.task_id`
# / `input.shell_id`. The stop
# closure is required: a stopped background Bash task usually writes no enqueue. The newest
# open item's age is what AGENT_BG_CEIL tests.
# Order-independent closure: a bounded task that fails at once has its notification enqueued
# BEFORE the tool result naming its backgroundTaskId, so the final selection drops every `b:`
# item whose id is in the task-id set, wherever the enqueue fell; `r:` items stay order-sensitive.
# QUEUED ITEMS (one more OPEN kind, same reduce): a non-sidechain queue-operation `enqueue` whose
# string content STARTS WITH the task-notification prefix (resolved from schemas/harness-origin.json,
# never spelled here, I91; no readable schema = nothing queued) and is LEAD-OWNED, decided at the end over the
# whole transcript: a `<tool-use-id>` that is the id of a lead tool_use (any tool name), or a
# `<task-id>` that is a lead agentId, backgroundTaskId or resumedAgentId (3045 of 19684 graph
# enqueues are not the lead's). CLOSED by a `remove` whose content is byte-equal, a LATER
# non-sidechain user record whose content (string or any text block) contains the item's content,
# or `popAll` (closes all). `dequeue` carries no content and is not read. Any other operation
# clears all queued items (to BLOCK, never allow). Own ceiling AGENT_BG_QCEIL (below), applied
# inside jq so the call site's AGENT_BG_CEIL test is unchanged. LIMITS: harness-internal record
# shape; a change of it reads as nothing queued.
# -----------------------------------------------------------------------------
AGENT_BG_ID=""; AGENT_BG_AGE=""
AGENT_BG_QCEIL=120
# THE ONE RESOLVER of the harness-origin declaration (schemas/harness-origin.json), read by agent_bg_read
# and by the pause-turn arm's write scan. Sets HO_DECL_PATH (no subshell); empty when neither layout carries
# it, and a reader then sees no prefix.
HO_DECL_PATH=""
harness_origin_path() {
  local _hc
  HO_DECL_PATH=""
  for _hc in "${PROJECT_DIR}/.claude/schemas/harness-origin.json" \
             "${PROJECT_DIR}/core/schemas/harness-origin.json"; do
    [ -f "$_hc" ] && { HO_DECL_PATH="$_hc"; return 0; }
  done
  return 0
}
agent_bg_read() {
  AGENT_BG_ID=""; AGENT_BG_AGE=""
  [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] || return 0
  command -v jq >/dev/null 2>&1 || return 0
  local _o
  harness_origin_path
  _o="$(jq -Rrn --slurpfile ho "${HO_DECL_PATH:-/dev/null}" --argjson now "$NOW" --argjson qceil "$AGENT_BG_QCEIL" --arg q "'" "$HK_CMD_JQ"'
    ([$ho[0].prefixes? // [] | .[] | select(type == "string" and ltrimstr("<") == "task-notification")] | first // null) as $tn
    | reduce (inputs | fromjson? | select(type == "object" and .isSidechain != true and .type != "api-request-blob")) as $r
      ({l: {}, ack: {}, aid: {}, fin: {}, enq: {}, tenq: {}, bc: {}, o: {}, tu: {}, own: {}, qi: []};
       ($r.message | if type == "object" then .content else null end) as $c
       | ($r.toolUseResult | if type == "object" then . else {} end) as $u
       | if ($c | type) == "array" then
           reduce $c[] as $b (.;
             (if ($b | type) == "object" and $b.type == "tool_use" and (($b.id // "") | type == "string")
                then .tu[$b.id // ""] = true else . end)
             | if ($b | type) != "object" then .
             elif $b.type == "tool_use" and ($b.name == "Agent" or $b.name == "Task")
                  and (($b.id // "") | type == "string") and ($b.id // "") != ""
               then .l[$b.id] = ($r.timestamp // "")
             elif $b.type == "tool_use" and $b.name == "Bash" and (($b.id // "") | type == "string") and ($b.id // "") != ""
                  and (($b.input | if type == "object" then .command else null end) // "" | type == "string")
                  and ($b.input.command // "" | bounded_cmd)
               then .bc[$b.id] = true
             elif $b.type == "tool_use" and ($b.name == "TaskStop" or $b.name == "KillShell") then
               ((($b.input | if type == "object" then . else {} end) | .task_id // .shell_id // "")) as $k
               | if ($k | type) == "string" and $k != "" then del(.o["b:" + $k]) else . end
             elif $b.type == "tool_result" and (($b.tool_use_id // "") | type == "string") and ($b.tool_use_id // "") != "" then
               (if ($u.isAsync == true) and ($u.status == "async_launched")
                  then .ack[$b.tool_use_id] = true
                       | if (($u.agentId // "") | type == "string") and ($u.agentId // "") != ""
                           then .aid[$b.tool_use_id] = $u.agentId else . end
                  else .fin[$b.tool_use_id] = true end)
               | if (($u.resumedAgentId // "") | type == "string") and ($u.resumedAgentId // "") != ""
                   then .o["r:" + $u.resumedAgentId] = ($r.timestamp // "") else . end
               | if (($u.backgroundTaskId // "") | type == "string") and ($u.backgroundTaskId // "") != ""
                    and (.bc[$b.tool_use_id] // false)
                   then .o["b:" + $u.backgroundTaskId] = ($r.timestamp // "") else . end
             else . end)
         else . end
       | reduce ([$u.agentId?, $u.resumedAgentId?, $u.backgroundTaskId?] | .[] | select(type == "string" and . != "")) as $k
           (.; .own[$k] = true)
       | if $r.type == "queue-operation" then
           ($r.content? | if type == "string" then . else "" end) as $qc
           | ($r.operation? // "") as $op
           | if $op == "enqueue" then
               if ($tn != null and $tn != "" and ($qc | startswith($tn)))
                 then .qi += [{c: $qc, ts: ($r.timestamp // ""),
                               ids: [($qc | scan("<task-id>([^<]+)</task-id>") | .[0]), ($qc | scan("<tool-use-id>([^<]+)</tool-use-id>") | .[0])]}]
                 else . end
             elif $op == "remove" then .qi |= map(select(.c != $qc))
             elif $op == "dequeue" then .
             elif $op == "popAll" then .qi = []
             else .qi = [] end
         else . end
       | if $r.type == "user" then
           ($c | if type == "string" then [.]
                 elif type == "array" then [.[] | select(type == "object" and .type == "text") | .text | select(type == "string")]
                 else [] end) as $tx
           | .qi |= map(select(.c as $q | ($tx | any(.[]; contains($q))) | not))
         else . end
       | if $r.type == "queue-operation" and $r.operation? == "enqueue" then
           reduce ($r.content? | select(type == "string") | scan("<tool-use-id>([^<]+)</tool-use-id>") | .[0]) as $k
             (.; .enq[$k] = true)
           | reduce ($r.content? | select(type == "string") | scan("<task-id>([^<]+)</task-id>") | .[0]) as $k
             (.; .tenq[$k] = true | del(.o["r:" + $k]))
         else . end)
    | . as $s
    | [ ( $s.l | to_entries[]
          | select(($s.ack[.key] // false) and (($s.fin[.key] // false) | not) and (($s.enq[.key] // false) | not)
                   and (($s.tenq[$s.aid[.key] // ""] // false) | not)) ),
        ( $s.o | to_entries[] | select((.key | startswith("b:") and ($s.tenq[.[2:]] // false)) | not) | .key |= .[2:] ),
        ( $s.qi[] | select(any(.ids[]; ($s.tu[.] // false) or ($s.own[.] // false)))
          | {key: ("q:" + (.ids[0] // "queue")), value: .ts}
          | select((.value | tostring | try (sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601) catch null) as $q
                   | $q != null and ($now - $q) <= $qceil) )
        | (.value | tostring | try (sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601) catch null) as $e
        | select($e != null and $now >= $e)
        | {id: .key, age: ($now - $e | floor)} ]
    | sort_by(.age) | first // empty
    | "\(.id) \(.age)"
  ' < "$TRANSCRIPT" 2>/dev/null)" || _o=""
  case "$_o" in
    *" "*) AGENT_BG_ID="${_o%% *}"; AGENT_BG_AGE="${_o##* }" ;;
  esac
  case "$AGENT_BG_AGE" in ''|*[!0-9]*) AGENT_BG_ID=""; AGENT_BG_AGE="" ;; esac
  return 0
}
# THE CEILING: over every background Agent launch in the reference consumer's 177 session
# transcripts, 5106 launch-to-notification pairs: median 247 s, p95 1479 s, max 17399 s. 3600 s
# allows the p95 with margin; past it the Stop falls through to BLOCK (too long costs one
# forced continue, too short is the stall Check 2c exists to avoid).
AGENT_BG_CEIL=3600
# THE QUEUE CEILING AGENT_BG_QCEIL, seconds from the enqueue record's timestamp: over graph lead
# transcripts the oldest open genuine queued item at an allowed stop has p99 42 s, max 97 s;
# never-delivered items begin at 3437 s. 120 s sits between them.

# -----------------------------------------------------------------------------
# Seed log header if needed
# -----------------------------------------------------------------------------
mkdir -p "$LOG_DIR"
# Only the hook that creates the log writes the header, and it appends: a truncating write here took another hook's row.
if [ ! -e "$LOG_FILE" ] && ( set -C; : > "$LOG_FILE" ) 2>/dev/null; then
  cat >> "$LOG_FILE" <<'EOF'
# Pipeline Flow Log

Records pipeline-level events: user pauses, Rule 3 enforcement, operator
acknowledgement denials, and rapid-fire stall detection. Generated by AI/DLC
hook scripts. Rotated per sprint at retro close (Rule 25(c)).

Event types:

- `USER_PAUSE`: the operator steered and the pipeline paused via flag file. TWO
  channels raise it and the entry's `Channel:` line names which: a typed message
  (UserPromptSubmit), or an AskUserQuestion answer carrying handoff intent. The
  second raises no UserPromptSubmit at all, so before it was routed a handoff
  asked for that way produced no USER_PAUSE, no flag, and no record that the
  operator had spoken
- `PAUSE_SKIPPED`: a UserPromptSubmit carried no operator prose, so no pause
  flag was created. The harness raises the event identically for a completed
  background task and for a human typing; this records the ones that were not
  a human (or a human typing in a session that is not the lead: a non-ai-dlc
  session, or a brand-new session whose transcript is not written yet), so a
  pause that never happened is distinguishable from one the lead already
  cleared
- `BLOCKED`: Stop event blocked; Rule 3 enforcement forced continue
- `ALLOWED_BY_PAUSE`: Stop event allowed because pause flag exists
- `PAUSE_QUESTION_IN_PROSE`: the pause flag was UP, the last line of the lead's
  reply was a question, and the turn carried no `AskUserQuestion`. The stop was
  allowed either way; the operator got one pointer line. A Rule 11(a) ambiguity
  question belongs in the tool, so a nonzero count is decisions the operator was
  asked for in prose and may never have seen — but the Production Validation
  Checkpoint is asked in prose by design and lands here too. Read each one before counting it as a miss.
  The same predicate on the flag-DOWN side does NOT raise its own event: the
  verdict there is `BLOCKED`, and those rows carry `- Question in prose: yes`
- `ACK_DENIED`: a pipeline-advancing tool call was DENIED because an operator
  message was outstanding and unacknowledged (Rule 29). A nonzero count means
  the lead tried to execute straight through a waiting human and the hook --
  not the lead's judgment -- is what stopped it. Investigate each one.
- `ACK_TEAMMATE_WRITE`: the pause flag was up and a DISPATCHED TEAMMATE's
  write under _bmad-output/ was let through, so an in-flight artifact is not
  left half-amended. Its dispatches are still denied. The row names the agent
  and the file; it is not a denial and is not counted as one
- `BACKOFF`: rapid-fire stop attempts detected; stall confirmed. A block
  continues the stall run when NO tool call came between it and the previous
  block, at any spacing, or when it came within 30s of it; only a tool call
  AND 30s start a new run. The hook releases once the run passes 3 blocks, or
  CLAUDE_CODE_STOP_HOOK_BLOCK_CAP when that is lower, so it lets go before
  the harness's own block cap ends the turn
- `ESCALATION_UNDELIVERED`: a SendMessage returned `success:false`, so an
  operator-bound message was never delivered. The harness does NOT mark these
  as tool errors, which is why they fell through silently; a nonzero count
  means an escalation the lead believed it had sent did not arrive. Read the
  recorded target -- a failure to reach `parent` is subagent routing, not an
  operator escalation. A failure to reach `lead` is a teammate using a role
  name as an address; a teammate reaches the lead with `to: "main"`

Retro reviews this log to assess pipeline flow:

- High USER_PAUSE counts mean the user intervened often (normal for
  interactive sprints, concerning if unexpected)
- High PAUSE_SKIPPED counts are normal in a sprint with heavy background
  dispatch; a SUDDEN change in the USER_PAUSE:PAUSE_SKIPPED ratio is the
  signal worth reading
- High BLOCKED counts mean Rule 3 enforcement is doing work; without
  the hook the pipeline would have stalled
- BACKOFF entries indicate the pipeline actually got stuck and the
  hook exhausted its retry budget. Investigate the transcript around
  each BACKOFF to find the upstream cause.

Counting entries: one event is one `## <timestamp> -- <EVENT>` line. Count with
`grep -c '^## .*-- <EVENT>'`. A bare `grep -c <EVENT>` also matches this header,
which mentions every event name, so it over-reports — and the inflated number is
plausible enough that nothing about the result signals it counted documentation.

---

EOF
fi

# -----------------------------------------------------------------------------
# Check 0: Handoff resume-prompt guard
# -----------------------------------------------------------------------------
# Minimum mechanism (Rule 26(c)).
#   Failure caught: the operator asks for a handoff and the turn ENDS without a
#     copy-pasteable `/ai-dlc resume` block. The successor session then has no
#     entry line and the operator hand-writes one. A prose mandate
#     (`steps/handoff.md` step 4) did not hold on its own; this moves emission to
#     the harness. Presence alone is insufficient — a `/ai-dlc resume` mentioned in
#     prose, or in a blockquote with no delimiter lines, is not copy-pasteable — so
#     the guard checks FORMAT: the command line must sit BETWEEN two delimiter
#     lines.
#   False-positive cost: one extra turn when the operator's message merely mentions
#     handoff without requesting one. It self-clears through the rapid-fire backoff
#     below (EFF_MAX), so it can never wedge the pipeline.
#   Removal condition: retire when two consecutive sprints record zero
#     handoff-emission misses, or when the resume block is generated rather than
#     hand-authored.
#
# THE DELIMITER IS `-{4,}`, NOT AN EXACT COUNT, AND THAT IS THE WHOLE LESSON.
# The reference consumer carried this guard for months matching EXACTLY six hyphens
# (`^------$`) while `steps/handoff.md` step 4 has ALWAYS mandated four (`----`).
# Six-hyphen appears nowhere in core, at any sha. So the guard fired on handoffs
# that were CORRECT per the rulebook: the lead emitted `----` as instructed, got
# blocked, read a block message telling it to use `------`, and complied with the
# HOOK instead of the RULE. The enforcer quietly overruled the rule it was written
# to enforce — a check that fires on compliance, which is worse than no check.
# The invariant that matters is "the command line is delimited for copy-paste",
# never the hyphen count. Accept four or more; quote the rulebook's own template.
#
# A HANDOFF ALSO HAS TO BE AUDITABLE, WHICH IS A SECOND ARM ON THE SAME EVENT.
# `steps/handoff.md` step 1 says stop every in-flight teammate and record them in the
# snapshot; step 2 says the finalized snapshot carries that record. Measured on the
# reference consumer: a lead read a handoff request correctly, called one TaskStop, edited
# the snapshot and touched the pause flag -- and confirmed afterwards that there had been
# "no full teammate sweep, no commit, no push attempt". The resume block was the only thing
# anything checked, so the handoff looked complete. The successor session then inherits a
# snapshot whose In-Flight Teammates rows still read `in-flight` for teammates that are
# gone, which is the one state no later step can reconstruct.
#
# THE PREDICATE IS THE ROW THAT ALREADY EXISTS, not a new field: no row in the snapshot's
# `## In-Flight Teammates` section may still read `in-flight` at a handoff. Stopping a
# teammate and NOT recording it is what this catches, because step 1 requires the row be
# rewritten to `stopped` rather than deleted -- a deleted row is a lost record, and the
# successor cannot tell it from a teammate that never existed.
#
# FAIL-OPEN IN THREE PLACES, each because the absence is unambiguous: no snapshot at all
# (no pipeline), no In-Flight section (it AUTO-HEALS per route.md, so snapshots predating
# it are legal), and no rows (nothing was dispatched). The arm fires only on a row that
# positively says a teammate is still running.
#
# A LIVE WAIT-BEAT LEASE DEFERS THE BLOCK, AND NOTHING ELSE DOES. `steps/handoff.md` step 1 ends
# the turn on one backgrounded `wait-for-deliverable.sh` beat before any TaskStop, so the Stop at
# that moment fails every arm by construction, and blocking it tells the lead to stop the very
# teammates the beat is waiting on. While `.beat-inflight` holds a future epoch (the same lease
# Check 2b reads, through the same `beat_lease_live`), an UNSATISFIED guard logs
# HANDOFF_GUARD_DEFERRED_BY_LIVE_BEAT and falls through without touching the stall counter or the
# arming record; the beat's return re-invokes the lead and the next Stop is guarded as before.
#
# Fail-open: any transcript parse failure skips this check entirely.
TRANSCRIPT=$(echo "$INPUT" | jq -r '.transcript_path // empty')
HANDOFF_STATE="${LOG_DIR}/handoff-guard-state.txt"

# -----------------------------------------------------------------------------
# The stall-run counter: ONE helper for Check 0's HANDOFF_STATE and Check 3's STATE_FILE
# -----------------------------------------------------------------------------
# THE HARNESS COUNTS BLOCKS FROM BOTH SITES AS ONE RUN, so the two sites cannot hold two
# rules. Before this helper Check 0 carried its own inline copy of the time test, and a fix
# landing in Check 3 alone would have left a slow handoff-guard stall blocked until the
# harness overrode it -- the defect this helper exists to close, one site over.
#
# THE MARK KEYS ON `.message.role`, NEVER ON THE TOP-LEVEL `.type`. The handoff fixtures seed
# transcript lines that carry no `type` at all, so a `.type=="assistant"` selector reads every
# one of them as "no tool call ever" and pins the mark at `none`. And it reads the tool_use ID,
# never a count: a raw `grep -c tool_use` moves when prose merely mentions the word, which is
# exactly what a stalled lead explaining itself writes. One type value is excluded: an
# `api-request-blob` record copies earlier message blocks, so its tool_use is not a new call.
#
# LAZY AND ONCE. The tail form costs ~26ms; the whole-file fallback runs only when the last 400
# lines hold no assistant tool_use at all. Nothing outside the two counter sites calls this, so
# an allow on Check 1, 2 or 2b pays nothing for it.
#
# UNKNOWN IS NOT "NO". No transcript, no jq, or a state file with no third line (an older
# hook's two-line file) leaves the tool test unanswered, and the time test decides alone --
# the counter this replaced, unchanged. A changed session id changes the mark, so a new
# session is a tool call by construction.
TOOL_MARK=""
TOOL_MARK_READ=0
TM_PROG='fromjson? | select(.message.role? == "assistant" and .type? != "api-request-blob") | .message.content | arrays | .[] | select(.type? == "tool_use") | .id // empty'
tool_mark() { # -> sets TOOL_MARK once per invocation; empty when the transcript cannot answer
  [ "$TOOL_MARK_READ" = "1" ] && return 0
  TOOL_MARK_READ=1
  TOOL_MARK=""
  [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ] || return 0
  command -v jq >/dev/null 2>&1 || return 0
  _tm_id="$(tail -n 400 "$TRANSCRIPT" 2>/dev/null | jq -rR "$TM_PROG" 2>/dev/null | tail -n 1)"
  [ -n "$_tm_id" ] || _tm_id="$(jq -rR "$TM_PROG" "$TRANSCRIPT" 2>/dev/null | tail -n 1)"
  TOOL_MARK="${SESSION_ID}:${_tm_id:-none}"
}

# stall_run <state-file>: reads the previous block from a 4-line state file (3- and 2-line ones parse as before) and decides whether
# THIS block continues that stall run. Sets RUN_LAST (previous epoch, 0 = none), RUN_DELTA,
# RUN_CNT (the new count), RUN_TOOL (yes|no|unknown -- a tool call since the previous block)
# and RUN_SIGNAL (tool|session|time|reset -- which test continued the run). The caller writes the state
# back with stall_run_write, so the mark it persists is the one this decision was made on.
#
# CONTINUE ON EITHER, RESET ONLY ON BOTH: no new tool call, OR under RAPID_WINDOW_SECONDS. The
# result is never lower than the time-only counter on any sequence, so this can only release
# EARLIER than the hook it replaced, and on the transcript path it is never lower than the
# harness's own count, so the hook releases before the harness overrides.
stall_run() {
  RUN_LAST=0; RUN_CNT=0; _run_prev=""; _run_sess=""
  if [ -f "$1" ]; then
    RUN_LAST=$(sed -n '1p' "$1" 2>/dev/null); RUN_CNT=$(sed -n '2p' "$1" 2>/dev/null)
    _run_prev=$(sed -n '3p' "$1" 2>/dev/null); _run_sess=$(sed -n '4p' "$1" 2>/dev/null)
    [[ "$RUN_LAST" =~ ^[0-9]+$ ]] || RUN_LAST=0; [[ "$RUN_CNT" =~ ^[0-9]+$ ]] || RUN_CNT=0
  fi
  RUN_DELTA=$((NOW - RUN_LAST))
  tool_mark
  RUN_TOOL=unknown
  if [ -n "$TOOL_MARK" ] && [ -n "$_run_prev" ]; then
    if [ "$TOOL_MARK" = "$_run_prev" ]; then RUN_TOOL=no; else RUN_TOOL=yes; fi
  fi
  if [ "$RUN_TOOL" = "no" ]; then
    RUN_CNT=$((RUN_CNT + 1)); RUN_SIGNAL=tool
  elif [ "$RUN_TOOL" = "unknown" ] && [ -n "$_run_sess" ] && [ -n "$SESSION_ID" ]; then
    # THE TOOL TEST CANNOT ANSWER, BUT THE STATE FILE NAMES THE SESSION THAT WROTE IT: the same
    # session continues the run at any spacing (a loaded box stretches the gap past the window
    # and would otherwise reset a stalled session on every block), and a different one starts
    # a new run. A file with no fourth line keeps the time test below, exactly as before.
    if [ "$_run_sess" = "$SESSION_ID" ]; then RUN_CNT=$((RUN_CNT + 1)); RUN_SIGNAL=session
    else RUN_CNT=1; RUN_SIGNAL=reset; fi
  elif [ "$RUN_DELTA" -lt "$RAPID_WINDOW_SECONDS" ]; then
    RUN_CNT=$((RUN_CNT + 1)); RUN_SIGNAL=time
  else
    RUN_CNT=1; RUN_SIGNAL=reset
  fi
}
stall_run_write() { # <state-file>: NOW, RUN_CNT, TOOL_MARK, SESSION_ID -- the last two may be empty
  printf '%s\n%s\n%s\n%s\n' "$NOW" "$RUN_CNT" "$TOOL_MARK" "$SESSION_ID" > "$1"
}
# The BACKOFF detail line, naming the test that closed the run.
stall_run_why() {
  if [ "$RUN_SIGNAL" = "tool" ]; then
    printf '%s' "no tool call across ${RUN_CNT} consecutive blocks (the last with none since the previous block, at any spacing); stall confirmed"
  elif [ "$RUN_SIGNAL" = "session" ]; then
    printf '%s' "${RUN_CNT} consecutive blocks in one session with the transcript unreadable (at any spacing); stall confirmed"
  else
    printf '%s' "${EFF_MAX} consecutive rapid-fire blocks (within ${RAPID_WINDOW_SECONDS}s of each other); stall confirmed"
  fi
}

# The handoff-intent vocabulary is NOT written here. It is declared once in
# schemas/pause-routing.json, because ai-dlc-answer-capture.sh needs the same set to route
# a handoff that arrives as an AskUserQuestion answer -- and a hand-maintained list of
# handoff phrasings in two files is two lists that drift, which ai-dlc-pause.sh's header
# already ruled on for its own list. `../schemas/` resolves in BOTH layouts from a hook
# (core/hooks/ upstream, .claude/hooks/ in a consumer); the env override is for fixtures
# driving a mutated copy from a temp directory.
#
# UNRESOLVED SKIPS THE WHOLE CHECK, and that silence is covered by a shipped fixture
# rather than by a log line: core/fixtures/handoff-resume-guard asserts the declaration
# resolves before it asserts anything about the guard, so an install that lost the schema
# fails at the consumer's own pre-push instead of quietly disarming the guard.
_hg_self="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PAUSE_ROUTING_SCHEMA=""
for _prs in "${AI_DLC_PAUSE_ROUTING_SCHEMA:-}" \
            "${_hg_self}/../schemas/pause-routing.json" \
            "${PROJECT_DIR}/.claude/schemas/pause-routing.json" \
            "${PROJECT_DIR}/core/schemas/pause-routing.json"; do
  [ -n "$_prs" ] && [ -f "$_prs" ] && { PAUSE_ROUTING_SCHEMA="$_prs"; break; }
done
HANDOFF_INTENT_RE=""
HANDOFF_MENTION_RE=""
if [ -n "$PAUSE_ROUTING_SCHEMA" ]; then
  HANDOFF_INTENT_RE="$(jq -rj '.handoff_intent_pattern // ""' "$PAUSE_ROUTING_SCHEMA" 2>/dev/null)"
  HANDOFF_MENTION_RE="$(jq -rj '.handoff_mention_exclusion_pattern // ""' "$PAUSE_ROUTING_SCHEMA" 2>/dev/null)"
fi
# A DEDICATED SKIP FLAG, not a blanked $TRANSCRIPT. Check 0b reads $TRANSCRIPT too (it
# passes it to the cycle reader further down), so disarming Check 0 by clearing that
# variable would silently disarm an unrelated guard on the same event.
HANDOFF_VOCAB_OK=0
[ -n "$HANDOFF_INTENT_RE" ] && [ -n "$HANDOFF_MENTION_RE" ] && HANDOFF_VOCAB_OK=1

# THE TRANSCRIPT IS NOT A DURABLE RECORD OF A HANDOFF REQUEST. A message typed while the lead is
# working never becomes a `message.role=="user"` entry: the harness writes a `queue-operation`
# record and, on delivery, an attachment of type `queued_command`. `LAST_USER` below is the last of
# two kinds in file order, a user text record or an operator-typed `queued_command`, so any later
# user record the harness raises replaces the request.
#
# `ai-dlc-pause.sh` does not lose it, because it fires on UserPromptSubmit regardless of queuing and writes
# the request to the continuation log. So the DURABLE record of "the operator asked for a
# handoff" is on disk, and this is the only channel that survives both a queued message and a
# compaction. The log is read, never written, here.
#
# BOUNDED BY SESSION, WHICH IS THE CROSS-SESSION DISCHARGE. The log is rotated per sprint (Rule
# 25(c)), so "any handoff row" would stay true for every later session in the sprint and would
# block ordinary work at its first Stop -- a guard that wedges correct sessions is worse than the
# defect. Keying on THIS session's rows bounds it to the conversation that was actually asked.
# Measured on the same episode: the request at 13:06:31Z and every turn through 13:43:15Z carry
# one session id, and it changes at 13:45:38Z.
#
# THE IN-SESSION DISCHARGE IS THE VERIFIED COMPLETION STAMP this hook writes below: a row of this
# session older than its `completed_at` no longer counts, and neither does `LAST_USER` when its
# record's `timestamp` is older. Both compare whole seconds, a tie counts, and a record with no
# readable timestamp counts. The pause flag discharges nothing in-
# session, because every operator message re-raises it.
#
# THE ROW'S OPERATOR-PROSE FIELD IS THE SIGNAL, NOT THE WHOLE ROW. `- Question` is lead-authored
# and `ai-dlc-answer-capture.sh` labels it "NOT the intent signal" in the row itself; letting it
# count would hand the lead a way to route its own guard. The patterns are the declared ones and
# are applied to the extracted VALUE -- the anchored `^ *hand[ -]?off *$` alternative cannot
# match a line still carrying its `- Prompt (first 120 chars): ` prefix, so a line-wise grep
# reads a real request as a non-instance and returns a clean, plausible zero.
# THE PREDICATE IS SOURCED, NOT SPELLED HERE. ai-dlc-recover.sh asks the same question after a
# compaction and the two answers must not drift; the library's header carries the three keys and
# the measurements behind them. Fail-open to today's behaviour if it is unreadable -- a Stop guard
# that cannot load a helper must not start blocking every Stop.
HANDOFF_ON_DISK=0
_AI_DLC_HP="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-handoff-pending.sh"
if [ -r "$_AI_DLC_HP" ]; then
  . "$_AI_DLC_HP"
  if ai_dlc_handoff_pending "$LOG_DIR" "$SESSION_ID" "$PAUSE_ROUTING_SCHEMA"; then
    HANDOFF_ON_DISK=1
  fi
fi

# THE ON-DISK KEYS ENTER THIS GUARD WITHOUT A TRANSCRIPT. The entry test used to require a
# readable transcript, so a Stop with no transcript path skipped every arm -- including the
# on-disk trigger built for exactly the request the transcript cannot see. The sticky record
# enters too: it is a file, and the lead it exists for (key 1 cleared before step 4's touch)
# has no key left to enter by.
#
# WITH NO TRANSCRIPT, THE TRANSCRIPT-DERIVED ARMS READ 1 = UNKNOWN, NEVER 0. The resume arm
# parses LAST_ASST and the In-Flight arm joins the transcript's dispatch ids; neither input
# exists here, and a verdict drawn from an input never read is the defect handoff-resume-guard
# case G pins for the In-Flight arm. Only PUSH, DRIVER, MARKER and TEAMMATES -- all read off
# disk or git -- may convict on this path.
#
# HANDOFF_VOCAB_OK STAYS A CONJUNCT. handoff-resume-guard assertion 0 pins "an unresolved
# declaration skips the whole check" as the contract, and key 3 reads the same vocabulary.
HANDOFF_TRANSCRIPT_OK=0
[ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && HANDOFF_TRANSCRIPT_OK=1
# Set only where Check 0 ARMED and so reached a decision; the fail-closed check after Check 0
# reads it and never overrides a Stop this guard actually examined.
HANDOFF_DECIDED=0
# STEP 4's DRIVER SIGNAL ENTERS AND ARMS THE GUARD WHEN THERE IS NO TRANSCRIPT (BL-700). It is the
# one handoff signal that is not a key of ai_dlc_handoff_pending, so a transcript-less Stop whose
# only evidence was the touch reached no decision and was ALLOWED on an unpublished branch. Read
# with the DRIVER arm's own freshness rule: a signal OLDER than the snapshot belongs to an earlier
# handoff. Bounded by the pause flag, which step 5 raises and the resume path takes down. Arming
# here costs a COMPLETED handoff nothing: every disk and git arm is satisfied and the Stop allows.
# With a readable transcript the transcript decides, so this stays 0 there.
HANDOFF_DRIVER_ENTRY=0
if [ "$HANDOFF_TRANSCRIPT_OK" != "1" ] && [ -f "$PAUSE_FLAG" ] && [ -f "${LOG_DIR}/.driver/handoff" ] \
   && ! { [ -f "$SNAPSHOT_FILE" ] && [ "$SNAPSHOT_FILE" -nt "${LOG_DIR}/.driver/handoff" ]; }; then
  HANDOFF_DRIVER_ENTRY=1
fi
if [ "$HANDOFF_VOCAB_OK" = "1" ] && { [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] || [ "$HANDOFF_ON_DISK" = "1" ] \
     || [ "$HANDOFF_DRIVER_ENTRY" = "1" ] \
     || [ -f "${LOG_DIR}/.handoff-guard-armed" ]; }; then
  # ONE LINE, BECAUSE THE DECLARED PATTERNS ANCHOR ON `^` AND `$` AND grep ANCHORS PER LINE.
  # A multi-line message with a middle line reading `handoff` (or, since the final-sentence
  # alternative, ending `. handoff`) matched on that line alone and routed the whole message --
  # a pasted filing quoting the incident row would arm the guard. ai-dlc-pause.sh already
  # collapses newlines before writing the row key 3 reads, so this is the transcript reader
  # seeing the same text shape as the on-disk reader, not a new rule.
  LAST_USER=""
  LAST_ASST=""
  #
  # READ LINE-WISE, NEVER SLURPED (BL-700). `jq -s` parses the whole file as one stream, so a
  # last line truncated mid-write -- the harness appends records while this hook runs -- or one
  # non-JSON line anywhere fails the WHOLE read and both readers came back empty: a requested
  # handoff then read as "no request" and the Stop was allowed with no HANDOFF_GUARD row. `-R`
  # with `fromjson?` drops only the damaged line, the idiom push_bg_read and
  # ai-dlc-dispatch-guard.sh already use. On a well-formed transcript the output is unchanged.
  # A pretty-printed record spanning several lines is dropped too; the harness writes one per line.
  # LAST_USER's second arm is a message the operator typed mid-turn, on the conditions of
  # queuedOperatorText in scripts/validate-steering-budget.sh: origin kind "human", a string prompt.
  # Any other origin is the harness or another session. An `api-request-blob` record is a copy, never a message.
  # A message older than this session's completion stamp was answered by that handoff and reads as empty.
  if [ "$HANDOFF_TRANSCRIPT_OK" = "1" ]; then
  _lu_since=""
  if [ -n "$SESSION_ID" ] && declare -F ai_dlc_handoff_stamp >/dev/null \
     && ai_dlc_handoff_stamp "${LOG_DIR}/.handoff-complete" && [ "$AI_DLC_HC_SESS" = "$SESSION_ID" ]; then _lu_since="$AI_DLC_HC_AT"; fi
  LAST_USER=$({ jq -Rrn --arg since "$_lu_since" '[inputs|fromjson?|objects|.timestamp as $ts|((select(.message.role=="user" and .type != "api-request-blob")|.message.content|(if type=="string" then . else (map(select(.type=="text")|.text)|join(" ")) end)),(select(.type=="attachment" and .isSidechain != true)|.attachment|objects|select(.type=="queued_command" and (.origin|type)=="object" and .origin.kind=="human")|.prompt|strings))|{t:.,ts:$ts}]|map(select(.t|length>0))|last // {t:""}|if $since != "" and (.ts|type)=="string" and (.ts|test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]+)?Z$")) and (.ts[0:19]+"Z") < $since then "" else .t end' "$TRANSCRIPT" 2>/dev/null || echo ""; } | tr '\n' ' ')
  # LAST_ASST is reconstructed with join("") (NOT " "): the format check below is
  # line-anchored, and a streaming split of one text block into chunks can land a
  # boundary mid-line — join(" ") then corrupts a `----` marker into `-- --` and the
  # lead's own well-formed block false-blocks. join("") rejoins contiguous text so
  # marker lines survive. LAST_USER keeps join(" ") (substring regex, spacing-tolerant).
  # An `api-request-blob` record copies an earlier message, so its text is never the last reply.
  LAST_ASST=$(jq -Rrn '[inputs|fromjson?|objects|select(.message.role=="assistant" and .type != "api-request-blob")|.message.content|(if type=="string" then . else (map(select(.type=="text")|.text)|join("")) end)]|map(select(length>0))|last // ""' "$TRANSCRIPT" 2>/dev/null || echo "")
  fi

  # Match REQUEST-shaped phrasings only — "handoff"/"hand off" as a VERB, a terse
  # standalone "handoff", or "continue in a new session". Do NOT match incidental
  # NOUN mentions ("the handoff prompt", "handoff guard", the injected pipeline-control
  # context): those are discussion, not a request, and a bare-substring regex fires on
  # every one of them and spams the operator with a spurious resume prompt. The second
  # grep excludes any message that IS a resume prompt or talks ABOUT the mechanism.
  # ONCE ARMED, ARMED UNTIL SATISFIED -- WITHIN THIS SESSION AND WHILE THE PIPELINE IS PAUSED.
  # The marker arm below asserts the ABSENCE of the file that is key 1 of the predicate, so a
  # lead that runs step 5's `rm -f` before step 4's touch removes the only thing arming the guard
  # and the next Stop is not examined at all. Measured by driving this hook: marker present and
  # driver signal never touched -> BLOCK; marker cleared, driver still untouched -> ALLOW. So the
  # first armed Stop records the session id here, and every later Stop of the same session with
  # the pause flag still up is armed by that record until the guard is satisfied or the backoff
  # releases, both of which remove it. A Stop with the pause flag DOWN removes it too: the resume
  # path took the flag, so the handoff was abandoned and the record must not outlive that.
  HANDOFF_ARMED_FILE="${LOG_DIR}/.handoff-guard-armed"
  HANDOFF_STICKY=0
  if [ -f "$HANDOFF_ARMED_FILE" ]; then
    if [ -f "${LOG_DIR}/pipeline-paused.flag" ] && [ -n "$SESSION_ID" ] \
       && [ "$(head -n 1 "$HANDOFF_ARMED_FILE" 2>/dev/null)" = "$SESSION_ID" ]; then
      HANDOFF_STICKY=1
    else
      rm -f "$HANDOFF_ARMED_FILE"
    fi
  fi

  # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
  if [ "$HANDOFF_ON_DISK" = "1" ] || [ "$HANDOFF_STICKY" = "1" ] || [ "$HANDOFF_DRIVER_ENTRY" = "1" ] \
     || { ( grep -qiE "$HANDOFF_INTENT_RE" <<<"$LAST_USER" ) \
          && ! grep -qiE "$HANDOFF_MENTION_RE" <<<"$LAST_USER"; }; then
    HANDOFF_DECIDED=1
    [ -n "$SESSION_ID" ] && printf '%s\n' "$SESSION_ID" > "$HANDOFF_ARMED_FILE"

    RESUME_OK=$(printf '%s' "$LAST_ASST" | awk '
      /^[[:space:]]*-{4,}[[:space:]]*$/ { marks++; if (marks==1){opened=1;sawcmd=0} else if (marks>=2 && sawcmd){ok=1}; next }
      opened && /^[[:space:]]*\/ai-dlc[[:space:]]+resume[[:space:]]*$/ { sawcmd=1 }
      END { print (ok?"1":"0") }')
    # NO TRANSCRIPT: the resume block was never read, so it is unknown, not missing.
    [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] || RESUME_OK=1

    # The teammate-sweep arm and the In-Flight row arm read ONE shared predicate,
    # ai_dlc_inflight_table and ai_dlc_live_dispatches in ai-dlc-handoff-pending.sh (sourced
    # above), whose header carries the table grammar, the set algebra and their measurements.
    # ai-dlc-commit-inflight-guard.sh asks the same question through the same functions. With
    # the library unloaded every arm keeps its fail-open default: no in-flight row, no open
    # dispatch.
    TEAMMATES_OK=1
    INFLIGHT_ROWS=""
    if [ -f "$SNAPSHOT_FILE" ]; then
      TEAMMATES_OK=$(ai_dlc_inflight_table "$SNAPSHOT_FILE" 2>/dev/null || printf "1\n0\n")
      # TWO LINES OUT OF ONE PARSE. Line 1 is the sweep verdict this arm has always
      # produced; line 2 is the data-row count the In-Flight arm below consumes.
      INFLIGHT_ROWS="$(printf '%s\n' "$TEAMMATES_OK" | sed -n '2p')"
      TEAMMATES_OK="$(printf '%s\n' "$TEAMMATES_OK" | sed -n '1p')"
      [ -n "$TEAMMATES_OK" ] || TEAMMATES_OK=1
    fi
    case "${INFLIGHT_ROWS:-}" in ''|*[!0-9]*) INFLIGHT_ROWS=0 ;; esac

    # THE IN-FLIGHT ROW ARM. The arm above asks whether a row that EXISTS still reads
    # `in-flight`; it has nothing to say about a table with no rows at all, and an empty
    # table is what a handoff that never wrote step 1 leaves behind. Measured on the
    # reference consumer: 459 role-bound dispatches across sprints 307-311 and ZERO rows
    # recorded in the In-Flight Teammates table over that span. The sweep arm was green on
    # every one of them, correctly, because it can only convict a row somebody wrote.
    #
    # THE PREDICATE is ai_dlc_live_dispatches in ai-dlc-handoff-pending.sh: Agent|Task
    # dispatches in this session transcript, joined with the spawn ledger and the spawn meta
    # sidecars on tool_use_id, minus every id with a subagent-context.jsonl stop record. BLOCK
    # iff that open set is non-empty AND the In-Flight table carries ZERO data rows.
    OPEN_IDS=""
    OPEN_N=0
    if declare -F ai_dlc_live_dispatches >/dev/null; then
      ai_dlc_live_dispatches "$TRANSCRIPT" "$LOG_DIR"
    fi
    INFLIGHT_OK=1
    OPEN_DETAIL=""
    if [ "$OPEN_N" -gt 0 ] && [ "$INFLIGHT_ROWS" -eq 0 ]; then
      INFLIGHT_OK=0
      # THE MESSAGE NAMES THE ROW THE LEAD HAS TO WRITE, WHICH MEANS IT NEEDS THE
      # LEDGER FIELDS. A bare tool-use id is not something a lead can turn into a table
      # row: the `agent` and `role` cells come from the dispatch, and the dispatch is
      # what the ledger recorded. Built here, once, and only on the blocking path -- the
      # per-id lookups cost nothing on the turns that allow.
      while IFS= read -r _oid; do
        [ -n "$_oid" ] || continue
        _orow="$(jq -rs --arg t "$_oid" '
            [ .[] | select(type == "object") | select((.tool_use_id // "") == $t) ] | last
            | if . == null then "" else ((.name // "<unnamed>") + " | " + (.role // "<no role>")) end
          ' "${LOG_DIR}/spawn-ledger.jsonl" 2>/dev/null)" || _orow=""
        [ -n "$_orow" ] || _orow="<no ledger row> | <no role>"
        OPEN_DETAIL="${OPEN_DETAIL}
  - \`${_oid}\` -- ${_orow}"
      done <<EOF
$OPEN_IDS
EOF
    fi

    # THE PUSH ARM. Step 3 is the half of this procedure nothing has ever checked, and it is the
    # half that loses work: the resume line and the teammate sweep are both recorded IN the
    # conversation, so a lead that skips them is visible, while an unpushed branch looks exactly
    # like a pushed one from inside the session. Two prior releases fixed the push and neither
    # asserted it -- v0.434.0 corrected the COMMAND (a bare `git push` cannot succeed on a branch
    # that has never been pushed) and v0.438.0 corrected the resume line's ROUTER. Each removed
    # one route to the same end state and the state came back by another. This asserts the state.
    #
    # NO REMOTE AT ALL IS NOT A FAILURE, AND THAT NARROWING IS THE WHOLE FALSE-POSITIVE STORY.
    # `steps/handoff.md` step 3 names three ENVIRONMENTAL causes it forgives -- no remote
    # configured, offline, protected branch -- and tells the lead to report and continue. A repo
    # with no remote can never satisfy a push assertion, so blocking there would wedge every
    # handoff in a local-only tree. A branch with no upstream WHERE A REMOTE EXISTS is the
    # opposite case: it is precisely the state v0.434.0 was filed against, and `-u origin HEAD`
    # is prescribed to resolve it. Offline and protected-branch both leave the commits ahead and
    # DO block -- deliberately, because the operator needs to know the work is stranded, and the
    # remediation text below says to report it rather than to retry forever. The backoff releases
    # after EFF_MAX either way, so this can delay a handoff but cannot wedge one.
    PUSH_OK=1
    if command -v git >/dev/null 2>&1 && git -C "$PROJECT_DIR" rev-parse --git-dir >/dev/null 2>&1; then
      if [ -n "$(git -C "$PROJECT_DIR" remote 2>/dev/null)" ]; then
        if _up="$(git -C "$PROJECT_DIR" rev-parse --abbrev-ref '@{u}' 2>/dev/null)" && [ -n "$_up" ]; then
          _ahead="$(git -C "$PROJECT_DIR" rev-list --count '@{u}..HEAD' 2>/dev/null)"
          case "$_ahead" in
            ''|*[!0-9]*) : ;;                      # unreadable: do not invent a finding
            0) : ;;
            *) PUSH_OK=0 ;;
          esac
        else
          PUSH_OK=0                                 # remote exists, branch never published
        fi
      fi
    fi

    # THE COMMIT ARM (step 2). The push arm counts COMMITS, so a handoff that skipped step 2
    # reads `ahead 0` and passes with the work still uncommitted -- the reference consumer read
    # ahead 0 with 7 dirty files. This asserts the working tree instead, and it sits OUTSIDE the
    # remote conjunct: step 3 forgives a push that cannot land, and handoff.md says in as many
    # words that the fallback is false whenever step 2 was also skipped.
    #
    # THREE EXCLUSIONS, AND THEY ARE THE WHOLE FALSE-POSITIVE STORY. The false-positive set was
    # measured on a consumer whose .gitignore already covers .claude/, so that measurement could
    # not see Claude Code's own per-user files; the distribution installs no such rule.
    #  - The pipeline root, WHOLE. Every path a shipped hook writes resolves under it, step 3
    #    commits it only "if the project tracks" it, and it is self-dirtying: this hook appends a
    #    row to the tracked continuation log on every block, so with the root in scope the first
    #    block would dirty the tree and every later Stop would block on the hook's own write.
    #  - `.claude/settings.local.json`, which Claude Code writes per user and which is never work.
    #  - `.claude/worktrees`, where agent worktrees live; each is its own checkout, not this
    #    tree's uncommitted work. A sibling such as `.claude/worktrees-not/` is NOT excluded.
    # Everything else under .claude/ -- a dirty tracked settings.json included -- still blocks.
    # Untracked files outside the exclusions count: step 2 names work teammates left in the
    # working tree. The exclusions are relative to the project dir, where all three live, so a
    # project dir below the repo top excludes its own `<sub>/_bmad-output` and `<sub>/.claude/...`;
    # `:/` keeps the rest of the repository in scope. An unreadable status is not a finding.
    COMMIT_OK=1
    COMMIT_DIRTY=""
    if command -v git >/dev/null 2>&1 && git -C "$PROJECT_DIR" rev-parse --git-dir >/dev/null 2>&1; then
      COMMIT_DIRTY="$(git -C "$PROJECT_DIR" status --porcelain -- ':/' ":(exclude)${LOG_DIR##*/}" \
          ':(exclude).claude/settings.local.json' \
          ':(exclude).claude/worktrees' \
          2>/dev/null)" || COMMIT_DIRTY=""
      [ -n "$COMMIT_DIRTY" ] && COMMIT_OK=0
    fi

    # THE DRIVER-SIGNAL ARM (step 4's touch) AND THE MARKER ARM (step 5's clear). Measured on
    # the reference consumer over every handoff its transcript corpus can score (39 of 120):
    # the `touch _bmad-output/.driver/handoff` was skipped on 20, the most-skipped step by six
    # times over the push, and the `rm -f` of the entry marker on 4 of the 17 in scope since it
    # was written. Neither had an arm; the three above did, and the skip rate of the guarded
    # steps fell to single digits while the unguarded one did not.
    #
    # `.driver/handoff` IS SAFE TO ASSERT HERE. The driver consumes it only when `.driver/idle`
    # is ALSO present, and idle is written by ai-dlc-driver-signal.sh, a Stop hook registered
    # after this one -- so at this seam a touched marker is still on disk. `touch` fails when
    # `.driver/` does not exist, which is why the remedy below says `mkdir -p` first and why
    # steps/handoff.md step 4 does too.
    #
    # PRESENCE IS NOT ENOUGH, AND THE REFERENCE CONSUMER IS THE PROOF. Only the session driver
    # ever removes this file, no driver is attached there, and `_bmad-output/.driver/handoff`
    # has sat on disk since the last handoff that touched it -- so a presence test is satisfied
    # forever on the very tree the 20-of-39 skip rate was measured on, and the arm for the
    # most-skipped step would have shipped inert. The reference is THIS handoff's step 2: the
    # finalized snapshot precedes the touch in the procedure, so a marker OLDER than the
    # snapshot predates this handoff. With no snapshot on disk there is no reference, and the
    # arm falls back to presence, stated. One known extra round: a lead that touched at step 4,
    # was blocked on the teammate arm and re-finalized the snapshot is told to touch again.
    #
    # THE TEST IS "SNAPSHOT NEWER THAN SIGNAL", NEVER "SIGNAL NEWER THAN SNAPSHOT". bash 3.2's
    # `-nt` compares whole seconds, and step 2's write and step 4's touch are adjacent tool
    # calls that routinely land in one second. Measured: two files created in the same second
    # are `-nt` each other in NEITHER direction, so the positive form would refuse a compliant
    # handoff and this negative form passes it; a signal back-dated to an earlier handoff is
    # older by more than a second and still trips it.
    #
    # THE MARKER ARM IS NOT THE MARKER KEY. Key 1 of ai_dlc_handoff_pending ARMS this guard on the
    # marker's presence; this arm asserts its ABSENCE once steps 1, 3 and 4 are recorded, which is
    # exactly step 5's "cleared here and nowhere earlier". A lead mid-procedure is caught by an
    # earlier arm first (dispatch order below), so this one fires only on a handoff that did
    # everything except finish. Clearing the marker BEFORE touching the driver signal would
    # disarm key 1 and escape both arms, which is what the sticky arming above exists for.
    DRIVER_OK=1
    _drv="${LOG_DIR}/.driver/handoff"
    if [ ! -f "$_drv" ]; then
      DRIVER_OK=0
    elif [ -f "$SNAPSHOT_FILE" ] && [ "$SNAPSHOT_FILE" -nt "$_drv" ]; then
      DRIVER_OK=0                                   # stale: predates this handoff's step 3
    fi
    MARKER_OK=1
    [ -f "${LOG_DIR}/.handoff-in-progress" ] && MARKER_OK=0

    # THE BLOCKED SHAPE: step 3's push was refused by the pre-push hook, so steps 4 and 5 are owed to the next session
    # (steps/handoff.md step 3, `handoff-run.sh blocked`). HANDOFF_BLOCKED = PUSH_OK=0 and the hook's refusal record
    # reads refused for HEAD (newest line BLOCKED, or newest two REFUSED), parsed by the sourced library
    # ai-dlc-prepush-refusal.sh, the same parser `handoff-run.sh blocked` reads. The record is written by the hook
    # itself: the lead's tool result keeps the head of the hook's output and drops its verdict line, so no transcript
    # read can carry it. Under it the PUSH, RESUME, DRIVER and MARKER arms are waived; COMMIT, TEAMMATES and INFLIGHT
    # still bind with their own texts. An unreadable library, record or HEAD leaves HANDOFF_BLOCKED=0: today's guard.
    HANDOFF_BLOCKED=0
    HANDOFF_BLOCKED_LINE=""
    if [ "$PUSH_OK" = "0" ]; then
      _AI_DLC_PRR="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-prepush-refusal.sh"
      if [ -r "$_AI_DLC_PRR" ] && . "$_AI_DLC_PRR" && ai_dlc_prepush_refused "$PROJECT_DIR"; then
        HANDOFF_BLOCKED=1
        HANDOFF_BLOCKED_LINE="${AI_DLC_PREPUSH_LINE:-}"
        RESUME_OK=1; PUSH_OK=1; DRIVER_OK=1; MARKER_OK=1
      fi
    fi

    if [ "$RESUME_OK" != "1" ] || [ "$TEAMMATES_OK" != "1" ] || [ "$INFLIGHT_OK" != "1" ] \
       || [ "$COMMIT_OK" != "1" ] || [ "$PUSH_OK" != "1" ] || [ "$DRIVER_OK" != "1" ] \
       || [ "$MARKER_OK" != "1" ]; then
      # THE SAME STALL-RUN RULE AS CHECK 3, through the same helper and the same EFF_MAX: the
      # harness counts this site's blocks and Check 3's as one run.
      stall_run "$HANDOFF_STATE"; H_CNT="$RUN_CNT"
      # WHICH ARM FIRED IS PART OF THE RECORD. Two different failures reach this block and
      # they have different remedies; a log line naming only the resume block would send a
      # retro reading HANDOFF_GUARD_BLOCK counts to the wrong cause.
      H_WHY=""
      [ "$RESUME_OK" != "1" ]    && H_WHY="no delimited /ai-dlc resume block"
      [ "$TEAMMATES_OK" != "1" ] && H_WHY="${H_WHY:+$H_WHY; }In-Flight Teammates still carries an \`in-flight\` row"
      [ "$INFLIGHT_OK" != "1" ]  && H_WHY="${H_WHY:+$H_WHY; }step 1's In-Flight Teammates table is EMPTY while ${OPEN_N} dispatched teammate(s) have no stop record"
      [ "$COMMIT_OK" != "1" ]    && H_WHY="${H_WHY:+$H_WHY; }step 2's commit has not landed ($(printf '%s\n' "$COMMIT_DIRTY" | sed '/^$/d' | wc -l | tr -d ' ') uncommitted path(s) outside ${LOG_DIR##*/})"
      [ "$PUSH_OK" != "1" ]      && H_WHY="${H_WHY:+$H_WHY; }step 3's push has not landed (branch unpublished or ahead of its upstream)"
      [ "$DRIVER_OK" != "1" ]    && H_WHY="${H_WHY:+$H_WHY; }step 4's driver signal was not touched (_bmad-output/.driver/handoff absent)"
      [ "$MARKER_OK" != "1" ]    && H_WHY="${H_WHY:+$H_WHY; }step 5's entry marker was not cleared (_bmad-output/.handoff-in-progress present)"
      # WHICH CHANNEL SAW THE REQUEST IS PART OF THE RECORD TOO. A row reached only by the
      # on-disk trigger means the transcript could not see the request -- a queued message, or a
      # compaction between the ask and the Stop -- and that is a different investigation from a
      # lead that was told plainly and skipped the steps.
      [ "$HANDOFF_ON_DISK" = "1" ] && H_WHY="${H_WHY} [pending handoff seen on disk via ${AI_DLC_HANDOFF_KEY:-unknown}, not the transcript]"
      [ "$HANDOFF_ON_DISK" != "1" ] && [ "$HANDOFF_STICKY" = "1" ] && H_WHY="${H_WHY} [armed by an earlier Stop of this session, no key holds now]"
      [ "$HANDOFF_ON_DISK" != "1" ] && [ "$HANDOFF_STICKY" != "1" ] && [ "$HANDOFF_DRIVER_ENTRY" = "1" ] && H_WHY="${H_WHY} [armed by step 4's driver signal with no transcript]"
      # Only the DRIVER text below says "the resume prompt is well-formed" -- it is dispatched after
      # the resume arm -- and with no transcript that clause was not checked; the record says so.
      [ "$HANDOFF_TRANSCRIPT_OK" != "1" ] && H_WHY="${H_WHY} [no transcript: the resume block and the dispatch set were not read]"
      # The remediation text is assembled the same way, so a lead that satisfied one arm is
      # not told to redo it.
      H_FIX_RESUME="Per steps/handoff.md step 4, emit exactly this, and nothing else -- no narrated body:"
      H_FIX_TEAM="Per steps/handoff.md step 1, stop every in-flight teammate, wait for each to return, and rewrite its In-Flight Teammates row's status to \`stopped\` -- do NOT delete the row. A deleted row is a lost record: the successor session cannot tell it from a teammate that never existed."
      # A LIVE WAIT-BEAT LEASE DEFERS THIS GUARD, AND IT IS STEP 1's OWN BEAT. handoff.md step 1
      # runs one backgrounded wait-for-deliverable.sh beat over the in-flight rows and ENDS THE
      # TURN on it. That Stop reaches here with every arm unsatisfied by construction -- no resume
      # block, commit, push or driver signal yet, the entry marker still present -- and a block
      # tells the lead to stop every teammate, which is the TaskStop the beat exists to avoid.
      # So while the lease reads live, the block is skipped and the Stop FALLS THROUGH to the
      # checks below, where Check 1 (the pause flag) or Check 2b (the same lease) allows it.
      #
      # THE DEFERRAL IS INSIDE THE UNSATISFIED BRANCH, after H_WHY. A satisfied handoff with a
      # lease still live takes the branch below and is stamped complete; deferring before the arm
      # test would skip that stamp. The stall counter is not written and the arming record is not
      # cleared: the beat's return re-invokes the lead, its next Stop is armed by the record, and
      # the guard fires then. stall_run above only READS the state file.
      #
      # THE LIMIT, STATED: a SIGKILLed beat's last lease, or one written by an unrelated beat,
      # defers a Stop with nothing left to re-invoke the lead -- the same hazard Check 2b carries,
      # bounded by the lease length (3*POLL, about 30s), after which the guard fires again.
      if beat_lease_live; then
        {
          echo "## ${TIMESTAMP} -- HANDOFF_GUARD_DEFERRED_BY_LIVE_BEAT"
          echo "- Session: ${SESSION_ID}"
          echo "- Wait-beat lease live until epoch ${BEAT_DEADLINE} (now ${NOW}); guard deferred, not cleared"
          echo "- Unsatisfied: ${H_WHY}"
          echo ""
        } >> "$LOG_FILE"
      # A BACKGROUNDED PUSH STILL RUNNING DEFERS THIS GUARD TOO, beside the beat and for the same
      # reason: the PUSH text tells the lead to push in the foreground, and with the first push
      # still inside its pre-push suite that is a SECOND concurrent suite on the same tree.
      # Measured on the reference consumer (BL-698): the harness backgrounded a step-3 push at
      # 600000 ms and the guard then blocked three Stops while it ran. The signal and its limits
      # are on push_bg_read above; the ceiling's derivation is on PUSH_BG_CEIL.
      #
      # Same posture as the beat deferral: inside the unsatisfied branch, after H_WHY; the stall
      # counter is not written and the arming record is not cleared, so the push's notification
      # re-invokes the lead and its next Stop is examined. The Stop FALLS THROUGH to the checks
      # below. In a directed handoff the pause flag is up (ai-dlc-pause.sh raised it when the
      # operator asked, and the sticky arming requires it), so Check 1 allows it as
      # ALLOWED_BY_PAUSE. With the flag down it continues to Checks 2-3 and the default path,
      # exactly as a beat-deferred Stop does.
      #
      # IT REPLACES THE PUSH ANSWER ONLY. It is read only when the PUSH text is what the dispatch
      # below would emit -- step 3 unsatisfied with steps 1 and 2 satisfied. A running push does
      # not excuse an unswept teammate, an empty In-Flight table or an uncommitted tree; those
      # keep their earliest-unsatisfied text, and none of their remedies is a second push.
      elif [ "$PUSH_OK" != "1" ] && [ "$COMMIT_OK" = "1" ] && [ "$TEAMMATES_OK" = "1" ] && [ "$INFLIGHT_OK" = "1" ] && push_bg_read && [ -n "$PUSH_BG_ID" ] && [ "${PUSH_BG_AGE:-0}" -le "$PUSH_BG_CEIL" ]; then
        {
          echo "## ${TIMESTAMP} -- HANDOFF_GUARD_DEFERRED_BY_PUSH"
          echo "- Session: ${SESSION_ID}"
          echo "- Background push task ${PUSH_BG_ID} has no exit record; backgrounded ${PUSH_BG_AGE}s ago (ceiling ${PUSH_BG_CEIL}s); guard deferred, not cleared"
          echo "- Unsatisfied: ${H_WHY}"
          echo ""
        } >> "$LOG_FILE"
      else
      if [ "$H_CNT" -le "$EFF_MAX" ]; then
        stall_run_write "$HANDOFF_STATE"
        {
          echo "## ${TIMESTAMP} -- HANDOFF_GUARD_BLOCK (${H_CNT}/${EFF_MAX})"
          echo "- Session: ${SESSION_ID}"
          echo "- Handoff requested but the turn ends with ${H_WHY}"
          echo "- Tool call since previous block: ${RUN_TOOL}"
          echo ""
        } >> "$LOG_FILE"
        # DISPATCHED IN THE PROCEDURE'S OWN ORDER -- step 1, then 2, then 3, then the resume line
        # (step 4), then step 4's touch and step 5's clear -- so the lead is told the EARLIEST
        # unsatisfied step rather than whichever arm this code tests first. The COMMIT and PUSH arms
        # are TESTED first but require the step-1 arms (TEAMMATES, INFLIGHT) satisfied, so their
        # effective order is after step 1. With two arms the old form could infer the cause from
        # `RESUME_OK`; with three that inference is wrong, and it would have answered a missing
        # PUSH with the teammate text.
        #
        # NEITHER THE COMMIT NOR THE PUSH ARM READS `RESUME_OK`. The conjunct came in with the old
        # two-arm dispatch (v0.447.0, push; copied to the commit arm by BL-159) and guarded no
        # recorded case. With it, a handoff whose step 2 or step 3 had not landed AND whose resume
        # line was not yet emitted skipped both arms and got the RESUME text -- an instruction to
        # emit a resume prompt pointing at an unpushed branch, which is the reverse of the
        # procedure. Measured on the reference consumer (BL-698): the resume text three times in
        # one handoff while the push was still inside its pre-push suite.
        #
        # STEP 2 PRECEDES STEP 3, so an uncommitted tree is answered before an unpushed branch.
        # A tree that is 0 ahead and dirty would otherwise reach no push text at all, and one
        # that is both is told to commit first -- a push then carries the work.
        if [ "$COMMIT_OK" != "1" ] && [ "$TEAMMATES_OK" = "1" ] && [ "$INFLIGHT_OK" = "1" ]; then
          jq -n --arg r "HANDOFF GUARD: the operator requested a handoff and the teammate sweep is recorded, but step 2's commit has NOT landed -- the working tree carries uncommitted work outside ${LOG_DIR##*/}/:
$(printf '%s\n' "$COMMIT_DIRTY" | sed '/^$/d' | head -10)

Per steps/handoff.md step 2, \`git add\` and \`git commit\` that work, including anything teammates left in the working tree, then push (step 3, \`git push -u origin HEAD\`) and end the turn again. A push cannot carry work that was never committed, so a clean push of the earlier commits does not satisfy this. Emit no resume prompt until the commit and the push have landed. Do not resume pipeline work." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        if [ "$PUSH_OK" != "1" ] && [ "$TEAMMATES_OK" = "1" ] && [ "$INFLIGHT_OK" = "1" ]; then
          # THIS TEXT CARRIES NO "END THE TURN AND WAIT", AND THAT ABSENCE IS THE POINT. Within the
          # ceiling a backgrounded push never reaches here -- the deferral above takes the Stop on
          # this arm's own conditions plus the id and the ceiling -- so the only background push
          # this text can meet is one PAST the ceiling. A lead told to wait there waits, every
          # wait is a block counting toward EFF_MAX, and BACKOFF then ALLOWS the unpushed handoff:
          # the original defect three turns later. So past the ceiling it is told to check the
          # push and re-push only if it exited without landing. push_bg_read ran in the deferral
          # test whenever this arm is reached, so PUSH_BG_ID/AGE describe this Stop; with no
          # background push recorded there is no clause at all.
          H_PUSH_BG=""
          if [ -n "$PUSH_BG_ID" ]; then
            H_PUSH_BG=" The backgrounded push (task ${PUSH_BG_ID}) has overrun its ceiling: it was backgrounded ${PUSH_BG_AGE}s ago, past the ${PUSH_BG_CEIL}s allowed for the longest recorded gate. Check its output file or its notification now. If it has exited without landing, push again as above; if the remote branch now carries this commit, the push landed and this arm clears on the next Stop."
          fi
          jq -n --arg r "HANDOFF GUARD: the operator requested a handoff and the teammate sweep is recorded, but step 3's push has NOT landed -- this branch is either unpublished or still ahead of its upstream, so the commits this handoff just made exist only on this machine. Per steps/handoff.md step 3, run \`git push -u origin HEAD\` in the foreground with \`timeout: 600000\`, as the whole command -- nothing chained, piped or redirected after it; its exit code is in the tool result. \`-u origin HEAD\`, never a bare \`git push\`: a bare push cannot succeed on a branch that has never been pushed, which is every sprint's FIRST handoff wherever a branch is cut per sprint.${H_PUSH_BG} Emit no resume prompt until the push has landed.

If the push exited non-zero, run \`bash scripts/ai-dlc/handoff-run.sh blocked\`. It reads the pre-push hook's own refusal record: where the hook refused this commit it pauses the pipeline, prints the one-line operator report, and you end the turn, except where the artifact-path gate refused it and \`blocked\` applied that gate's own printed remedy: it then names \`bash scripts/ai-dlc/handoff-run.sh commit\` and one more push, and you follow it; otherwise it refuses and names the remedy -- after one REFUSED, push once more; where the hook did not refuse, re-push, or, for no remote configured, offline, or a protected branch, report that to the operator in ONE line, then finish steps 4 and 5 in this same turn with \`bash scripts/ai-dlc/handoff-run.sh finish --unpublished <no-remote|offline|protected>\` and end it. A branch that merely has no upstream yet is NOT one of those three. Do not resume pipeline work." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        if [ "$TEAMMATES_OK" != "1" ]; then
          jq -n --arg r "HANDOFF GUARD: the operator requested a handoff, but the pipeline snapshot's \`## In-Flight Teammates\` section still carries a row whose status reads \`in-flight\`. ${H_FIX_TEAM}

Then finalize the snapshot (step 2) and end the turn again. A handoff whose teammate sweep is not recorded looks identical to one that had no teammates." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        # SAME STEP, THE OTHER HALF. The arm above convicts a row that still reads
        # `in-flight`; this one convicts an EMPTY table with dispatches outstanding, and
        # it is dispatched second because a table carrying a stale row is the more
        # specific finding and its remedy is an edit rather than a new row.
        if [ "$INFLIGHT_OK" != "1" ]; then
          jq -n --arg r "HANDOFF GUARD: the operator requested a handoff, but the pipeline snapshot's \`## In-Flight Teammates\` table has NO data rows while ${OPEN_N} role-bound dispatch(es) from this session have no SubagentStop record:
${OPEN_DETAIL}

Per steps/handoff.md step 1, WRITE a row for each into the In-Flight Teammates table before ending the turn with \`scripts/ai-dlc/snapshot-update.sh --row-add '<agent> | <role> | <deliverable> | <dispatched-at> | <status>'\`, then \`--row-status <agent> stopped\` if you stopped it, or \`--row-status <agent> delivered-reachable\` if its deliverable landed. Do NOT call \`TaskStop\` to satisfy this: the missing stop record is not evidence the teammate is running. A teammate that FINISHED cleanly can leave no record at all -- the case this arm was built on returned normally with no error and wrote none -- so TaskStop would neither clear the state nor tell you anything, and the successor session reads the ROW, not the tool call.

An empty table with dispatches outstanding is the one state no later step can reconstruct: it is indistinguishable from a session that dispatched nothing. Write the rows, finalize the snapshot (step 2), and end the turn again. Do not resume pipeline work." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        if [ "$RESUME_OK" != "1" ]; then
        jq -n --arg r "HANDOFF GUARD: the operator requested a handoff, but this turn ends WITHOUT a copy-pasteable resume prompt. ${H_FIX_RESUME}

\`\`\`
----
/ai-dlc resume
----
\`\`\`

The \`/ai-dlc resume\` line MUST sit BETWEEN two delimiter lines (four or more hyphens, each on its own line). A blockquote is not a delimiter, and a bare mention in prose is not copy-pasteable. Finalize the pipeline snapshot first (step 2) if you have not -- state lives in the snapshot, not the resume line." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        # Steps 1, 3 and the resume line are all recorded. What remains is step 4's touch, then
        # step 5's clear -- in that order, because step 5 is the last action before ending.
        if [ "$DRIVER_OK" != "1" ]; then
          jq -n --arg r "HANDOFF GUARD: the teammate sweep is recorded, the push has landed and the resume prompt is well-formed, but step 4's driver signal was NOT touched -- \`_bmad-output/.driver/handoff\` is absent, or is older than the snapshot this handoff finalized and so belongs to an earlier handoff. Per steps/handoff.md step 4, run \`mkdir -p _bmad-output/.driver && touch _bmad-output/.driver/handoff\` and end the turn again. The touch is unconditional: a session cannot tell from inside itself whether a driver is attached, and with none attached the marker is inert. Then step 5: \`touch _bmad-output/pipeline-paused.flag\` and \`rm -f _bmad-output/.handoff-in-progress\`. Do not resume pipeline work." '{decision:"block",reason:$r,suppressOutput:true}'
          exit 0
        fi
        jq -n --arg r "HANDOFF GUARD: steps 1 through 4 are recorded, but step 5's entry marker is still present -- \`_bmad-output/.handoff-in-progress\` exists, which tells the next compaction that this session is still INSIDE the handoff procedure. Per steps/handoff.md step 5, run \`rm -f _bmad-output/.handoff-in-progress\` (the pause flag is already set) and end the turn again. Do not resume pipeline work." '{decision:"block",reason:$r,suppressOutput:true}'
        exit 0
      fi
      # BACKOFF EXHAUSTED: ALLOW THE STOP HERE, AND NEVER FALL THROUGH TO CHECK 3. Check 3 keeps its
      # own state file and never saw this site's blocks, so a fall-through with the pause flag DOWN
      # blocked again, and the next Stop re-armed this guard at a fresh run of 1. Measured on 30
      # text-only stops at 5s and at 45s: `HHHbHHHbHHHb...`, fifteen consecutive blocks before the
      # first allow, past the harness's ninth. Terminal here, the longest run is EFF_MAX.
      {
        echo "## ${TIMESTAMP} -- BACKOFF"
        echo "- Session: ${SESSION_ID}"
        echo "- Handoff guard: $(stall_run_why)"
        echo "- Allowing stop. Investigate transcript for upstream cause."
        echo ""
      } >> "$LOG_FILE"
      rm -f "$HANDOFF_STATE" "$HANDOFF_ARMED_FILE"   # possible false positive, as before
      exit 0
      fi
    elif [ "$HANDOFF_BLOCKED" = "1" ]; then
      # A BLOCKED HANDOFF ENDS HERE, AND IT IS NOT A COMPLETION. The Stop is allowed and recorded; the entry marker,
      # the arming record and keys 2 and 3 are left alone, because the successor finishes steps 4 and 5.
      rm -f "$HANDOFF_STATE"
      {
        echo "## ${TIMESTAMP} -- HANDOFF_GUARD_ALLOWED_BLOCKED"
        echo "- Session: ${SESSION_ID}"
        echo "- HEAD: ${AI_DLC_PREPUSH_HEAD:-unknown}"
        echo "- Pre-push refusal record: ${HANDOFF_BLOCKED_LINE}"
        echo "- Steps 4 and 5 left for the next session"
        echo ""
      } >> "$LOG_FILE"
      exit 0
    else
      rm -f "$HANDOFF_STATE"   # every arm satisfied: the handoff is complete
      # The resume block this branch just read is the operator-action line for the pause-turn arm.
      [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] && [ "${RESUME_OK:-}" = "1" ] && HANDOFF_RESUME_READ=1
      # THE ARMING RECORD IS CLEARED ONLY WHEN THE RESUME ARM WAS ACTUALLY READ. With no transcript
      # RESUME_OK is forced to 1 because the block is UNKNOWN, not present; removing the sticky
      # record on that Stop let the next Stop -- transcript present, no resume block -- arrive
      # unarmed and pass. Measured by driving this hook: no-transcript Stop then transcript Stop
      # without the block was ALLOW with the unconditional removal and BLOCK without it.
      [ "$HANDOFF_TRANSCRIPT_OK" = "1" ] && rm -f "$HANDOFF_ARMED_FILE"
      # AND THE SNAPSHOT'S HANDOFF RECORD AND THIS SESSION'S REQUEST ROWS ARE DISCHARGED HERE,
      # which is the whole in-session lifecycle of keys 2 and 3.
      # That key reads a LINE in a document whose writers only append, so nothing in this
      # distribution can remove it and it armed this guard permanently -- measured on the
      # reference consumer as five blocks across one session against a record two days old.
      # Key 1 needed no such stamp because it is a file step 5 deletes.
      #
      # THE STAMP BELONGS ON THIS BRANCH AND NOT ON THE ONE ABOVE. This is the branch where
      # every arm -- the sweep, the push, the driver signal and the entry marker -- was just
      # READ and found satisfied, so the stamp records a verified completion rather than a
      # step the lead claimed. The backoff branch allows a Stop it could NOT verify; stamping
      # there would discharge the key on exactly the handoffs that failed their own arms,
      # three rapid blocks after the operator asked for one.
      #
      # THE STAMP'S CONTENT is `completed_at: <TIMESTAMP>`, `session: <SESSION_ID>`, then every
      # snapshot line ai_dlc_handoff_records selects at this moment, verbatim. It discharges key 2
      # (a record line it holds no longer arms) and, for this session, key 3 (a request row older
      # than completed_at no longer counts). A LATER handoff re-arms key 2 by writing a NEW record
      # line, and key 3 by a new request row.
      #
      # completed_at IS $TIMESTAMP, SET AT HOOK START, NEVER A FRESH `date`: a request typed while
      # this Stop is being judged must count.
      #
      # WRITTEN TO A TEMP FILE AND MOVED OVER THE STAMP, so a reader never sees a half-written one.
      # With the predicate library unloaded there is no grammar and no stamp is written; no key was
      # read either, so there is nothing to discharge.
      #
      # NOT WITH NO TRANSCRIPT. There the resume arm read 1 = unknown, so "every arm was READ and
      # found satisfied" is false and the stamp would discharge keys 2 and 3 on an unverified
      # resume.
      if [ "$HANDOFF_TRANSCRIPT_OK" = "1" ]; then
        if declare -F ai_dlc_handoff_records >/dev/null; then
          _hc_tmp="${LOG_DIR}/.handoff-complete.tmp.$$"
          { printf 'completed_at: %s\nsession: %s\n' "$TIMESTAMP" "$SESSION_ID"
            ai_dlc_handoff_records "${LOG_DIR}/pipeline-snapshot.md" || :; } > "$_hc_tmp" 2>/dev/null \
            && mv -f "$_hc_tmp" "${LOG_DIR}/.handoff-complete" 2>/dev/null || rm -f "$_hc_tmp" 2>/dev/null
        fi
      fi
    fi
  fi
fi

# -----------------------------------------------------------------------------
# Check 0f: with NO jq, the handoff guard FAILS CLOSED (BL-700)
# -----------------------------------------------------------------------------
# Check 0 needs jq for everything: the session id, the transcript path and the handoff vocabulary
# are all read with it, so with no jq HANDOFF_VOCAB_OK is 0 and Check 0 is skipped outright. A
# requested handoff on an unpublished branch was then ALLOWED with no HANDOFF_GUARD row. This
# check blocks that Stop with one constant block, at most EFF_MAX times per session. With jq and
# no transcript, Check 0 itself is entered by the driver signal (HANDOFF_DRIVER_ENTRY) and decides
# from disk and git, so that case never reaches here.
#
# THE ARMING PREDICATE, from every writer and clearer of the signals involved:
#  - the pause flag is up. steps/handoff.md step 5 raises it and the resume path takes it down,
#    so every signal below is bounded by it;
#  - the handoff vocabulary resolved (PAUSE_ROUTING_SCHEMA), so an install that lost it skips
#    this check exactly as handoff-resume-guard assertion 0 pins for Check 0;
#  - and one of: a key of ai_dlc_handoff_pending (keys 1 and 2 need no jq: the entry marker,
#    which ai-dlc-handoff-entry.sh writes and step 5 removes, and the snapshot HANDOFF POINT
#    record not yet stamped complete); this session in .handoff-guard-armed, which Check 0
#    writes when it arms and removes on completion or backoff; or `.driver/handoff`, which the
#    lead touches at step 4 and only the session driver removes, read with the DRIVER arm's
#    own freshness rule -- a signal OLDER than the snapshot belongs to an earlier handoff.
# AND IT NEVER OVERRIDES A READ: with a working jq it never fires.
#
# THE FALSE-POSITIVE SET: a paused Stop on a no-jq box after a handoff that DID complete -- the
# driver signal stays newer than the snapshot until the next snapshot write, and a key-2 record is
# never stamped without jq. The bound below makes that a cost and not a wedge. A NEW session on
# such a box gets EFF_MAX fresh blocks; install.sh refuses to install without jq, so this is a box
# that lost jq after install.
#
# BOUNDED PER SESSION. The run counts through stall_run and the same EFF_MAX, keyed on the session
# id, recovered here with sed, so the run continues at any spacing instead of resetting on every
# 30 s gap. An input carrying no session id falls back to the 30 s time test, bounded in the end by
# the harness block cap. Past EFF_MAX the count is kept, so every later Stop of this session passes
# through; BACKOFF is written once, at the release, and the Stop FALLS THROUGH to the checks below,
# so Check 1 still logs and allows it. A live wait-beat lease defers it, as it defers Check 0.
#
# THE BLOCK IS A CONSTANT. Every other block in this hook is built with jq -n; none can be here,
# so the reason is one literal printed whole, with nothing escaped at run time.
#
# A jq THAT CANNOT RUN IS NO jq. A PATH entry named jq that exits non-zero (handoff-resume-guard
# case F seeds one) leaves every jq read above empty exactly as an absent one does, so it is probed
# here, once, and only on a paused Stop Check 0 did not decide.
FC_ARM=""
if [ "$HANDOFF_DECIDED" != "1" ] && [ -f "$PAUSE_FLAG" ] && [ -n "$PAUSE_ROUTING_SCHEMA" ] \
   && { ! command -v jq >/dev/null 2>&1 || ! jq -n true >/dev/null 2>&1; }; then
  if [ -z "$SESSION_ID" ]; then
    SESSION_ID="$(sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([^"\\]*\)".*/\1/p' <<<"$INPUT" | head -n 1)"
  fi
  if [ "$HANDOFF_ON_DISK" = "1" ]; then
    FC_ARM="pending handoff key ${AI_DLC_HANDOFF_KEY:-unknown}"
  elif [ -n "$SESSION_ID" ] && [ -f "${LOG_DIR}/.handoff-guard-armed" ] \
       && [ "$(head -n 1 "${LOG_DIR}/.handoff-guard-armed" 2>/dev/null)" = "$SESSION_ID" ]; then
    FC_ARM="armed by an earlier Stop of this session"
  elif [ -f "${LOG_DIR}/.driver/handoff" ] \
       && ! { [ -f "$SNAPSHOT_FILE" ] && [ "$SNAPSHOT_FILE" -nt "${LOG_DIR}/.driver/handoff" ]; }; then
    FC_ARM="step 4 driver signal newer than the snapshot"
  fi
fi
if [ -n "$FC_ARM" ]; then
  if beat_lease_live; then
    {
      echo "## ${TIMESTAMP} -- HANDOFF_GUARD_DEFERRED_BY_LIVE_BEAT"
      echo "- Session: ${SESSION_ID}"
      echo "- Wait-beat lease live until epoch ${BEAT_DEADLINE} (now ${NOW}); fail-closed guard deferred, not cleared"
      echo "- Unreadable: jq is not on PATH; ${FC_ARM}"
      echo ""
    } >> "$LOG_FILE"
  else
    stall_run "$HANDOFF_STATE"
    stall_run_write "$HANDOFF_STATE"
    if [ "$RUN_CNT" -le "$EFF_MAX" ]; then
      {
        echo "## ${TIMESTAMP} -- HANDOFF_GUARD_FAIL_CLOSED (${RUN_CNT}/${EFF_MAX})"
        echo "- Session: ${SESSION_ID}"
        echo "- A handoff is pending (${FC_ARM}) and the guard can read nothing: jq is not on PATH"
        echo "- Tool call since previous block: ${RUN_TOOL}"
        echo ""
      } >> "$LOG_FILE"
      printf '%s\n' '{"decision":"block","reason":"HANDOFF GUARD (fail-closed): a handoff is pending on disk, but jq is not on PATH, so this guard cannot read the transcript and cannot check any step of the handoff. Complete steps 3 to 5 of steps/handoff.md now: finalize the snapshot and run git push -u origin HEAD in the foreground (step 3), emit the delimited /ai-dlc resume block and run mkdir -p _bmad-output/.driver and touch _bmad-output/.driver/handoff (step 4), then touch _bmad-output/pipeline-paused.flag and rm -f _bmad-output/.handoff-in-progress (step 5), and end the turn again. If all of that is already done, end the turn again: this guard releases after a bounded number of blocks. Install jq so the guard can verify the handoff. Do not resume pipeline work.","suppressOutput":true}'
      exit 0
    fi
    if [ "$RUN_CNT" -eq $((EFF_MAX + 1)) ]; then
      {
        echo "## ${TIMESTAMP} -- BACKOFF"
        echo "- Session: ${SESSION_ID}"
        echo "- Fail-closed handoff guard: $(stall_run_why)"
        echo "- Releasing; the guard could not read the handoff (jq is not on PATH)."
        echo ""
      } >> "$LOG_FILE"
    fi
  fi
fi

# THE SESSION-SKILL SCAN, ONE COPY (I126): is this Stop's session an /ai-dlc lead, the updater, or neither.
# Check 0b, Check 1's pause-turn arm and Check 2a ask it; memoised in STOP_SESSION_SKILL so a Stop pays the
# whole-transcript scan once. The scan drops `api-request-blob` lines and keeps every marker left; the
# `case` patterns match a suffix, so the last marker decides. An unreadable or missing transcript leaves `unknown` (see Check 2a).
# NO MARKER IS NOT YET `none`: a lead continued after a compaction in a new transcript has no marker there, only the
# harness's `invoked_skills` attachment. One attachment lists several skills and `ai-dlc` may stand anywhere in the list.
# A quoted copy has escaped quotes and an `ai-dlc-update` entry another name, so neither matches. The INVOKED line is the
# one ai-dlc-pause.sh, ai-dlc-acknowledge.sh and ai-dlc-gate-remediation-guard.sh carry (I126): a session this hook blocks must be one whose operator can pause it.
STOP_SESSION_SKILL=""
stop_session_skill_scan() {
  [ -z "$STOP_SESSION_SKILL" ] || return 0
  STOP_SESSION_SKILL="unknown"
  if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
    LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
    case "$LAST_SKILL" in
      *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') STOP_SESSION_SKILL="ai-dlc-update" ;;
      *'/ai-dlc</command-name>'|*'"skill":"ai-dlc"')               STOP_SESSION_SKILL="ai-dlc" ;;
      *)
        STOP_SESSION_SKILL="none"
        INVOKED=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -acE '"type":"invoked_skills".*\{"name":"ai-dlc","path":"') || INVOKED=0
        if [ "$INVOKED" -gt 0 ]; then STOP_SESSION_SKILL="ai-dlc"; fi ;;
    esac
  fi
}

# -----------------------------------------------------------------------------
# Check 0b: the adversarial cycle STOPPED (Rule 8)
# -----------------------------------------------------------------------------
# Minimum mechanism (Rule 26(c)).
#   Failure caught: an adversarial cycle reaches a state where another pass cannot help --
#     it DIVERGED (the repair is injecting defects into text a previous pass had already
#     cleared) or it STALLED (a blocking MAJOR count above MAJOR_EXIT_CEILING, at no more
#     than CRITICAL_EXIT_CEILING CRITICAL, not reduced across more than STALL_THRESHOLD
#     consecutive passes) --
#     and the lead runs another pass anyway. Rule 8 says stop and escalate. Check 24 reads
#     the state, but Check 24 runs at the GATE, after the cycle is over, so the one signal
#     that means STOP had no teeth at the only moment it mattered.
#   Measured: a live cycle stamped DIVERGENT_HARD_BLOCK at pass 15 and the lead ran pass 16;
#     it stamped DIVERGENT_HARD_BLOCK again at pass 17. Between them MAJORs went 1 -> 4 and
#     CRITICALs began appearing in PRIOR scope. Earlier in the SAME cycle it had held
#     0 CRITICAL / 1 MAJOR across passes 11-14 -- a stall, four passes long, and nothing
#     spoke. THAT RESIDUE IS NO LONGER A STALL. The exit criteria are now 0 CRITICAL and at
#     most 3 blocking MAJOR (CRITICAL_EXIT_CEILING / MAJOR_EXIT_CEILING in
#     validate-adversarial-convergence.sh), so the plateau above is a MET exit condition and
#     arm E does not count it. The episode is kept because it is why this check exists; read
#     it as history, not as the live predicate.
#   False-positive cost: one operator adjudication on a cycle that was going to need one.
#   Removal condition: retire when two consecutive sprints record zero STOP states.
#
# THIS HOOK IS NOT THE ENFORCER, AND v0.57.0's MISTAKE WAS THINKING IT WAS.
# `Stop` fires only when the lead YIELDS -- and Rule 3, plus this very hook's Check 2, exist
# to make the lead never yield. A lead that dispatches pass N+1 in the same turn as pass N's
# join never triggers a Stop event, so this check never runs. It fired on the reference
# consumer by LUCK: the lead happened to present its results and stop. An enforcer that
# depends on the failure pausing to let itself be caught is not an enforcer.
# The teeth are in `ai-dlc-acknowledge.sh` (PreToolUse), which can deny the dispatch itself.
# This check's job is narrower and still worth doing: SURFACE the escalation to the operator
# -- raise the pause flag, block the stop once, and write the flow-log entry -- so a human
# learns about it in the same turn it happens.
#
# NO ADJUDICATION HERE (Rule 26, and v0.54.3's "one predicate, two implementations, and the
# tool wins"). This hook used to scrape `verdict:` out of the newest file with awk, and it
# picked that file with `ls -t` -- by MTIME, not by pass number, which is `order_key()`'s
# original bug reintroduced in a different file nine releases later. It now asks the
# validator, which owns ordering, and reads an exit code.
#   mtime picks the SERIES  -- "which cycle is live" is a RECENCY question. Correct.
#   the VALIDATOR picks the PASS -- "which pass is last" is an ORDERING question. Not mtime.
ADVERSARIAL_STOP="${LOG_DIR}/.adversarial-stop"
ART_DIR="${LOG_DIR}/planning-artifacts"
CONVERGENCE_VALIDATOR="${PROJECT_DIR}/scripts/ai-dlc/validate-adversarial-convergence.sh"

CYCLE_STATE=""; CYCLE_RC=0; CYCLE_PASS=""
# --- LIVE-SERIES DERIVATION -- ONE definition; I81 asserts both hooks carry it verbatim ---
# TWO HALVES. The first is the SCOPE, and it is what this hook could not have before
# `artifact-path-grammar.md`: the sprint is DECLARED (`sprint-status.sh sprint-id`, the one
# home for that answer) and the glob runs inside that sprint's own directory, so "which cycle
# is live" is asked of one sprint's candidate set. It used to be asked of every series the
# project had ever written -- measured on the reference consumer at 135 files spanning 56
# series (s288..s301) in one never-pruned directory, where any touch on a long-converged
# series redirected the guard. The reason it stood for so long is that there was no
# naming-safe filter to add: series took the sprint as a filename SUFFIX
# (`architecture-adversarial-s288-`) as often as a prefix, so an `s<N>-` filter would have
# silently EXCLUDED real series -- a worse failure than the one it fixed. The directory slot
# is what makes the scope expressible.
#
# NO CROSS-SPRINT FALLBACK, deliberately. When the sprint does not resolve, the glob is
# pointed at a name that cannot exist and the caller logs the state as unadjudicable. A
# fallback to the unscoped glob would restore the exact defect this replaces, and would do it
# precisely when the pipeline's declared state is already broken.
#
# AND THE SCOPE CARRIES ITS OWN CONTROL, because `sprint-id` NEVER FAILS. With no envelope
# on disk it returns 1 -- route.md Step 6 rule 2, greenfield, and correct there. So an
# unreadable envelope does not produce an empty SPRINT_N; it produces a CONFIDENT WRONG ONE,
# and the guard would then scope to `s1/`, find nothing, adjudicate nothing and allow the
# dispatch in silence. That is the defect class this release removes, arriving through the
# repair. `SERIES_UNSCOPED` is the same control Check 6 uses: a sprint directory that does
# not exist is only suspicious when OTHER sprint directories do. A project before its first
# adversarial pass has none, and stays quiet.
#
# The second half is the FILTER. `sed -n 's/.../p'` PRINTS ONLY WHERE THE SUBSTITUTION
# SUCCEEDED. The previous form picked the newest glob match FIRST and stripped it SECOND, so a
# filename the strip could not match produced a SERIES that was the entire filename. `--series
# <whole-filename>` then resolved exactly ONE file, and a one-pass series can never be STALLED
# or DIVERGENT -- so the stall guard adjudicated nothing, reported a clean state, and allowed
# the dispatch. Measured on the reference consumer: 6 of 135 files matching this glob defeat
# the strip (`s289-adversarial-pass1-discovery.md`, `prd-adversarial-sprint-150.md` and four
# siblings), each one a live opportunity for that silent pass. Filtering INSIDE the pick makes
# the state unrepresentable -- a non-conforming name is never a candidate and the newest
# CONFORMING series wins -- rather than detecting it afterwards, which is a second thing to
# keep in sync. The last stage prints the newest name and quits; closing the pipe early is safe here: no
# hook sets `pipefail`. IT SKIPS A NAME CARRYING `-resolution-` OR `-repair-` AFTER `adversarial`: that is a
# record beside the passes, not a series, and its prefix resolves no pass. An ARTIFACT name may carry either
# word, before `adversarial`, and stays a candidate. `[^/]*$` keeps the test on the file NAME, so a project
# directory carrying either word does not empty the pick.
# >>> I81 LIVE-SERIES BLOCK >>>
SPRINT_N="$("${PROJECT_DIR}/scripts/ai-dlc/sprint-status.sh" sprint-id --root "${PROJECT_DIR}" 2>/dev/null | head -1)"
case "$SPRINT_N" in ''|*[!0-9]*) SPRINT_N="" ;; esac
SPRINT_DIR="${ART_DIR}/s${SPRINT_N:-.no-sprint-resolved}"
SERIES_UNSCOPED=0
[ -d "$SPRINT_DIR" ] || for _d in "${ART_DIR}"/s[0-9]*/; do [ -d "$_d" ] && SERIES_UNSCOPED=1; done
SPRINT_PENDING=0
_later=0
if [ "$SERIES_UNSCOPED" -eq 1 ] && [ -n "$SPRINT_N" ]; then
for _d in "${ART_DIR}"/s[0-9]*/; do _k="${_d%/}"; _k="${_k##*/s}"; case "$_k" in ''|*[!0-9]*) continue ;; esac; [ "$((10#$_k))" -gt "$((10#$SPRINT_N))" ] && _later=1; done
[ "$((10#$SPRINT_N))" -gt 1 ] && [ -d "${ART_DIR}/s$((10#$SPRINT_N - 1))" ] && [ "$_later" -eq 0 ] && SPRINT_PENDING=1
fi
SERIES="$(ls -t "${SPRINT_DIR}"/*adversarial*p*.md 2>/dev/null | sed -E -n 's/(pass|p)[0-9]+\.md$//p' | sed -E -n '/adversarial[^/]*-(resolution|repair)-[^/]*$/!{p;q;}')"
# <<< I81 LIVE-SERIES BLOCK <<<
# PENDING vs MIS-DECLARED (BL-571). The scope directory is absent in two states, and only one of
# them is a wrong declaration. SPRINT_PENDING (in the I81 block, so both hooks decide it alike) is
# 1 when the sprint before the resolved one has its s<N-1>/ and no s<K>/ with K > N exists: the
# sprint is new and has written no artifact yet, which is every sprint's first hours. Nothing can
# be adjudicated then because no pass exists to adjudicate. Measured on the reference consumer:
# 67 entries across one window, each resolving the next sprint correctly and each telling the lead
# to "fix" it; 0 adversary dispatches ran in that window, and every prior-sprint series stood at
# EXIT_CONDITION_MET. Anything else -- a skipped number, a sprint behind one that already wrote, no
# resolution at all -- stays the loud form. Same event name in both. No retro step reads these rows; the one
# program that does is the dedupe in the two hooks, which compares a validator row with the last row of this name.
if [ -z "$SPRINT_N" ] || [ "$SERIES_UNSCOPED" -eq 1 ]; then
  # LOUD, not silent: a reader that finds nothing and says nothing reads as a guard that is armed. LOUD FOR THE
  # PIPELINE ONLY: an /ai-dlc-update session or a plain one has no pass to run past, so its Stop writes no row, and
  # the state is recorded when a pipeline session stops. `unknown` writes it, as it asks for the cycle state below.
  stop_session_skill_scan
  case "$STOP_SESSION_SKILL" in none|ai-dlc-update) SCOPE_ROW=0 ;; *) SCOPE_ROW=1 ;; esac
  if [ "$SCOPE_ROW" -eq 0 ]; then :
  elif [ "$SPRINT_PENDING" -eq 1 ]; then
  {
    echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
    echo "- Session: ${SESSION_ID}"
    echo "- Sprint ${SPRINT_N} has no artifact directory yet: ${SPRINT_DIR} is not yet created,"
    echo "  and the previous sprint's s$((10#$SPRINT_N - 1))/ exists with no later sprint directory."
    echo "  The declared sprint is consistent; this is the state before its first artifact."
    echo "  The Rule 8 divergence/stall hard block is unarmed until that directory exists --"
    echo "  there is no adversarial pass in this sprint to adjudicate. No action is owed."
    echo ""
  } >> "$LOG_FILE"
  else
  {
    echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
    echo "- Session: ${SESSION_ID}"
    echo "- The live adversarial series could not be scoped to a sprint directory."
    echo "  sprint-id resolved: '${SPRINT_N:-<none>}'"
    echo "  scope directory:    ${SPRINT_DIR} (absent, while other s<N>/ directories exist)"
    echo "  The Rule 8 divergence/stall hard block is NOT armed for this turn."
    echo "  sprint-id resolves to 1 with no envelope on disk (greenfield, route.md Step 6"
    echo "  rule 2), and REFUSES (empty here) when a canonical exists with no \`sprint:\`"
    echo "  key -- the current-state record is gone; run it for the message naming the file."
    echo "  Fix the declared sprint; there is deliberately no fallback to"
    echo "  an unscoped glob, which is the mtime-across-every-sprint defect this replaced."
    echo ""
  } >> "$LOG_FILE"
  fi
fi
# ONLY THE PIPELINE'S OWN STOP ASKS FOR THE CYCLE STATE. An /ai-dlc-update session or a plain one (the classes
# Check 2a lets stop) is not the session that adjudicates the series, and the pause the block raises is
# project-wide. `unknown` still asks: a lead whose transcript cannot be read is still a lead.
# The scan is called only where its answer is used, for a scope row above or a live series here, so a Stop with
# neither reads no transcript in this check. It is never called inside `$( )`, which would lose the memo Check 1 and
# Check 2a read. It stays outside the I81 block, which both hooks carry verbatim.
# A SKIP IS NOT A CLEARED STATE. It leaves CYCLE_RC at 0 with nothing asked, so the marker removal below reads
# CYCLE_SKIPPED too: a marker removed here would raise an already adjudicated stop again at the pipeline's next Stop.
CYCLE_SKIPPED=0
if [ -n "$SERIES" ]; then
  stop_session_skill_scan
  case "$STOP_SESSION_SKILL" in none|ai-dlc-update) CYCLE_SKIPPED=1 ;; esac
fi
if [ -n "$SERIES" ] && [ "$CYCLE_SKIPPED" -eq 0 ]; then
  if [ ! -f "$CONVERGENCE_VALIDATOR" ]; then
    # A partial install must not SILENTLY disable the hard block. That is the
    # `core/git-hooks/`-at-a-dead-path failure -- an enforcer at a path nothing reads, and
    # nothing saying so for two minor releases. Leave a trace in the log.
    {
      echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
      echo "- Session: ${SESSION_ID}"
      echo "- scripts/ai-dlc/validate-adversarial-convergence.sh is MISSING; the Rule 8 stop state"
      echo "  cannot be adjudicated and the divergence/stall hard block is NOT armed."
      echo ""
    } >> "$LOG_FILE"
  else
    # Pass the transcript so RESOLVED requires a VERIFIED operator citation (arm F6): the stop
    # state must not self-heal on a resolution the operator never authorized. Fails open when
    # no transcript is readable (acknowledge.sh, PreToolUse, is where the dispatch is denied).
    CYCLE_ARGS=(--series "$SERIES" --cycle-state)
    [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ] && CYCLE_ARGS+=(--transcript "$TRANSCRIPT")
    # AND THE DIRECTORY IT LIVES IN. `transcript_path` is always THIS session -- the one
    # asking permission -- never the session in which the operator spoke. A resolution
    # record outlives its session; its citation must too, or every record goes
    # unverifiable across a handoff or /clear and the stall re-deadlocks.
    [ -n "$TRANSCRIPT" ] && [ -d "$(dirname "$TRANSCRIPT")" ] && \
      CYCLE_ARGS+=(--transcript-dir "$(dirname "$TRANSCRIPT")")
    # stderr is read with stdout: the state line is the LAST line the validator prints, and when it gives
    # no state (any code but 0 and 3) its FAIL lines are what the log entry below names.
    OUT="$( ( bash "$CONVERGENCE_VALIDATOR" "${CYCLE_ARGS[@]}" 2>&1 ) )"
    CYCLE_RC=$?
    if [ "$CYCLE_RC" -eq 0 ] || [ "$CYCLE_RC" -eq 3 ]; then
      _nl=$'\n'; OUT="${OUT##*"$_nl"}"
    else
      CYCLE_WHY=""; CYCLE_LINE1=""
      while IFS= read -r _l; do
        case "$_l" in "FAIL ("*) CYCLE_WHY="$_l"; break ;; esac
        [ -n "$CYCLE_LINE1" ] || CYCLE_LINE1="$_l"
      done <<< "$OUT"
      CYCLE_WHY="${CYCLE_WHY:-${CYCLE_LINE1:-no file in the series was a pass}}"
      OUT=""
      # Skipped when the last entry of its kind, from either hook, carries the same line.
      UNADJ_ID="- Series: ${SERIES} | validator rc: ${CYCLE_RC} | ${CYCLE_WHY}"
      if ! ( U="$UNADJ_ID" LC_ALL=C awk '/^## / { on = ($0 ~ / -- ADVERSARIAL_STATE_UNADJUDICABLE$/); if (on) hit = 0; next }
          on && $0 == ENVIRON["U"] { hit = 1 } END { exit !hit }' "$LOG_FILE" 2>/dev/null ); then
        mkdir -p "$LOG_DIR"
        {
          echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
          echo "- Session: ${SESSION_ID}"
          echo "$UNADJ_ID"
          echo "- The convergence validator could not adjudicate this series, so the Rule 8 DENY is NOT armed for it."
          echo ""
        } >> "$LOG_FILE"
      fi
    fi
    CYCLE_STATE="$(printf '%s' "$OUT" | cut -f1)"
    CYCLE_PASS="$(printf '%s' "$OUT" | cut -f2)"
  fi
fi

# Self-healing GC. `.divergence-raised` was written and never removed by anything -- it
# survived the cycle, the sprint, and the retro rotation. State that only ever accumulates
# is a stale-flag bug waiting for its turn. Any turn the cycle is NOT stopped, the record
# of the stop goes away.
if [ "$CYCLE_RC" -eq 0 ] && [ "$CYCLE_SKIPPED" -eq 0 ] && [ -f "$ADVERSARIAL_STOP" ]; then
  rm -f "$ADVERSARIAL_STOP"
fi

# Idempotent by (state, pass). The operator clearing the flag IS the adjudication, and this
# must not fight it -- but a NEW stop, on a NEW pass, is a new escalation and raises again.
if [ "$CYCLE_RC" -eq 3 ] && [ "$(cat "$ADVERSARIAL_STOP" 2>/dev/null)" != "${CYCLE_STATE}	${CYCLE_PASS}" ]; then
  printf '%s\t%s\n' "$CYCLE_STATE" "$CYCLE_PASS" > "$ADVERSARIAL_STOP"
  # UNFILLED raises NO pause: the pause waits on the operator, and a record's unfilled after-state is the
  # lead's to complete. It is told once per (state, pass) like every other stop.
  if [ "$CYCLE_STATE" = UNFILLED ]; then
    {
      echo "## ${TIMESTAMP} -- ADVERSARIAL_STOP"
      echo "- Session: ${SESSION_ID}"
      echo "- ${CYCLE_STATE} at $(basename "$CYCLE_PASS"); the resolution record's after-state is not filled; no pause raised (Rule 8)"
      echo ""
    } >> "$LOG_FILE"
    jq -n --arg r "RULE 8 -- A RESOLUTION RECORD IS NOT FILLED IN (UNFILLED).

${OUT##*	}

The record's after-state is the only thing wrong with it. NO OPERATOR
DECISION IS OWED: the pipeline is not paused for it, do not escalate it, and do not write a second
record. The PreToolUse hook denies every dispatch until the fix above is made. Make it, confirm that
\`scripts/ai-dlc/validate-adversarial-convergence.sh --series ${SERIES} --cycle-state\` no longer
answers UNFILLED, and continue." \
      '{decision:"block",reason:$r,suppressOutput:true}'
    exit 0
  fi
  printf '%s: %s\n' "$CYCLE_STATE" "$(basename "$CYCLE_PASS")" > "$PAUSE_FLAG"
  {
    echo "## ${TIMESTAMP} -- ADVERSARIAL_STOP"
    echo "- Session: ${SESSION_ID}"
    echo "- ${CYCLE_STATE} at $(basename "$CYCLE_PASS"); pipeline paused (Rule 8)"
    echo ""
  } >> "$LOG_FILE"

  # One branch per exit-3 state. The `else` used to assume STALLED, so any new state
  # described itself as a plateau and handed the lead the wrong remedy confidently.
  case "$CYCLE_STATE" in
    DIVERGENT)
      WHAT="\`$(basename "$CYCLE_PASS")\` stamps \`verdict: DIVERGENT_HARD_BLOCK\`: it found CRITICALs in scope a previous pass had ALREADY cleared. Those are defects the REPAIR injected, and the next pass only finds the next wave." ;;
    REOPENED)
      WHAT="This series had ALREADY stamped \`EXIT_CONDITION_MET\`, and \`$(basename "$CYCLE_PASS")\` ran after it reporting CRITICAL/MAJOR work. A non-zero residue after MET is proof the artifact moved after it was signed off -- a RE-OPEN, costing a fresh sub-cycle nobody scheduled. Declare it with \`resolution: REOPEN_AFTER_MET\` naming what moved, or defer the improvement to the next step's artifact." ;;
    STALLED)
      WHAT="The cycle has held a blocking MAJOR count above \`MAJOR_EXIT_CEILING\`, at no more than \`CRITICAL_EXIT_CEILING\` CRITICAL, without reducing it across more than \`STALL_THRESHOLD\` consecutive passes. It is neither converging nor diverging -- it is STALLED. Each repair rewrites the prose around a claim nobody verified, and the next pass falsifies the rewrite with one more counterexample. Passes are buying counterexamples, not convergence." ;;
    CEILING)
      WHAT="This series has taken the sanctioned resolution exit more times than \`RESOLUTION_CEILING\` allows without converging, and its newest record (through \`$(basename "$CYCLE_PASS")\`) declares an UNANCHORED kind -- \`CHANGE_APPROACH\` or \`RESTART_CYCLE\`, which no byte-level predicate can check. The cycle is being RELEASED too cheaply. Another record of either unanchored kind does NOT lift this: re-adjudicate to \`CUT_SCOPE\` (the artifact shrinks, or scope_delta quotes a removed span of reviewed bytes this checkout still holds) or \`REVERT_REPAIR\` (\`artifact_sha_after\` must match bytes an earlier pass notarized)." ;;
    CAPPED)
      WHAT="The series is CAPPED at p3: \`$(basename "$CYCLE_PASS")\` is pass 3 or later and does not stamp \`EXIT_CONDITION_MET\` (or a later pass ran past such a pass without a valid record). A series is bounded at p3, and another repair-and-review pass is not the remedy. Adjudicate on a timed DECISION PENDING block (step 2 below), write \`s<N>/<artifact>-resolution-p<M>.md\` resolving the capped pass (\`CUT_SCOPE\`, \`REVERT_REPAIR\`, or \`CHANGE_APPROACH\` for a ruled repair-once-more, which \`RESOLUTION_CEILING\` counts), and have the next pass declare it in \`resolves_divergence:\`." ;;
    *)
      WHAT="The convergence validator reported stop state \`${CYCLE_STATE}\` at \`$(basename "$CYCLE_PASS")\`, and this hook carries no description of that state. Do not guess its remedy from the list below: run \`scripts/ai-dlc/validate-adversarial-convergence.sh\` on this series and read the arm it names." ;;
  esac

  # THE SENTENCE THAT USED TO STAND HERE READ: "Do NOT dispatch another adversarial pass,
  # and do NOT clear the pause flag to get past this."
  #
  # It was false, and it was the deadlock. The flag CANNOT be made un-clearable -- Bash is
  # the deliberate escape hatch (see ai-dlc-acknowledge.sh: "Allowing Bash is what makes
  # deadlock impossible") -- so this prose was trying to enforce something the mechanism
  # deliberately cannot, while arm D of Check 24 was simultaneously REQUIRING the terminal
  # clean pass that this text FORBADE. The lead, correctly reading both, concluded that no
  # legal move existed and parked the pipeline on an escalation.
  #
  # The exit is real. It is a RESOLUTION, and it is now a file the validator reads.
  jq -n --arg r "RULE 8 -- THE ADVERSARIAL CYCLE HAS STOPPED (${CYCLE_STATE}). ${WHAT}

ANOTHER PASS IS NOT THE REMEDY, and the pipeline is PAUSED until this stop is adjudicated.

THE EXIT:  STOP -> ADJUDICATE -> RESOLVE -> VERIFY

1. STOP. No further pass on the artifact as it stands. (You cannot dispatch one: the
   PreToolUse hook will deny it, and it will keep denying it until step 3 is done.)
2. ADJUDICATE. Put this as a TIMED decision now: file it as DP-<sprint>-<n> with its
   \`**Proceeds at:**\` and arm its beat (rule-bodies/rule-11.md, the timed route), and end the
   turn on its DECISION PENDING block, naming \`$(basename "$CYCLE_PASS")\` above the heading. With
   no answer by the stated time, proceed on your recommendation: step 3 records it as
   \`timed_decision:\`; an answer is quoted in \`operator_authorization:\` instead. No
   AskUserQuestion: it holds you until it is answered. Present: (a) the finding and the repair that
   caused it; (b) whether that repair deleted or weakened something LOAD-BEARING -- an AC,
   a predicate, a guard, a LOCKED_REQUIREMENTS entry. A repair that makes a check
   unfalsifiable is the defect, not the fix; (c) one option line per resolution KIND you
   offer, opening with that kind, your recommended one badged
   \`(Recommended)\` on exactly one option, an option that touches a LOCKED_REQUIREMENTS entry
   included: state each option's effect on that entry, including the value it leaves in
   force, and badge the one you recommend.
3. RESOLVE. A repair edits the artifact to close findings on UNCHANGED scope -- that is
   what diverged, and doing it again is not a resolution. A resolution changes WHAT IS
   UNDER REVIEW:
     REVERT_REPAIR   put the artifact back to a state an earlier pass actually reviewed
     CUT_SCOPE       remove the contested scope; the artifact gets SMALLER, or scope_delta quotes
                     20 or more removed bytes (this checkout must still hold the reviewed
                     text: the pass's snapshot, or a commit)
     CHANGE_APPROACH a different approach entirely, on the operator's authority
     RESTART_CYCLE   abandon the series, archive it, and start over
   Write the resolution record -- planning-artifacts/<sprint>-<artifact>-resolution-p<N>.md
   -- and then clear the pause flag. Writing that record is ALLOWED while paused; it is the
   one write the pause is waiting for.
   For CHANGE_APPROACH and CUT_SCOPE, artifact_sha_after and artifact_bytes_after may read the
   literal PENDING while the repair runs. Fill both from disk BEFORE dispatching the
   verification pass; no other kind accepts PENDING.
   (FREEZE is NOT on this list. A hard block means CRITICALs rose in text that is ALREADY
   frozen, so freezing it again removes nothing and the gate can never pass over it.)
4. VERIFY. Run ONE pass on the resolved artifact, as the NEXT PASS NUMBER IN THIS SAME
   SERIES, declaring \`resolves_divergence:\`. That is the terminal clean pass Check 24
   requires. Do not start a new series -- the glob spans both and the pass numbers collide." \
    '{decision:"block",reason:$r,suppressOutput:true}'
  exit 0
fi

# -----------------------------------------------------------------------------
# THE PAUSE-QUESTION PREDICATE: evaluated at most ONCE, and only by the TWO branches that read it
# -----------------------------------------------------------------------------
# It changes no verdict. Check 1 still allows the stop; the default below still blocks it.
# What it adds is one paragraph, addressed to a different reader on each branch.
#
# Minimum mechanism (Rule 26(c)).
#   Failure caught: the lead put a real pending decision to the operator as trailing prose at
#     the end of a longer reply, and ended the turn. The operator's own account: "you haven't
#     asked any question. You just threw something in your output ... buried in the transcript
#     and not readily apparent." The decision was never taken and had to be re-asked. Rule
#     11(a) requires `AskUserQuestion` for an ambiguity question; this is the reader that
#     notices when a question went out as prose instead.
#   WHY TWO BRANCHES, AND WHY THE BLOCK BRANCH IS THE LOAD-BEARING HALF. Measured on the
#     reference consumer: the burial turn ended with the pause flag DOWN, so this hook took
#     the DEFAULT BLOCK path, and that path's REASON text tells the lead "If you genuinely
#     have no next action: create the pause flag". The lead did exactly that and re-asked in
#     prose on the next turn. An arm sited only in Check 1 could not have fired on the turn
#     that motivated it, and the block reason was steering the lead toward the FLAG where the
#     rule wanted the TOOL -- that reason text was the defect's other half. Roughly a third of
#     the fires on that corpus are flag-DOWN.
#   Why the allow path WARNS and never blocks: pause point (b) -- the Production
#     Validation Checkpoint -- legitimately ends the turn
#     carrying a prose question, and a block would wedge the pause the pipeline is built
#     around. `systemMessage` is a universal hook field shown to the user; the JSON carries NO
#     `decision` and NO `hookSpecificOutput.additionalContext`, either of which would change
#     what happens to the turn. On the block path the verdict is ALREADY block and is
#     unchanged -- only the reason text grows a paragraph.
#   BOTH MESSAGES ARE TRUE AT EVERY PAUSE POINT, and that is a constraint, not a courtesy. A
#     message reading "Rule 11(a) requires the tool, ask it again" is FALSE at (b),
#     where a prose question is the mandated form. The operator-facing line therefore POINTS
#     and does not accuse; the lead-facing paragraph names both readings and lets the lead
#     take the one it is in.
#   NOT ON THE BACKOFF PATH, and not on any handoff or cycle path. Check 3 allows the stop
#     precisely because the lead is looping, and a fresh instruction there re-arms the loop
#     the backoff exists to end.
#   FALSE-POSITIVE SET, MEASURED BEFORE THIS SHIPPED, over the reference consumer's
#     transcripts: the predicate fires on 97 of 3660 turn-ends, against a control of 138 turns
#     that do carry the tool. 84 of the 97 carry a genuine pending question. Of the 65
#     flag-up fires, 43 are real ambiguity decisions, 7 are (b)/(c) prompts, 8 are
#     session-opening greetings that fire because the flag persists on disk across sessions, 2
#     are handoff prompts and 5 are other. The only fire carrying no question at all is a `?`
#     inside a regex in a code span. THE NARROWING THAT WAS REJECTED: requiring the reply to
#     END on the `?` character loses 22 real questions to remove 1 false positive.
#   COST, measured against the same hook without this arm, on the reference consumer's largest
#     session file (28.3 MB, 9938 records), five interleaved reps each: a NON-firing Stop is
#     about 1.15x the base hook on both branches -- six or seven milliseconds, all of it the
#     tail prefilter. A FIRING Stop is about 4.5x, because that is where the full-file parse
#     runs, and it runs on 97 of 3660 turn-ends. The first cut of this arm ran 45x on EVERY
#     Stop; the two paragraphs below are the two things that cost that, and both are gone.
#   Removal condition: retire when every pause point carrying a decision is solicited with
#     `AskUserQuestion`, at which point this arm has no population left.
#
# THE TURN IS BOUNDED BY THE LAST USER RECORD CARRYING GENUINE TEXT, and that exclusion is what
# makes "no AskUserQuestion in the turn" a legible key. An AskUserQuestion ANSWER arrives as a
# `message.role=="user"` record whose content array holds a `tool_result` and no text block --
# `core/scripts/validate-steering-budget.sh` :249-262 reads the same shape for the same reason.
# Counting that record as a turn boundary would cut the turn BETWEEN the tool_use and the text
# the lead wrote after the answer came back, so a question that WAS asked with the tool would
# read as one that was not.
#
# AN `api-request-blob` RECORD IS NO PART OF A TURN. The harness writes it as a copy of an earlier message block
# with no toolUseResult, so PQ_PRE drops it before it bounds the turn: a copied user text would otherwise open one.
#
# A MESSAGE THE OPERATOR TYPED MID-TURN OPENS A TURN. Its only record of its own is a `queued_command` attachment;
# `typed` reads it on the conditions LAST_USER uses, so an AskUserQuestion before it belongs to the earlier turn.
#
# The transcript's record shape, and why assistant text is rebuilt with join("") rather than
# join(" "), are stated at :253-306 and are not restated here.
#
# A DENIED ASK IS NOT AN ASK. An AskUserQuestion tool_use is paired by id with its tool_result; one whose result is
# `is_error` (a hook deny, `ai-dlc-ask-shape.sh`) is not counted, so a denied ask followed by a prose question still warns.
# An `is_error` result whose content opens `The user doesn.t want to proceed with this tool use` (a regex; `.` is the apostrophe) is the operator's
# REJECTION (clarify): the question was put to them, so it still counts as asked.
#
# FAIL-OPEN IN EVERY DIRECTION. No transcript path, no file, unparseable JSON, or any jq
# failure leaves the verdict at 0, and both branches then behave byte-identically to what they
# did before this predicate existed. A Stop guard that cannot read a transcript must not start
# printing warnings on every pause.
#
# WHAT THE FIXTURE SEEDS -- core/fixtures/pause-question-in-prose: the firing case on BOTH
# sides of the flag; the same text with an AskUserQuestion tool_use in the turn; a `?` on a
# MIDDLE line only; a tool_use in the PREVIOUS turn only (fires); an answer-shaped tool_result
# user record sitting between the tool_use and the final text (does not fire); a non-firing
# flag-down seed whose block reason must stay byte-identical to the pre-arm hook's; and an
# absent transcript.
PQ_PRE='
def typed: .type=="attachment" and .isSidechain != true and (.attachment|type)=="object" and .attachment.type=="queued_command"
           and (.attachment.origin|type)=="object" and .attachment.origin.kind=="human" and (.attachment.prompt|type)=="string";
def txt: if typed then .attachment.prompt
         elif (.message.content|type)=="string" then (.message.content // "")
         else ((.message.content // []) | map(select(.type=="text") | (.text // "")) | join("")) end;
def blank: (test("\\S") | not);
def genuine: (typed or .message.role=="user") and ((txt|blank)|not);
def auqids: if (.message.content|type)=="array"
         then [(.message.content // [])[] | select(.type=="tool_use" and .name=="AskUserQuestion") | (.id // "")]
         else [] end;
def errids: if (.message.content|type)=="array"
         then [(.message.content // [])[] | select(.type=="tool_result" and .is_error==true and ((.content|type)=="string" and (.content|test("^The user doesn.t want to proceed with this tool use"))|not)) | (.tool_use_id // "")]
         else [] end;
map(select((.type? // "") != "api-request-blob")) as $r
| ([ range(0; ($r|length)) | select($r[.]|genuine) ] | last) as $i
| (if $i == null then $r else $r[($i+1):] end) as $turn
| ([ $turn[] | select(.message.role=="assistant") ]) as $a
| ([ $a[] | txt ] | map(select(blank|not)) | last // "") as $last
| ([ $turn[] | errids[] ]) as $denied
| ([ $a[] | auqids[] | . as $x | select($x == "" or (($denied | map(select(. == $x)) | length) == 0)) ] | length) as $n
| (($last | split("\n") | map(select(blank|not)) | last) // "") as $final_line
'
PQ_PROG="${PQ_PRE}"'| if (($final_line | index("?")) != null) and $n == 0 then "1" else "0" end
'
# DECISION PENDING JOIN (route A). A turn that ends on the block `DECISION PENDING -- DP-<s>-<n> --
# proceeding on (Recommended) unless you veto` followed ONLY by option lines is not a stalled question
# when `docs/escalations/pending.md` holds exactly one entry whose Veto window line names that token
# `open`, with `**Status:** DECIDED_AUTONOMOUSLY` and a Decision/Question line opening `source:
# recommendation`. pq_fire then returns 1 (silent); no stop-allow branch is added, Check 1, 2b, 3 and the
# default block are untouched. Every other case -- no entry, two entries, a closed window, a trailing
# question after the block, an unreadable file -- leaves pq_fire at its verdict above.
# THE TIMED HEADING (a reversible decision the lead proceeds on after 30 minutes) reads
# `DECISION PENDING -- DP-<s>-<n> -- proceeding on (Recommended) at <HH:MMZ> unless you answer`. It joins
# only when that one open entry ALSO carries a `**Proceeds at:**` line AND the wait-beat lease
# (`.beat-inflight`, beat_lease_live) holds a future epoch: a timed block with no live beat has nothing to
# wake the lead at the stated time, so it keeps its warning. The program prints `<token>` for route A and
# `<token> timed` for the timed heading. It is reachable with the pause flag UP only: with the flag down a
# live lease exits at Check 2b first.
PQ_DP_PROG="${PQ_PRE}"'| ($last | split("\n")) as $L
| ([ range(0; ($L|length)) | select($L[.] | test("^\\s*DECISION PENDING \u2014 DP-[0-9]+-[0-9]+ \u2014 proceeding on \\(Recommended\\) (unless you veto|at [0-9]{2}:[0-9]{2}Z unless you answer)\\s*$")) ] | last) as $h
| if $h == null then ""
  else (([ $L[($h+1):][] | select(blank|not) ] | map(test("^\\s*([-*\u2022]|[0-9]+[.)]|[A-Za-z][.)])\\s+\\S")) | all) as $ok
        | if $ok then ($L[$h] | capture("(?<t>DP-[0-9]+-[0-9]+)").t) + (if ($L[$h] | test("unless you answer\\s*$")) then " timed" else "" end) else "" end)
  end
'
pq_dp_open() { # $1 = token, $2 = "timed" or empty -> 0 when exactly one entry names it open under the recommendation shape
  [ -f "${PROJECT_DIR}/docs/escalations/pending.md" ] || return 1
  if [ "${2:-}" = "timed" ]; then beat_lease_live || return 1; fi
  ( awk -v t="$1" -v timed="${2:-}" '
    function flush() { if (hit) { n++; if (st && src && op && (timed == "" || pa)) ok++ } hit = 0; st = 0; src = 0; op = 0; pa = 0 }
    /^## / { flush(); next }
    { v = $0; sub(/[ \t\r]+$/, "", v) }
    index(v, "**Veto window:**") == 1 {
      i = index(v, t)
      if (i > 0 && substr(v, i + length(t), 1) !~ /[0-9]/) hit = 1
      if (v == "**Veto window:** open \342\200\224 " t) op = 1
    }
    v == "**Status:** DECIDED_AUTONOMOUSLY" { st = 1 }
    index(v, "**Decision/Question:** source: recommendation") == 1 { src = 1 }
    index(v, "**Proceeds at:** ") == 1 && length(v) > 17 { pa = 1 }
    END { flush(); exit !(n == 1 && ok == 1) }
  ' "${PROJECT_DIR}/docs/escalations/pending.md" 2>/dev/null )
}
# LAZY, AND MEMOISED. The predicate is a `jq -s` over the WHOLE transcript, and the transcript
# is the largest thing this hook can touch -- measured on the reference consumer's biggest
# session file (28.3 MB, 9938 records), one evaluation is roughly a third of the base hook's
# whole Stop-to-exit cost. Every path that exits BEFORE Check 1 or the default block must
# therefore not pay it: Check 0's handoff exits, the adversarial-cycle exit, Check 2 (no
# pipeline), Check 2b (a live wait-beat) and Check 3 (backoff) all return without a reader,
# and each of those is a common outcome.
#
# THE TWO READERS CALL THIS; NOTHING ELSE MAY. It caches in `PQ_FIRE` so the default block's
# reason and its log row cost one evaluation between them, not two.
#
# `blank` IS A SEARCH, NEVER A SUBSTITUTION, AND THAT IS THE FIRST HALF OF THE COST. `gsub`
# rewrites every record's full text before measuring the result, which is linear in the
# transcript and was 16.2s of a 16.4s run on that file; `test("\\S")` stops at the first
# non-space character, usually offset 0, for the same answer -- a text is blank when it holds
# no non-whitespace.
#
# THE SECOND HALF IS THE SLURP, AND A 200-RECORD TAIL IS A PREFILTER, NEVER THE ANSWER. `jq -s`
# over the whole file parses 28 MB to decide a question about its last few records, and that
# alone measured ~200ms with `blank` already fixed. So the tail runs first and the full parse
# runs ONLY when the tail says yes -- which, on the reference consumer, is 97 of 3660 turn-ends.
#
# THE PREFILTER IS SOUND IN ONE DIRECTION AND THAT IS THE ONE IT IS USED IN. Truncating the
# front of the file can only make the windowed turn a SUBSET of the true turn, and both end on
# the same record. While the turn's last assistant text is inside the 200 lines that text is
# identical and the AskUserQuestion count can only fall, so a window that says NO guarantees the
# full file says no. `api-request-blob` lines use up the window without supplying text; when the
# last assistant text lies outside it, the window says NO and the warning is not given. A window that
# says YES guarantees nothing, which is exactly why its yes is not taken as the verdict: a
# tool_use further back than 200 records would otherwise manufacture a warning. The answer this
# hook acts on is always the full-file one.
PQ_FIRE=""
pq_fire() { # -> 0 when the pause-question predicate holds, 1 otherwise
  if [ -z "$PQ_FIRE" ]; then
    PQ_FIRE=0
    if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ]; then
      _pq_w="$(tail -n 200 "$TRANSCRIPT" 2>/dev/null | jq -rs "$PQ_PROG" 2>/dev/null)" || _pq_w=0
      if [ "$_pq_w" = "1" ]; then
        PQ_FIRE="$(jq -rs "$PQ_PROG" "$TRANSCRIPT" 2>/dev/null)" || PQ_FIRE=0
        if [ "$PQ_FIRE" = "1" ]; then
          _pq_t="$(jq -rs "$PQ_DP_PROG" "$TRANSCRIPT" 2>/dev/null)" || _pq_t=""
          if [ -n "$_pq_t" ] && pq_dp_open ${_pq_t}; then PQ_FIRE=0; fi
        fi
      fi
      [ "$PQ_FIRE" = "1" ] || PQ_FIRE=0
    fi
  fi
  [ "$PQ_FIRE" = "1" ]
}

# -----------------------------------------------------------------------------
# THE PAUSE-TURN ARM: a pause the LEAD made must say what it needs from the operator
# -----------------------------------------------------------------------------
# A Stop on the pause-flag path is BLOCKED ONCE when the lead WROTE the pause flag in this turn
# (a Bash `touch` or `rm` of pipeline-paused.flag in one simple command, a redirect into it,
# `handoff-run.sh finish|blocked`, or a Write/Edit of the flag; a read such as `[ -f ... ]`, `ls` or
# `cat` is not a touch) and the turn ends without saying what the operator must do. The reason tells the lead to
# end on an AskUserQuestion carrying a (Recommended) option, or on a final line opening
# `Operator action:` naming the exact action.
#
# EXEMPT, each read from the transcript this hook already holds:
#   (a) the final line names `/ai-dlc resume`, opens `Operator action:`, or closes a block (`----`
#       or a code fence); or a handoff whose resume block Check 0 read (HANDOFF_RESUME_READ);
#   (b) a `?` anywhere in the reply's last paragraph;
#   (c) a live wait-beat lease; a background Agent/Task (or bounded Bash, or queued notification) that
#       agent_bg_read -- Check 2c's one reader, with its AGENT_BG_CEIL age bound -- reads OPEN; or a
#       run_in_background Bash or Monitor launched in the write-scan window (below) whose
#       task-notification, matched by tool-use id, has not arrived (an earlier turn's job exempts nothing);
#   (d) a `DECISION PENDING -- DP-` block in the last paragraph;
#   an executed AskUserQuestion in the turn ($n, PQ_PRE: a denied ask is not an ask);
#   `stop_hook_active` true (the once-guard: the forced turn is never blocked again);
#   a session Check 2a's scan does not read as `/ai-dlc` (stop_session_skill_scan, I126).
# FAIL-OPEN: no jq, an unparseable payload, a missing or unreadable transcript, or a jq error in the
# full parse each ALLOWS; only a literal `1` from the full parse blocks.
#
# THE TURN IS PQ_PRE's for the final text, `?`, DP block and ask: bounded by the last user record
# carrying genuine text, a message typed mid-turn included. THE FLAG-WRITE SCAN AND THE BACKGROUND-JOB SET read a wider window, from the
# last genuine user record that is an operator prompt, a typed command or a task-notification: a record
# the harness-origin declaration (schemas/harness-origin.json, harness_origin_path) marks as
# harness-raised otherwise -- Stop-hook feedback, a teammate or agent message -- does not open a new
# turn there, so a lead that wrote the flag and was then re-stopped by hook feedback is still read as
# having written it, and a hook-feedback re-stop does not reopen the job set. Leading
# `<system-reminder>` blocks are stripped before the prefix test, as the declaration says; a record
# that is nothing but such blocks (hook-injected context) is no boundary either. With no readable
# declaration every genuine record carrying text outside those blocks is a boundary.
#
# COST AND SOUNDNESS. The verdict is the full-file one. A 200-record tail runs first and answers
# only EXEMPT: (a), (b) and (d) read the last assistant text, identical in the tail and the file when
# the tail holds it (a tail with none exempts nothing on them); an
# ask inside the tail is inside the file too, and a dispatch inside the tail has any notification
# after it, so the tail reads its notification ids from its own records. Lead-touch is NOT read on
# the tail (a tail can miss it), so a tail that finds no exemption goes on to the scan, agent_bg_read
# and the full-file parse, whose notification ids come from one grep of the file.
H13_PROG="${PQ_PRE}"'
| ($last | sub("\\s+$"; "") | [splits("\n[ \t]*\n")] | last // "") as $lastp
| ([ ($ho[0].prefixes? // [])[] | select(type == "string" and ((ltrimstr("<") | IN("task-notification", "command-")) | not)) ]) as $skip
| ([ range(0; ($r|length)) | select(($r[.] | genuine)
     and (($r[.] | txt | sub("^(\\s*<system-reminder>[\\s\\S]*?</system-reminder>)+\\s*"; "")) as $t
          | ($t | test("\\S")) and (([ $skip[] | . as $p | $t | startswith($p) ] | any) | not))) ] | last) as $wi
| (if $wi == null then $r else $r[($wi+1):] end) as $wturn
| ([ $wturn[] | select(.message.role=="assistant") | (.message.content | if type=="array" then .[] else empty end)
     | select(.type=="tool_use")
     | select( (.name=="Bash" and (((.input.command // "") | tostring) | test("(^|[^A-Za-z0-9_.-])(touch|rm)\\s[^;&|\\n]*pipeline-paused\\.flag|>>?\\s*[\"'"'"']?[^\\s;&|]*pipeline-paused\\.flag|handoff-run\\.sh[\"'"'"']?\\s+(finish|blocked)\\b")))
            or ((.name=="Write" or .name=="Edit") and (((.input.file_path // "") | tostring) | test("pipeline-paused\\.flag"))) ) ] | length) as $touch
| ([ $wturn[] | select(.message.role=="assistant") | (.message.content | if type=="array" then .[] else empty end)
     | select(.type=="tool_use")
     | select((.name=="Bash" and .input.run_in_background==true) or .name=="Monitor")
     | (.id // "") ] | map(select(. != ""))) as $bg
| ([ $r[] | errids[] | {key: ., value: true} ] | from_entries) as $bgerr
| (if $scope then ($notified | split("\n"))
   else [ $r[] | tostring | select(index("<tool-use-id>") != null) | scan("<tool-use-id>([^<]+)</tool-use-id>") | .[0] ] end
   | map(select(. != "") | {key: ., value: true}) | from_entries) as $nt
| ([ $bg[] | select(($nt[.] | not) and ($bgerr[.] | not)) ] | length) as $pending
| ( ($final_line | test("/ai-dlc resume"))
    or ($final_line | test("^\\s*Operator action:"))
    or ($final_line | test("^\\s*(-{4,}|```+|~~~+)\\s*$"))
    or (($lastp | index("?")) != null)
    or ($lastp | test("DECISION PENDING \u2014 DP-"))
    or ($n > 0)
    or ($pending > 0) ) as $exempt
| if $exempt then "0" elif ($scope and $touch == 0) then "0" else "1" end
'
H13_FIRE=""
h13_fire() { # -> 0 when the pause-turn arm blocks this Stop
  if [ -z "$H13_FIRE" ]; then
    H13_FIRE=0
    [ "${HANDOFF_RESUME_READ:-0}" = "1" ] && return 1
    [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] || return 1
    command -v jq >/dev/null 2>&1 || return 1
    [ "$(printf '%s' "$INPUT" | jq -r '.stop_hook_active // false' 2>/dev/null)" = "false" ] || return 1
    beat_lease_live && return 1
    harness_origin_path
    _h13_w="$(tail -n 200 "$TRANSCRIPT" 2>/dev/null | jq -rs --slurpfile ho "${HO_DECL_PATH:-/dev/null}" --argjson scope false --arg notified "" "$H13_PROG" 2>/dev/null)" || _h13_w=0
    [ "$_h13_w" = "1" ] || return 1
    stop_session_skill_scan
    [ "$STOP_SESSION_SKILL" = "ai-dlc" ] || return 1
    if agent_bg_read && [ -n "$AGENT_BG_ID" ] && [ "${AGENT_BG_AGE:-0}" -le "$AGENT_BG_CEIL" ]; then return 1; fi
    _h13_nt="$(grep -oE '<tool-use-id>[^<]+</tool-use-id>' "$TRANSCRIPT" 2>/dev/null | sed -e 's/<[^>]*>//g')" || _h13_nt=""
    H13_FIRE="$(jq -rs --slurpfile ho "${HO_DECL_PATH:-/dev/null}" --argjson scope true --arg notified "$_h13_nt" "$H13_PROG" "$TRANSCRIPT" 2>/dev/null)" || H13_FIRE=0
    [ "$H13_FIRE" = "1" ] || H13_FIRE=0
  fi
  [ "$H13_FIRE" = "1" ]
}

# -----------------------------------------------------------------------------
# Check 0g: a timed decision whose time has passed
# -----------------------------------------------------------------------------
# An open timed entry in docs/escalations/pending.md whose `**Proceeds at:**` has passed and which carries no
# `**Proceeded:**`, `**Act check:**` or `**Not taken:**` line is work the lead owes now (rule-11.md, the timed route). The Stop is blocked once with
# each such id. The entry on disk is the whole state, so a compaction or a dead beat loses nothing.
#
# DEGRADES TO SILENCE: no pending.md, a missing or unparseable time, a session that is not the /ai-dlc lead, and
# the forced turn (`stop_hook_active`) each fall through to Check 1 unchanged. An operator's pause wins: with the
# flag up the arm speaks only when the flag holds the series-STOP text this hook wrote (`<STATE>: <pass>`) and
# the log carries no USER_PAUSE after that stop (ai-dlc-pause.sh touches the flag and leaves its content).
# LIMIT: a Stop hook runs when a turn ends. A lead already idle when its beat dies is not reached.
DP_DUE=""
dp_due_read() { # -> DP_DUE, the due ids, comma-joined
  DP_DUE=""
  [ -r "${PROJECT_DIR}/docs/escalations/pending.md" ] || return 0
  DP_DUE="$(LC_ALL=C awk -v now="${TIMESTAMP:0:16}" '
    function flush() { if (id != "" && st && src && at != "" && !done && at <= now) out = out (out == "" ? "" : ", ") id
                       id = ""; st = 0; src = 0; at = ""; done = 0 }
    /^## / { flush(); next }
    { v = $0; sub(/[ \t\r]+$/, "", v) }
    v ~ /^\*\*Veto window:\*\* open \342\200\224 DP-[0-9]+-[0-9]+$/ { id = v; sub(/^.* /, "", id) }
    v == "**Status:** DECIDED_AUTONOMOUSLY" { st = 1 }
    index(v, "**Decision/Question:** source: recommendation") == 1 { src = 1 }
    v ~ /^\*\*Proceeds at:\*\* [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9](:[0-9][0-9](\.[0-9]+)?)?Z$/ { at = substr(v, 18, 16) }
    index(v, "**Proceeded:**") == 1 || index(v, "**Act check:**") == 1 || index(v, "**Not taken:**") == 1 { done = 1 }
    END { flush(); print out }' "${PROJECT_DIR}/docs/escalations/pending.md" 2>/dev/null)" || DP_DUE=""
}
dp_due_pause_ok() { # -> 0 when no operator pause stands in the way
  [ -f "$PAUSE_FLAG" ] || return 0
  local _l=""
  IFS= read -r _l < "$PAUSE_FLAG" 2>/dev/null
  [[ "$_l" =~ ^(DIVERGENT|REOPENED|STALLED|CEILING|CAPPED):\ .+ ]] || return 1
  ( awk '/^## .* -- ADVERSARIAL_STOP$/ { s = 1; u = 0 } /^## .* -- USER_PAUSE$/ { u = 1 } END { exit !(s && !u) }' "$LOG_FILE" 2>/dev/null )
}
dp_due_read
if [ -n "$DP_DUE" ] && [ "$(printf '%s' "$INPUT" | jq -r '.stop_hook_active // false' 2>/dev/null)" = "false" ] && dp_due_pause_ok; then
  stop_session_skill_scan
  if [ "$STOP_SESSION_SKILL" = "ai-dlc" ]; then
    {
      echo "## ${TIMESTAMP} -- TIMED_DECISION_DUE"
      echo "- Session: ${SESSION_ID}"
      echo "- Due and not proceeded on: ${DP_DUE}; blocked once"
      echo ""
    } >> "$LOG_FILE"
    jq -n --arg r "AI/DLC: the proceed time of ${DP_DUE} has passed (docs/escalations/pending.md) and no \`**Proceeded:**\` line is recorded. For each one, proceed on its (Recommended) option now, unless the operator has answered THIS decision since its block: record \`**Proceeded:** <UTC ISO>\` in the entry first, then write its resolution record or dispatch the work. Where escalations.md, Timed decisions, releases it, \`timed-decision.sh proceed\` with its \`--release\` writes that line, or \`pre-act\` for an act that cannot be undone. If the operator did answer it, apply that answer and close its veto window instead (rule-bodies/rule-11.md, the timed route). This block fires once; the next Stop is allowed." \
      '{decision:"block",reason:$r,suppressOutput:true}'
    exit 0
  fi
fi

# -----------------------------------------------------------------------------
# Check 1: Pause flag (user-initiated pause)
# -----------------------------------------------------------------------------
if [ -f "$PAUSE_FLAG" ]; then
  if h13_fire; then
    {
      echo "## ${TIMESTAMP} -- PAUSE_WITHOUT_OPERATOR_ACTION"
      echo "- Session: ${SESSION_ID}"
      echo "- The lead touched the pause flag this turn and the reply names no operator action; blocked once"
      echo ""
    } >> "$LOG_FILE"
    jq -n --arg r "AI/DLC: you paused the pipeline in this turn, and the reply does not say what you need from the operator. End the turn on what you need: put a decision as a timed DECISION PENDING block (rule-bodies/rule-11.md), one option badged (Recommended) and each premise cited by path:line; or end the reply with a final line opening \`Operator action:\` that names the exact action (for a handoff, the \`/ai-dlc resume\` block). This block fires once; the next Stop is allowed." \
      '{decision:"block",reason:$r,suppressOutput:true}'
    exit 0
  fi
  {
    echo "## ${TIMESTAMP} -- ALLOWED_BY_PAUSE"
    echo "- Session: ${SESSION_ID}"
    echo "- Pause flag present; stop allowed"
    echo ""
  } >> "$LOG_FILE"
  # Reset block state -- pause-resume cycle counts as progress
  rm -f "$STATE_FILE"

  if pq_fire; then
    {
      echo "## ${TIMESTAMP} -- PAUSE_QUESTION_IN_PROSE"
      echo "- Session: ${SESSION_ID}"
      echo "- Pause allowed; the reply's final line is a question and the turn carries no AskUserQuestion"
      echo ""
    } >> "$LOG_FILE"
    jq -n --arg m "AI/DLC: the pipeline is PAUSED and the last line of the reply above is a question. If it is a decision for you, it is in that final paragraph -- it sits inside the recap and is easy to read past. A decision is put as a timed DECISION PENDING block (rule-bodies/rule-11.md), the Production Validation Checkpoint included." \
      '{systemMessage:$m}'
  fi
  exit 0
fi

# -----------------------------------------------------------------------------
# Check 2: No active pipeline
# -----------------------------------------------------------------------------
if [ ! -f "$SNAPSHOT_FILE" ]; then
  # No pipeline; no state to track
  rm -f "$STATE_FILE"
  exit 0
fi

# -----------------------------------------------------------------------------
# Check 2a: This session is not an /ai-dlc session
# -----------------------------------------------------------------------------
# The snapshot is project-wide, so every session in the project reaches the default block
# below once a pipeline exists. That was masked while ai-dlc-pause.sh raised the (equally
# project-wide) pause flag for prose typed in ANY session: a side session's own message let
# its stop through at Check 1. Since the pause hook asks the typing session's transcript
# whether it is an /ai-dlc session, a plain session or an /ai-dlc-update session gets no flag
# -- and here it would then be forced to continue three times per turn end, by a block whose
# remedy text tells it to touch the flag, which pauses the REAL lead.
#
# SAME QUESTION, SAME SCAN as the pause hook and ai-dlc-acknowledge.sh: the LAST ai-dlc marker
# in this session's own transcript. With no marker, the harness's attachment of the ai-dlc skill decides, here and in the
# pause hook; ai-dlc-acknowledge.sh reads it only for whether its cycle check runs, not for Check 2z. Neither, or `ai-dlc-update` -> not a lead, ALLOW the stop.
# The scan line is bound byte-identical across those hooks by I126 (scripts/validate-enforcement-map.sh).
#
# AN UNREADABLE OR MISSING TRANSCRIPT BLOCKS, AS BEFORE -- the opposite default from the pause
# hook, and for the same reason: each keeps the direction that cannot silently drop the
# lead's obligation. A false allow here is a stalled lead ending its turn with work
# outstanding, which is what Rule 3 and this whole hook exist to stop; a false block is the
# behaviour every session had before this check. A lead always has a transcript, so a lost
# path is an anomaly, and the anomaly gets the old answer.
#
# SITED AFTER Check 2, not before it: with no snapshot the stop is allowed anyway, and the
# scan reads the whole transcript, so a project with no pipeline must not pay for it.
# The scan is stop_session_skill_scan, defined above Check 0b, which asks the same question, as
# Check 1's pause-turn arm does; it runs once per Stop whichever of them asks first.
stop_session_skill_scan
case "$STOP_SESSION_SKILL" in
  none|ai-dlc-update)
    {
      echo "## ${TIMESTAMP} -- ALLOWED_NOT_AIDLC_SESSION"
      echo "- Session: ${SESSION_ID}"
      echo "- This session's transcript's last ai-dlc marker: ${STOP_SESSION_SKILL}; stop allowed"
      echo ""
    } >> "$LOG_FILE"
    exit 0 ;;
esac

# -----------------------------------------------------------------------------
# Check 2b: A backgrounded wait-beat is live (Rule 29 yield-during-join, v0.81.0)
# -----------------------------------------------------------------------------
# The lead is permitted to END ITS TURN while a teammate join is outstanding, on
# the one condition that a backgrounded `wait-for-deliverable.sh` beat is genuinely
# sleeping -- because THAT process will exit and re-invoke this idle session (the
# harness re-invokes a session when a background task it spawned exits). Yielding
# there is not a stall: it is the bounded wait, off the foreground, and a queued
# operator lands on the very next turn instead of after a 120s blocking beat.
#
# The signal is a marker the script writes ONLY on its genuine-sleep path. We
# allow the stop iff the marker exists AND its epoch is still in the future.
# Every other case -- missing, unreadable, non-numeric, or expired -- FALLS
# THROUGH to the block below. The fail-safe direction is the pre-0.81.0 behavior
# (force-continue), never a new silent stall.
#
# THE MARKER IS A SHORT LEASE, NOT THE BEAT'S END TIME (v0.167.0). It once held
# the beat's worst-case end epoch, written once at arming; a SIGKILLed beat skips
# its EXIT trap, so this check kept allowing the yield for the whole remaining
# quantum with nothing left alive to re-invoke the lead. The script now re-stamps
# the marker every poll with `now + 3*POLL`, so a dead beat's marker expires in
# ~30s regardless of how long the quantum is -- which is what made raising the
# quantum from 120s to 600s safe. Nothing here changed: `epoch > now` reads a
# lease exactly as it read a promise.
#
# THE LEASE TEST IS beat_lease_live, DEFINED BESIDE `NOW` AND SHARED WITH CHECK 0. Check 0 defers
# its handoff guard on the same lease, because handoff.md step 1 ends the turn on exactly this
# beat; one reader keeps the two decisions from drifting apart.
if beat_lease_live; then
    {
      echo "## ${TIMESTAMP} -- ALLOWED_BY_LIVE_BEAT"
      echo "- Session: ${SESSION_ID}"
      echo "- Backgrounded wait-beat live until epoch ${BEAT_DEADLINE} (now ${NOW}); yield allowed"
      echo ""
    } >> "$LOG_FILE"
    # THE BLOCK STATE IS DELIBERATELY NOT TOUCHED HERE, AND IT USED TO BE WIPED.
    # A removal of the state file sat on this line from v0.81.0 -- deliberately
    # NOT spelled out, because the s305 triage probe for this fix greps this
    # window for that exact command and a quotation of it reads as the defect.
    # It was reasoned as "a live beat is forward progress, so reset the
    # rapid-fire counter" -- but it took the TIMESTAMP with the counter, so the
    # next block read
    # `LAST_TS=0`, computed `DELTA = NOW - 0` (~1.79e9), took the `gap > window`
    # branch every time, and pinned the counter at 1. The backoff could then never
    # be reached by any sequence that put a beat between two blocks -- which is the
    # sequence a join-wait stall IS. Measured on the reference consumer's sprint
    # 305: `BLOCKED` 15, all 15 reading `rapid-fire 1/3`, `ALLOWED_BY_LIVE_BEAT`
    # 240, `BACKOFF` 0, against 170 wait-beat arms and 16.7 h inside join-wait
    # loops that nothing reported.
    #
    # PRESERVING `LAST_TS` WHILE STILL ZEROING THE COUNTER FIXES NOTHING, and that
    # is why the fix is a deletion rather than a rewrite. A zeroed counter makes
    # the next block `0 + 1 = 1` -- the identical value the epoch delta forced.
    # Driven both ways over four event sequences, the decision sequence came back
    # byte-identical; only the printed delta moved.
    #
    # THE CLOCK AND THE TOOL CALL ARE THE PROGRESS SIGNAL, so the counter needs no
    # separate reset. Arming a beat is a tool call, and a beat that genuinely consumed
    # time pushes `DELTA` past `RAPID_WINDOW_SECONDS` too, so `stall_run` below resets
    # the counter on its own -- it resets only when BOTH hold. A beat that
    # returned instantly -- every target already on disk, one of the four ways the
    # block reason below says you can believe you have a beat and not have one --
    # consumes no time, so the counter keeps climbing and the stall is reported.
    #
    # A YIELD BURST STILL CANNOT TRIP THE BACKOFF. Nothing on this path increments
    # the counter; only a BLOCK does, twenty lines below. The v0.81.0 comment's
    # stated fear was of a state this code cannot reach.
    exit 0
fi

# -----------------------------------------------------------------------------
# Check 2c: a background Agent of this session is still running
# -----------------------------------------------------------------------------
# A background Agent|Task launch with its acknowledgement, a SendMessage-resumed agent, or a
# self-bounded background Bash task, with no completion record: its task-notification arrives
# as a NEW TURN and re-invokes the lead, exactly as a live beat's exit does. The log line names
# the agent or task id. Keyed on the session's own transcript (see agent_bg_read), never on
# snapshot In-Flight
# rows or the `<summary>Agent "` name join. Older than AGENT_BG_CEIL falls through to the
# block below. The block state is not touched, as in Check 2b. The log token is
# `ALLOWED_BY_LIVE_AGENT`; it is not in the seeded legend, which the five hooks carry
# byte-identically (pause-hook-origin assertion 8), exactly as `ALLOWED_BY_LIVE_BEAT` is not.
if agent_bg_read && [ -n "$AGENT_BG_ID" ] && [ "${AGENT_BG_AGE:-0}" -le "$AGENT_BG_CEIL" ]; then
  {
    echo "## ${TIMESTAMP} -- ALLOWED_BY_LIVE_AGENT"
    echo "- Session: ${SESSION_ID}"
    case "$AGENT_BG_ID" in
      q:*) echo "- Queued task-notification ${AGENT_BG_ID} ${AGENT_BG_AGE}s old, not yet delivered (ceiling ${AGENT_BG_QCEIL}s); it re-invokes the lead; yield allowed" ;;
      *) echo "- Background agent ${AGENT_BG_ID} launched ${AGENT_BG_AGE}s ago has no completion record (ceiling ${AGENT_BG_CEIL}s); its notification re-invokes the lead; yield allowed" ;;
    esac
    echo ""
  } >> "$LOG_FILE"
  exit 0
fi

# -----------------------------------------------------------------------------
# Read block state and compute rapid-fire status
# -----------------------------------------------------------------------------
# Through the shared stall_run helper (defined beside Check 0, which uses it too): the run
# continues on no new tool call OR under RAPID_WINDOW_SECONDS, and resets only on both.
stall_run "$STATE_FILE"
LAST_TS="$RUN_LAST"
DELTA="$RUN_DELTA"
COUNTER="$RUN_CNT"

# -----------------------------------------------------------------------------
# Check 3: Stall run exceeds EFF_MAX (genuine stall)
# -----------------------------------------------------------------------------
if [ "$COUNTER" -gt "$EFF_MAX" ]; then
  {
    echo "## ${TIMESTAMP} -- BACKOFF"
    echo "- Session: ${SESSION_ID}"
    echo "- $(stall_run_why)"
    echo "- Allowing stop. Investigate transcript for upstream cause."
    echo ""
  } >> "$LOG_FILE"
  rm -f "$STATE_FILE"
  exit 0
fi

# -----------------------------------------------------------------------------
# Default: Block the stop. Pipeline is active and autonomous.
# -----------------------------------------------------------------------------

# Extract current step and last gate from snapshot (best-effort).
# Snapshots may format as "current_step_file: <path>" or
# "- **current_step_file:** <path>". No line-start anchor; sed strips
# markdown bullet/bold and the leading label.
#
# `head -1` IS FIRST-MATCH-WINS AND THE FIELD IS SINGLE-VALUED. Where the `## Pipeline Position`
# section carries two live bullets naming DIFFERENT step files, the value appended to the block
# reason -- "Current step: X." -- is whichever the file happened to list first, told to the lead
# as a fact about where the pipeline is. Resolving EMPTY there is the honest answer: the reason
# text simply omits the sentence, which is the same thing it does for a snapshot that carries no
# such field at all. Nothing is added to the block for this: a Stop hook's reason is read under
# pressure and a paragraph about snapshot hygiene there would compete with the instruction the
# hook exists to give.
#
# THE COUNT GRAMMAR IS BYTE-IDENTICAL IN THREE FILES -- this one, core/hooks/ai-dlc-recover.sh
# and core/scripts/validate-mandatory-rules.sh -- and I113 in scripts/validate-enforcement-map.sh
# binds the three and refuses a fourth. Copies rather than a sourced helper for I33's reason:
# install.sh splits core/hooks/ from core/scripts/ and a hook that sources a missing helper fails
# OPEN. The key alternation is NOT narrowed: a strict `current_step_file:` key un-resolves 94 of
# the reference consumer's 2218 snapshot revisions, so the count is layered over the reader this
# hook already had rather than replacing it.
AI_DLC_POS_SECTION_AWK='/^## Pipeline Position/{f=1;next} /^## /{f=0} f'
AI_DLC_POS_BULLET_RE='^[[:space:]]*-[^:]*(current_step_file|current[ _]step|current[ _]phase)[^:]*:'
AI_DLC_POS_LABEL_RE='^[^:]*(prior|superseded|retained history)'
AI_DLC_POS_BASE_SED='s/[`*,.;:)]*$//; s|^.*/||'

POSITION_BULLETS="$(awk "$AI_DLC_POS_SECTION_AWK" "$SNAPSHOT_FILE" 2>/dev/null \
  | grep -iE "$AI_DLC_POS_BULLET_RE" 2>/dev/null \
  | grep -ivE "$AI_DLC_POS_LABEL_RE" 2>/dev/null)"
POSITION_COUNT=0
if [ -n "$POSITION_BULLETS" ]; then
  POSITION_COUNT="$(printf '%s\n' "$POSITION_BULLETS" | grep -c .)" || POSITION_COUNT=0
fi

pos_value() { # pos_value <line> -> the step file that line names
  printf '%s\n' "$1" | sed -E 's/^[^:]*://; s/^[-*[:space:]]+//; s/[[:space:]]*$//' \
    | sed -E 's/^`([^`]+)`.*/\1/; s/^([^[:space:]]+)[[:space:]]+—.*/\1/' \
    | sed -E 's/^[`*]+//; s/[`*]+$//'
}
pos_base() { # pos_base <value> -> its basename, trailing markdown punctuation removed
  printf '%s\n' "$1" | awk '{print $1}' | sed "$AI_DLC_POS_BASE_SED"
}

POSITION_AMBIGUOUS=0
if [ "$POSITION_COUNT" -ge 2 ]; then
  _pos_bases=""
  _pos_distinct=0
  while IFS= read -r _pos_line; do
    [ -n "$_pos_line" ] || continue
    _pos_b="$(pos_base "$(pos_value "$_pos_line")")"
    [ -n "$_pos_b" ] || continue
    case " $_pos_bases " in
      *" $_pos_b "*) ;;
      *) _pos_bases="$_pos_bases $_pos_b"; _pos_distinct=$((_pos_distinct + 1)) ;;
    esac
  done <<EOF
$POSITION_BULLETS
EOF
  [ "$_pos_distinct" -ge 2 ] && POSITION_AMBIGUOUS="$_pos_distinct"
fi

if [ "$POSITION_AMBIGUOUS" -ge 2 ]; then
  CURRENT_STEP=""
elif [ "$POSITION_COUNT" -ge 1 ]; then
  CURRENT_STEP="$(pos_value "$(printf '%s\n' "$POSITION_BULLETS" | sed -n '1p')")"
else
  CURRENT_STEP=$(grep -iE "(current_step_file|current[ _]step|current[ _]phase)" "$SNAPSHOT_FILE" 2>/dev/null | head -1 | sed 's/^[^:]*://;s/^[-* ]*//;s/[-* ]*$//' || echo "")
fi
LAST_GATE=$(grep -iE "(last_gate_passed|last[ _]gate)" "$SNAPSHOT_FILE" 2>/dev/null | head -1 | sed 's/^[^:]*://;s/^[-* ]*//;s/[-* ]*$//' || echo "")

# THE FIDELITY CHECK SENDS THE LEAD TO step-resume-ranges.sh, as Rule 22 does; this hook does not run it. A STEP
# FILE OVER 16384 BYTES ADDS THE CHUNK CLAUSE to the whole-file read that is left when no range is printed; one at
# or under it is one whole Read. The size is measured on the installed step file, else the distribution's.
FIDELITY_CHUNK=""
if [ -n "$CURRENT_STEP" ]; then
  _fc_base="$(pos_base "$CURRENT_STEP")"
  for _fc_f in "${PROJECT_DIR}/.claude/skills/ai-dlc/steps/${_fc_base}" "${PROJECT_DIR}/core/skills/ai-dlc/steps/${_fc_base}"; do
    [ -n "$_fc_base" ] && [ -f "$_fc_f" ] || continue
    _fc_n="$(wc -c < "$_fc_f" 2>/dev/null)"; _fc_n="${_fc_n//[!0-9]/}"
    case "$_fc_n" in ''|*[!0-9]*) _fc_n=0 ;; esac
    [ "$_fc_n" -gt 16384 ] && FIDELITY_CHUNK=' (it is over 16 KB: Read it in consecutive `offset`/`limit` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit)'
    break
  done
fi

REASON="Pipeline is active. You ended your turn without a tool call. This may be legitimate (presenting results mid-phase before the next action) or a stall.

CHECK BEFORE ACTING: Did you just complete a sub-skill and need to present its output before invoking the next one? If so, this is a FALSE POSITIVE — combine the presentation with the next tool call in your next response. Do NOT skip steps to avoid this hook.

If you genuinely have no next action: create the pause flag (touch _bmad-output/pipeline-paused.flag). Handoff and a push refused by its hook are EXAMPLES, not the closed set. While a timed decision is open, re-arm its wait-beat and leave the pause flag alone. A Rule 11(a) AMBIGUITY QUESTION IS NOT ON THIS LIST at any severity: it is put as a timed DECISION PENDING block (rule-bodies/rule-11.md), and it sets no flag. An UNATTENDED SESSION is one too: no genuine operator turn has occurred at all, every user-role turn having been raised by the harness rather than typed by a human. DERIVE that, never feel it — scripts/ai-dlc/validate-steering-budget.sh already classifies harness-raised turns against the declaration in schemas/harness-origin.json, and _bmad-output/operator-requests-history.md records the genuine ones keyed by session. A quiet stretch is not evidence. Having no next action is the condition; not wanting to take one is not.

IF YOU ARE WAITING ON A TEAMMATE, this block means NO LIVE WAIT-BEAT IS ARMED. Your turn may end during a join only while _bmad-output/.beat-inflight holds a future epoch, and the ONLY thing that writes it is scripts/ai-dlc/wait-for-deliverable.sh, on its sleeping path. Four ways you can believe you have a beat and not have one: (1) a hand-rolled sleep/stat/until loop — it writes no marker, and is the Rule 29 Check A violation gate Check 25 counts; (2) a foreground call — its exit trap clears the marker before your turn ends; (3) a call that RETURNED INSTANTLY because every target was already on disk; (4) a second beat chained into the same Bash call as another. Do NOT emit filler tool calls to get past this block. Re-arm the real beat and end your turn in the SAME response: Bash(run_in_background: true) scripts/ai-dlc/wait-for-deliverable.sh <path> [<path>...] -- that is the bare beat; a teammate's markdown result file whose dispatch's spawn-ledger row carries mark rendered is re-armed with --complete --dispatch <agentId>, exactly as _gate-procedures.md, Bounded-join beat, renders it.

If you have a next action but emitted text first: pair the text with the tool call in your next response. Text + tool call = valid turn. Text alone = this hook fires.

IMPORTANT: This hook exists to prevent 'should I continue?' stalls (Rule 3). It does NOT mean 'skip the current step to produce a tool call faster.' Every numbered section in the current step file must be completed in full (Rule 4). If a section produces text output (party-mode results, failure classification, gate announcements), emit that text WITH the next section's tool call in the same response.

FIDELITY CHECK: Do NOT pattern-match on prior sprint execution. Run \`bash scripts/ai-dlc/step-resume-ranges.sh '<sub_step>' <step file path> --headings\` on the snapshot's sub_step and re-read the line ranges it prints, or the whole current step file${FIDELITY_CHUNK} when it prints none or the snapshot has no sub_step; then enumerate the remaining numbered sections and execute each one literally. The pipeline is designed for fidelity, not throughput. Rushing through deploy-validate and retro — treating them as formalities because implementation feels 'done' — is the documented failure mode. Each section exists for a reason. Execute it."

# THE PAUSE-QUESTION PARAGRAPH, PREPENDED. Second reader of the predicate computed above; the
# verdict is already block and does not move. It goes FIRST because the paragraph it has to
# outrank is the one telling the lead to create the pause flag, and on the motivating turn that
# is the instruction the lead obeyed instead of asking with the tool.
if pq_fire; then
  REASON="RULE 11(a) -- THE LAST LINE OF YOUR REPLY IS A QUESTION AND THIS TURN CARRIES NO AskUserQuestion. A question left in prose with no pause flag is not a pause: the pipeline blocks, you are told to create the flag, and a flag on its own does not make the question visible. Take whichever of the two readings you are in.

(i) A Rule 11(a) AMBIGUITY QUESTION: put it as a timed DECISION PENDING block (rule-bodies/rule-11.md) or, only where a step prescribes it, with AskUserQuestion, every option stating its effect and the value it leaves in force, the option you recommend badged \`(Recommended)\` -- an operator-owned value (a value the operator alone owns and no operator answer fixes: a config leaf, a money-path threshold, a byte-pin, an LR-/LRC- id, a D-<n> decision) included: you recommend, the operator decides; a design choice a source settles that leaves every such value in force decides no value, so it is decided and listed under the checkpoint's For Your Information, not asked -- and set NO pause flag -- either form waits by itself, so a flag there is a pause nobody clears. Every question badges one option \`(Recommended)\` and cites each premise it states as fact by path:line, or carries \`No premise: <reason>\`; \`ai-dlc-ask-shape.sh\` denies a question missing either.

(ii) The PRODUCTION VALIDATION CHECKPOINT: that is asked in prose, with the timed decision that routes the sprint: end the turn on both, keep that decision's wait-beat armed and leave the pause flag alone.

${REASON}"
fi

if [ -n "$CURRENT_STEP" ]; then
  REASON="${REASON} Current step: ${CURRENT_STEP}."
fi
if [ -n "$LAST_GATE" ]; then
  REASON="${REASON} Last gate: ${LAST_GATE}."
fi

# -----------------------------------------------------------------------------
# Write updated state and log the block
# -----------------------------------------------------------------------------
stall_run_write "$STATE_FILE"

{
  echo "## ${TIMESTAMP} -- BLOCKED (rapid-fire ${COUNTER}/${EFF_MAX})"
  echo "- Session: ${SESSION_ID}"
  if pq_fire; then
    echo "- Question in prose: yes"
  fi
  if [ -n "$CURRENT_STEP" ]; then
    echo "- Current step: ${CURRENT_STEP}"
  fi
  if [ -n "$LAST_GATE" ]; then
    echo "- Last gate: ${LAST_GATE}"
  fi
  # NEVER PRINT AN EPOCH AS A DELTA. With no previous block recorded `LAST_TS` is
  # 0 and `DELTA` is the current epoch -- a number that reads as an interval, is
  # off by fifty years, and was the visible symptom of the wiped-state defect
  # above. All 15 of sprint 305's blocks printed one (min `1787395192`) and it was
  # read as a long quiet gap rather than as a broken clock.
  if [ "$LAST_TS" -eq 0 ]; then
    echo "- Seconds since previous block: first block (no previous block recorded)"
  else
    echo "- Seconds since previous block: ${DELTA}"
  fi
  echo "- Tool call since previous block: ${RUN_TOOL}"
  echo "- Reason returned to Claude: forced continuation (Rule 3)"
  echo ""
} >> "$LOG_FILE"

jq -n \
  --arg reason "$REASON" \
  '{
    decision: "block",
    reason: $reason,
    suppressOutput: true
  }'

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
hkcont_main "$@"
