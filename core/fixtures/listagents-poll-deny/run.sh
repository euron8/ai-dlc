#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# listagents-poll-deny — drive the REAL ai-dlc-listagents-poll.sh (PreToolUse: ListAgents) in process with synthesized
# payloads over seeded transcripts, lines shaped as the harness writes them (compact JSON, one content block per line).
#
# THE DEFECT. A lead polls the roster with ListAgents call after call while nothing arrives. The hook denies a
# ListAgents whose previous tool call was ListAgents with no boundary between. Every DENY cell has its ALLOW twin one
# property apart, in the same run. AI_DLC_LISTAGENTS_WAIT=0 in every cell but W, whose `sleep` is a counting stub: no
# cell sleeps or depends on timing.
#   D1  ListAgents, its result, ListAgents -> deny; the reason says to end the turn
#   A1  the same with an executed Bash between whose result is a non-hook error (a non-zero exit) -> allow
#   A2  a task notification (user string record) between -> allow
#   A3  a task_status attachment between -> allow; a queued_command attachment between -> allow; a user record whose
#       list content carries no tool_result (a notification as text blocks) -> allow
#   A3x a hook_success attachment and an hook_additional_context attachment between -> still deny (not boundaries)
#   D2  ListAgents, a hook-DENIED ListAgents (is_error, `PreToolUse:`), ListAgents -> deny (the denied call is skipped);
#       a hook-denied Bash between -> deny. Twin: A1, an is_error Bash whose text does not open `PreToolUse:` -> allow
#   M1  own message [ListAgents, ListAgents] on disk, the first without a result -> deny (a sibling counts)
#   M2  own message [Bash, ListAgents] on disk -> allow
#   M4  one line holding [ListAgents (incoming), ListAgents] after a Bash -> allow (a later sibling is not previous)
#   M3  the M1 world with the own message NOT on disk (a multi-call message's lines land after its hooks) -> allow,
#       empty stdout; lap_wait_own_line answers 1 there and 0 on the M1 world
#   W   the own line NOT on disk and a non-zero wait; `sleep` is a stub that counts its calls and can land lines:
#       Wa  the last call on disk is a Bash, or a notification follows the ListAgents -> allow with 0 sleeps
#       Wb  the last call on disk is a ListAgents with no boundary -> the wait is reached; the line never lands ->
#           allow; the same world with the own line landing during the wait -> deny
#       Wc  the EARLIER ListAgents line is not on disk either, only an older Bash -> allow (the stated fail-open)
#       Wd  a hook-denied Bash after the ListAgents whose denial result is not on disk -> allow (the same fail-open)
#   S1  agent_id with its subagent file holding a back-to-back pair -> deny; the lead's file holding the same pair
#       is not read for it: agent_id with no subagent file -> allow
#   N   a non-ListAgents tool_name, a payload with no tool_use_id, a missing transcript -> allow, empty stdout
#   J   jq absent -> allow, with the stderr line
#   CLI the program's own start gives the in-process answer byte for byte (cells.decl)
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
HD=""
for _c in "$HERE/../../hooks" "$HERE/../../../.claude/hooks"; do
  [ -f "$_c/ai-dlc-listagents-poll.sh" ] && { HD="$(cd "$_c" && pwd)"; break; }
done
if [ -z "$HD" ]; then echo "SKIP: subject ai-dlc-listagents-poll.sh is absent (ships ahead of its subject)"; fx_skip_exit "$HERE"; fi
HOOK="$HD/ai-dlc-listagents-poll.sh"
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq not found; the fixture builds its payloads with it" >&2; exit 2; }
echo "listagents-poll-deny: $HOOK"
echo "HERMETIC-CONSUMED $HOOK"
grep -q '^lap_main() {$' "$HOOK"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then echo "FIXTURE ERROR: cannot read $HOOK" >&2; exit 2; fi
[ "$_wd$_wg" = 00 ] || { echo "  FAIL $HOOK lacks \`lap_main() {\` or the column-0 source guard"; echo "listagents-poll-deny: FAIL (1 assertion(s))"; exit 1; }
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }
export AI_DLC_LISTAGENTS_WAIT=0

WORK="$(mktemp -d)" || exit 2
trap 'rm -rf "$WORK"' EXIT
WORK="$(cd "$WORK" && pwd -P)"

