#!/usr/bin/env bash
# seed.sh — write REAL transcript files (JSONL) to disk and print the sandbox root.
#
# THE SEEDS ARE WRITTEN FROM WHAT THE HARNESS EMITS, not from what the predicate accepts.
# A seed derived from the reader's own accept-set proves the reader accepts its own grammar
# and stays green through a change to both. The three record shapes here are the ones the
# transcript actually carries: a user message whose content is a plain string, an assistant
# message whose content is an array of `text` / `tool_use` blocks, and — the one that matters
# — an AskUserQuestion ANSWER, which arrives as a `message.role=="user"` record holding a
# `tool_result` block and no text block at all.
#
# EVERY CASE SHARES ONE ASSISTANT TEXT where it can, so a difference in verdict cannot come
# from a difference in the question. `$QTEXT` is the firing text; the cases that must NOT fire
# differ from it in exactly one property each.
set -euo pipefail

ROOT="$(mktemp -d)"

u_text()   { jq -nc --arg t "$1" '{message:{role:"user",content:$t}}'; }
a_text()   { jq -nc --arg t "$1" '{message:{role:"assistant",content:[{type:"text",text:$t}]}}'; }
a_auq()    { jq -nc --arg i "$1" '{message:{role:"assistant",content:[{type:"tool_use",id:$i,name:"AskUserQuestion",input:{questions:[]}}]}}'; }
u_result() { jq -nc --arg i "$1" --arg c "$2" '{message:{role:"user",content:[{type:"tool_result",tool_use_id:$i,content:$c}]}}'; }
# The shape of a REAL PreToolUse deny result, copied from /Users/n8/.claude/projects/-Users-n8-git-graph/02774920-7a5f-42fc-bc47-c4fc97db1c6f.jsonl
# line 330 (an Agent dispatch refused by ai-dlc-dispatch-guard.sh): {"type":"tool_result","content":"PreToolUse:Agent hook error: <reason>",
# "is_error":true,"tool_use_id":...}; only the tool name differs here.
u_denied() { jq -nc --arg i "$1" --arg c "PreToolUse:AskUserQuestion hook error: $2" '{message:{role:"user",content:[{type:"tool_result",content:$c,is_error:true,tool_use_id:$i}]}}'; }
a_bash()   { jq -nc --arg i "$1" --arg c "$2" '{message:{role:"assistant",content:[{type:"tool_use",id:$i,name:"Bash",input:{command:$c}}]}}'; }

# The BURIAL shape, as it happened: a long recap whose closing line is the decision.
QTEXT="Gate 3 checks 1-9 are green. Checks 10 and 11 both show the same injection pattern,
which is the third time this sprint.

Should I continue through the remaining gate-3 checks, or pause given the pattern?"

# The same two sentences, ORDER REVERSED, so the `?` sits on a middle line and the final line
# is a statement. One property apart from QTEXT and nothing else.
MIDTEXT="Gate 3 checks 1-9 are green.

Should I continue through the remaining gate-3 checks, or pause given the pattern?

Continuing through the remaining checks now."

# QTEXT with the terminal `?` removed. A7's baseline: the arm must not fire, and the block
# reason must come back byte-identical to the pre-arm hook's.
NOQTEXT="Gate 3 checks 1-9 are green. Checks 10 and 11 both show the same injection pattern,
which is the third time this sprint.

Continuing through the remaining gate-3 checks."

ASK="gate 3 is showing an injection pattern in two checks"

# (F1/F2/A5) the firing shape: one genuine user turn, one assistant reply ending on a question.
{ u_text "$ASK"; a_text "$QTEXT"; } > "$ROOT/fire.jsonl"

# (A1) same text, but the turn CARRIES an AskUserQuestion tool_use -> must not fire.
{ u_text "$ASK"; a_auq "tu_a1"; a_text "$QTEXT"; } > "$ROOT/asked.jsonl"

# (A2) the `?` is on a MIDDLE line; the final line is a statement -> must not fire.
{ u_text "$ASK"; a_text "$MIDTEXT"; } > "$ROOT/midq.jsonl"

# (A3) an AskUserQuestion in the PREVIOUS turn only. A genuine-text user record sits between
#      it and the closing question, so the tool_use is outside the turn -> must FIRE.
{ u_text "start gate 3"
  a_auq "tu_a3"
  u_result "tu_a3" "Run all remaining checks"
  a_text "Taking that option."
  u_text "$ASK"
  a_text "$QTEXT"; } > "$ROOT/prevturn.jsonl"

