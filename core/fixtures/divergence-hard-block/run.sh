#!/usr/bin/env bash
# divergence-hard-block — Rule 8's STOP states must actually stop the cycle, AND must let
# an adjudicated cycle start again.
#
# THE DEFECT THIS CATCHES, IN TWO HALVES.
#
# STOP. `DIVERGENT_HARD_BLOCK` means the REPAIR is injecting defects into text a previous
# pass had already cleared; a STALL means a blocking MAJOR count above MAJOR_EXIT_CEILING, at
# no more than CRITICAL_EXIT_CEILING CRITICAL, not reduced across more than STALL_THRESHOLD
# consecutive passes. Rule 8: stop, escalate, change approach — never another pass. Check 24 reads both,
# but Check 24 runs at the GATE, after the cycle is over.
#
# v0.57.0 put the guard in the Stop hook, and that was the wrong hook. `Stop` fires only
# when the lead YIELDS — and Rule 3, plus the continue hook itself, exist to make the lead
# never yield. It fired on the reference consumer by LUCK. The teeth belong in PreToolUse,
# where a dispatch can actually be denied, so THIS FIXTURE DRIVES BOTH HOOKS.
#
# RESUME. And the other half is the one that cost a pipeline. The Stop hook's deny reason
# said "do NOT dispatch another adversarial pass, and do NOT clear the pause flag to get
# past this" — while Check 24 arm D simultaneously REQUIRED a terminal clean pass. The gate
# demanded the pass the hook forbade, and no wording of any option could satisfy both. The
# lead read both correctly and parked the pipeline on an escalation.
#
# So the assertions below are symmetric, and both halves must hold:
#   a STOPPED cycle cannot dispatch                    (or the hard block is decorative)
#   a RESOLVED cycle CAN dispatch                      (or the deadlock is back)
set -uo pipefail

# HERMETIC — scrub the operator's tuning before invoking any hook (I10).
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# The harness block cap clamps the continue hook's EFF_MAX; an exported one moves its counts.
unset CLAUDE_CODE_STOP_HOOK_BLOCK_CAP

HERE="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
STOP_HOOK="$(pick "$HERE/../../hooks/ai-dlc-continue.sh" \
                  "$HERE/../../../.claude/hooks/ai-dlc-continue.sh" \
                  "$HERE/../../../core/hooks/ai-dlc-continue.sh")"
ACK_HOOK="$(pick "$HERE/../../hooks/ai-dlc-acknowledge.sh" \
                 "$HERE/../../../.claude/hooks/ai-dlc-acknowledge.sh" \
                 "$HERE/../../../core/hooks/ai-dlc-acknowledge.sh")"
[ -n "$STOP_HOOK" ] && [ -n "$ACK_HOOK" ] \
  || { echo "FIXTURE ERROR: cannot locate the hooks" >&2; exit 2; }

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }

# Drive the Stop hook. A transcript is required by Check 0 but we give none, so Check 0
# fails open and we land on Check 0b — which is what we are testing.
drive_stop() { # <work> [transcript] -> stdout
  printf '{"session_id":"t","transcript_path":"%s"}' "${2:-}" \
    | CLAUDE_PROJECT_DIR="$1" bash "$STOP_HOOK" 2>/dev/null
}

# Ask the PreToolUse hook what it answers the lead dispatching the next adversarial pass, IN PROCESS (lib/inproc.sh): the
# hook is loaded once and ack_main is called, so no cell starts a bash for the hook itself. The only program starts are
# section 14's three cells.decl cells, one per distinct outcome.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A hook with neither the `ack_main() {` line nor the column-0 source guard
# predates the wrap, and sourcing it would run its whole body: SKIP and exit 0 (FIXTURE BROKEN in the distribution), never
# an ok. Exactly one half is a respelled hook this fixture cannot drive, which FAILS.
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
ack_unread() { echo "FIXTURE ERROR: cannot read $ACK_HOOK (grep exit $1) -- an unreadable hook is not one that predates the wrap" >&2; exit 2; }
_ah=1; _ag=1
grep -qxF 'ack_main() {' "$ACK_HOOK"; _x=$?
case "$_x" in 0) ;; 1) _ah=0 ;; *) ack_unread "$_x" ;; esac
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$ACK_HOOK"; _x=$?
case "$_x" in 0) ;; 1) _ag=0 ;; *) ack_unread "$_x" ;; esac
case "$_ah$_ag" in
  11) inproc_load "$ACK_HOOK" || { echo "FIXTURE BROKEN: sourcing $ACK_HOOK defined nothing" >&2; exit 2; } ;;
  00) echo "SKIP: divergence-hard-block: $ACK_HOOK predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$ACK_HOOK carries one half of the in-process wrap (ack_main line, column-0 source guard: $_ah$_ag) -- a respelled subject this fixture cannot drive"
     report_end divergence-hard-block ;;
esac
unset _ah _ag _x
ask_ack() { # <work> <tool> [file_path] -> stdout
  printf '{"session_id":"t","transcript_path":"","tool_name":"%s","tool_input":{"file_path":"%s"}}' "$2" "${3:-}" \
    | CLAUDE_PROJECT_DIR="$1" inproc_run "$ACK_HOOK" ack_main 2>/dev/null
}
denied() { case "$1" in *'"permissionDecision": "deny"'*|*'"permissionDecision":"deny"'*) return 0 ;; esac; return 1; }

# Each distinct world is built by seed.sh ONCE per run, into a pristine cache, and every cell that uses it gets
# its own `cp -Rp` copy (mtimes kept: the resolved-then-touched world orders its series by them). No cell ever
# touches the cache, so no cell can mutate a world another cell reads. Called inside $( ), so the cache is on disk.
WORLD_CACHE="$(mktemp -d "${TMPDIR:-/tmp}/divergence-cache-XXXXXX")"
# Removed on EVERY exit, early ones included, and only when it is the mktemp directory made above:
# non-empty, a directory, and directly under the TMPDIR it was made in, with the mktemp prefix.
drop_world_cache() {
  case "$WORLD_CACHE" in "${TMPDIR:-/tmp}"/divergence-cache-??????) ;; *) return 0 ;; esac
  [ -d "$WORLD_CACHE" ] && [ ! -L "$WORLD_CACHE" ] && rm -rf -- "$WORLD_CACHE"
  return 0
}
trap drop_world_cache EXIT
seed_world() { # <case> -> a fresh private copy of the case's world
  local c="$1" w
  if [ ! -d "$WORLD_CACHE/$c" ]; then
    w="$(bash "$HERE/seed.sh" "$c")" || return 1
    [ -d "$w" ] || return 1
    mv "$w" "$WORLD_CACHE/$c" || return 1
  fi
  w="$(mktemp -d "${TMPDIR:-/tmp}/divergence-XXXXXX")" || return 1
  cp -Rp "$WORLD_CACHE/$c/." "$w/" || return 1
  printf '%s' "$w"
}

echo "divergence-hard-block:"

# =============================================================================
# 1. THE TEETH — PreToolUse denies the dispatch. This is the whole point.
# =============================================================================
# Under v0.57.0 the acknowledge hook ALLOWED every one of these: it knew nothing about the
# adversarial cycle, and the pause flag it did know about is cleared by the lead as its
# sanctioned resume. So the dispatch went through and the cycle ran pass 16, and pass 17.
W="$(seed_world divergent)"
OUT="$(ask_ack "$W" Agent)"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-acknowledge.sh"
if denied "$OUT"; then ok "DIVERGENT: the Agent dispatch is DENIED (the lead cannot run another pass)"
else bad "DIVERGENT: the Agent dispatch was ALLOWED — the hard block has no teeth"; fi

# The deny must survive the flag being cleared. Otherwise `rm -f pipeline-paused.flag` — the
# deliberate, must-stay-open escape hatch — doubles as a bypass of the hard block, and the
# flag stops being an escape hatch and becomes a back door.
rm -f "$W/_bmad-output/pipeline-paused.flag"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then ok "the deny SURVIVES clearing the pause flag (the escape hatch is not a bypass)"
else bad "clearing the pause flag walked straight past the hard block"; fi

