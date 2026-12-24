#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# inflight-row-hook/run.sh -- drive the REAL ai-dlc-inflight-row.sh hook and the waiter's armed
# `--dispatch` row write over seeded worlds, and prove each writes the In-Flight Teammates row the
# lead used to write by hand, and writes nothing where it must not.
#
# THE SUBJECT. A PostToolUse `Agent|Task` payload that launched a background teammate makes the hook
# add `<agentId> <toolu_id> | <role> | <deliverable> | <dispatched-at> | in-flight`, the stamp copied
# from the spawn ledger by `wait-for-deliverable.sh --dispatch-ts`, never read off a clock. A
# SubagentStop whose deliverable is on disk flips the row to `delivered-reachable`, and so does a
# waiter beat armed with `--dispatch <id>` that says DELIVERED. Every write goes through
# snapshot-update.sh. A check that cannot fire reads exactly like one that passed, so every
# no-write arm asserts BOTH the exit code AND that the snapshot is byte-identical, and every
# write arm asserts the exact row line.
#
# THE WORLD is a consumer layout built once and copied per cell: the hook's siblings under
# scripts/ai-dlc/, the step file the era gate reads under .claude/skills/ai-dlc/steps/, a spawn
# ledger whose first row is an epoch row that is NOT the dispatch under test, and a dispatch row
# stamped 2026-11-01T10:00:00Z -- a ts that is not now, so a clock stamp differs from it.
#
# ARMS (each a CELL: it takes a program and answers pass or fail)
#   DISPATCH    async_launched, brief carrying ``Deliverable: write `x/y.md` in your worktree``
#               -> exit 0 and exactly the row `a0123456789abcdef toolu_01abc | dev | x/y.md |
#               2026-11-01T10:00:00Z | in-flight`: agent cell `<agentId> <toolu_id>`, stamp
#               byte-equal to the ledger ts. Era gate, new era: the real step file is installed.
#   ERAOLD      the installed _gate-procedures.md WITHOUT the era sentence -> exit 0, file unchanged
#   NESTED      a payload `agent_id` (an Agent call made inside a subagent) -> exit 0, unchanged
#   UPDATER     an /ai-dlc-update transcript_path -> exit 0, nothing printed, unchanged (twin LEADTR: /ai-dlc writes)
#   NOLEDGER    a tool_use_id with no spawn-ledger row -> exit 0, unchanged
#   DLPARSE     a Deliverable line naming two `.md` paths -> the FIRST path-shaped token, x/y.md
#   DLFALL      no Deliverable line -> the ledger row's mark_file, m/k.md
#   NODL        no Deliverable line and no mark_file -> exit 2, stderr names `--row-add`, unchanged
#   ROWDIFF     a seeded row carrying the dispatch's toolu_ id with DIFFERENT cells (first word not the agentId) ->
#               the hook's --row-add is refused by snapshot-update.sh, exit 2, stderr names --row-replace
#               (not the looping --row-add), unchanged
#   SUBSTOP     SubagentStop, deliverable on disk -> exit 0, NOTHING printed, row delivered-reachable
#   SUBSTOPABS  SubagentStop, deliverable absent -> exit 0, nothing printed, file unchanged
#   WSTATUS     waiter `--status --dispatch toolu_01abc x/y.md` -> says DELIVERED, file unchanged
#   WDTS        waiter `--dispatch-ts toolu_01abc` -> prints the ledger ts, file unchanged
#   WBEAT       waiter beat `--dispatch toolu_01abc x/y.md` -> DELIVERED, row delivered-reachable
#   WBEATOLD    the same armed beat in the OLD era (step file without the era sentence) over a
#               hand-written row whose first word is the bare agentId -> DELIVERED, file unchanged
#
# IN PROCESS. Every cell drives the hook (ifrow_main) and the waiter (wfd_beat_main) through inproc_run (lib/inproc.sh);
# the hook still starts snapshot-update.sh and the waiter's --dispatch-ts as child programs. The hook and the waiter are
# started as programs only for the five cli cells of cells.decl (cli-dispatch, cli-nodl, cli-nested, cli-wdts, cli-wbeat),
# each on a twin world seeded alike and compared with the in-process answer: stdout, stderr, exit status and the snapshot.
#
# CLOCK AND BACKGROUND, per arm. No arm runs a background process. No arm reads the clock for its
# verdict: the stamp compared is the seeded ledger ts, and AI_DLC_SNAPSHOT_NOW_EPOCH pins the stamp
# check's "now" to 2030-01-01. The waiter beat delivers on its FIRST check (the file's mtime is past
# the 2026-11-01 join epoch and no --complete is armed), so it never sleeps on a poll.
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_CODE_SESSION_ID CLAUDE_PROJECT_DIR

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
pick() { local c; for c in "$@"; do [ -f "$c" ] && { printf '%s' "$c"; return 0; }; done; return 1; }
HOOK="$(pick "$ROOT/core/hooks/ai-dlc-inflight-row.sh" "$ROOT/.claude/hooks/ai-dlc-inflight-row.sh")" \
  || { echo "FIXTURE ERROR: ai-dlc-inflight-row.sh not found in either layout" >&2; exit 2; }