# (A4) the AskUserQuestion ANSWER between the tool_use and the closing question, with NO
#      genuine-text user record between them. The answer does not start a turn, so the
#      tool_use is still IN the turn -> must not fire.
{ u_text "$ASK"
  a_auq "tu_a4"
  u_result "tu_a4" "Pause here"
  a_text "$QTEXT"; } > "$ROOT/answered.jsonl"

# (A8) a DENIED ask: the AskUserQuestion tool_use is answered by an `is_error` tool_result (a PreToolUse deny,
#      ai-dlc-ask-shape.sh), then the lead asks the same question in prose -> the denied ask never reached the operator: must FIRE.
{ u_text "$ASK"
  a_auq "tu_a8"
  u_denied "tu_a8" "AI/DLC ask shape: this AskUserQuestion call was NOT asked"
  a_text "$QTEXT"; } > "$ROOT/denied.jsonl"
# (A10) a REJECTED ask: the operator declined the tool use to clarify. The tool_result is `is_error` like a hook deny,
#       but its content is the harness's rejection text, so the question WAS put to the operator -> must stay SILENT.
#       The content is copied verbatim from a real transcript, ~/.claude/projects/-Users-n8-git-ai-dlc/
#       1dd0c9e9-9bb6-44f3-9bb4-82440a234911.jsonl line 632 (tool_use_id there toolu_015TY7y3wttTArYSDhFrMKu8).
cat > "$ROOT/rejection.txt" <<'REJEOF'
The user doesn't want to proceed with this tool use. The tool use was rejected (eg. if it was a file edit, the new_string was NOT written to the file). To tell you how to proceed, the user said:
The user wants to clarify these questions.
    This means they may have additional information, context or questions for you.
    Take their response into account and then reformulate the questions if appropriate.
    Start by asking them what they would like to clarify.

    Questions asked:
- "Item 9 (strip the rationale from the always-loaded rules) is set up as cluster F13 with backlog id BL-1042, and its brief is written. It covers CLAUDE.md and the six rule files without a paths: key, 75,420 bytes in total. As lead I don't build, and no free session holds it. Who builds F13?"
  (No answer provided)

Note: The user's next message may contain a correction or preference. Pay close attention — if they explain what went wrong or how they'd prefer you to work, consider saving that to memory for future sessions.
REJEOF
REJ_TEXT="$(cat "$ROOT/rejection.txt")"
{ u_text "$ASK"
  a_auq "tu_a10"
  jq -nc --arg i "tu_a10" --arg c "$REJ_TEXT" '{message:{role:"user",content:[{type:"tool_result",content:$c,is_error:true,tool_use_id:$i}]}}'
  a_text "$QTEXT"; } > "$ROOT/rejected.jsonl"
# (A9) a denied ask, then the ask re-issued and ANSWERED, then the closing text -> one ask went through: must not fire.
{ u_text "$ASK"
  a_auq "tu_a9a"
  u_denied "tu_a9a" "AI/DLC ask shape: this AskUserQuestion call was NOT asked"
  a_auq "tu_a9b"
  u_result "tu_a9b" "Pause here"
  a_text "$QTEXT"; } > "$ROOT/deniedthenanswered.jsonl"

# (F3) THE ORDINARY TURN. Same closing question, but the turn does real work first: a `Bash`
#      tool_use and the tool_result it returns. This is what almost every real turn looks like,
#      and it must still FIRE -- the predicate asks whether the OPERATOR was asked with
#      AskUserQuestion, not whether the lead called a tool. A predicate keyed on any `tool_use`
#      would acquit most of the population while passing every other case in this file.
{ u_text "$ASK"
  a_bash "tu_f3" "bash scripts/ai-dlc/gate-check.sh 3"
  u_result "tu_f3" "checks 10 and 11: injection pattern"
  a_text "$QTEXT"; } > "$ROOT/othertool.jsonl"

# (A7) the non-firing flag-down baseline: same reply, no terminal question mark.
{ u_text "$ASK"; a_text "$NOQTEXT"; } > "$ROOT/noq.jsonl"

