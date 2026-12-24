#!/usr/bin/env bash
# pause-question-in-prose — assert the Stop hook notices a pause point whose QUESTION went out
# as prose, on BOTH sides of the pause flag, and stays silent on every adjacent shape.
#
# THE DEFECT THIS FIXTURE EXISTS FOR. The lead put a real pending decision to the operator as
# the closing line of a long recap and ended its turn. The operator read narration, not a
# question; the decision was never taken and had to be re-asked. Measured on the reference
# consumer, the burial turn had the pause flag DOWN, so the hook took the DEFAULT BLOCK path
# and that path's reason told the lead to create the pause flag — which it did, then re-asked
# in prose. So the predicate is computed once and read twice, and F2 below is the assertion
# that covers the turn that actually happened.
#
# EVERY FIRING ARM HAS ITS NON-FIRING TWIN ONE PROPERTY APART: A1 adds the tool_use, A2 moves
# the `?` off the final line, A4 puts an AskUserQuestion ANSWER where A3 puts a genuine user
# message, A7 removes the terminal `?`. A firing arm alone cannot tell a predicate that reads
# its input from one that fires on everything.
#
# Usage: run.sh [path-to-ai-dlc-continue.sh]
set -uo pipefail

# HERMETIC — scrub the operator's tuning before invoking any hook. A fixture that INHERITS
# ambient config tests the config, not the code: a consumer that pins any AI_DLC_* tunable in
# settings.json exports it into every session, `git push` inherits it, and the gate then runs
# this fixture against a hook configured differently from what these assertions assume.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# The harness block cap clamps the continue hook's EFF_MAX; an exported one moves its counts.
unset CLAUDE_CODE_STOP_HOOK_BLOCK_CAP

HERE="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
HOOK="$(pick "${1:-}" "$HERE/../../hooks/ai-dlc-continue.sh" \
                      "$HERE/../../../core/hooks/ai-dlc-continue.sh" \
                      "$HERE/../../../.claude/hooks/ai-dlc-continue.sh")"
[ -n "$HOOK" ] || { echo "FIXTURE ERROR: cannot locate ai-dlc-continue.sh" >&2; exit 2; }
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq required" >&2; exit 2; }
SCHEMA="$(pick "$HERE/../../schemas/pause-routing.json" \
               "$HERE/../../../core/schemas/pause-routing.json" \
               "$HERE/../../../.claude/schemas/pause-routing.json")"
# The harness-origin declaration, copied into a project only by drive's `ho` argument (H13): the pause-turn arm's
# write scan reads it to tell Stop-hook feedback from an operator prompt.
HO="$(pick "$HERE/../../schemas/harness-origin.json" \
           "$HERE/../../../core/schemas/harness-origin.json" \
           "$HERE/../../../.claude/schemas/harness-origin.json")"

ROOT="$(bash "$HERE/seed.sh")"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE ERROR: cannot source lib/layout.sh" >&2; exit 2; }

# PRE-WRAP GATE. A hook without the wrap would RUN when sourced (reading this shell's stdin and exiting), a silent
# green, so both halves are required before the load. Neither half predates the wrap: SKIP on a consumer, FIXTURE
# BROKEN in the distribution. Exactly one half is a respelled hook this fixture cannot drive, which FAILS.
[ -r "$HOOK" ] || { echo "FIXTURE ERROR: cannot read $HOOK -- an unreadable hook is not one that predates the wrap" >&2; exit 2; }
_pw_d=0; _pw_g=0
grep -qxF 'hkcont_main() {' "$HOOK" && _pw_d=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK" && _pw_g=1
case "$_pw_d$_pw_g" in
  11) : ;;
  00) echo "SKIP: pause-question-in-prose: $HOOK predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) echo "  FAIL  $HOOK carries one half of the in-process wrap (hkcont_main line, column-0 source guard: $_pw_d$_pw_g) -- a respelled hook this fixture cannot drive" >&2; echo "pause-question-in-prose: 1 assertion(s) FAILED" >&2; exit 1 ;;
esac
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }
declare -F hkcont_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $HOOK defined no hkcont_main" >&2; exit 2; }

# THE SUBJECT MAY BE ABSENT, AND THAT MUST NOT READ AS GREEN. A core fixture ships one pull
# ahead of the code it guards, so on the pull that delivers this file the hook beside it may
# still be the pre-arm one. Every arm below is PRESENCE-shaped or paired with one, and this
# sanity arm states the resolved path so a mutation applied to a copy the run never loads
# cannot pass for an arm that could not fire.
printf '        driving: %s\n' "$HOOK"
# The REQUIRED input of inputs.decl: every arm below drives this hook.
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-continue.sh"
# The hook sources its handoff library and loads the schema only if present, and fails open
# without either, so each is REQUIRED and proven present here rather than by a verdict.
HP="$(dirname "$HOOK")/ai-dlc-handoff-pending.sh"
if [ -f "$HP" ]; then echo "HERMETIC-CONSUMED core/hooks/ai-dlc-handoff-pending.sh"; fi
if [ -n "$SCHEMA" ] && [ -f "$SCHEMA" ]; then echo "HERMETIC-CONSUMED core/schemas/pause-routing.json"; fi