# And the message must carry the exit. A denial with no sanctioned way out IS the deadlock.
#
# EVERY ONE OF THESE IS GUARDED ON `denied "$OUT"` FIRST, AND THAT GUARD IS NOT CEREMONY.
# A grep-for-absence over an EMPTY string passes. So "the deny reason must not say 'do NOT
# clear the pause flag'" scores a silent ok against a hook that never denies anything at
# all — which is precisely the hook we are replacing. That is a check that cannot fire,
# living inside the fixture written to catch checks that cannot fire. Assert the denial
# exists before asserting anything about what it says.
if denied "$OUT"; then
  case "$OUT" in
    *"STOP -> ADJUDICATE -> RESOLVE -> VERIFY"*) ok "the deny names the EXIT (STOP -> ADJUDICATE -> RESOLVE -> VERIFY)" ;;
    *) bad "the deny gives no sanctioned exit — which is exactly what parked the pipeline" ;;
  esac
  case "$OUT" in
    *"do NOT clear the pause flag"*) bad "the deadlock sentence is BACK. A denial that forbids its own exit is the bug." ;;
    *) ok "does NOT tell the lead to never clear the flag (that sentence WAS the deadlock)" ;;
  esac
  case "$OUT" in
    *"LOAD-BEARING"*) ok "asks whether the repair weakened an AC / predicate / LOCKED entry" ;;
    *) bad "does not ask what the repair broke — a repair that makes a check unfalsifiable is the defect" ;;
  esac
  case "$OUT" in
    *"FREEZE is deliberately NOT on the list"*) ok "says WHY freezing is not an option (it cannot clear a prior-scope block)" ;;
    *) bad "does not rule out FREEZE — the lead recommended it, the operator took it, and it was void" ;;
  esac
  case "$OUT" in
    *"For CHANGE_APPROACH and CUT_SCOPE"*PENDING*"BEFORE dispatching"*) ok "says the after fields may read PENDING for two kinds, and when they must be filled" ;;
    *) bad "does not say PENDING is legal while the repair runs — the record is owed before its after-state exists" ;;
  esac
  case "$OUT" in
    *"RESOLVE"*"handoff-run.sh clear-pause"*"VERIFY. "*) ok "clears the pause flag inside RESOLVE, before the repair is dispatched: a paused repair would be denied" ;;
    *) bad "RESOLVE does not clear the pause flag — the repair it authorizes is denied by the pause" ;;
  esac
else
  bad "no denial to inspect: the six message assertions below cannot fire, so they prove nothing"
  bad "  (deny-names-the-exit)"
  bad "  (deny-does-not-forbid-its-own-exit)"
  bad "  (deny-asks-what-the-repair-broke)"
  bad "  (deny-rules-out-FREEZE)"
  bad "  (deny-names-PENDING)"
  bad "  (deny-clears-the-flag)"
fi
rm -rf "$W"

# --- a STALL must deny too. v0.57.0 read only the verdict field, and a stall has no verdict
# of its own — it is a property of the series. So it denied nothing.
W="$(seed_world stalled)"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then
  ok "STALLED: the Agent dispatch is DENIED (a plateau is not a reason for another pass)"
  # The message must state the validator's predicate by constant NAME. The old text said "a
  # nonzero MAJOR held at zero CRITICAL", which a plateau at or below the exit ceiling also
  # satisfies -- and that plateau is a MET exit condition, not a stall.
  case "$OUT" in
    *"(STALLED)"*MAJOR_EXIT_CEILING*STALL_THRESHOLD*) ok "STALLED: the deny names the stall predicate by its constants" ;;
    *) bad "STALLED: the deny does not state the validator's predicate (MAJOR_EXIT_CEILING / STALL_THRESHOLD)" ;;
  esac
else bad "STALLED: dispatch ALLOWED — the cycle held 0C/4M -- above the exit ceiling -- for four passes and nothing stopped it"; fi
rm -rf "$W"

# --- CEILING is the validator's fourth rc-3 state, and both hooks once described it as a
# STALL: their `case` had DIVERGENT and REOPENED branches and a catch-all asserting STALLED.
# A deny that misnames the state hands the operator the wrong remedy with a confident verdict
# -- another CHANGE_APPROACH record, which is exactly what this state refuses.
# Each message is classified PRESENCE-first. `ceiling` = the CEILING text and no stall text;
# `stalled` = the CEILING header carrying the STALL text; `none` = neither.
ceiling_msg_class() { # <out> -> ceiling | stalled | none
  case "$1" in *"(CEILING)"*) ;; *) echo none; return ;; esac
  case "$1" in *"it is STALLED"*) echo stalled; return ;; esac
  case "$1" in *RESOLUTION_CEILING*CUT_SCOPE*) echo ceiling; return ;; esac
  echo none
}
drive_ceiling() { # -> "<ack-verdict> <ack-class> <stop-class>"
  local w a s r=""
  w="$(seed_world ceiling)"
  a="$(ask_ack "$w" Agent)"
  s="$(drive_stop "$w")"
  if denied "$a"; then r="deny"; else r="allow"; fi
  r="$r $(ceiling_msg_class "$a") $(ceiling_msg_class "$s")"
  rm -rf "$w"
  printf '%s' "$r"
}
CEIL="$(drive_ceiling)"
case "$CEIL" in
  "deny "*) ok "CEILING: the Agent dispatch is DENIED" ;;
  *) bad "CEILING: dispatch ALLOWED on a series past the resolution ceiling ($CEIL)" ;;
esac
case "$CEIL" in
  *" ceiling "*) ok "CEILING: the PreToolUse deny names the resolution ceiling, not a stall" ;;
  *) bad "CEILING: the PreToolUse deny misnames the state ($CEIL)" ;;
esac
case "$CEIL" in
  *" ceiling") ok "CEILING: the Stop-hook block names the resolution ceiling, not a stall" ;;
  *) bad "CEILING: the Stop-hook block misnames the state ($CEIL)" ;;
esac

# =============================================================================
# 2. THE RESUME — a resolved cycle CAN dispatch. If this fails, the deadlock is back.
# =============================================================================
W="$(seed_world divergent-resolved)"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then bad "RESOLVED: the verification pass was DENIED — there is no exit and the pipeline is wedged"
else ok "RESOLVED: the verification pass is ALLOWED (the record is the sanctioned exit)"; fi
rm -rf "$W"

# --- and the record itself must be WRITEABLE while paused. Check 2a denies every dispatch
# until the record exists; if the pause flag then denies the record, the two checks lock the
# pipeline against itself and the only way out is to switch off a hook.
W="$(seed_world divergent)"
drive_stop "$W" >/dev/null                      # raises the pause flag
REC="$W/_bmad-output/planning-artifacts/s7/brief-resolution-p2.md"
OUT="$(ask_ack "$W" Write "$REC")"
if denied "$OUT"; then bad "the resolution record was DENIED while paused — the pause denies its own exit"
else ok "the resolution record is WRITEABLE while paused (the one write the pause waits for)"; fi

# ...but the carve-out must be NARROW. Any other _bmad-output write is still denied.
OUT="$(ask_ack "$W" Write "$W/_bmad-output/planning-artifacts/product-brief.md")"
if denied "$OUT"; then ok "the carve-out is narrow: other _bmad-output writes are still denied while paused"
else bad "the carve-out leaked — every artifact write now bypasses the pause"; fi

# ...and the pipeline SNAPSHOT is writeable while paused. It is a state record (it mirrors an
# already-passed gate / delivered teammate), not a dispatch, and the handoff path raises this
# very flag before Rule 2(c) requires finalizing it — deny it and a handoff cannot write its
# own snapshot (deadlock) and the resume reads stale state.
OUT="$(ask_ack "$W" Edit "$W/_bmad-output/pipeline-snapshot.md")"
if denied "$OUT"; then bad "the pipeline snapshot was DENIED while paused — a handoff that raised the flag cannot finalize its own snapshot, and the resume reads a stale checkpoint"
else ok "the pipeline snapshot is WRITEABLE while paused (a state record, not a dispatch)"; fi

# ...and so is the snapshot's ARCHIVE half. Rule 25(a) and Check 14's `trim` remedy both say to
# MOVE superseded snapshot prose here rather than delete it, so denying this file denies half of
# a write the rulebook mandates — and the lead compresses in place instead, which is not what
# the rule prescribes. Measured live on the reference consumer at a handoff seam.
OUT="$(ask_ack "$W" Edit "$W/_bmad-output/pipeline-snapshot-history.md")"
if denied "$OUT"; then bad "the snapshot HISTORY was DENIED while paused — the Rule 25(a) trim has nowhere to move to, so an over-budget snapshot can only be compressed in place"
else ok "the snapshot history is WRITEABLE while paused (the archive half of the file above)"; fi