# (P1-P5) DECISION PENDING block, route A. HEAD is the grammar's heading line; the option lines end
# on a `?` so the base predicate FIRES on every case here and only the DP join can silence it.
HEAD="$(printf 'DECISION PENDING \xe2\x80\x94 DP-308-1 \xe2\x80\x94 proceeding on (Recommended) unless you veto')"
BLOCK="$HEAD
1. Keep the 30-day window (Recommended)
2. Use a 7-day window instead?"
{ u_text "$ASK"; a_text "Gate 3 is green.

$BLOCK"; } > "$ROOT/dpopen.jsonl"
# (P2) same options, NO heading line: an unheaded question.
{ u_text "$ASK"; a_text "Gate 3 is green.

1. Keep the 30-day window (Recommended)
2. Use a 7-day window instead?"; } > "$ROOT/dpnohead.jsonl"
# (P5) heading + options, then a different trailing question.
{ u_text "$ASK"; a_text "$BLOCK

Should I also rerun gate 3?"; } > "$ROOT/dptrail.jsonl"

# (T1-T3) the TIMED DECISION PENDING heading (a reversible decision the lead proceeds on after 30 minutes).
#          The option lines end on a `?`, so the base predicate fires and only the timed join can silence it.
THEAD="$(printf 'DECISION PENDING \xe2\x80\x94 DP-308-1 \xe2\x80\x94 proceeding on (Recommended) at 14:30Z unless you answer')"
{ u_text "$ASK"; a_text "Gate 3 is green.

$THEAD
1. Keep the 30-day window (Recommended)
2. Use a 7-day window instead?"; } > "$ROOT/dptimed.jsonl"

# (H1-H9) THE PAUSE-TURN ARM: the lead touches the pause flag in this turn and the reply names no operator
# action. Every case shares HTEXT's shape and differs from h13fire in one property.
a_bgbash() { jq -nc --arg i "$1" --arg c "$2" '{message:{role:"assistant",content:[{type:"tool_use",id:$i,name:"Bash",input:{command:$c,run_in_background:true}}]}}'; }
HTEXT="Gate 3 is green. Checks 10 and 11 need a look.

Pausing here; the gate waits on the review."
h13() { # <file> <final text> [touch command]
  { u_text "$ASK"
    a_bash "tu_h13" "${3:-touch _bmad-output/pipeline-paused.flag}"
    u_result "tu_h13" ""
    a_text "$2"; } > "$ROOT/$1.jsonl"
}
h13 h13fire "$HTEXT"
h13 h13opaction "$HTEXT
Operator action: review checks 10 and 11, then reply validated."
h13 h13resume "$HTEXT

----
/ai-dlc resume
----"
# the resume line itself as the final line, no closing fence after it
h13 h13resline "$HTEXT
Next: /ai-dlc resume"
# a `?` in the LAST paragraph, on a line that is not the final line (so the prose-question warning stays quiet)
h13 h13lastq "Gate 3 is green.

Shall I wait for the review of checks 10 and 11?
The gate waits on the review."
# its twin: the `?` in an EARLIER paragraph only
h13 h13earlyq "Shall I wait for the review of checks 10 and 11?

Pausing here; the gate waits on the review."
# the same reply, no flag touch in the turn
h13 h13notouch "$HTEXT" "bash scripts/ai-dlc/gate-check.sh 3"
# a run_in_background Bash of the lead's with no task-notification yet
{ u_text "$ASK"
  a_bgbash "tu_h13bg" "bash scripts/ai-dlc/wait-for-deliverable.sh x"
  u_result "tu_h13bg" "Command running in background"
  a_bash "tu_h13" "touch _bmad-output/pipeline-paused.flag"
  u_result "tu_h13" ""
  a_text "$HTEXT"; } > "$ROOT/h13bg.jsonl"
# the same never-notified background Bash launched in an EARLIER turn: it exempts nothing in this one
{ u_text "start the beat"
  a_bgbash "tu_h13bg" "bash scripts/ai-dlc/wait-for-deliverable.sh x"
  u_result "tu_h13bg" "Command running in background"
  a_text "Started the beat."
  u_text "$ASK"
  a_bash "tu_h13" "touch _bmad-output/pipeline-paused.flag"
  u_result "tu_h13" ""
  a_text "$HTEXT"; } > "$ROOT/h13oldbg.jsonl"
# a READ of the flag is not a touch
h13 h13readflag "$HTEXT" "[ -f _bmad-output/pipeline-paused.flag ] && echo paused"
# the lead writes the flag, a Stop-hook feedback record re-stops it, and it stops again naming no action: the
# write is still this turn's (H13); so is a record holding only hook-injected <system-reminder> context (H13d). Its twin: the record after the write is an operator prompt, so the write
# belongs to the previous turn (H13b); likewise a task-notification, which the declaration lists as harness-raised
# but which opens a turn (H13c).
for _k in hookfb hookctx opprompt notif; do
  case "$_k" in
    hookctx)  _u="<system-reminder>
Stop hook additional context: resident context is high.
</system-reminder>" ;;
    notif)    _u="<task-notification>
<tool-use-id>toolu_other</tool-use-id>
<status>completed</status>
</task-notification>" ;;
    hookfb)   _u="Stop hook feedback:
HANDOFF GUARD: the teammate sweep is not recorded yet." ;;
    opprompt) _u="ok, what now" ;;
  esac
  { u_text "$ASK"
    a_bash "tu_h13" "touch _bmad-output/pipeline-paused.flag"
    u_result "tu_h13" ""
    a_text "Paused."
    u_text "$_u"
    a_text "$HTEXT"; } > "$ROOT/h13$_k.jsonl"