# drive <case> <transcript> <flag 0|1> <snapshot 0|1> [hook]
# A fresh project dir per case, so the rapid-fire counter cannot leak between them and turn a
# BLOCKED into a BACKOFF. The project is LEFT ON DISK: the continuation log is half the
# verdict, and the arms below read it by event line.
mkproj() { # <dir> <flag 0|1> <snapshot 0|1> [pending.md to copy under docs/escalations]
  rm -rf "$1"; mkdir -p "$1/_bmad-output"
  if [ -n "${4:-}" ]; then mkdir -p "$1/docs/escalations"; cp "$4" "$1/docs/escalations/pending.md"; fi
  [ "$2" = "1" ] && touch "$1/_bmad-output/pipeline-paused.flag"
  [ "$3" = "1" ] && cp "$ROOT/snapshot.md" "$1/_bmad-output/pipeline-snapshot.md"
  return 0
}
# drive's 8th argument `ho` copies the harness-origin declaration into the project's .claude/schemas/.
# drive's 7th argument `lease` writes a wait-beat lease (`.beat-inflight`) an hour ahead; STOP_ACTIVE=true sends
# `stop_hook_active: true` (the harness's forced-continuation flag).
# STOP_FLAG="<text>" writes the pause flag holding that text, beside a log carrying the rows in STOP_ROWS.
# STEP_BIG=1 installs a step file over 16,384 B under the name the seeded snapshot's current_step_file gives.
STOP_ACTIVE=false; STOP_FLAG=""; STOP_ROWS=""; STEP_BIG=""
drive() {
  local case="$1" t="$2" flag="$3" snap="$4" hk="${5:-$HOOK}" pend="${6:-}" lease="${7:-}" ho="${8:-}"
  local proj="$ROOT/proj-$case"
  mkproj "$proj" "$flag" "$snap" "$pend"
  [ "$ho" = ho ] && mkdir -p "$proj/.claude/schemas" && cp "$HO" "$proj/.claude/schemas/harness-origin.json"
  if [ -n "$STOP_FLAG" ]; then
    printf '%s\n' "$STOP_FLAG" > "$proj/_bmad-output/pipeline-paused.flag"
    printf '# log\n\n' > "$proj/_bmad-output/pipeline-continuation-log.md"
    for _sr in $STOP_ROWS; do printf '## 2026-11-20T14:00:00Z -- %s\n\n' "$_sr" >> "$proj/_bmad-output/pipeline-continuation-log.md"; done
  fi
  if [ -n "$STEP_BIG" ]; then
    mkdir -p "$proj/.claude/skills/ai-dlc/steps"
    awk 'BEGIN { for (i = 0; i < 400; i++) print "a step line of fifty characters, padded to size..." }' > "$proj/.claude/skills/ai-dlc/steps/gate-validation.md"
  fi
  [ "$lease" = lease ] && echo "$(( $(date +%s) + 3600 ))" > "$proj/_bmad-output/.beat-inflight"
  jq -nc --arg t "$t" --arg s "fx-$case" --argjson sa "$STOP_ACTIVE" '{transcript_path:$t,session_id:$s} + (if $sa then {stop_hook_active:true} else {} end)' \
    | CLAUDE_PROJECT_DIR="$proj" AI_DLC_PAUSE_ROUTING_SCHEMA="${SCHEMA:-}" \
      inproc_run "$hk" hkcont_main > "$ROOT/out-$case.json" 2>"$ROOT/err-$case.txt"
  printf '%s' "$?" > "$ROOT/rc-$case"
}

haskey()  { jq -e --arg k "$2" 'has($k)' < "$ROOT/out-$1.json" >/dev/null 2>&1; }
reason()  { jq -r '.reason // ""' < "$ROOT/out-$1.json" 2>/dev/null || printf ''; }
logged()  { grep -q "$2" "$ROOT/proj-$1/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; }
rc()      { cat "$ROOT/rc-$1" 2>/dev/null || printf 'x'; }

RULE11='RULE 11(a) -- THE LAST LINE OF YOUR REPLY IS A QUESTION'

# --- F1: flag UP, question in prose, no AskUserQuestion in the turn -----------------------
drive f1 "$ROOT/fire.jsonl" 1 0
if haskey f1 systemMessage; then
  ok "F1 flag UP + prose question -> systemMessage emitted"
else
  bad "F1 the arm did not fire on its own subject — flag up, the reply's last line is a question, and no AskUserQuestion in the turn. Output: $(cat "$ROOT/out-f1.json")"
fi
if haskey f1 decision; then
  bad "F1 the JSON carries a \`decision\` key. This branch must not touch the stop verdict — an operator warning that also blocks turns every (b) pause into a wedged pipeline"
else
  ok "F1 no \`decision\` key — the stop stays allowed"
fi
[ "$(rc f1)" = "0" ] && ok "F1 exit 0" || bad "F1 exited $(rc f1), not 0"
logged f1 '^## .*-- PAUSE_QUESTION_IN_PROSE$' \
  && ok "F1 PAUSE_QUESTION_IN_PROSE logged" \
  || bad "F1 nothing logged the event; retro counts these from the log, so a fire nobody records is a fire nobody reviews"
logged f1 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "F1 ALLOWED_BY_PAUSE still logged beside it (the pre-existing event is intact)" \
  || bad "F1 the ALLOWED_BY_PAUSE row is GONE — this arm displaced the event Check 1 already wrote"

# --- F2: flag DOWN, same text, snapshot present -> the DEFAULT BLOCK path ------------------
# This is the turn that actually happened. An arm sited only in Check 1 cannot reach it.
drive f2 "$ROOT/fire.jsonl" 0 1
if jq -e '.decision=="block"' < "$ROOT/out-f2.json" >/dev/null 2>&1; then
  ok "F2 flag DOWN -> the block verdict is unchanged"
else
  bad "F2 the default block verdict moved. This branch adds a paragraph to the reason and nothing else: $(cat "$ROOT/out-f2.json")"
fi
case "$(reason f2)" in
  *"$RULE11"*) ok "F2 the block reason carries the Rule 11(a) paragraph" ;;
  *) bad "F2 the block reason does NOT name Rule 11(a). This is the motivating turn: the reason text told the lead to create the pause flag, it did, and the question stayed prose" ;;
esac
case "$(reason f2)" in
  *UNBADGED*|*"no option is badged"*) bad "F2 the paragraph still offers an unbadged ask: $(reason f2)" ;;
  *"AskUserQuestion, every option stating its effect and the value it leaves in force, the option you recommend badged \`(Recommended)\`"*"an operator-owned value"*"you recommend, the operator decides"*"No premise: <reason>"*) ok "F2 the paragraph names the tool, the effects clause, the badge on every question (an operator-owned value included) and the premise rule" ;;
  *) bad "F2 the paragraph does not name AskUserQuestion with each option's effect, the recommended option badged on every question, an operator-owned value included, and the premise rule — the lead is told it is wrong and not what to do instead" ;;
esac
case "$(reason f2)" in
  *"PRODUCTION VALIDATION CHECKPOINT: that is asked in prose"*)
    ok "F2 the paragraph carries the (b) reading too — a prose question at that pause point is correct, and a message that only names Rule 11(a) is false there" ;;
  *) bad "F2 the paragraph names only the Rule 11(a) reading. At the PVC a prose question is the mandated form, so a one-reading message instructs the lead to break Rule 3" ;;