# Transcript lines, as the harness writes them.
use() { printf '{"type":"assistant","message":{"id":"%s","content":[{"type":"tool_use","id":"%s","name":"%s","input":{}}]}}\n' "$1" "$2" "$3"; }
res() { printf '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"%s","content":"%s"}]}}\n' "$1" "$2"; }
err() { printf '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"%s","content":"%s","is_error":true}]}}\n' "$1" "$2"; }
att() { printf '{"type":"attachment","attachment":{"type":"%s","prompt":"x"}}\n' "$1"; }
note() { printf '{"type":"user","message":{"content":"<task-notification>\\n<task-id>b1</task-id>\\n<status>completed</status>\\n</task-notification>"}}\n'; }
notelist() { printf '{"type":"user","message":{"content":[{"type":"text","text":"<task-notification>\\n<task-id>b1</task-id>\\n</task-notification>"}]}}\n'; }
pre() { use m1 toolu_L1 ListAgents; res toolu_L1 "roster: a1 running"; } # the first poll and its result

# call <transcript_path> [tool_use_id] [agent_id] [tool_name] -> OUT, RC, V (DENY | ALLOW | OTHER), in process
call() {
  PAYLOAD="$(jq -cn --arg t "$1" --arg i "${2-toolu_L2}" --arg a "${3:-}" --arg n "${4:-ListAgents}" \
    '{hook_event_name:"PreToolUse", tool_name:$n, tool_input:{}, transcript_path:$t}
     + (if $i == "" then {} else {tool_use_id:$i} end) + (if $a == "" then {} else {agent_id:$a} end)')"
  OUT="$(printf '%s' "$PAYLOAD" | inproc_run "$HOOK" lap_main 2>"$WORK/err")"; RC=$?
  verdict
}
verdict() {
  if [ "$RC" -eq 0 ] && [ -z "$OUT" ]; then V=ALLOW
  elif [ "$RC" -eq 0 ] && [ "$(printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecision // empty' 2>/dev/null)" = deny ]; then V=DENY
  else V=OTHER; fi
}
is() { # <expected verdict> <name>
  if [ "$V" = "$1" ]; then ok "$2"; else bad "$2 (expected $1, got $V rc=$RC out=[$OUT] err=[$(cat "$WORK/err")])"; fi
}
T="$WORK/t"; mkdir -p "$T" || exit 2

# --- D1 / A1 / A2: back-to-back, and the twins one property apart -----------------------------------------------
{ pre; use m2 toolu_L2 ListAgents; } > "$T/d1.jsonl"
call "$T/d1.jsonl"; is DENY "D1 ListAgents, its result, ListAgents is denied"
case "$(printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecisionReason // empty')" in
  *'End the turn (a teammate: stop polling and wait for the notification); a task notification or the armed beat re-invokes you.'*) ok "D1 the reason tells the caller to end the turn, with the teammate clause" ;;
  *) bad "D1 the reason does not say to end the turn: $OUT" ;;
esac
{ pre; use m2 toolu_B1 Bash; err toolu_B1 "Exit code 1"; use m3 toolu_L2 ListAgents; } > "$T/a1.jsonl"
call "$T/a1.jsonl"; is ALLOW "A1 a Bash call between with a non-zero exit (is_error, not a hook denial) allows"
{ pre; note; use m2 toolu_L2 ListAgents; } > "$T/a2.jsonl"
call "$T/a2.jsonl"; is ALLOW "A2 a task notification user record between allows"

# --- A3: the attachment and list-content boundaries; A3x: attachments that are not boundaries --------------------
{ pre; att task_status; use m2 toolu_L2 ListAgents; } > "$T/a3s.jsonl"
call "$T/a3s.jsonl"; is ALLOW "A3 a task_status attachment between allows"
{ pre; att queued_command; use m2 toolu_L2 ListAgents; } > "$T/a3q.jsonl"
call "$T/a3q.jsonl"; is ALLOW "A3 a queued_command attachment between allows"
{ pre; notelist; use m2 toolu_L2 ListAgents; } > "$T/a3l.jsonl"
call "$T/a3l.jsonl"; is ALLOW "A3 a user record with list content and no tool_result between allows"
{ pre; att hook_success; att hook_additional_context; use m2 toolu_L2 ListAgents; } > "$T/a3x.jsonl"
call "$T/a3x.jsonl"; is DENY "A3x hook_success and hook_additional_context attachments between are not boundaries: denied"

# --- D2: a hook-denied call between is skipped -------------------------------------------------------------------
{ pre; use m2 toolu_LD ListAgents; err toolu_LD "PreToolUse:ListAgents hook error: ai-dlc-listagents-poll.sh: denied"; use m3 toolu_L2 ListAgents; } > "$T/d2.jsonl"
call "$T/d2.jsonl"; is DENY "D2 a hook-denied ListAgents between is skipped: the retry is denied"
{ pre; use m2 toolu_BD Bash; err toolu_BD "PreToolUse:Bash hook error: some-hook: denied"; use m3 toolu_L2 ListAgents; } > "$T/d2b.jsonl"
call "$T/d2b.jsonl"; is DENY "D2 a hook-denied Bash between is skipped too: denied"