# ...and so is the UPDATER's own scratch space. /ai-dlc-update is a different skill from
# /ai-dlc: it advances no sprint and runs precisely when the pipeline is not running, so
# denying its reconcile report blocks a skill that has no pipeline to pause. Observed live: the
# updater was denied mid-reconcile on its own ledger. This arm shipped with NO fixture naming
# it — it could be deleted whole and the entire suite stayed green.
OUT="$(ask_ack "$W" Write "$W/_bmad-output/ai-dlc-update/reconcile-report.md")"
if denied "$OUT"; then bad "the updater's reconcile report was DENIED while paused — a skill with no pipeline to pause was stopped by a pipeline pause"
else ok "the updater's own scratch space is WRITEABLE while paused (not pipeline output)"; fi
rm -rf "$W"

# =============================================================================
# 3. SURFACING — the Stop hook still raises the flag and blocks, so a human hears about it.
# =============================================================================
W="$(seed_world divergent)"
OUT="$(drive_stop "$W")"
if [ -f "$W/_bmad-output/pipeline-paused.flag" ]; then
  ok "raises the pause flag so the operator is asked to adjudicate"
else
  bad "no pause flag — the divergence never reaches a human"
fi
case "$OUT" in
  *'"decision":"block"'*|*'"decision": "block"'*) ok "blocks the stop so the lead must surface the escalation" ;;
  *) bad "the hook did not block — the lead ends its turn and the divergence goes unreported" ;;
esac
case "$OUT" in
  *"ANOTHER PASS IS NOT THE REMEDY"*) ok "names the remedy (not 'run another pass')" ;;
  *) bad "the block message does not say another pass is wrong — the advice that produced p16 and p17" ;;
esac
case "$OUT" in
  *"For CHANGE_APPROACH and CUT_SCOPE"*PENDING*"BEFORE dispatching"*) ok "the Stop block says the after fields may read PENDING for two kinds, and when they must be filled" ;;
  *) bad "the Stop block does not say PENDING is legal while the repair runs" ;;
esac
rm -rf "$W"

# --- THE EFFECTS CLAUSE. On a locked entry ADJUDICATE still badges the option it recommends and
# states each option's effect, INCLUDING the value it leaves in force -- what the operator needs
# to decide the locked value. Both hooks carry it; each is pinned on its own message. The
# message is read with its whitespace runs (a wrapped line's newline and indent, JSON's `\n`)
# collapsed to one space, as the lead reads it. Classified PRESENCE-first: `none` = no
# deny/block to inspect, never a pass.
effects_class() { # <out> -> yes | no | none
  local t
  case "$1" in *'"permissionDecision": "deny"'*|*'"permissionDecision":"deny"'*|*'"decision":"block"'*|*'"decision": "block"'*) ;; *) echo none; return ;; esac
  t="$(printf '%s' "$1" | tr '\n' ' ' | sed -e 's/\\n/ /g' -e 's/[[:space:]][[:space:]]*/ /g')"
  case "$t" in *"value it leaves in force"*) echo yes ;; *) echo no ;; esac
}
drive_effects() { # -> "<ack-class> <stop-class>"
  local w a s
  w="$(seed_world divergent)"
  a="$(ask_ack "$w" Agent)"
  rm -f "$w/_bmad-output/pipeline-paused.flag"
  s="$(drive_stop "$w")"
  rm -rf "$w"
  printf '%s %s' "$(effects_class "$a")" "$(effects_class "$s")"
}
EFF="$(drive_effects)"
case "$EFF" in
  "yes "*) ok "ACK_HOOK: the ADJUDICATE step names the value each option leaves in force" ;;
  *) bad "ACK_HOOK: the dispatch deny does not name the value each option leaves in force ($EFF)" ;;
esac
case "$EFF" in
  *" yes") ok "STOP_HOOK: the ADJUDICATE step names the value each option leaves in force" ;;
  *) bad "STOP_HOOK: the Stop block does not name the value each option leaves in force ($EFF)" ;;
esac

# =============================================================================
# 4. THE DECOYS — a guard that fires on a working cycle gets ripped out.
# =============================================================================
for c in converged in-progress; do
  W="$(seed_world "$c")"
  drive_stop "$W" >/dev/null
  OUT="$(ask_ack "$W" Agent)"
  if [ -f "$W/_bmad-output/pipeline-paused.flag" ]; then
    bad "$c raised the pause flag — the guard fires on a cycle that is working"
  else
    ok "$c does not pause the pipeline"
  fi
  if denied "$OUT"; then bad "$c: the dispatch was denied on a healthy cycle"
  else ok "$c: the dispatch is allowed"; fi
  rm -rf "$W"
done

# =============================================================================
# 5. ORDERING — mtime picks the SERIES, never the PASS.
# =============================================================================
# The old hook chose the "newest" pass with `ls -t`. Touch an already-adjudicated divergent
# pass in a cycle that has since CONVERGED — a re-read, an editor, a `git checkout` — and it
# becomes the newest file, its verdict is DIVERGENT_HARD_BLOCK, and the hook re-raised the
# hard block on a finished cycle. This is order_key()'s original bug, whose own comment reads
# "THIS FUNCTION WAS THE BUG, AND IT FAILED EXACTLY WHERE IT MATTERED" — reintroduced in a
# hook nine releases later, in the one file that documents it.
W="$(seed_world resolved-then-touched)"
drive_stop "$W" >/dev/null
OUT="$(ask_ack "$W" Agent)"
if [ -f "$W/_bmad-output/pipeline-paused.flag" ]; then
  bad "touching an old divergent pass re-raised the block on a CONVERGED cycle (mtime picked the pass)"
else
  ok "touching an old divergent pass does not re-raise: the VALIDATOR orders the series, not mtime"
fi
if denied "$OUT"; then bad "a converged cycle was denied because an old pass had a fresh mtime"
else ok "a converged cycle still dispatches after an old pass is touched"; fi
rm -rf "$W"

# =============================================================================
# 6. GC — the stop state must not outlive the stop.
# =============================================================================
# `.divergence-raised` was written and never removed by anything: not the hook, not the
# retro rotation. State that only accumulates is a stale-flag bug waiting for its turn.
W="$(seed_world divergent)"
drive_stop "$W" >/dev/null
[ -f "$W/_bmad-output/.adversarial-stop" ] || bad "no .adversarial-stop written on a STOP"
# the operator resolves it; the state must self-heal on the next turn
cat > "$W/_bmad-output/planning-artifacts/s7/brief-resolution-p2.md" <<'EOF'
<!-- ADVERSARIAL_RESOLUTION v1
resolves: brief-adversarial-p2.md
resolution: REVERT_REPAIR
adjudicated_by: operator
artifact: product-brief.md
artifact_sha_before: bbb2
artifact_sha_after: aaa1
artifact_bytes_before: 4200
artifact_bytes_after: 4000
scope_delta: reverted the p1->p2 repair wholesale
operator_authorization: 2026-07-12T03:00:00Z | "revert the p1 to p2 repair wholesale"
ADVERSARIAL_RESOLUTION_END -->
EOF
drive_stop "$W" >/dev/null
if [ -f "$W/_bmad-output/.adversarial-stop" ]; then
  bad ".adversarial-stop survived the resolution — stop state that only accumulates is the next stale flag"
else
  ok "the stop state self-heals once the cycle is resolved (no manual GC, no stale flag)"
fi
rm -rf "$W"