esac
logged f2 '^- Question in prose: yes$' \
  && ok "F2 the BLOCKED row records the prose question" \
  || bad "F2 the BLOCKED row carries no \`- Question in prose: yes\` line, so the flag-down half of this population is invisible to retro"

# --- F4: an api-request-blob record after the question -------------------------------------
# The harness's copy of a message block: type, sessionId, hash and message only. Its user text opens no turn.
BLOB='{"type":"api-request-blob","sessionId":"fx","hash":"h1","message":{"role":"user","content":[{"type":"text","text":"<system-reminder>\nStop hook additional context: resident rules\n</system-reminder>"}]}}'
{ cat "$ROOT/fire.jsonl"; printf '%s\n' "$BLOB"; } > "$ROOT/fireblob.jsonl"
drive f4 "$ROOT/fireblob.jsonl" 1 0
haskey f4 systemMessage \
  && ok "F4 an api-request-blob user copy after the question -> still fires (a copied record opens no turn)" \
  || bad "F4 did not fire: a copied user record after the reply was read as a new turn, so the question went unseen"

# --- F5: A4's turn with a message the operator typed mid-turn after the answer -> must FIRE ---
# The typed message is a queued_command attachment of origin kind "human"; it opens a turn, so the ask before it is
# the earlier turn's. A4 is the twin without it.
{ sed '$d' "$ROOT/answered.jsonl"
  echo '{"isSidechain":false,"attachment":{"type":"queued_command","prompt":"why am i","commandMode":"prompt","origin":{"kind":"human"}},"type":"attachment"}'
  tail -n 1 "$ROOT/answered.jsonl"; } > "$ROOT/typedafterask.jsonl"
drive f5 "$ROOT/typedafterask.jsonl" 1 0
haskey f5 systemMessage \
  && ok "F5 an answered ask, then a message typed mid-turn, then a prose question -> fires (the typed message opens a turn)" \
  || bad "F5 did not fire: an ask from before the operator's typed message silenced the warning"

# --- F3: an ORDINARY turn -- a Bash tool_use and its result -- still fires -----------------
# THE POPULATION IS THIS SHAPE, NOT F1'S. A turn that calls no tool at all is the exception; a
# predicate keyed on any `tool_use` rather than on the tool's NAME passes F1, A1, A2, A3, A4,
# A5, A6, A7 and every receipt, and acquits most of the real fires. F3 is the only seed that
# can tell the two apart, and A1 is its twin one property away: same shape, AskUserQuestion in
# place of Bash.
drive f3 "$ROOT/othertool.jsonl" 1 0
haskey f3 systemMessage \
  && ok "F3 an ordinary Bash tool_use in the turn -> still fires (the key is the tool's NAME)" \
  || bad "F3 did not fire on a turn that merely called Bash. The predicate is counting ANY tool_use, so it acquits every turn that did some work -- which is nearly all of them -- and the arm is dead on the population it was written for"

# --- A1: same text, but the turn CARRIES an AskUserQuestion tool_use -----------------------
drive a1 "$ROOT/asked.jsonl" 1 0
haskey a1 systemMessage \
  && bad "A1 fired on a turn that DID use AskUserQuestion — the predicate is not reading the tool_use blocks at all, and every fire above is a fire on everything" \
  || ok "A1 AskUserQuestion in the turn -> no systemMessage"
logged a1 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A1 control: the hook ran and allowed the stop (so the silence above is a verdict, not a dead script)" \
  || bad "A1 HARNESS BROKEN — no ALLOWED_BY_PAUSE row, so the hook did not reach Check 1 and A1's silence proves nothing"

# --- A2: the `?` is on a MIDDLE line; the final line is a statement ------------------------
drive a2 "$ROOT/midq.jsonl" 1 0
haskey a2 systemMessage \
  && bad "A2 fired on a reply whose FINAL line is a statement. The predicate is keyed on \`?\` anywhere in the last assistant text, which fires on any reply that asked a rhetorical question three paragraphs up" \
  || ok "A2 \`?\` on a middle line only -> no systemMessage"
logged a2 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A2 control: the hook ran and allowed the stop" \
  || bad "A2 HARNESS BROKEN — no ALLOWED_BY_PAUSE row"

# --- A3: AskUserQuestion in the PREVIOUS turn only -> must FIRE ----------------------------
drive a3 "$ROOT/prevturn.jsonl" 1 0
haskey a3 systemMessage \
  && ok "A3 tool_use in the PREVIOUS turn only -> still fires (the search is turn-scoped)" \
  || bad "A3 did not fire. The AskUserQuestion sits before a genuine user message, so it belongs to an earlier turn; a whole-transcript search acquits every session that ever used the tool once"

# --- A4: the AskUserQuestion ANSWER between the tool_use and the closing text --------------
# The answer is a `user` record holding only a tool_result. It must NOT start a turn, or the
# turn is cut between the tool_use and the reply the lead wrote after the answer came back.
drive a4 "$ROOT/answered.jsonl" 1 0
haskey a4 systemMessage \
  && bad "A4 fired although the turn's own AskUserQuestion is right there — the tool_result-only user record was taken as a turn boundary, so a question that WAS asked with the tool reads as one that was not" \
  || ok "A4 an AskUserQuestion answer does not start a turn -> no systemMessage"
logged a4 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A4 control: the hook ran and allowed the stop" \
  || bad "A4 HARNESS BROKEN — no ALLOWED_BY_PAUSE row"

# --- A8: the ask was DENIED by a hook (is_error tool_result), then the question went out in prose -> must FIRE ------
drive a8 "$ROOT/denied.jsonl" 1 0
haskey a8 systemMessage \
  && ok "A8 a denied AskUserQuestion followed by a prose question -> still fires (a hook-denied ask was never shown to the operator)" \
  || bad "A8 did not fire: the predicate counts a tool_use whose result is a hook deny as an ask that was made"
# --- A9: denied, then re-asked and answered -> must NOT fire (its twin, one property apart) ----------------------
drive a9 "$ROOT/deniedthenanswered.jsonl" 1 0
haskey a9 systemMessage \
  && bad "A9 fired although the turn carries an ask that WAS answered after the denied one" \
  || ok "A9 a denied ask then an answered ask -> no systemMessage"