# --- M: the incoming call's own message --------------------------------------------------------------------------
{ note; use m5 toolu_L1 ListAgents; use m5 toolu_L2 ListAgents; } > "$T/m1.jsonl"
call "$T/m1.jsonl"; is DENY "M1 own message [ListAgents, ListAgents] on disk, the sibling without a result: denied"
{ note; use m5 toolu_B1 Bash; use m5 toolu_L2 ListAgents; } > "$T/m2.jsonl"
call "$T/m2.jsonl"; is ALLOW "M2 own message [Bash, ListAgents] on disk: allowed"
{ note; use m4 toolu_B1 Bash; res toolu_B1 ok
  printf '{"type":"assistant","message":{"id":"m6","content":[{"type":"tool_use","id":"toolu_L2","name":"ListAgents","input":{}},{"type":"tool_use","id":"toolu_L3","name":"ListAgents","input":{}}]}}\n'; } > "$T/m4.jsonl"
call "$T/m4.jsonl"; is ALLOW "M4 a ListAgents AFTER the incoming call on its own line is not its previous call: allowed"
{ pre; } > "$T/m3.jsonl"
call "$T/m3.jsonl"; is ALLOW "M3 the incoming call's own line not on disk at the bound (multi-call message): allowed"
[ -z "$OUT" ] && [ ! -s "$WORK/err" ] && ok "M3 the absent-line allow prints nothing on stdout or stderr" \
  || bad "M3 the absent-line allow printed: out=[$OUT] err=[$(cat "$WORK/err")]"
inproc_run "$HOOK" lap_wait_own_line "$T/m3.jsonl" toolu_L2; _w3=$?
inproc_run "$HOOK" lap_wait_own_line "$T/m1.jsonl" toolu_L2; _w1=$?
[ "$_w3$_w1" = 10 ] && ok "M3 lap_wait_own_line answers 1 for an absent line and 0 for a present one at a 0 bound" \
  || bad "M3 lap_wait_own_line answered $_w3 (absent) and $_w1 (present), expected 1 and 0"

# --- W: the own line absent at a non-zero wait: what is on disk is judged first, and only a DENY waits -------------
SB="$WORK/sleepbin"; mkdir -p "$SB" || exit 2
# The stub logs one line per call; with LAND_TO set it appends LAND_LINES there on its first call.
cat > "$SB/sleep" <<'STUB'
#!/bin/bash
echo tick >> "$SLEEP_LOG"
[ -z "${LAND_TO:-}" ] || [ -e "$SLEEP_LOG.landed" ] || { : > "$SLEEP_LOG.landed"; printf '%s\n' "$LAND_LINES" >> "$LAND_TO"; }
STUB
chmod +x "$SB/sleep" || exit 2
# wcall <world> [<lines the stub lands>] -> call's OUT, RC, V, and SLEPT, the number of sleeps
wcall() {
  export SLEEP_LOG="$WORK/$1.sleeps" LAND_LINES="${2:-}" LAND_TO=""
  [ -z "$LAND_LINES" ] || LAND_TO="$T/$1.jsonl"
  : > "$SLEEP_LOG"
  PATH="$SB:$PATH" AI_DLC_LISTAGENTS_WAIT=1 call "$T/$1.jsonl"
  SLEPT="$(grep -c tick "$SLEEP_LOG")" || SLEPT=0
}
wis() { # <expected verdict> <none|some> <name>
  local s=none; [ "$SLEPT" -eq 0 ] || s=some
  if [ "$V/$s" = "$1/$2" ]; then ok "$3"; else bad "$3 (expected $1 with $2 slept, got $V with $SLEPT sleep(s), rc=$RC out=[$OUT] err=[$(cat "$WORK/err")])"; fi
}
{ pre; use m2 toolu_B1 Bash; res toolu_B1 ok; } > "$T/wa.jsonl"
wcall wa; wis ALLOW none "Wa own line absent, the last call on disk a Bash (multi-call message): allowed without a sleep"
{ pre; note; } > "$T/wan.jsonl"
wcall wan; wis ALLOW none "Wa own line absent, a notification after the ListAgents on disk: allowed without a sleep"
cp "$T/m3.jsonl" "$T/wb.jsonl"
wcall wb; wis ALLOW some "Wb own line absent, the last call on disk a ListAgents: the wait is reached and its expiry allows"
cp "$T/m3.jsonl" "$T/wbl.jsonl"
wcall wbl "$(use m2 toolu_L2 ListAgents)"; wis DENY some "Wb the same world with the own line landing during the wait: denied"
{ note; use m0 toolu_B0 Bash; res toolu_B0 ok; } > "$T/wc.jsonl"
wcall wc "$(pre; use m2 toolu_L2 ListAgents)"; wis ALLOW none "Wc the EARLIER ListAgents line not on disk when the hook judges: allowed (the hook's stated fail-open)"
{ pre; use m2 toolu_BD Bash; } > "$T/wd.jsonl"
wcall wd "$(err toolu_BD "PreToolUse:Bash hook error: some-hook: denied"; use m3 toolu_L2 ListAgents)"; wis ALLOW none "Wd the denial result of a hook-denied Bash not on disk when the hook judges: allowed (the hook's stated fail-open)"