SDIR=""
for d in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  [ -f "$d/wait-for-deliverable.sh" ] && [ -f "$d/snapshot-update.sh" ] && { SDIR="$d"; break; }
done
[ -n "$SDIR" ] || { echo "FIXTURE ERROR: wait-for-deliverable.sh and snapshot-update.sh not found together in either layout" >&2; exit 2; }
WFD="$SDIR/wait-for-deliverable.sh"
GATEPROC="$(pick "$ROOT/core/skills/ai-dlc/steps/_gate-procedures.md" "$ROOT/.claude/skills/ai-dlc/steps/_gate-procedures.md")" \
  || { echo "FIXTURE ERROR: _gate-procedures.md not found in either layout" >&2; exit 2; }
SIBS="snapshot-update.sh validate-artifact-budget.sh wait-for-deliverable.sh validate-adversarial-convergence.sh merge-adversarial-shards.sh wfd-start-of.sh"
for f in $SIBS; do [ -f "$SDIR/$f" ] || { echo "FIXTURE ERROR: $SDIR/$f is absent; the hook and the waiter run it as a sibling" >&2; exit 2; }; done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/inflight-row-hook.XXXXXX")" || exit 2
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
# Pre-wrap gate: a consumer can receive this fixture one pull before the wrapped hook or waiter, and sourcing a pre-wrap
# program would run its whole body in this shell. Nothing below sources or runs either before this line.
_pre=""
ifr_halves() { # ifr_halves <file> <entry>: a subject with neither half joins _pre; exactly one half FAILs
  grep -qxF "$2() {" "$1"; _wd=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; _wg=$?
  if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then echo "FIXTURE ERROR: cannot read $1" >&2; exit 2; fi
  case "$_wd$_wg" in # grep exits: 0 present, 1 absent
    00) : ;;
    11) _pre="$_pre $1" ;;
    *) bad "$1 carries one half of the in-process wrap ($2 line, column-0 source guard, 0 = present: $_wd$_wg) -- a respelled subject this fixture cannot drive"
       report_end inflight-row-hook; exit 1 ;;
  esac
}
ifr_halves "$HOOK" ifrow_main
ifr_halves "$WFD" wfd_beat_main
if [ -n "$_pre" ]; then echo "SKIP: inflight-row-hook:$_pre predate(s) the in-process wrap"; fx_skip_exit "$HERE"; fi
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$HOOK" "$WFD" "$GATEPROC"
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$SDIR/snapshot-update.sh" "$SDIR/validate-artifact-budget.sh"
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }

export AI_DLC_SNAPSHOT_NOW_EPOCH=1893456000      # 2030-01-01T00:00:00Z: the stamp check's "now", pinned
LEDGER_TS="2026-11-01T10:00:00Z"
AGENT="a0123456789abcdef"
ROW_IN="$AGENT toolu_01abc | dev | x/y.md | $LEDGER_TS | in-flight"
ROW_DR="$AGENT toolu_01abc | dev | x/y.md | $LEDGER_TS | delivered-reachable"
# The old-era hand-written row: a bare agentId first word, the shape most hand-written rows carry.
ROW_HAND="$AGENT | dev | x/y.md | $LEDGER_TS | in-flight"
SENTINEL='rows are written by the ai-dlc-inflight-row hook'