logged a9 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A9 control: the hook ran and allowed the stop" \
  || bad "A9 HARNESS BROKEN — no ALLOWED_BY_PAUSE row"

# --- A10: the operator REJECTED the ask to clarify (is_error result, rejection text), then the lead wrote prose -> must NOT fire
drive a10 "$ROOT/rejected.jsonl" 1 0
haskey a10 systemMessage \
  && bad "A10 fired on an ask the operator rejected to clarify: the question WAS put to them, but the predicate counted the is_error result as a hook deny" \
  || ok "A10 a user-rejected AskUserQuestion then a prose clarify reply -> no systemMessage"
logged a10 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A10 control: the hook ran and allowed the stop" \
  || bad "A10 HARNESS BROKEN — no ALLOWED_BY_PAUSE row"

# --- A5: flag DOWN, firing text, NO snapshot -> Check 2 allows, nothing is emitted ---------
# Check 1 is not reached, and neither is the default block. The predicate is computed either
# way, so this asserts a computed fire does not leak an operator message onto an allow path
# that never asked for one.
drive a5 "$ROOT/fire.jsonl" 0 0
haskey a5 systemMessage \
  && bad "A5 emitted an operator message on the no-pipeline allow path. The predicate is computed before Check 1 and must be READ only by the two branches that own it" \
  || ok "A5 flag DOWN + no pipeline -> no systemMessage (Check 2's allow is untouched)"
[ "$(rc a5)" = "0" ] && ok "A5 exit 0" || bad "A5 exited $(rc a5), not 0"

# --- A6: the transcript path is absent -> fail open ----------------------------------------
drive a6 "$ROOT/no-such-transcript.jsonl" 1 0
haskey a6 systemMessage \
  && bad "A6 emitted a warning with NO transcript to read. The predicate must fail open: a Stop guard that cannot read a transcript would otherwise warn on every pause in every session" \
  || ok "A6 absent transcript -> no systemMessage"
logged a6 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "A6 ALLOWED_BY_PAUSE still logged (the pause path is intact without a transcript)" \
  || bad "A6 the pause path stopped logging when the transcript went missing"
[ "$(rc a6)" = "0" ] && ok "A6 exit 0" || bad "A6 exited $(rc a6), not 0"

# --- A7: flag DOWN, snapshot, same reply with the terminal `?` REMOVED ---------------------
# The near-miss for F2, one character apart. The block still happens; the reason must be the
# reason it always was. An arm that only asserted the paragraph APPEARS would pass against a
# hook that prepends it unconditionally.
drive a7 "$ROOT/noq.jsonl" 0 1
if jq -e '.decision=="block"' < "$ROOT/out-a7.json" >/dev/null 2>&1; then
  ok "A7 no terminal \`?\` -> still blocks (the pre-existing verdict is untouched)"
else
  bad "A7 a reply with no question stopped blocking: $(cat "$ROOT/out-a7.json")"
fi
case "$(reason a7)" in
  *"$RULE11"*) bad "A7 the Rule 11(a) paragraph was prepended to a reply carrying NO question. The prepend is unconditional, so F2 proves nothing" ;;
  *) ok "A7 the block reason carries no Rule 11(a) paragraph" ;;
esac
case "$(reason a7)" in
  *"Pipeline is active. You ended your turn without a tool call."*)
    ok "A7 the original block reason is intact and unshortened" ;;
  *) bad "A7 the standing block reason is GONE — the prepend replaced it instead of preceding it" ;;
esac
logged a7 '^- Question in prose: yes$' \
  && bad "A7 the BLOCKED row claims a prose question on a reply that has none" \
  || ok "A7 the BLOCKED row carries no prose-question line"
logged a7 '^## .*-- BLOCKED' \
  && ok "A7 control: a BLOCKED row was written (the hook reached the default path)" \
  || bad "A7 HARNESS BROKEN — no BLOCKED row, so the two absences above prove nothing"

# --- R1-R2: the FIDELITY CHECK sends the lead to step-resume-ranges.sh -----------------------
# R1 reads A7's answer (no step file installed); R2 is the same Stop with a step file over 16,384 B, which adds the chunk
# clause to the whole-file read left for a value the script prints no range for. Each requires its text to APPEAR.
FID_RUN="Run \`bash scripts/ai-dlc/step-resume-ranges.sh '<sub_step>' <step file path> --headings\` on the snapshot's sub_step and re-read the line ranges it prints, or the whole current step file"
FID_END=" when it prints none or the snapshot has no sub_step; then enumerate the remaining numbered sections and execute each one literally."
FID_CHUNK=' (it is over 16 KB: Read it in consecutive `offset`/`limit` chunks of at most 16 KB through its last line; when a chunk is refused for size, halve its limit)'
if ! grep -qF 'step-resume-ranges.sh' "$HOOK" && ! fx_dist_layout "$HERE"; then
  echo "  SKIP  R1-R2 the hook's FIDELITY CHECK does not name step-resume-ranges.sh; this fixture ships one pull ahead of its subject"
else
  case "$(reason a7)" in
    *"$FID_RUN$FID_END"*) ok "R1 the block reason runs step-resume-ranges.sh, reads the ranges it prints or the whole step file, and has each section executed literally" ;;
    *) bad "R1 the FIDELITY CHECK does not send the lead to step-resume-ranges.sh: $(reason a7 | grep -o 'FIDELITY CHECK:.*')" ;;
  esac
  STEP_BIG=1; drive r2 "$ROOT/noq.jsonl" 0 1; STEP_BIG=""
  [ "$(wc -c < "$ROOT/proj-r2/.claude/skills/ai-dlc/steps/gate-validation.md")" -gt 16384 ] || { echo "FIXTURE BROKEN: R2's step file is not over 16,384 B" >&2; exit 2; }
  case "$(reason r2)" in
    *"$FID_RUN$FID_CHUNK$FID_END"*) ok "R2 a step file over 16 KB -> the whole-file read carries the chunk clause, after the same script" ;;
    *) bad "R2 a step file over 16 KB did not get the script and the chunk clause: $(reason r2 | grep -o 'FIDELITY CHECK:.*')" ;;
  esac