# --- S1: a teammate is judged on its own transcript --------------------------------------------------------------
mkdir -p "$T/lead/subagents" || exit 2
{ note; use m9 toolu_X1 Bash; use m9 toolu_L2 ListAgents; } > "$T/lead.jsonl"
{ pre; use m2 toolu_L2 ListAgents; } > "$T/lead/subagents/agent-a77.jsonl"
call "$T/lead.jsonl" toolu_L2 a77; is DENY "S1 agent_id: the subagent file's back-to-back pair is judged and denied"
call "$T/lead.jsonl" toolu_L2; is ALLOW "S1 the same id without agent_id judges the lead's file: allowed"
call "$T/lead.jsonl" toolu_L2 a88; is ALLOW "S1 agent_id with no subagent file: allowed"

# --- N: inputs the hook does not judge ---------------------------------------------------------------------------
call "$T/d1.jsonl" toolu_L2 "" Bash; is ALLOW "N a non-ListAgents tool_name on a back-to-back world: allowed"
call "$T/d1.jsonl" ""; is ALLOW "N no tool_use_id on a back-to-back world: allowed"
call "$T/missing.jsonl"; is ALLOW "N a missing transcript: allowed"

# --- J: jq absent fails open -------------------------------------------------------------------------------------
NJ="$WORK/nojq"; mkdir -p "$NJ" || exit 2
for _b in cat grep awk head; do
  _w="$(command -v "$_b")" && [ -n "$_w" ] && ln -s "$_w" "$NJ/$_b" || { echo "FIXTURE BROKEN: $_b not found for the no-jq PATH" >&2; exit 2; }
done
[ ! -e "$NJ/jq" ] || exit 2
NJIN="$(jq -cn --arg t "$T/d1.jsonl" '{tool_name:"ListAgents", tool_use_id:"toolu_L2", transcript_path:$t}')"
OUT="$(printf '%s' "$NJIN" | PATH="$NJ" inproc_run "$HOOK" lap_main 2>"$WORK/err")"; RC=$?; verdict
is ALLOW "J jq absent on a back-to-back world: allowed"
grep -q 'jq not found; allowing' "$WORK/err" && ok "J the jq-absent allow says why on stderr" || bad "J no jq-absent stderr line: [$(cat "$WORK/err")]"

# --- the cli cells (cells.decl): the hook started as a PROGRAM once per distinct outcome -------------------------
EQ="$WORK/eq"; mkdir -p "$EQ" || exit 2
eqv() { # <id> <payload> [<PATH>]
  local id="$1" pth="${3:-$PATH}"
  printf '%s' "$2" > "$EQ/$id.in"
  PATH="$pth" inproc_run "$HOOK" lap_main < "$EQ/$id.in" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" PATH="$pth" "$BASH" "$HOOK" < "$EQ/$id.in" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
mk() { jq -cn --arg t "$1" '{hook_event_name:"PreToolUse", tool_name:"ListAgents", tool_input:{}, tool_use_id:"toolu_L2", transcript_path:$t}'; }
if eqv cli-deny "$(mk "$T/d1.jsonl")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny.cl.out")" = deny ]; then
  ok "cli-deny: the program denies exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-deny: the program and the in-process call differ, or no deny"; fi
if eqv cli-allow "$(mk "$T/a2.jsonl")" && [ -f "$EQ/cli-allow.cl.out" ] && [ ! -s "$EQ/cli-allow.cl.out" ] && [ "$(cat "$EQ/cli-allow.cl.rc")" = 0 ]; then
  ok "cli-allow: the program is silent exactly as the in-process call is"
else bad "cli-allow: the program and the in-process call differ, or it printed"; fi
[ -f "$EQ/cli-allow.cl.err" ] && [ ! -s "$EQ/cli-allow.cl.err" ] && ok "cli-allow: started as a program, an allow writes 0 stderr bytes" \
  || bad "cli-allow: the program wrote stderr on an allow: [$(cat "$EQ/cli-allow.cl.err" 2>/dev/null)]"
if eqv cli-nojq "$(mk "$T/d1.jsonl")" "$NJ" && [ ! -s "$EQ/cli-nojq.cl.out" ] && grep -q 'jq not found' "$EQ/cli-nojq.cl.err"; then
  ok "cli-nojq: with jq absent the program allows exactly as the in-process call does"
else bad "cli-nojq: the program and the in-process call differ, or it did not allow with the stderr line"; fi
report_end listagents-poll-deny