# --- the world template, built once ------------------------------------------------------------
TPL="$WORK/tpl"
mkdir -p "$TPL/.claude/skills/ai-dlc/steps" "$TPL/scripts/ai-dlc" "$TPL/_bmad-output" "$TPL/home" "$TPL/td" "$TPL/x" || exit 2
cp "$GATEPROC" "$TPL/.claude/skills/ai-dlc/steps/_gate-procedures.md" || exit 2
for f in $SIBS; do cp "$SDIR/$f" "$TPL/scripts/ai-dlc/$f" || exit 2; done
{
  printf '{"v":1,"ts":"2026-11-01T09:00:00Z","name":"epoch","role":"pm","tool_use_id":"toolu_01epoch"}\n'
  printf '{"v":1,"ts":"%s","name":"dev-1","role":"dev","tool_use_id":"toolu_01abc","mark":"--mark","mark_file":"m/k.md"}\n' "$LEDGER_TS"
  printf '{"v":1,"ts":"2026-11-01T10:05:00Z","name":"dev-2","role":"dev","tool_use_id":"toolu_01nomk"}\n'
  printf '{"v":1,"ts":"2026-11-01T10:06:00Z","name":"dev-3","role":"dev","tool_use_id":"toolu_01ph","mark":"rendered","mark_file":"<record>"}\n'
  printf '{"v":1,"ts":"2026-11-01T10:07:00Z","name":"dev-4","role":"dev","tool_use_id":"toolu_01phn","mark":"rendered","mark_file":"m/<k>.md"}\n'
} > "$TPL/_bmad-output/spawn-ledger.jsonl"
printf '{"agentType":"dev","toolUseId":"toolu_01abc"}\n' > "$TPL/td/agent-$AGENT.meta.json"
printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: implementation.md\n\n## Sprint Context\n- sprint_id: 5\n\n## In-Flight Teammates\nagent | role | deliverable | dispatched-at | status\n' \
  > "$TPL/_bmad-output/pipeline-snapshot.md"
# The old-era step file: the real one with its era sentence removed, which must change it.
grep -vF -- "$SENTINEL" "$GATEPROC" > "$WORK/gate-old.md"
n_sent="$(grep -cF -- "$SENTINEL" "$GATEPROC")" || n_sent=0
if [ "$n_sent" != 1 ] || cmp -s "$GATEPROC" "$WORK/gate-old.md"; then
  echo "FIXTURE BROKEN: the installed _gate-procedures.md carries the era sentence $n_sent time(s), not once on one line; the era arms cannot be built" >&2; exit 2
fi

# mkworld <name> [row] [deliverable 0|1] [old-era 0|1] -> a fresh copy of the template; prints its path
mkworld() {
  local w="$WORK/w-$1"
  cp -R "$TPL" "$w" || { echo "FIXTURE BROKEN: cannot copy the world template" >&2; exit 2; }
  [ -z "${2:-}" ] || printf '%s\n' "$2" >> "$w/_bmad-output/pipeline-snapshot.md"
  [ "${3:-0}" = 1 ] && printf 'the deliverable\n' > "$w/x/y.md"
  [ "${4:-0}" = 1 ] && cp "$WORK/gate-old.md" "$w/.claude/skills/ai-dlc/steps/_gate-procedures.md"
  printf '%s' "$w"
}
post() { # <status> <tool_use_id> <prompt> [agent_id] [transcript_path] -> a PostToolUse Agent payload on stdout
  jq -n --arg st "$1" --arg tu "$2" --arg p "$3" --arg ag "$AGENT" --arg na "${4:-}" --arg tp "${5:-}" '
    {hook_event_name:"PostToolUse", tool_name:"Agent", session_id:"sess-fixture", tool_use_id:$tu,
     tool_input:{prompt:$p, subagent_type:"dev"}, tool_response:{status:$st, agentId:$ag}}
    + (if $na == "" then {} else {agent_id:$na, agent_type:"dev"} end)
    + (if $tp == "" then {} else {transcript_path:$tp} end)'
}
stop_payload() { jq -n --arg ag "$AGENT" '{hook_event_name:"SubagentStop", session_id:"sess-fixture", agent_id:$ag, agent_transcript_path:""}'; }