# =============================================================================
# 6b. WHOSE STOP -- only the pipeline's own session takes the Rule 8 block.
# =============================================================================
# The series is project-wide and so is the pause, so the hook asks for the cycle state only when the stopping session is
# an /ai-dlc one or cannot be read. The cells share one DIVERGENT world and differ in the transcript's one record. The
# unreadable class is section 3's drive (no transcript: flag and block) and section 6's (marker).
# A lead continued after a compaction has no marker in its new transcript, only the harness's `invoked_skills` attachment:
# `attached` lists ai-dlc first, `attached-second` after another skill. `attached-quoted` holds that same record only as
# text inside a tool_result, and `attached-update` lists only ai-dlc-update; both are class none.
# One run is read as one line, so a hook that prints nothing and logs nothing matches no wanted line:
#   <rule8|silent|other> marker=<text|-> flag=<up|-> stops=<ADVERSARIAL_STOP rows> allowed=<the class the allow row names|->
inv_skill() { printf '{"name":"%s","path":"projectSettings:%s","content":"Base directory for this skill: /p/.claude/skills/%s\\n\\n# Skill"}' "$1" "$1" "$1"; }
inv_line() { # <skill>[,<skill>] -> the harness's attachment record, trimmed to the keys the harness opens and closes it with
  local l; l="$(inv_skill "${1%%,*}")"; [ "${1#*,}" = "$1" ] || l="$l,$(inv_skill "${1#*,}")"
  printf '{"parentUuid":"2991ccc8","isSidechain":false,"attachment":{"type":"invoked_skills","skills":[%s]},"type":"attachment","uuid":"73ddfb98","sessionId":"t"}\n' "$l"
}
class_stop() { # <work> <ai-dlc|ai-dlc-update|none|attached|attached-second|attached-quoted|attached-update> -> that line
  local b="$1/_bmad-output" log="$1/_bmad-output/pipeline-continuation-log.md" t="$1/session.jsonl" o r m=- f=- n al
  if [ "$2" = none ]; then printf '%s\n' '{"type":"user","message":{"role":"user","content":"why does /ai-dlc pause here?"}}' > "$t"
  elif [ "$2" = attached ]; then inv_line ai-dlc > "$t"
  elif [ "$2" = attached-second ]; then inv_line bmad-party-mode,ai-dlc > "$t"
  elif [ "$2" = attached-update ]; then inv_line ai-dlc-update > "$t"
  elif [ "$2" = attached-quoted ]; then
    printf '{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu-9","content":"%s"}]}}\n' "$(inv_line ai-dlc | sed 's/[\\"]/\\&/g')" > "$t"
  else printf '{"type":"user","message":{"role":"user","content":"<command-message>%s</command-message>\\n<command-name>/%s</command-name>"}}\n' "$2" "$2" > "$t"; fi
  o="$(drive_stop "$1" "$t")"
  case "$o" in '') r=silent ;; *'"decision": "block"'*"ANOTHER PASS IS NOT THE REMEDY"*|*'"decision":"block"'*"ANOTHER PASS IS NOT THE REMEDY"*) r=rule8 ;; *) r=other ;; esac
  [ ! -f "$b/.adversarial-stop" ] || m="$(tr '\t' ' ' < "$b/.adversarial-stop")"
  [ ! -f "$b/pipeline-paused.flag" ] || f=up
  n="$(grep -c '^## .* -- ADVERSARIAL_STOP$' "$log" 2>/dev/null)" || n=0
  al="$(sed -n "s/^- This session's transcript's last ai-dlc marker: \(.*\); stop allowed\$/\1/p" "$log" 2>/dev/null)"
  printf '%s marker=%s flag=%s stops=%s allowed=%s' "$r" "${m##*/}" "$f" "$n" "${al:--}"
}
for c in ai-dlc-update none; do
  W="$(seed_world divergent)"
  _g="$(class_stop "$W" "$c")"
  if [ "$_g" = "silent marker=- flag=- stops=0 allowed=$c" ]; then ok "WHOSE STOP: a session of class $c stops on a DIVERGENT series, logged as allowed; no block, marker, pause or stop row"
  else bad "WHOSE STOP: a session of class $c on a DIVERGENT series gave '$_g'"; fi
  rm -rf "$W"
done
W="$(seed_world divergent)"
_g="$(class_stop "$W" ai-dlc)"
case "$_g" in
  "rule8 marker="*"brief-adversarial-p2.md flag=up stops=1 allowed=-") ok "WHOSE STOP twin: the same series stops an /ai-dlc session: block, marker, pause flag and one stop row" ;;
  *) bad "WHOSE STOP twin: an /ai-dlc session on the same series gave '$_g'" ;;
esac
for c in attached attached-second; do
  w="$(seed_world divergent)"
  _g="$(class_stop "$w" "$c")"
  case "$_g" in
    "rule8 marker="*"brief-adversarial-p2.md flag=up stops=1 allowed=-") ok "WHOSE STOP: a continued lead with no marker ($c) is stopped like an /ai-dlc session: block, marker, pause flag and one stop row" ;;
    *) bad "WHOSE STOP: a continued lead with no marker ($c) on a DIVERGENT series gave '$_g'" ;;
  esac
  rm -rf "$w"
done
for c in attached-quoted attached-update; do
  w="$(seed_world divergent)"
  _g="$(class_stop "$w" "$c")"
  if [ "$_g" = "silent marker=- flag=- stops=0 allowed=none" ]; then ok "WHOSE STOP near-miss: a transcript of shape $c is class none: logged as allowed; no block, marker, pause or stop row"
  else bad "WHOSE STOP near-miss: a transcript of shape $c on a DIVERGENT series gave '$_g'"; fi
  rm -rf "$w"
done
# The operator adjudicates by clearing the flag, and the marker is what keeps the same stop from being raised again. A
# skipped check has not asked, so it must not read as "no longer stopped" and take the marker away.
rm -f "$W/_bmad-output/pipeline-paused.flag"
_g="$(class_stop "$W" ai-dlc-update)"
case "$_g" in
  "silent marker="*"brief-adversarial-p2.md flag=- stops=1 allowed=ai-dlc-update") ok "WHOSE STOP: an updater session's stop leaves the pipeline's recorded stop in place" ;;
  *) bad "WHOSE STOP: an updater session's stop after the pipeline's gave '$_g', want the marker kept and no new row" ;;
esac
rm -rf "$W"
unset _g

# =============================================================================
# 7. PARTIAL INSTALL — must not SILENTLY disarm.
# =============================================================================
# The `core/git-hooks/` failure: an enforcer shipped to a path nothing reads, and nothing
# said so for two minor releases. If the validator is missing the hooks fail OPEN (a hook
# that wedges the pipeline on its own bug gets switched off) — but they must leave a trace.
W="$(seed_world divergent)"
rm -f "$W/scripts/ai-dlc/validate-adversarial-convergence.sh"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then bad "a missing validator DENIED the dispatch — hooks must fail OPEN on their own breakage"
else ok "a missing validator fails OPEN (a hook that wedges the pipeline gets switched off)"; fi
if grep -q 'ADVERSARIAL_STATE_UNADJUDICABLE' "$W/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then
  ok "...but says so in the flow log — a disarmed guard must never be silent"
else
  bad "the hard block was disarmed SILENTLY. A check that cannot fire reads exactly like one that passed."
fi
rm -rf "$W"

# =============================================================================
# 8. NO DECLARED SPRINT — the other way this guard can go quiet.
# =============================================================================
# Both hooks now scope the live-series glob to `s<sprint-id>/`, and the sprint comes from
# `sprint-status.sh sprint-id`. That buys the scope the old mtime pick could not have, and
# it buys a NEW way to resolve nothing: an unreadable envelope. The tempting repair is a
# fallback to the unscoped glob, which is exactly the defect the scope replaced — so there
# is deliberately none, and the state is reported instead.
#
# THE SERIES IS INTACT IN EVERY OTHER RESPECT. Only the envelope is removed, so a hook that
# quietly widened its glob would still find the DIVERGENT series and still deny. An arm that
# also deleted the pass files could not tell "found nothing because unscoped-and-empty" from
# "found nothing because correctly scoped".
W="$(seed_world divergent)"
rm -f "$W/_bmad-output/implementation-artifacts/sprint-status.yaml" \
      "$W/_bmad-output/planning-artifacts/sprint-status.yaml"
[ -f "$W/_bmad-output/planning-artifacts/s7/brief-adversarial-p2.md" ] \
  || bad "FIXTURE BROKEN: the pass series was removed along with the envelope; this arm proves nothing"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then bad "an unresolvable sprint DENIED the dispatch — hooks must fail OPEN on their own breakage"
else ok "an unresolvable sprint fails OPEN (as a missing validator does)"; fi
if grep -q 'ADVERSARIAL_STATE_UNADJUDICABLE' "$W/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then
  ok "...and says so in the flow log — no silent fallback to an unscoped glob"
else
  bad "no sprint resolved, nothing scoped, nothing logged: the guard went quiet exactly where the old mtime pick did"
fi
# ...and that report is the LOUD, mis-declared form: sprint-id fell back to 1, which no s0/ precedes.
if grep -q 'Fix the declared sprint' "$W/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then
  ok "...in the mis-declared form (\"Fix the declared sprint\"), not the pending-sprint form"
else
  bad "an unresolvable sprint was reported WITHOUT the fix-the-sprint remedy — the pending form swallowed a real mis-declaration"
fi
rm -rf "$W"