fi

# --- S1-S4: Check 2a -- a session that is not an /ai-dlc session may STOP ---------------------
# THE DEFECT. The snapshot is project-wide, so once a pipeline exists every session in the
# project reaches the default block. That was masked while ai-dlc-pause.sh raised the pause flag
# for prose typed in ANY session; once it stopped doing so for side sessions, a plain session and
# an /ai-dlc-update session were each forced to continue three times per turn end, by a reason
# that tells them to touch the project-wide flag -- which pauses the real lead. All four cells
# below are flag DOWN with a snapshot present, the configuration where Check 2a is the only
# difference between an allow and the default block. Each is presence-shaped on its own side.
blocked() { jq -e '.decision=="block"' < "$ROOT/out-$1.json" >/dev/null 2>&1; }
drive s1 "$ROOT/plain.jsonl" 0 1
if ! blocked s1 && logged s1 '^- This session.s transcript.s last ai-dlc marker: none; stop allowed$'; then
  ok "S1 a plain session (no ai-dlc marker) may stop, and ALLOWED_NOT_AIDLC_SESSION names why"
else
  bad "S1 a session that never invoked /ai-dlc was BLOCKED (or allowed with no record): $(cat "$ROOT/out-s1.json") — every side session in a project with a live pipeline is forced to continue and told to pause the lead"
fi
drive s2 "$ROOT/updater.jsonl" 0 1
if ! blocked s2 && logged s2 '^- This session.s transcript.s last ai-dlc marker: ai-dlc-update; stop allowed$'; then
  ok "S2 an /ai-dlc-update session (last marker) may stop"
else
  bad "S2 the updater session was BLOCKED (or allowed with no record): $(cat "$ROOT/out-s2.json") — a pull is forced to continue as though it were the lead"
fi
drive s3 "$ROOT/noq.jsonl" 0 1
if blocked s3 && ! logged s3 'ALLOWED_NOT_AIDLC_SESSION'; then
  ok "S3 the /ai-dlc lead, flag down, is still BLOCKED (Rule 3 holds for the lead)"
else
  bad "S3 the /ai-dlc lead was allowed to stop with the flag down: $(cat "$ROOT/out-s3.json") — Check 2a is acquitting the session it exists to leave alone"
fi
drive s4 "$ROOT/no-such-transcript.jsonl" 0 1
if blocked s4 && ! logged s4 'ALLOWED_NOT_AIDLC_SESSION'; then
  ok "S4 an unreadable transcript keeps today's answer: BLOCKED"
else
  bad "S4 a Stop whose transcript cannot be read was ALLOWED: $(cat "$ROOT/out-s4.json") — a lost transcript path now lets a stalled lead end its turn"
fi

# --- P1-P6: a DECISION PENDING block whose token joins one open entry stops the warning ----------
# The entries are written in the shape escalations.md gives (## header, **Status:** line,
# **Decision/Question:** line, **Veto window:** line). Each silent arm has a firing twin one property
# apart, and every case ends on a `?` so the base predicate fires on all of them.
DASH="$(printf '\342\200\224')"
mkentry() { # <file> <status> <window text>
  { echo "# Pending escalations"; echo ""
    echo "## [S308-1] lead - 2026-11-20 10:00"
    echo "**Status:** $2"
    echo "**Decision/Question:** source: recommendation -- keep the 30-day window"
    echo "**Veto window:** $3"
    echo ""; } > "$1"
}
mkentry "$ROOT/p-open.md" DECIDED_AUTONOMOUSLY "open $DASH DP-308-1"
mkentry "$ROOT/p-closed.md" DECIDED_AUTONOMOUSLY "closed $DASH _bmad-output/operator-requests-history.md:## 2026-11-20 -- /ai-dlc"
mkentry "$ROOT/p-other.md" DECIDED_AUTONOMOUSLY "open $DASH DP-308-2"
{ cat "$ROOT/p-open.md"; sed -n '3,$p' "$ROOT/p-open.md"; } > "$ROOT/p-two.md"

drive p1 "$ROOT/dpopen.jsonl" 1 0 "$HOOK" "$ROOT/p-open.md"
haskey p1 systemMessage \
  && bad "P1 a headed DECISION PENDING block with one open entry still raised the prose-question warning" \
  || ok "P1 headed block + one open entry (flag UP) -> no systemMessage"
logged p1 '^## .*-- ALLOWED_BY_PAUSE$' \
  && ok "P1 control: the hook reached Check 1 and allowed the stop (the silence is a verdict)" \
  || bad "P1 HARNESS BROKEN — no ALLOWED_BY_PAUSE row"
logged p1 '^## .*-- PAUSE_QUESTION_IN_PROSE$' \
  && bad "P1 PAUSE_QUESTION_IN_PROSE was logged for a joined open decision" \
  || ok "P1 no PAUSE_QUESTION_IN_PROSE row"

drive p1b "$ROOT/dpopen.jsonl" 0 1 "$HOOK" "$ROOT/p-open.md"
case "$(reason p1b)" in
  *"$RULE11"*) bad "P1b flag DOWN: the Rule 11(a) paragraph rode on the block reason of a joined open decision" ;;
  *) ok "P1b flag DOWN + open entry -> block reason carries no Rule 11(a) paragraph" ;;
esac
blocked p1b && ok "P1b the default block verdict is unchanged (no new stop-allow branch)" \
  || bad "P1b the verdict is no longer block: $(cat "$ROOT/out-p1b.json")"
case "$(reason p1b)" in
  *"Pipeline is active. You ended your turn without a tool call."*) ok "P1b the standing block reason is intact" ;;
  *) bad "P1b the standing block reason is gone" ;;
esac

drive p2 "$ROOT/dpnohead.jsonl" 1 0 "$HOOK" "$ROOT/p-open.md"
haskey p2 systemMessage \
  && ok "P2 an UNHEADED question with an open entry on disk -> still fires" \
  || bad "P2 an unheaded question went silent: the join keys on the entry, not on the heading"
drive p3 "$ROOT/dpopen.jsonl" 1 0 "$HOOK" "$ROOT/p-other.md"
haskey p3 systemMessage \
  && ok "P3 headed block, no entry for ITS token -> fires" \
  || bad "P3 a headed block with no recorded decision went silent"