RC=""; OUT=""; ERR=""
# hook <program> <world> <tag> <payload>: one in-process pass of the hook (ifrow_main); <tag> names the cell for the reader
# Under a counted run each pass first appends an `#inproc` parent marker (id i<pid>.h<n>, the previous FXCOUNT_PARENT, the hook's
# path) and exports FXCOUNT_PARENT as that id inside its own subshell, so the waiter the hook starts as a program from the world's
# installed scripts/ai-dlc/ names the pass as its parent and is covered by cells.decl's nested row. Every in-process hook pass is
# this one, so the markers equal the hook's .inproc rows (the judge's marker-row equality).
# The id's counter lives in $WORK/.ifn (builtins only), so a pass inside a command substitution never reuses an id.
hook() {
  local pr="$1" w="$2" n=0
  if [ -n "${FXCOUNT_LOG:-}" ]; then
    [ -f "$WORK/.ifn" ] && read -r n < "$WORK/.ifn"; n=$((n + 1)); printf '%s\n' "$n" > "$WORK/.ifn"
  fi
  printf '%s' "$4" | ( cd "$w" || exit 125
    if [ -n "${FXCOUNT_LOG:-}" ]; then
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.h$n" "${FXCOUNT_PARENT:-}" "$pr" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.h$n"
    fi
    HOME="$w/home" AI_DLC_PROJECT_ROOT="$w" inproc_run "$pr" ifrow_main > "$w/.out" 2> "$w/.err" ); RC=$?
  OUT="$(cat "$w/.out")"; ERR="$(cat "$w/.err")"
}
# waiter <program> <world> <tag> <argv...>: one in-process pass of the waiter (wfd_beat_main). It reads its AI_DLC_* tuning when
# it is sourced, so it is sourced afresh per call (INPROC_LOADED empty: the copy is sourced in the subshell and logged as a pass of
# <program>). Every call here delivers on its first check, so none sleeps.
# Under a counted run it appends an `#inproc` marker for the waiter (id i<pid>.w<n>) the way hook() does, so the snapshot-update.sh
# the pass starts names the pass as its parent; every in-process waiter pass is this one, so the markers equal its .inproc rows.
waiter() {
  local pr="$1" w="$2" n=0; shift 3
  if [ -n "${FXCOUNT_LOG:-}" ]; then
    [ -f "$WORK/.ifn" ] && read -r n < "$WORK/.ifn"; n=$((n + 1)); printf '%s\n' "$n" > "$WORK/.ifn"
  fi
  ( if [ -n "${FXCOUNT_LOG:-}" ]; then
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.w$n" "${FXCOUNT_PARENT:-}" "$pr" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.w$n"
    fi
    cd "$w" && HOME="$w/home" AI_DLC_PROJECT_ROOT="$w" AI_DLC_TEAMMATE_DIR="$w/td" \
      AI_DLC_WAIT_BEAT_SECS=2 AI_DLC_WAIT_POLL_SECS=1 AI_DLC_WAIT_MARGIN_SECS=1 INPROC_LOADED="" \
      inproc_run "$pr" wfd_beat_main "$@" > "$w/.out" 2> "$w/.err" ); RC=$?
  OUT="$(cat "$w/.out")"; ERR="$(cat "$w/.err")"
}
# The cli cells: the same call as a PROGRAM, tagged FXCELL=<tag>, on a twin world.
hook_cli() { # <world> <tag> <payload>
  printf '%s' "$3" | ( cd "$1" && HOME="$1/home" AI_DLC_PROJECT_ROOT="$1" FXCELL="$2" bash "$HOOK" > "$1/.out" 2> "$1/.err" ); RC=$?
  OUT="$(cat "$1/.out")"; ERR="$(cat "$1/.err")"
}
waiter_cli() { # <world> <tag> <argv...>
  local w="$1" tag="$2"; shift 2
  ( cd "$w" && HOME="$w/home" AI_DLC_PROJECT_ROOT="$w" AI_DLC_TEAMMATE_DIR="$w/td" \
      AI_DLC_WAIT_BEAT_SECS=2 AI_DLC_WAIT_POLL_SECS=1 AI_DLC_WAIT_MARGIN_SECS=1 FXCELL="$tag" \
      bash "$WFD" "$@" > "$w/.out" 2> "$w/.err" ); RC=$?
  OUT="$(cat "$w/.out")"; ERR="$(cat "$w/.err")"
}
snap() { printf '%s' "$1/_bmad-output/pipeline-snapshot.md"; }
rows_of() { grep -c '^a[0-9a-f]* toolu_' "$(snap "$1")"; }

BRIEF_DEV=$'You are the dev.\nDeliverable: write `x/y.md` in your worktree\nClose with the seal line.'
BRIEF_TWO=$'You are the dev.\nDeliverable: write `x/y.md` in your worktree, beside its draft x/draft.md\nClose with the seal line.'
BRIEF_NONE=$'You are the dev. Write your findings where the mark says.'