# =============================================================================
# 9. A SPRINT BEFORE ITS FIRST ARTIFACT is not a mis-declared sprint (BL-571).
# =============================================================================
# The resolved sprint's s<N>/ is absent in TWO states: the declaration is wrong, or the sprint is
# new and has written nothing yet -- the second is every sprint's first hours, and the reference
# consumer logged 67 such entries in one window, each telling the lead to "Fix the declared sprint"
# that was correct. The hooks now tell them apart inside the I81 block: PENDING when s<N-1>/ exists
# and no s<K>/ with K > N does. Every world here is a minimal tree with a stub `sprint-id`, because
# the s<N>/ directory being absent means no series exists to adjudicate -- seed.sh's validator and
# envelope would buy nothing. Each hook is driven alone on a fresh tree and classified PRESENCE-
# first: `none` = no UNADJUDICABLE row, `pending` = the pending form and no fix-the-sprint text,
# `loud` = the fix-the-sprint form, `both` = a row carrying both (a broken emitter).
pend_world() { # <sprint-id> <existing s<K> dirs...> -> work dir
  local n="$1" w k; shift
  w="$(mktemp -d "${TMPDIR:-/tmp}/divergence-pend-XXXXXX")"
  mkdir -p "$w/_bmad-output/planning-artifacts" "$w/scripts/ai-dlc"
  : > "$w/_bmad-output/pipeline-snapshot.md"
  for k in "$@"; do mkdir -p "$w/_bmad-output/planning-artifacts/s$k"; done
  printf '#!/bin/bash\necho %s\n' "$n" > "$w/scripts/ai-dlc/sprint-status.sh"
  chmod +x "$w/scripts/ai-dlc/sprint-status.sh"
  printf '%s' "$w"
}
unadj_class() { # <work> -> none | pending | loud | both
  local log="$1/_bmad-output/pipeline-continuation-log.md" p=0 l=0
  grep -q '^## .*-- ADVERSARIAL_STATE_UNADJUDICABLE$' "$log" 2>/dev/null || { echo none; return; }
  grep -q 'not yet created' "$log" && p=1
  grep -q 'Fix the declared sprint' "$log" && l=1
  case "$p$l" in 10) echo pending ;; 01) echo loud ;; 11) echo both ;; *) echo none ;; esac
}
pend_cells() { # -> "<ack class>/<stop class>" for worlds pend skip later present
  local spec w r="" ca cs
  for spec in "8 7" "9 7" "8 7 9" "8 7 8"; do
    # shellcheck disable=SC2086
    w="$(pend_world $spec)"
    printf '{"session_id":"t","transcript_path":"","tool_name":"Agent","tool_input":{}}' \
      | CLAUDE_PROJECT_DIR="$w" inproc_run "$ACK_HOOK" ack_main >/dev/null 2>&1
    ca="$(unadj_class "$w")"
    rm -f "$w/_bmad-output/pipeline-continuation-log.md"
    drive_stop "$w" >/dev/null
    cs="$(unadj_class "$w")"
    rm -rf "$w"
    r="$r $ca/$cs"
  done
  printf '%s' "${r# }"
}
PEND_WANT="pending/pending loud/loud loud/loud none/none"
PEND="$(pend_cells)"
set -- $PEND
case "$1" in pending/pending) ok "PENDING: sprint-id 8 with s7/ present and no s8/ yet logs the pending form in BOTH hooks — no \"Fix the declared sprint\"" ;;
  *) bad "PENDING: a sprint before its first artifact was not reported in the pending form by both hooks (ack/stop '$1')" ;; esac
case "$2" in loud/loud) ok "SKIP: sprint-id 9 with only s7/ (no s8/) keeps the mis-declared form in BOTH hooks" ;;
  *) bad "SKIP: a declaration that skips a sprint was not reported as mis-declared by both hooks (ack/stop '$2')" ;; esac
case "$3" in loud/loud) ok "LATER: sprint-id 8 with s7/ AND s9/ keeps the mis-declared form in BOTH hooks — a later sprint already wrote" ;;
  *) bad "LATER: a sprint behind an existing later sprint was reported as pending (ack/stop '$3')" ;; esac
case "$4" in none/none) ok "PRESENT: sprint-id 8 with s8/ present logs no UNADJUDICABLE row in either hook (the control)" ;;
  *) bad "PRESENT: the sprint's own directory exists and a hook still logged UNADJUDICABLE (ack/stop '$4')" ;; esac

set --

# WHOSE STOP, for a sprint with no directory: the row is the pipeline's. The two forms above, each stopped by a session
# of each class; section 6b's line follows the row's class, so "no row" is read beside the allow row naming the class.
# The unreadable class is `pend_cells`' own Stop drive, which gives no transcript and logs the row.
for _s in "8 7:pending" "9 7:loud"; do
  for c in ai-dlc-update none ai-dlc; do
    # shellcheck disable=SC2086
    w="$(pend_world ${_s%%:*})"
    _g="$(class_stop "$w" "$c")"; _g="$(unadj_class "$w") $_g"
    case "$c" in ai-dlc) _w="${_s#*:} other marker=- flag=- stops=0 allowed=-" ;; *) _w="none silent marker=- flag=- stops=0 allowed=$c" ;; esac
    if [ "$_g" = "$_w" ]; then ok "WHOSE STOP, no sprint directory (${_s#*:} form): class $c gives '$_g'"
    else bad "WHOSE STOP, no sprint directory (${_s#*:} form): class $c gave '$_g', want '$_w'"; fi
    rm -rf "$w"
  done
done
unset _s _g _w

# =============================================================================
# 10. THE CAP AND ITS ERA (BL-911) -- a series is bounded at p3, and the bound reaches the hooks.
# =============================================================================
# A pass numbered 3 or more that does not stamp EXIT_CONDITION_MET STOPS the series (`--cycle-state` CAPPED,
# rc 3) until a resolution record resolving it exists; a later pass that walked past it without a valid one
# keeps it CAPPED. Both hooks shell out to the SAME validator, so each cell drives the world's own
# scripts/ai-dlc/ copy and reads three things: the PreToolUse dispatch (`capped` = denied AND naming
# "CAPPED at p3", `allow`, `other` = denied for some other reason), the Stop hook's message (`capped` = it names
# "CAPPED at p3", `none` otherwise -- the Stop hook blocks every active pipeline that yields, so its decision
# is not the signal), and, for the era worlds, the GATE's arms M and N (`pending` = both PENDING lines and no
# FAIL (M/N), `fail` = a FAIL (M or (N, `none`). Every deny cell has an ALLOW twin one property apart:
#   cap-notoken   the real rulebook with the token sentence reworded; no git     allow none
#   cap-bound     p1 p2 p3(NOT_MET), token committed 2026-07-01 before the series capped capped
#   cap-from-p2   p2 p3(NOT_MET): p3 is the SECOND pass; the cap keys on NUMBER   capped capped
#   cap-inprog    p1 p2(NOT_MET): no p3                                            allow none
#   cap-norecord  p4 MET walked past the capped p3 with no resolves_divergence:    capped capped fail
#   cap-record    the same p4 declaring a valid record resolving p3               allow none none
#   cap-badrecord the same p4 declaring a record that resolves p9, which is absent capped capped fail
#                 (the three record worlds read the GATE too, handed the seeded operator transcript, so the
#                 gate is shown ACCEPTING the valid record, not only the fail-open --cycle-state path)
#   era-between   engine committed 07-01, the token committed 07-20, the series   allow none pending
#                 opened 07-12: the era is the token's commit, so it is LEGACY at the gate AND at the hooks
#   era-bound     the same, token committed 07-05: bound, and its sharded p2 lacks capped capped fail
#                 shard_set_derived_from: (arm N)
#   era-merge-before  the token committed on main 07-05, --no-ff merged into the  allow none pending
#                 sprint branch 07-20, the series opened 07-10: dated by the merge (first parent), LEGACY
#   era-merge-after   the same topology, the series opened 07-21: bound            capped capped fail
# All dates are literal (BL-868); seed.sh commits with fixed GIT_COMMITTER_DATE.
cap_cell() { # <validator copy or -> <case> [gate] -> "<ack> <stop>[ <gate>]"
  local w a s ac sc gc g
  w="$(seed_world "$2")" || { printf 'SEED SEED SEED'; return 0; }
  [ "$1" = - ] || cp "$1" "$w/scripts/ai-dlc/validate-adversarial-convergence.sh"
  a="$(ask_ack "$w" Agent)"
  rm -f "$w/_bmad-output/pipeline-paused.flag"
  s="$(drive_stop "$w")"
  if denied "$a"; then case "$a" in *"CAPPED at p3"*) ac=capped ;; *) ac=other ;; esac; else ac=allow; fi
  case "$s" in *"CAPPED at p3"*) sc=capped ;; *) sc=none ;; esac
  if [ "${3:-}" = gate ]; then
    # The record worlds carry the operator transcript the gate verifies their citation against (F6); a gate run
    # without one fails CLOSED on the citation, which would read as the cap refusing a valid record.
    g="$(bash "$w/scripts/ai-dlc/validate-adversarial-convergence.sh" --series "$w/_bmad-output/planning-artifacts/s7/brief-adversarial-p" \
          ${4:+--transcript "$w/operator-transcript.jsonl"} 2>&1)"
    case "$g" in
      *"adversarial convergence --"*) ;;
      *) printf '%s %s norun' "$ac" "$sc"; rm -rf "$w"; return 0 ;;
    esac
    case "$g" in
      *"FAIL (M -- CAP)"*|*"FAIL (N -- WIDTH)"*) gc=fail ;;
      *"PENDING (M -- CAP)"*"PENDING (N -- WIDTH)"*) gc=pending ;;
      *) gc=none ;;
    esac
    printf '%s %s %s' "$ac" "$sc" "$gc"
  else
    printf '%s %s' "$ac" "$sc"
  fi
  rm -rf "$w"
}
cap_want() { # <case> -> the shipped validator's row
  case "$1" in
    cap-notoken|cap-inprog) echo "allow none" ;;
    cap-bound|cap-from-p2) echo "capped capped" ;;
    cap-norecord|cap-badrecord) echo "capped capped fail" ;;
    cap-record) echo "allow none none" ;;
    era-between|era-merge-before) echo "allow none pending" ;;
    era-bound|era-merge-after) echo "capped capped fail" ;;
  esac
}
# The era worlds and the three record worlds also read the GATE; the record worlds hand it their transcript.
cap_gate() { case "$1" in era-*) echo gate ;; cap-norecord|cap-record|cap-badrecord) echo "gate t" ;; esac; }
CAP_CASES="cap-notoken cap-bound cap-from-p2 cap-inprog cap-norecord cap-record cap-badrecord era-between era-bound era-merge-before era-merge-after"
CAP_N=0; CAP_WANT_N=0
for _c in $CAP_CASES; do CAP_WANT_N=$((CAP_WANT_N + 1)); done
for _c in $CAP_CASES; do
  _g="$(cap_cell - "$_c" $(cap_gate "$_c"))"; _w="$(cap_want "$_c")"
  if [ "$_g" = "$_w" ]; then ok "CAP $_c: dispatch/stop$([ -n "$(cap_gate "$_c")" ] && echo /gate) = $_g"; CAP_N=$((CAP_N + 1))
  else bad "CAP $_c: dispatch/stop$([ -n "$(cap_gate "$_c")" ] && echo /gate) = '$_g', want '$_w'"; fi