drive p3b "$ROOT/dpopen.jsonl" 1 0
haskey p3b systemMessage \
  && ok "P3b headed block, pending.md absent -> fires (fail closed)" \
  || bad "P3b a missing pending.md silenced the warning"
drive p4 "$ROOT/dpopen.jsonl" 1 0 "$HOOK" "$ROOT/p-closed.md"
haskey p4 systemMessage \
  && ok "P4 stale: same token, window closed -> fires" \
  || bad "P4 a closed window still silences the warning"
drive p5 "$ROOT/dptrail.jsonl" 1 0 "$HOOK" "$ROOT/p-open.md"
haskey p5 systemMessage \
  && ok "P5 a different trailing question after the block -> fires" \
  || bad "P5 a trailing question after the block went silent"
drive p6 "$ROOT/dpopen.jsonl" 1 0 "$HOOK" "$ROOT/p-two.md"
haskey p6 systemMessage \
  && ok "P6 two entries naming the token -> fires (fail closed)" \
  || bad "P6 two matching entries went silent"

# --- T1-T3: the TIMED DECISION PENDING heading joins only with a Proceeds-at line AND a live wait-beat lease ----------
# Seeded with the pause flag UP: with the flag down a live lease exits at Check 2b first, so a flag-down world would pass
# vacuously. T1 is silent; T2 drops the lease and T3 the Proceeds-at line, one property apart, and both still warn.
mkentry "$ROOT/t-open.md" DECIDED_AUTONOMOUSLY "open $DASH DP-308-1"
printf '**Proceeds at:** 2026-11-20T14:30:00Z\n' >> "$ROOT/t-open.md"
drive t1 "$ROOT/dptimed.jsonl" 1 0 "$HOOK" "$ROOT/t-open.md" lease
if ! haskey t1 systemMessage && logged t1 '^## .*-- ALLOWED_BY_PAUSE$'; then
  ok "T1 timed heading + one open entry with Proceeds at + a live lease (flag UP) -> allowed, no systemMessage"
else bad "T1 the timed DECISION PENDING block with its entry and a live beat still warned, or the stop was not allowed: $(cat "$ROOT/out-t1.json")"; fi
drive t2 "$ROOT/dptimed.jsonl" 1 0 "$HOOK" "$ROOT/t-open.md"
haskey t2 systemMessage \
  && ok "T2 the same timed block with NO lease -> still warns (nothing wakes the lead at the stated time)" \
  || bad "T2 a timed block with no live beat went silent"
drive t3 "$ROOT/dptimed.jsonl" 1 0 "$HOOK" "$ROOT/p-open.md" lease
haskey t3 systemMessage \
  && ok "T3 the timed block with a live lease but no Proceeds at line in the entry -> still warns" \
  || bad "T3 a timed block whose entry carries no Proceeds at line went silent"

# --- D1-D9: THE DUE ARM. An open timed entry whose Proceeds-at has passed, with no Proceeded line, blocks the Stop once
# and names its id. Fixed past and far-future times: no verdict reads the clock near a threshold. Every silent cell is one
# property from D1 and asserts the verdict the Stop reached instead.
due() { jq -e '.decision=="block"' < "$ROOT/out-$1.json" >/dev/null 2>&1 && logged "$1" '^## .*-- TIMED_DECISION_DUE$'; }
due_quiet() { # <case> <why>: the due arm said nothing and the default block still answered
  if blocked "$1" && ! logged "$1" '^## .*-- TIMED_DECISION_DUE$' && case "$(reason "$1")" in *"Pipeline is active. You ended your turn"*) true ;; *) false ;; esac; then ok "$2"
  else bad "$2 -- $(cat "$ROOT/out-$1.json")"; fi; }
drive d1 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-open.md"
if due d1; then case "$(reason d1)" in
  *"DP-308-1"*"unless the operator has answered THIS decision"*) ok "D1 a due timed entry with no Proceeded line -> BLOCKED, naming DP-308-1 and the operator-answer exception" ;;
  *) bad "D1 the due block does not name the decision or its exception: $(reason d1)" ;; esac
else bad "D1 a due timed entry did not block the Stop: $(cat "$ROOT/out-d1.json")"; fi
STOP_ACTIVE=true; drive d2 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-open.md"; STOP_ACTIVE=false
due_quiet d2 "D2 stop_hook_active true (the forced turn) -> the due arm is silent: it blocks once"
{ cat "$ROOT/t-open.md"; printf '**Proceeded:** 2026-11-20T14:31:00Z\n'; } > "$ROOT/t-done.md"
drive d3 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-done.md"
due_quiet d3 "D3 the same entry with a Proceeded line -> silent"
{ cat "$ROOT/t-open.md"; printf '**Act check:** 2026-11-20T14:31:00Z MATCH git push\n'; } > "$ROOT/t-act.md"
drive d3b "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-act.md"
due_quiet d3b "D3b the same entry whose act was checked and run -> silent"
sed 's/^\*\*Proceeds at:.*/**Proceeds at:** half past two/' "$ROOT/t-open.md" > "$ROOT/t-bad.md"
drive d4 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-bad.md"
due_quiet d4 "D4 an unparseable Proceeds at -> silent"
sed 's/^\*\*Proceeds at:.*/**Proceeds at:** 2999-01-01T00:00:00Z/' "$ROOT/t-open.md" > "$ROOT/t-later.md"
drive d5 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-later.md"
due_quiet d5 "D5 a Proceeds at still ahead -> silent"
drive d6 "$ROOT/noq.jsonl" 1 0 "$HOOK" "$ROOT/t-open.md"
h13_none() { ! blocked "$1" && logged "$1" '^## .*-- ALLOWED_BY_PAUSE$' && ! logged "$1" '^## .*-- TIMED_DECISION_DUE$'; }
h13_none d6 && ok "D6 the pause flag is up with no series-stop text -> allowed by pause: an operator's pause wins" \
  || bad "D6 a due decision overrode a pause: $(cat "$ROOT/out-d6.json")"