# cell <CELL> <hook program> <waiter program> <tag> -> 0 GREEN, 1 RED; CELL_MSG carries a failure.
CELL_MSG=""
cell() {
  local c="$1" hp="$2" wp="$3" t="$4" w cs
  CELL_MSG=""
  case "$c" in
    DISPATCH)
      w="$(mkworld "$t-dispatch")"
      hook "$hp" "$w" "$t.dispatch" "$(post async_launched toolu_01abc "$BRIEF_DEV")"
      [ "$RC" = 0 ] && [ "$(grep -cxF -- "$ROW_IN" "$(snap "$w")")" = 1 ] && [ "$(rows_of "$w")" = 1 ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w") err=$(printf '%s' "$ERR" | tr '\n' ' ')"; return 1 ;;
    ERAOLD)
      w="$(mkworld "$t-eraold" "" 0 1)"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.eraold" "$(post async_launched toolu_01abc "$BRIEF_DEV")"
      [ "$RC" = 0 ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w")"; return 1 ;;
    NESTED)
      w="$(mkworld "$t-nested")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.nested" "$(post async_launched toolu_01abc "$BRIEF_DEV" aparent00000000001)"
      [ "$RC" = 0 ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w")"; return 1 ;;
    UPDATER|LEADTR)
      # An updater-marker transcript writes no row and prints nothing; its twin, the same payload over a
      # /ai-dlc (pipeline) transcript, writes the row.
      local mk='"skill":"ai-dlc-update"'; [ "$c" = LEADTR ] && mk='"skill":"ai-dlc"'
      w="$(mkworld "$t-$c")"; cs="$(cksum < "$(snap "$w")")"
      printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{%s}}]}}\n' "$mk" > "$w/transcript.jsonl"
      hook "$hp" "$w" "$t.$(printf '%s' "$c" | tr 'A-Z' 'a-z')" "$(post async_launched toolu_01abc "$BRIEF_DEV" "" "$w/transcript.jsonl")"
      if [ "$c" = LEADTR ]; then
        [ "$RC" = 0 ] && [ "$(grep -cxF -- "$ROW_IN" "$(snap "$w")")" = 1 ] && return 0
        CELL_MSG="rc=$RC rows=$(rows_of "$w") err=$(printf '%s' "$ERR" | tr '\n' ' ')"; return 1
      fi
      [ "$RC" = 0 ] && [ -z "$OUT" ] && [ -z "$ERR" ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w") printed=[$OUT$ERR]"; return 1 ;;
    NOLEDGER)
      w="$(mkworld "$t-noledger")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.noledger" "$(post async_launched toolu_01none "$BRIEF_DEV")"
      [ "$RC" = 0 ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w")"; return 1 ;;
    DLPARSE|DLFALL)
      local br="$BRIEF_TWO" want="x/y.md"
      [ "$c" = DLFALL ] && { br="$BRIEF_NONE"; want="m/k.md"; }
      w="$(mkworld "$t-$c")"
      hook "$hp" "$w" "$t.$(printf '%s' "$c" | tr 'A-Z' 'a-z')" "$(post async_launched toolu_01abc "$br")"
      [ "$RC" = 0 ] && [ "$(grep -cxF -- "$AGENT toolu_01abc | dev | $want | $LEDGER_TS | in-flight" "$(snap "$w")")" = 1 ] && return 0
      CELL_MSG="rc=$RC row=$(grep 'toolu_01abc' "$(snap "$w")" | tr '\n' ' ')"; return 1 ;;
    NODL)
      w="$(mkworld "$t-nodl")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.nodl" "$(post async_launched toolu_01nomk "$BRIEF_NONE")"
      [ "$RC" = 2 ] && grep -qF -- "--row-add '$AGENT toolu_01nomk | dev | <deliverable path> |" <<<"$ERR" \
        && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC err=$(printf '%s' "$ERR" | head -3 | tr '\n' ' ')"; return 1 ;;
    DLPH|DLPHNEAR)
      # A ledger mark_file that is wholly an unfilled `<...>` placeholder is no deliverable (NODL's outcome);
      # its near-miss, a real path merely containing `<`, is still taken.
      local tu=toolu_01ph; [ "$c" = DLPHNEAR ] && tu=toolu_01phn
      w="$(mkworld "$t-$c")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.$(printf '%s' "$c" | tr 'A-Z' 'a-z')" "$(post async_launched "$tu" "$BRIEF_NONE")"
      if [ "$c" = DLPH ]; then
        [ "$RC" = 2 ] && grep -qF -- "--row-add '$AGENT $tu | dev | <deliverable path> |" <<<"$ERR" \
          && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
        CELL_MSG="rc=$RC row=$(grep "$tu" "$(snap "$w")" | tr '\n' ' ') err=$(printf '%s' "$ERR" | head -3 | tr '\n' ' ')"; return 1
      fi
      [ "$RC" = 0 ] && [ "$(grep -cxF -- "$AGENT $tu | dev | m/<k>.md | 2026-11-01T10:07:00Z | in-flight" "$(snap "$w")")" = 1 ] && return 0
      CELL_MSG="rc=$RC row=$(grep "$tu" "$(snap "$w")" | tr '\n' ' ')"; return 1 ;;
    ROWDIFF)
      w="$(mkworld "$t-rowdiff" "toolu_01abc | dev | other.md | $LEDGER_TS | in-flight")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.rowdiff" "$(post async_launched toolu_01abc "$BRIEF_DEV")"
      [ "$RC" = 2 ] && grep -qF -- "--row-replace" <<<"$ERR" && ! grep -qF -- "--row-add '" <<<"$ERR" \
        && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC err=$(printf '%s' "$ERR" | head -4 | tr '\n' ' ')"; return 1 ;;
    SUBSTOP|SUBSTOPABS)
      local dl=1; [ "$c" = SUBSTOPABS ] && dl=0
      w="$(mkworld "$t-$c" "$ROW_IN" "$dl")"; cs="$(cksum < "$(snap "$w")")"
      hook "$hp" "$w" "$t.$(printf '%s' "$c" | tr 'A-Z' 'a-z')" "$(stop_payload)"
      if [ "$RC" != 0 ] || [ -n "$OUT" ] || [ -n "$ERR" ]; then CELL_MSG="rc=$RC printed=[$OUT$ERR]"; return 1; fi
      if [ "$c" = SUBSTOP ]; then
        [ "$(grep -cxF -- "$ROW_DR" "$(snap "$w")")" = 1 ] && return 0
        CELL_MSG="the row was not set delivered-reachable"; return 1
      fi
      [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="the snapshot changed with the deliverable absent"; return 1 ;;
    WSTATUS|WDTS)
      w="$(mkworld "$t-$c" "$ROW_IN" 1)"; cs="$(cksum < "$(snap "$w")")"
      if [ "$c" = WSTATUS ]; then
        waiter "$wp" "$w" "$t.wstatus" --status --dispatch toolu_01abc x/y.md
        [ "$RC" = 0 ] && grep -qx 'DELIVERED x/y.md' <<<"$OUT" && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      else
        waiter "$wp" "$w" "$t.wdts" --dispatch-ts toolu_01abc
        [ "$RC" = 0 ] && [ "$OUT" = "$LEDGER_TS" ] && [ -z "$ERR" ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      fi
      CELL_MSG="rc=$RC changed=$([ "$(cksum < "$(snap "$w")")" = "$cs" ] && echo no || echo yes) out=$(printf '%s' "$OUT" | head -3 | tr '\n' ' ')"; return 1 ;;
    WBEAT)
      w="$(mkworld "$t-wbeat" "$ROW_IN" 1)"
      waiter "$wp" "$w" "$t.wbeat" --dispatch toolu_01abc x/y.md
      grep -q '^DELIVERED x/y.md' <<<"$OUT" && [ "$(grep -cxF -- "$ROW_DR" "$(snap "$w")")" = 1 ] && return 0
      CELL_MSG="rc=$RC out=$(printf '%s' "$OUT" | head -3 | tr '\n' ' ')"; return 1 ;;
    WBEATOLD)
      w="$(mkworld "$t-wbeatold" "$ROW_HAND" 1 1)"; cs="$(cksum < "$(snap "$w")")"
      waiter "$wp" "$w" "$t.wbeatold" --dispatch toolu_01abc x/y.md
      grep -q '^DELIVERED x/y.md' <<<"$OUT" && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC changed=$([ "$(cksum < "$(snap "$w")")" = "$cs" ] && echo no || echo yes) out=$(printf '%s' "$OUT" | head -3 | tr '\n' ' ')"; return 1 ;;
    BRIEFOK|BRIEFNODL|BRIEFMISS|BRIEFESC)
      # The prompt carries one `Brief: <path>` line; the Deliverable line lives only in the brief file. toolu_01nomk has
      # no mark_file, so the ledger fallback cannot stand in for the expansion.
      local bp="_bmad-output/planning-artifacts/b.md" rowb="$AGENT toolu_01nomk | dev | x/y.md | 2026-11-01T10:05:00Z | in-flight"
      w="$(mkworld "$t-$c")"; cs="$(cksum < "$(snap "$w")")"
      mkdir -p "$w/_bmad-output/planning-artifacts"
      printf '# Brief\nDeliverable: x/y.md\n' > "$w/_bmad-output/escape.md"
      case "$c" in
        BRIEFOK) printf '# Brief\nDeliverable: x/y.md\n' > "$w/$bp" ;;
        BRIEFNODL) printf '# Brief\nnothing to find\n' > "$w/$bp" ;;
        BRIEFMISS) ;;
        BRIEFESC) bp="_bmad-output/planning-artifacts/../escape.md" ;;
      esac
      hook "$hp" "$w" "$t.$(printf '%s' "$c" | tr 'A-Z' 'a-z')" "$(post async_launched toolu_01nomk "You are the dev."$'\n'"Brief: $bp")"
      if [ "$c" = BRIEFOK ]; then
        [ "$RC" = 0 ] && [ "$(grep -cxF -- "$rowb" "$(snap "$w")")" = 1 ] && return 0
        CELL_MSG="rc=$RC row=$(grep 'toolu_01nomk' "$(snap "$w")" | tr '\n' ' ') err=$(printf '%s' "$ERR" | head -2 | tr '\n' ' ')"; return 1
      fi
      [ "$RC" = 2 ] && [ "$(cksum < "$(snap "$w")")" = "$cs" ] && return 0
      CELL_MSG="rc=$RC rows=$(rows_of "$w")"; return 1 ;;
    *) echo "FIXTURE BROKEN unknown cell $c" >&2; exit 2 ;;
  esac
}