done
if [ "$CAP_N" -eq "$CAP_WANT_N" ]; then ok "CAP row: all $CAP_WANT_N cap/era cells hold on the shipped validator and hooks"
else bad "CAP row: $CAP_N of $CAP_WANT_N cap/era cells hold"; fi
unset _c _g _w

# =============================================================================
# 10b. ONE CITATION QUESTION IS ASKED ONCE PER RUN.
# =============================================================================
# The validator checks one record from several arms, and each check asks validate-steering-budget.sh whether the
# operator said the cited words. The world's copy of that program is replaced by a stub that writes one line per start
# and exits with the given code. "<starts> <state> rc=<validator exit>":
#   once    one record, checked by the ceiling count and by the cap arm: one question
#   quotes  a second record of the same pass citing other words: two questions
#   bounds  the ceiling series, whose two records cite the same words for two passes (another --since), plus a third
#           record of the first pass citing them at another time (another --authorized-at): three questions
#   error   `once` with a stub that fails as a tool: no answer to keep, so it is asked both times
cite_cell() { # <seeded case> <stub exit> [edit function] -> that line
  local w o rc n
  w="$(seed_world "$1")" || { printf SEED; return 0; }
  printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> "%s/asked"\nexit %s\n' "$w" "$2" > "$w/scripts/ai-dlc/validate-steering-budget.sh"
  printf '{"type":"user","message":{"role":"user","content":"x"}}\n' > "$w/t.jsonl"
  [ -z "${3:-}" ] || "$3" "$w/_bmad-output/planning-artifacts/s7"
  o="$(bash "$w/scripts/ai-dlc/validate-adversarial-convergence.sh" --series "$w/_bmad-output/planning-artifacts/s7/brief-adversarial-p" \
        --cycle-state --transcript "$w/t.jsonl" 2>/dev/null)"; rc=$?
  n="$(grep -c -- ' --cite ' "$w/asked" 2>/dev/null)" || n=0
  printf '%s %s rc=%s' "$n" "$(printf '%s' "$o" | cut -f1)" "$rc"
  rm -rf "$w"
}
cite_quotes() { sed 's/| "revert the repairs back/| "please revert the repairs back/' "$1/brief-resolution-p3.md" > "$1/brief-resolution-p3b.md"; }
cite_bounds() { # a verified citation goes on to the options fields, which this case's records do not carry
  local r
  for r in "$1"/brief-resolution-p?.md; do
    awk '/^ADVERSARIAL_RESOLUTION_END/ { print "options_presented: 3"; print "recommended_option: CHANGE_APPROACH" } { print }' "$r" > "$r.n" && mv "$r.n" "$r"
  done
  sed 's/^operator_authorization: 2026-07-12T03:00:00Z/operator_authorization: 2026-07-12T03:20:00Z/' "$1/brief-resolution-p2.md" > "$1/brief-resolution-p2b.md"
}
cite_want() { # <what> <got> <want>
  if [ "$2" = "$3" ]; then ok "CITE $1: $2"; else bad "CITE $1: got '$2', want '$3'"; fi
}
cite_want "once: one record checked twice starts the citation check once" "$(cite_cell cap-record 0)" "1 CONVERGED rc=0"
cite_want "quotes: two records citing different words start it twice" "$(cite_cell cap-record 0 cite_quotes)" "2 CONVERGED rc=0"
cite_want "bounds: the same words for another pass and at another time are other questions" "$(cite_cell ceiling 0 cite_bounds)" "3 CEILING rc=3"
cite_want "error: a tooling error is not an answer, so the repeat asks again" "$(cite_cell cap-record 1)" "2 CONVERGED rc=0"

# =============================================================================
# 11. A RECORD BESIDE THE PASSES IS NOT THE LIVE SERIES.
# =============================================================================
# The series is picked by mtime from every name that ends in a pass number, so a resolution or repair record named
# after the review, once it was the NEWEST file, was picked: its prefix resolved no pass, the validator exited 1 and
# the dispatch went through on a capped series. Each name is tried beside the capped series (deny) and beside the
# same series one pass earlier (allow). The names are tested on the FILE: section 13's project directory carries both
# words, and its series is still picked.
beside_cell() { # <case> <file name written newest in the series directory> [stop] [artifact name, for brief] -> "<ack>[ <stop>]"
  local w s7 a s ac sc=""
  w="$(seed_world "$1")" || { printf SEED; return 0; }
  s7="$w/_bmad-output/planning-artifacts/s7"
  if [ -n "${4:-}" ]; then for _bf in "$s7"/brief-*; do mv "$_bf" "$s7/$4-${_bf##*/brief-}"; done; fi
  printf '# A record of the review, not a pass.\n' > "$s7/$2"
  # The order is written, never waited for (BL-868), and asserted.
  for _bf in "$s7"/"${4:-brief}"-adversarial-p?.md; do touch -c -t 202607120000.00 "$_bf"; done
  touch -c -t 202607120100.00 "$s7/$2"
  [ "$(ls -t "$s7"/*adversarial*p*.md | head -1)" = "$s7/$2" ] || { printf ORDER; return 0; }
  a="$(ask_ack "$w" Agent)"
  if denied "$a"; then case "$a" in *"CAPPED at p3"*) ac=capped ;; *) ac=other ;; esac
  elif grep -q 'ADVERSARIAL_STATE_UNADJUDICABLE' "$w/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then ac=unadj
  else ac=allow; fi
  if [ "${3:-}" = stop ]; then
    s="$(drive_stop "$w")"
    case "$s" in *"CAPPED at p3"*) sc=" capped" ;; *) sc=" none" ;; esac
  fi
  printf '%s%s' "$ac" "$sc"
  rm -rf "$w"
}
_g="$(beside_cell cap-bound brief-adversarial-resolution-p3.md stop)"
if [ "$_g" = "capped capped" ]; then ok "BESIDE: a newest brief-adversarial-resolution-p3.md does not disarm the capped series (dispatch denied, stop named)"
else bad "BESIDE: a newest brief-adversarial-resolution-p3.md beside a capped series gave dispatch/stop '$_g', want 'capped capped'"; fi
# Both hooks pick by one byte-identical block (I81), so the other name and the twin ask the dispatch alone.
# The ARTIFACT may carry the word itself: only a word AFTER `adversarial` names a record, so this series is still picked.
_g="$(beside_cell cap-bound conflict-resolution-spec-adversarial-repair-p3.md "" conflict-resolution-spec)"
if [ "$_g" = capped ]; then ok "BESIDE: an artifact named conflict-resolution-spec keeps its cap, with a newest ...-adversarial-repair-p3.md beside it"
else bad "BESIDE: the capped series of an artifact named conflict-resolution-spec gave '$_g', want 'capped'"; fi
_g="$(beside_cell cap-inprog brief-adversarial-resolution-p3.md)"
if [ "$_g" = allow ]; then ok "BESIDE twin: the same file beside a healthy series still dispatches, and the series is adjudicated"
else bad "BESIDE twin: the same file beside a healthy series gave '$_g', want 'allow'"; fi