STOP_FLAG="CAPPED: s308-prd-adversarial-p3.md"; STOP_ROWS="USER_PAUSE ADVERSARIAL_STOP"
drive d7 "$ROOT/noq.jsonl" 0 0 "$HOOK" "$ROOT/t-open.md"
due d7 && ok "D7 the flag holds the series-stop text and no pause followed that stop -> BLOCKED (its adjudication is what is due)" \
  || bad "D7 a series stop's own flag silenced its due decision: $(cat "$ROOT/out-d7.json")"
STOP_ROWS="ADVERSARIAL_STOP USER_PAUSE"
drive d7b "$ROOT/noq.jsonl" 0 0 "$HOOK" "$ROOT/t-open.md"
h13_none d7b && ok "D7b twin: the operator paused after that stop -> allowed by pause" \
  || bad "D7b an operator pause behind a series stop did not win: $(cat "$ROOT/out-d7b.json")"
STOP_FLAG=""; STOP_ROWS=""
mkentry "$ROOT/t-second.md" DECIDED_AUTONOMOUSLY "open $DASH DP-308-2"
{ cat "$ROOT/t-done.md"; sed -n '3,$p' "$ROOT/t-second.md"; printf '**Proceeds at:** 2026-11-20T15:00:00Z\n'; } > "$ROOT/t-both.md"
drive d8 "$ROOT/noq.jsonl" 0 1 "$HOOK" "$ROOT/t-both.md"
if due d8; then case "$(reason d8)" in *DP-308-1*) bad "D8 the block names a decision already proceeded on: $(reason d8)" ;;
  *DP-308-2*) ok "D8 two entries, the first proceeded and the second due -> BLOCKED, naming only DP-308-2" ;; *) bad "D8 the block names neither: $(reason d8)" ;; esac
else bad "D8 the due entry behind a proceeded one was missed: $(cat "$ROOT/out-d8.json")"; fi
drive d9 "$ROOT/h13plain.jsonl" 0 1 "$HOOK" "$ROOT/t-open.md"
if ! blocked d9 && logged d9 'ALLOWED_NOT_AIDLC_SESSION' && ! logged d9 '^## .*-- TIMED_DECISION_DUE$'; then ok "D9 a session with no /ai-dlc marker -> allowed, the due arm silent"
else bad "D9 the due arm spoke to a session that is not the lead: $(cat "$ROOT/out-d9.json")"; fi

# --- H1-H13: THE PAUSE-TURN ARM. The lead touched the pause flag this turn and the reply names no operator action:
# the Stop is BLOCKED ONCE. Every silent cell is one property away from H1 and asserts the stop was allowed by pause.
h13_blocked() { jq -e '.decision=="block"' < "$ROOT/out-$1.json" >/dev/null 2>&1 && logged "$1" '^## .*-- PAUSE_WITHOUT_OPERATOR_ACTION$'; }
h13_quiet() { # <case> <why>
  if ! blocked "$1" && logged "$1" '^## .*-- ALLOWED_BY_PAUSE$' && ! logged "$1" '^## .*-- PAUSE_WITHOUT_OPERATOR_ACTION$'; then ok "$2"
  else bad "$2 -- the stop was blocked or not allowed by pause: $(cat "$ROOT/out-$1.json")"; fi; }
drive h1 "$ROOT/h13fire.jsonl" 1 0
if h13_blocked h1; then ok "H1 the lead touched the flag this turn and named no operator action -> BLOCKED, PAUSE_WITHOUT_OPERATOR_ACTION logged"
else bad "H1 the pause-turn arm did not block its own subject: $(cat "$ROOT/out-h1.json")"; fi
case "$(reason h1)" in
  *"Operator action:"*"(Recommended)"*|*"(Recommended)"*"Operator action:"*) ok "H1 the reason names both ways out: an AskUserQuestion badged (Recommended), or an Operator action: line" ;;
  *) bad "H1 the block reason does not say how to comply: $(reason h1)" ;;
esac
logged h1 '^## .*-- ALLOWED_BY_PAUSE$' && bad "H1 an ALLOWED_BY_PAUSE row was written beside the block" || ok "H1 no ALLOWED_BY_PAUSE row beside the block"
STOP_ACTIVE=true; drive h2 "$ROOT/h13fire.jsonl" 1 0; STOP_ACTIVE=false
h13_quiet h2 "H2 stop_hook_active true (the forced turn) -> allowed: the block fires once"
drive h3 "$ROOT/h13opaction.jsonl" 1 0
h13_quiet h3 "H3 a final line opening Operator action: -> allowed"
drive h4 "$ROOT/h13resume.jsonl" 1 0
h13_quiet h4 "H4 a final /ai-dlc resume block closed by ---- -> allowed"
{ cat "$ROOT/h13resume.jsonl"; printf '%s\n' "$BLOB"; } > "$ROOT/h13resumeblob.jsonl"
drive h4c "$ROOT/h13resumeblob.jsonl" 1 0
h13_quiet h4c "H4c the same reply followed by an api-request-blob user copy -> allowed (the copy does not hide the reply)"
drive h4b "$ROOT/h13resline.jsonl" 1 0
h13_quiet h4b "H4b a final line naming /ai-dlc resume, no fence after it -> allowed"
drive h5 "$ROOT/h13lastq.jsonl" 1 0
h13_quiet h5 "H5 a ? in the last paragraph -> allowed"
drive h6 "$ROOT/h13earlyq.jsonl" 1 0
h13_blocked h6 && ok "H6 twin: a ? in an EARLIER paragraph only -> still BLOCKED" \
  || bad "H6 a ? outside the last paragraph exempted the turn: $(cat "$ROOT/out-h6.json")"
drive h7 "$ROOT/h13plain.jsonl" 1 0
h13_quiet h7 "H7 the same turn in a session with no /ai-dlc marker -> allowed"
drive h8 "$ROOT/h13bg.jsonl" 1 0
h13_quiet h8 "H8 a run_in_background Bash of the lead's with no task-notification yet -> allowed"
drive h9 "$ROOT/h13notouch.jsonl" 1 0
h13_quiet h9 "H9 the same reply with no flag touch in the turn -> allowed (the arm keys on the lead's touch)"
drive h10 "$ROOT/h13oldbg.jsonl" 1 0
h13_blocked h10 && ok "H10 twin of H8: the never-notified background Bash was launched in an EARLIER turn -> still BLOCKED" \
  || bad "H10 a background job from an earlier turn exempted this turn: $(cat "$ROOT/out-h10.json")"