echo "inflight-row-hook:"

# --- the shipped hook and waiter -------------------------------------------------------------
say_cell() { # <cell> <ok text>
  if cell "$1" "$HOOK" "$WFD" ship; then ok "$1: $2"; else bad "$1: $CELL_MSG"; fi
}
say_cell DISPATCH "an async launch writes \`$ROW_IN\` with no lead call, stamp byte-equal to the ledger ts"
say_cell ERAOLD "with the installed step file lacking the era sentence the hook writes nothing and exits 0"
say_cell NESTED "a nested spawn (payload agent_id) writes nothing and exits 0"
say_cell UPDATER "an /ai-dlc-update transcript: the dispatch writes no row, prints nothing and exits 0"
say_cell LEADTR "the same dispatch over an /ai-dlc transcript still writes the row"
say_cell NOLEDGER "a dispatch with no spawn-ledger row writes nothing and exits 0"
say_cell DLPARSE "a Deliverable line naming two .md paths yields its FIRST path, x/y.md"
say_cell DLFALL "a brief with no Deliverable line falls back to the ledger's mark_file, m/k.md"
say_cell NODL "no Deliverable line and no mark_file: no row, exit 2, stderr names the exact --row-add call"
say_cell DLPH "a ledger mark_file that is an unfilled <record> placeholder is no deliverable: no row, exit 2, stderr names the --row-add call"
say_cell DLPHNEAR "a ledger mark_file merely containing < (m/<k>.md) is still taken as the deliverable"
say_cell ROWDIFF "an existing row with the same toolu_ id and different cells: no write, exit 2, the remedy names --row-replace and not --row-add"
say_cell SUBSTOP "SubagentStop with the deliverable on disk prints nothing and sets the row delivered-reachable"
say_cell SUBSTOPABS "SubagentStop with the deliverable absent prints nothing, exits 0 and writes nothing"
say_cell WSTATUS "the waiter's --status on a --dispatch-armed target says DELIVERED and leaves the file byte-identical"
say_cell WDTS "the waiter's --dispatch-ts prints the ledger ts and leaves the file byte-identical"
say_cell WBEAT "a --dispatch-armed beat that says DELIVERED sets the row delivered-reachable"
say_cell WBEATOLD "in the old era the same armed beat says DELIVERED and leaves the lead's bare-agentId row byte-identical"
say_cell BRIEFOK "a prompt whose Deliverable line is only in its Brief: file under planning-artifacts writes the row"
say_cell BRIEFNODL "a Brief: file with no Deliverable line writes no row (exit 2)"
say_cell BRIEFMISS "a Brief: path that does not exist writes no row (exit 2)"
say_cell BRIEFESC "a Brief: path that climbs out of planning-artifacts with .. writes no row though its target carries a Deliverable line"