# =============================================================================
# 12. AN UN-ADJUDICABLE SERIES IS ALLOWED, AND SAID.
# =============================================================================
# The divergent series plus one file whose name carries no pass number: the validator exits 1 (ORDER) and prints no
# state. The hooks fail OPEN, so what is asserted is that they say it: one log entry naming the series, the code and
# the FAIL line, and additionalContext on the allowed call. Without the extra file the same world is DENIED (section 1).
unadj_n() { local n; n="$(grep -c '^## .* -- ADVERSARIAL_STATE_UNADJUDICABLE$' "$1/_bmad-output/pipeline-continuation-log.md" 2>/dev/null)" || n=0; printf '%s' "$n"; }
json_n() { local n; n="$(printf '%s' "$1" | jq -s length 2>/dev/null)" || n=unparsed; printf '%s' "$n"; }
ctx_of() { printf '%s' "$1" | jq -r '.hookSpecificOutput.additionalContext // empty' 2>/dev/null; }
W="$(seed_world divergent)"
S7="$W/_bmad-output/planning-artifacts/s7"
cp "$S7/brief-adversarial-p2.md" "$S7/brief-adversarial-pass-final.md"
LOG="$W/_bmad-output/pipeline-continuation-log.md"
OUT="$(ask_ack "$W" Agent)"
CTX="$(ctx_of "$OUT")"
if denied "$OUT"; then bad "UNADJ: an un-adjudicable series DENIED the dispatch -- it must fail OPEN"
else case "$CTX" in
  *"\`$S7/brief-adversarial-\`"*"NOT armed"*"exited 1: FAIL ("*) ok "UNADJ: the dispatch is allowed and the lead is told the series, the code and the FAIL line" ;;
  *) bad "UNADJ: the allowed dispatch carries no additionalContext naming the series, rc 1 and the FAIL line (got '$CTX')" ;;
esac; fi
case "$CTX" in *"). Repair the file"*) ok "UNADJ: the FAIL line and the remedy are joined by one period" ;;
  *) bad "UNADJ: the FAIL line and the remedy are not joined by one period (got '$CTX')" ;; esac
LINE="$(grep -F -- "- Series: $S7/brief-adversarial- | validator rc: 1 | FAIL (" "$LOG" 2>/dev/null)"
if [ "$(unadj_n "$W")" = 1 ] && [ -n "$LINE" ]; then ok "UNADJ: one log entry, naming the series, rc 1 and the FAIL line"
else bad "UNADJ: want one log entry naming the series, rc 1 and the FAIL line; got $(unadj_n "$W") entries, line '$LINE'"; fi
OUT="$(ask_ack "$W" Agent)"; CTX="$(ctx_of "$OUT")"
drive_stop "$W" >/dev/null
if [ "$(unadj_n "$W")" = 1 ] && [ -n "$CTX" ]; then ok "UNADJ: a second dispatch and the Stop hook add no entry, and the lead is still told"
else bad "UNADJ: after a second dispatch and a Stop: $(unadj_n "$W") entries (want 1), additionalContext '$CTX'"; fi
# PAUSED, the same series, a tool the pause denies: the deny is the only JSON on stdout.
printf 'handoff\n' > "$W/_bmad-output/pipeline-paused.flag"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT" && [ "$(json_n "$OUT")" = 1 ]; then ok "UNADJ paused: the dispatch is denied by the pause with exactly one JSON object on stdout"
else bad "UNADJ paused: want one deny object, got $(json_n "$OUT") object(s): $OUT"; fi
rm -f "$W/_bmad-output/pipeline-paused.flag"
# A DIFFERENT first FAIL line is a different entry: the dedupe is on the finding, not on the kind. The Stop hook
# writes this one, so both writers are shown to write.
cp "$S7/brief-adversarial-p2.md" "$S7/brief-adversarial-p-early.md"
drive_stop "$W" >/dev/null
LINE2="$(grep -F -- "- Series: $S7/brief-adversarial- | validator rc: 1 | FAIL (" "$LOG" 2>/dev/null | tail -1)"
if [ "$(unadj_n "$W")" = 2 ] && [ -n "$LINE2" ] && [ "$LINE2" != "$LINE" ]; then ok "UNADJ: a different FAIL line is logged again, by the Stop hook"
else bad "UNADJ: a different FAIL line gave $(unadj_n "$W") entries (want 2), last '$LINE2'"; fi
# A validator that says nothing at all, and exits 2: any code but 0 and 3 is said, once, on one JSON object.
mv "$W/scripts/ai-dlc/validate-adversarial-convergence.sh" "$W/validator.kept"
printf '#!/usr/bin/env bash\nexit 2\n' > "$W/scripts/ai-dlc/validate-adversarial-convergence.sh"
N0="$(unadj_n "$W")"; OUT="$(ask_ack "$W" Agent)"; CTX="$(ctx_of "$OUT")"
case "$CTX" in *"exited 2: no file in the series was a pass"*) ok "UNADJ: a silent exit 2 is said as \"no file in the series was a pass\"" ;;
  *) bad "UNADJ: a silent exit 2 was not said (additionalContext '$CTX')" ;; esac
if [ "$(json_n "$OUT")" = 1 ] && [ "$(unadj_n "$W")" = $((N0 + 1)) ]; then ok "UNADJ: exit 2 gives one JSON object and one new log entry"
else bad "UNADJ: exit 2 gave $(json_n "$OUT") JSON object(s) and entries $N0 -> $(unadj_n "$W"), want 1 and one more"; fi
mv "$W/validator.kept" "$W/scripts/ai-dlc/validate-adversarial-convergence.sh"
# An artifact whose NAME carries -repair-: the hook picks its series, the validator excludes every file in it, and
# that is said like any other un-adjudicable series.
for _bf in "$S7"/brief-*; do mv "$_bf" "$S7/user-repair-flow-${_bf##*/brief-}"; done
CTX="$(ctx_of "$(ask_ack "$W" Agent)")"
case "$CTX" in *"$S7/user-repair-flow-adversarial-"*"NOT armed"*"exited 1"*) ok "UNADJ: an artifact named user-repair-flow is not silent: the lead is told its series is not adjudicated" ;;
  *) bad "UNADJ: the series of an artifact named user-repair-flow went unsaid (additionalContext '$CTX')" ;; esac
rm -rf "$W"

# =============================================================================
# 13. UNFILLED -- a pass followed a resolution record whose after fields were never filled.
# =============================================================================
# The lead can complete the record, so nothing here waits on the operator: the dispatch is denied with the fix and
# without the STOP/ADJUDICATE sequence, and the Stop hook raises no pause. Filling the record is the accepting twin.
# The project directory carries -resolution- and -repair-: the pick tests the file name, so the series is still found.
# The world is the cached ceiling world cut back to p3, its p2 record's two after fields set to PENDING.
W0="$(seed_world ceiling)"; W="$W0/app-resolution-repair-x"; mkdir -p "$W"
mv "$W0/_bmad-output" "$W0/scripts" "$W0/.claude" "$W/"
S7="$W/_bmad-output/planning-artifacts/s7"; REC="$S7/brief-resolution-p2.md"
rm -f "$S7/brief-adversarial-p4.md" "$S7/brief-resolution-p4.md" "$S7/brief-adversarial-p5.md"
awk '/^artifact_(sha|bytes)_after: /{sub(/: .*/, ": PENDING")} {print}' "$REC" > "$REC.n" && mv "$REC.n" "$REC"
[ "$(cd "$S7" && echo *)" = "brief-adversarial-p1.md brief-adversarial-p2.md brief-adversarial-p3.md brief-resolution-p2.md" ] \
  && [ "$(grep -c '_after: PENDING$' "$REC")" = 2 ] || bad "UNFILLED: FIXTURE ERROR: the world is not p1 to p3 with one unfilled record"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then
  case "$OUT" in *"(UNFILLED)"*"brief-resolution-p2.md: artifact_sha_after still reads PENDING"*"write artifact_sha_after: ccc3"*) ok "UNFILLED: the dispatch is DENIED, naming the record, the field and the value (project directory named -resolution-/-repair-)" ;;
    *) bad "UNFILLED: the deny does not name the record, the field and the value: $OUT" ;; esac
  case "$OUT" in *"ADJUDICATE -> RESOLVE"*) bad "UNFILLED: the deny carries the STOP/ADJUDICATE sequence -- it sends the lead to the operator for a field the lead can fill" ;;
    *"OPERATOR"*"DECISION IS OWED"*) ok "UNFILLED: the deny says no operator decision is owed, and carries no STOP/ADJUDICATE sequence" ;;
    *) bad "UNFILLED: the deny does not say that no operator decision is owed" ;; esac
  case "$OUT" in *"record's after-state is the only thing wrong"*) ok "UNFILLED: the deny says the after-state is the only thing wrong, whether or not a pass followed" ;;
    *) bad "UNFILLED: the deny does not say the record's after-state is the only thing wrong" ;; esac
  if grep -q '^- UNFILLED at .*after-state is not filled' "$W/_bmad-output/pipeline-continuation-log.md"; then ok "UNFILLED: the denial is logged as an unfilled after-state"
  else bad "UNFILLED: the denial's log entry does not name the unfilled after-state"; fi