drive h11 "$ROOT/h13readflag.jsonl" 1 0
h13_quiet h11 "H11 the lead only READ the flag ([ -f ... ]) -> allowed (a read is not a touch)"
drive h12 "$ROOT/h13deepbad.jsonl" 1 0
h13_quiet h12 "H12 an unparseable line beyond the 200-record tail: the full parse fails -> allowed (fail-open)"
drive h12ok "$ROOT/h13deepok.jsonl" 1 0
h13_blocked h12ok && ok "H12 twin: the same file without the bad line -> BLOCKED (the full parse was reached)" \
  || bad "H12 twin: the padded firing turn did not block, so H12 proves nothing: $(cat "$ROOT/out-h12ok.json")"
if [ -n "$HO" ]; then
  echo "HERMETIC-CONSUMED core/schemas/harness-origin.json"
  drive h13 "$ROOT/h13hookfb.jsonl" 1 0 "$HOOK" "" "" ho
  h13_blocked h13 && ok "H13 a flag write, then a Stop-hook feedback record, then a stop naming no action -> BLOCKED (feedback opens no turn for the write scan)" \
    || bad "H13 a Stop-hook feedback record hid the lead's flag write: $(cat "$ROOT/out-h13.json")"
  drive h13d "$ROOT/h13hookctx.jsonl" 1 0 "$HOOK" "" "" ho
  h13_blocked h13d && ok "H13 a flag write, then a record holding only hook-injected <system-reminder> context -> BLOCKED (no turn opens)" \
    || bad "H13 a hook-injected context record hid the lead's flag write: $(cat "$ROOT/out-h13d.json")"
  drive h13b "$ROOT/h13opprompt.jsonl" 1 0 "$HOOK" "" "" ho
  h13_quiet h13b "H13 twin: the record after the write is an operator prompt -> allowed (the write was the previous turn's)"
  drive h13c "$ROOT/h13notif.jsonl" 1 0 "$HOOK" "" "" ho
  h13_quiet h13c "H13 twin: the record after the write is a task-notification -> allowed (a notification opens a turn)"
else
  bad "H13 the harness-origin declaration (schemas/harness-origin.json) was not found beside the hook"
fi

# --- the cli cells (cells.decl): the hook started as a PROGRAM once per distinct outcome -----------------------
# The hook exits 0 on every path; its outcomes are a block verdict, an allow carrying an operator systemMessage, and
# a silent allow. Each is started as FXCELL=<id> bash "$HOOK" on a seeded project and compared with the in-process
# call on another copy of it: stdout, stderr, exit and the project tree (timestamps and the copy's path normalised).
# Each cell asserts its own outcome, so two runs that both did nothing cannot read as equal.
EQ="$ROOT/eq"; rm -rf "$EQ"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir $EQ" >&2; exit 2; }
proj_sig() { # <dir> -> the tree's file list and contents, timestamps and the dir path normalised
  ( cd "$1" && find . -type f | sort | while read -r f; do printf '== %s\n' "$f"; cat "$f"; done ) \
    | sed -E -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+Z?/TS/g' -e 's/^TS [0-9a-f]{16}$/TS NONCE/' -e 's/[0-9]{10}/EPOCH/g' -e "s|$1|DIR|g"
}
cli_cell() { # <id> <transcript> <flag> <snapshot> <outcome test on $EQ/<id>/cl.out> <outcome words>
  local id="$1" ip="$EQ/$1/ip" cl="$EQ/$1/cl" pl
  mkdir -p "$EQ/$id" && mkproj "$ip" "$3" "$4" && mkproj "$cl" "$3" "$4" || { bad "$id: could not seed the project"; return; }
  pl="$(jq -nc --arg t "$2" --arg s "fx-$id" '{transcript_path:$t,session_id:$s}')"
  printf '%s' "$pl" | CLAUDE_PROJECT_DIR="$ip" AI_DLC_PAUSE_ROUTING_SCHEMA="${SCHEMA:-}" inproc_run "$HOOK" hkcont_main > "$EQ/$id/ip.out" 2> "$EQ/$id/ip.err"; echo "$?" > "$EQ/$id/ip.rc"
  printf '%s' "$pl" | CLAUDE_PROJECT_DIR="$cl" AI_DLC_PAUSE_ROUTING_SCHEMA="${SCHEMA:-}" FXCELL="$id" bash "$HOOK" > "$EQ/$id/cl.out" 2> "$EQ/$id/cl.err"; echo "$?" > "$EQ/$id/cl.rc"
  proj_sig "$ip" > "$EQ/$id/ip.sig"; proj_sig "$cl" > "$EQ/$id/cl.sig"
  if cmp -s "$EQ/$id/ip.out" "$EQ/$id/cl.out" && cmp -s "$EQ/$id/ip.err" "$EQ/$id/cl.err" && cmp -s "$EQ/$id/ip.rc" "$EQ/$id/cl.rc" \
     && cmp -s "$EQ/$id/ip.sig" "$EQ/$id/cl.sig" && [ "$(cat "$EQ/$id/cl.rc")" = 0 ] && [ -s "$EQ/$id/cl.sig" ] && eval "$5"; then
    ok "$id: the program $6 exactly as the in-process call does (stdout, stderr, exit 0 and the project tree)"
  else
    bad "$id: the program and the in-process call differ, or the outcome is not: $6"
  fi
}
cli_cell cli-block "$ROOT/noq.jsonl" 0 1 \
  'jq -e ".decision==\"block\"" "$EQ/$id/cl.out" >/dev/null 2>&1' "blocks the stop with a decision on stdout"
cli_cell cli-warn "$ROOT/fire.jsonl" 1 0 \
  'jq -e "has(\"systemMessage\") and (has(\"decision\")|not)" "$EQ/$id/cl.out" >/dev/null 2>&1' "allows the stop with an operator systemMessage and no decision"
cli_cell cli-allow "$ROOT/fire.jsonl" 0 0 \
  '[ ! -s "$EQ/$id/cl.out" ]' "allows the stop silently with no pipeline"

rm -rf "$ROOT"
echo ""
report_end pause-question-in-prose