# --- the cli cells (cells.decl): one program start per distinct outcome, equal to the in-process answer -----------
# Each cell seeds twin worlds alike (<id>-ip, <id>-cl), takes the in-process answer on the first and the program's on the second, and
# captures rc, stdout, stderr (the world's own path read as <W>) and the snapshot's checksum; the cell passes when all four agree.
EQ="$WORK/eq"; mkdir -p "$EQ" || exit 2
eq_cap() { # <world> <prefix>
  printf '%s' "$RC" > "$EQ/$2.rc"; printf '%s' "${OUT//$1/<W>}" > "$EQ/$2.out"; printf '%s' "${ERR//$1/<W>}" > "$EQ/$2.err"
  cksum < "$(snap "$1")" > "$EQ/$2.snap"
}
eq_same() { local x; for x in rc out err snap; do cmp -s "$EQ/$1.ip.$x" "$EQ/$1.cl.$x" || { EQ_MSG="$x differs"; return 1; }; done; return 0; }
EQ_MSG=""
eq_hook() { # <id> <payload> [mkworld args...]
  local id="$1" pl="$2" wi wc; shift 2
  wi="$(mkworld "$id-ip" "$@")"; wc="$(mkworld "$id-cl" "$@")"
  hook "$HOOK" "$wi" x "$pl"; eq_cap "$wi" "$id.ip"
  hook_cli "$wc" "$id" "$pl"; eq_cap "$wc" "$id.cl"
  EQ_W="$wc"; eq_same "$id"
}
eq_waiter() { # <id> <argv...>: the armed waiter on a world carrying the in-flight row and its deliverable
  local id="$1" wi wc; shift
  wi="$(mkworld "$id-ip" "$ROW_IN" 1)"; wc="$(mkworld "$id-cl" "$ROW_IN" 1)"
  waiter "$WFD" "$wi" x "$@"; eq_cap "$wi" "$id.ip"
  waiter_cli "$wc" "$id" "$@"; eq_cap "$wc" "$id.cl"
  EQ_W="$wc"; eq_same "$id"
}
EQ_TPL_SNAP="$(cksum < "$(snap "$TPL")")"
if eq_hook cli-dispatch "$(post async_launched toolu_01abc "$BRIEF_DEV")" && [ "$(cat "$EQ/cli-dispatch.cl.rc")" = 0 ]    && [ "$(grep -cxF -- "$ROW_IN" "$(snap "$EQ_W")")" = 1 ]; then
  ok "cli-dispatch: the program writes the in-flight row exactly as the in-process call does (rc, stdout, stderr, snapshot)"