else bad "UNFILLED: the dispatch was ALLOWED over an unfilled record"; bad "  (no denial to inspect: three assertions)"; fi
OUT="$(drive_stop "$W")"
case "$OUT" in *'"decision": "block"'*"(UNFILLED)"*"write artifact_sha_after: ccc3"*|*'"decision":"block"'*"(UNFILLED)"*"write artifact_sha_after: ccc3"*) ok "UNFILLED: the Stop hook blocks once with the fix" ;;
  *) bad "UNFILLED: the Stop hook did not tell the lead what to fill: $OUT" ;; esac
if [ -f "$W/_bmad-output/.adversarial-stop" ] && [ ! -f "$W/_bmad-output/pipeline-paused.flag" ]; then ok "UNFILLED: the stop is recorded and NO pause flag is raised"
else bad "UNFILLED: want .adversarial-stop and no pause flag; got $(cd "$W/_bmad-output" && ls -A | tr '\n' ' ')"; fi
OUT="$(drive_stop "$W")"
case "$OUT" in *"(UNFILLED)"*) bad "UNFILLED: the Stop hook told the lead twice for one (state, pass)" ;;
  *'"decision"'*) ok "UNFILLED: a second yield gets the ordinary continuation, not the UNFILLED text again" ;;
  *) bad "UNFILLED: the second yield was not blocked at all, so the once-only arm proves nothing: $OUT" ;; esac
awk '/^artifact_sha_after: /{$0="artifact_sha_after: ccc3"} /^artifact_bytes_after: /{$0="artifact_bytes_after: 4300"} {print}' "$REC" > "$REC.n" && mv "$REC.n" "$REC"
OUT="$(ask_ack "$W" Agent)"
if denied "$OUT"; then bad "UNFILLED twin: the record is filled and the dispatch is still DENIED"
elif [ "$(unadj_n "$W")" = 0 ]; then ok "UNFILLED twin: with the two after fields filled the dispatch is ALLOWED, on an adjudicated series"
else bad "UNFILLED twin: the filled series was not adjudicated"; fi
rm -rf "$W0"
unset _g _bf N0 W0 S7 LOG CTX LINE LINE2 REC

# =============================================================================
# 14. THE HOOK AS A PROGRAM -- one start per distinct outcome (cells.decl), each beside its in-process twin.
# =============================================================================
# The hook exits 0 with an empty stderr on all three, so the outcomes are its stdout: a deny, silence, and
# additionalContext on an allowed call. Each side runs on a fresh `cp -Rp` of one world, at the SAME path one after the
# other, so a path or a file time in the output or the state is compared as it is; only the UTC second is masked. The
# provenance store is seeded, so both sides print one nonce. The directory sits in the cache, whose removal takes it.
EQ="$WORLD_CACHE/.eq"; EQW="$EQ/world"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir $EQ" >&2; exit 2; }
eq_side() { # <cell> <ip|cl> -> $EQ/<cell>.<side>.{out,err,rc,st}, on a copy of $EQ/<cell>.tmpl
  local o="$EQ/$1.$2" in='{"session_id":"t","transcript_path":"","tool_name":"Agent","tool_input":{"file_path":""}}'
  cp -Rp "$EQ/$1.tmpl" "$EQW" || { echo "FIXTURE ERROR: cannot build $EQW" >&2; exit 2; }
  if [ "$2" = ip ]; then printf '%s' "$in" | CLAUDE_PROJECT_DIR="$EQW" inproc_run "$ACK_HOOK" ack_main > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc"
  else printf '%s' "$in" | CLAUDE_PROJECT_DIR="$EQW" FXCELL="$1" bash "$ACK_HOOK" > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc"; fi
  ( cd "$EQW/_bmad-output" && find . -type f | LC_ALL=C sort | while IFS= read -r _ef; do printf '== %s\n' "$_ef"; cat "$_ef"; done ) \
    | sed -E 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z/<utc>/g' > "$o.st"
  mv "$EQW" "$o.world" || { echo "FIXTURE ERROR: cannot set $EQW aside" >&2; exit 2; }
}
eq_ack() { # <cell> <case> [file to add beside p2] -> 0 when both sides agree on stdout, stderr, exit 0 and the state left
  local w x s7
  w="$(seed_world "$2")" && mv "$w" "$EQ/$1.tmpl" || { echo "FIXTURE ERROR: cannot seed $1" >&2; exit 2; }
  s7="$EQ/$1.tmpl/_bmad-output/planning-artifacts/s7"
  [ -z "${3:-}" ] || cp "$s7/brief-adversarial-p2.md" "$s7/$3" || exit 2
  printf '2026-11-13T00:00:00Z 0123456789abcdef\n' > "$EQ/$1.tmpl/_bmad-output/.ai-dlc-context-nonce"
  eq_side "$1" ip; eq_side "$1" cl
  for x in out err rc st; do cmp -s "$EQ/$1.ip.$x" "$EQ/$1.cl.$x" || return 1; done
  [ "$(cat "$EQ/$1.cl.rc")" = 0 ] && [ ! -s "$EQ/$1.cl.err" ] && [ -s "$EQ/$1.cl.st" ]
}
eq_show() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" "$(head -c 300 "$EQ/$1.ip.out")" \
  "$(head -1 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(head -c 300 "$EQ/$1.cl.out")" "$(head -1 "$EQ/$1.cl.err")"; }
_dv=0
if eq_ack cli-divergent divergent && denied "$(cat "$EQ/cli-divergent.cl.out")" && grep -qF 'STOP -> ADJUDICATE -> RESOLVE -> VERIFY' "$EQ/cli-divergent.cl.out"; then
  _dv=1; ok "cli-divergent: the program denies the dispatch and names the exit, exit 0, exactly as the in-process call does"
else bad "cli-divergent: the program and the in-process call differ, or the outcome is not the deny ($(eq_show cli-divergent))"; fi
# Silence alone is also what a hook that does nothing gives, so this cell needs the deny the same series drew above.
if eq_ack cli-resolved divergent-resolved && [ "$_dv" = 1 ] && [ ! -s "$EQ/cli-resolved.cl.out" ] && [ "$(unadj_n "$EQ/cli-resolved.cl.world")" = 0 ]; then
  ok "cli-resolved: the series denied above, once resolved, is allowed in silence and as adjudicated, exit 0, by the program exactly as by the in-process call"
else bad "cli-resolved: the program and the in-process call differ, or the resolved series was not allowed in silence beside a denied one ($(eq_show cli-resolved))"; fi
if eq_ack cli-unadj divergent brief-adversarial-pass-final.md && ! denied "$(cat "$EQ/cli-unadj.cl.out")" \
   && case "$(ctx_of "$(cat "$EQ/cli-unadj.cl.out")")" in *" nonce=0123456789abcdef "*"NOT armed"*"exited 1: FAIL ("*) true ;; *) false ;; esac \
   && [ "$(unadj_n "$EQ/cli-unadj.cl.world")" = 1 ]; then
  ok "cli-unadj: the program allows the dispatch on an un-adjudicable series, tells the lead and logs it once, exit 0, exactly as the in-process call does"
else bad "cli-unadj: the program and the in-process call differ, or the outcome is not additionalContext on an allowed call ($(eq_show cli-unadj))"; fi
unset _dv

drop_world_cache

echo
report_end divergence-hard-block