done
unset _k _u

# EVERY CASE ABOVE IS AN /ai-dlc SESSION. The Stop hook's Check 2a lets a session that is NOT an
# /ai-dlc session stop (its transcript's last ai-dlc marker absent or ai-dlc-update), so a flag-DOWN
# case seeded without one reaches an ALLOW before the default block and F2/A7 would test nothing.
# The marker is the harness's typed-command user record, written as the harness writes it, and it
# opens the transcript as an earlier turn -- a genuine-text user record, so it is a turn boundary
# and never inside the turn the pause-question predicate reads.
u_cmd() { jq -nc --arg n "$1" '{type:"user",message:{role:"user",content:("<command-message>"+$n+"</command-message>\n<command-name>/"+$n+"</command-name>")}}'; }
for _c in fire asked midq prevturn answered othertool noq dpopen dpnohead dptrail dptimed \
          h13fire h13opaction h13resume h13resline h13lastq h13earlyq h13notouch h13bg h13oldbg h13readflag h13hookfb h13hookctx h13opprompt h13notif; do
  { u_cmd ai-dlc; cat "$ROOT/$_c.jsonl"; } > "$ROOT/$_c.jsonl.tmp"
  cat "$ROOT/$_c.jsonl.tmp" > "$ROOT/$_c.jsonl"; rm -f "$ROOT/$_c.jsonl.tmp"
done

# (H12) FAIL-OPEN on the full parse: one unparseable line, then 250 records, then the firing turn, so the
# 200-record tail parses and says yes and only the whole-file parse fails. Its twin is the same file without
# the bad line, which must BLOCK (it proves the path reaches the full parse).
{ i=0; while [ "$i" -lt 250 ]; do echo '{"type":"system","content":"x"}'; i=$((i+1)); done; cat "$ROOT/h13fire.jsonl"; } > "$ROOT/h13deepok.jsonl"
{ printf '{"broken\n'; cat "$ROOT/h13deepok.jsonl"; } > "$ROOT/h13deepbad.jsonl"

# (S1) a PLAIN session -- no ai-dlc marker at all -- with the flag down and a snapshot present.
{ u_text "$ASK"; a_text "$NOQTEXT"; } > "$ROOT/plain.jsonl"
# (H) the pause-turn firing shape in a session with no ai-dlc marker.
cat "$ROOT/h13fire.jsonl" > "$ROOT/h13plain.jsonl"
sed -n '2,$p' "$ROOT/h13plain.jsonl" > "$ROOT/h13plain.jsonl.tmp"; cat "$ROOT/h13plain.jsonl.tmp" > "$ROOT/h13plain.jsonl"; rm -f "$ROOT/h13plain.jsonl.tmp"
# (S2) an /ai-dlc session that then ran /ai-dlc-update: the LAST marker decides, so it is the updater.
{ u_cmd ai-dlc; u_cmd ai-dlc-update; u_text "$ASK"; a_text "$NOQTEXT"; } > "$ROOT/updater.jsonl"

# A snapshot, so the flag-DOWN cases reach the DEFAULT BLOCK rather than Check 2's allow.
# Written from route.md's section shape, not from anything the hook parses for this arm.
cat > "$ROOT/snapshot.md" <<'EOF'
# Pipeline Snapshot

## Pipeline Position
current_step_file: gate-validation.md

## Sprint Context
sprint_id: 308

## Recent Activity
- gate 3 in progress

## Open Items
- none

## Locked Decisions
- none

## In-Flight Teammates
| agent | role | deliverable | dispatched-at | status |
|---|---|---|---|---|

## Context Reminders
context_reminders_sent: none
EOF

printf '%s\n' "$ROOT"