else bad "cli-dispatch: the program and the in-process call differ, or no row ($EQ_MSG)"; fi
if eq_hook cli-nodl "$(post async_launched toolu_01nomk "$BRIEF_NONE")" && [ "$(cat "$EQ/cli-nodl.cl.rc")" = 2 ]    && grep -qF -- "--row-add '$AGENT toolu_01nomk | dev | <deliverable path> |" "$EQ/cli-nodl.cl.err" && [ "$(cat "$EQ/cli-nodl.cl.snap")" = "$EQ_TPL_SNAP" ]; then
  ok "cli-nodl: the program exits 2 naming the --row-add call and writes nothing, exactly as the in-process call does"
else bad "cli-nodl: the program and the in-process call differ, or it is not the exit-2 refusal ($EQ_MSG)"; fi
if eq_hook cli-nested "$(post async_launched toolu_01abc "$BRIEF_DEV" aparent00000000001)" && [ "$(cat "$EQ/cli-nested.cl.rc")" = 0 ]    && [ ! -s "$EQ/cli-nested.cl.out" ] && [ ! -s "$EQ/cli-nested.cl.err" ] && [ "$(cat "$EQ/cli-nested.cl.snap")" = "$EQ_TPL_SNAP" ]; then
  ok "cli-nested: the program is silent, exit 0, snapshot untouched, exactly as the in-process call is"
else bad "cli-nested: the program and the in-process call differ, or it printed or wrote ($EQ_MSG)"; fi
if eq_waiter cli-wdts --dispatch-ts toolu_01abc && [ "$(cat "$EQ/cli-wdts.cl.out")" = "$LEDGER_TS" ] && [ ! -s "$EQ/cli-wdts.cl.err" ] && [ "$(cat "$EQ/cli-wdts.cl.rc")" = 0 ]; then
  ok "cli-wdts: the waiter program prints the ledger ts exactly as the in-process call does"
else bad "cli-wdts: the program and the in-process call differ, or the ts is not the ledger's ($EQ_MSG)"; fi
if eq_waiter cli-wbeat --dispatch toolu_01abc x/y.md && grep -q '^DELIVERED x/y.md' "$EQ/cli-wbeat.cl.out" && [ "$(grep -cxF -- "$ROW_DR" "$(snap "$EQ_W")")" = 1 ]; then
  ok "cli-wbeat: the armed waiter program says DELIVERED and flips the row exactly as the in-process call does"
else bad "cli-wbeat: the program and the in-process call differ, or the row was not flipped ($EQ_MSG)"; fi
if [ "$(cat "$EQ/cli-dispatch.cl.snap")" != "$(cat "$EQ/cli-nested.cl.snap")" ] && [ "$(cat "$EQ/cli-dispatch.cl.rc")" != "$(cat "$EQ/cli-nodl.cl.rc")" ]    && [ "$(cat "$EQ/cli-wdts.cl.out")" != "$(cat "$EQ/cli-wbeat.cl.out")" ]; then
  ok "cli cells discriminate: a row written, a refusal and a silent skip differ, and the waiter's two answers differ"
else bad "cli cells do not discriminate"; fi
report_end inflight-row-hook
