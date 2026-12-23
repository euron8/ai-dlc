#!/usr/bin/env bash
# round-run.sh -- merge or join one fan-out round, then print its digest and write its snapshot line, in one call.
#
# usage:
#   round-run.sh merge [--series <prefix>] [--snapshot <path>] -- <merge-adversarial-shards.sh arguments>
#   round-run.sh join  [--series <prefix>] [--snapshot <path>] -- <join-remediator-shards.sh arguments>
#   --series <prefix>   also print validate-adversarial-convergence.sh's cycle state for that series (the value its own
#                       --series takes). Without it the row reads SKIPPED
#   --snapshot <path>   the pipeline snapshot; default <root>/_bmad-output/pipeline-snapshot.md
#   --help, -h          this header
#
# The hand commands stay valid: this program runs them, with the same arguments, and changes none of their answers.
#
# Refused, because they write no record (run the script itself): merge --dry-run, --check-keys, --check-header,
# --check-shard, --check-shard-dir, --body-counts, --batch, --map, --derived-map, --derived-set,
# --repair-introduced, --pair-sep; join --escalations, --sources, --agent-writes, --check-part, --seat-round.
#
# What one call does, in order:
#   1. Runs the script. The bytes of its stdout and of its stderr each pass through unchanged; the order of one stream
#      against the other is not kept. A non-zero exit is this program's exit and nothing below runs.
#   2. Finds the record in its `MERGED:` / `JOINED:` line. `UNCHANGED:` (a merge re-run): the digest is printed, nothing
#      is written, and the row is SNAPSHOT-UNCHANGED. Neither line: NO-RECORD-LINE, and nothing below runs.
#   3. Prints the digest: `look.sh round --dir <the round's shard dir>`. After a join it leaves out the plan rows the
#      join has just printed; a join that printed no PLAN-FILE: line is reported as PLAN-NOT-WRITTEN.
#   4. Prints one `cycle-state` row: the validator's --cycle-state line and exit, or SKIPPED and why.
#   5. Makes ONE snapshot-update.sh call and passes its output through: an --activity line composed from what was printed,
#      and --close-item for the round's Open Items line when exactly one names it, `fan-out round <shard dir name> since `.
#      With none or several, only the activity line is written and the candidate lines are printed with the command that
#      closes one. A snapshot that is absent, or a refused call, prints SNAPSHOT-NOT-WRITTEN, the reason and the command.
#   6. After a join whose plan names lanes or a fan-in: the NEXT row.
#
# Not run here, and still the lead's: `join-remediator-shards.sh --escalations`, the gate's convergence run through
# verdict.sh, and every part of the sub-step snapshot update except Recent Activity and the round's own open item.
#
# Exit: the wrapped script's when it is not 0; 2 usage, or a wrapped argument that writes no record (the direct command is
# printed), or no project root; else 0, whatever steps 3 to 6 printed.
#
# Root: AI_DLC_PROJECT_ROOT, else the walk-up below (both layouts). Siblings are this file's own directory: core/scripts/
# in the distribution, scripts/ai-dlc/ installed.
rr_main() {
set -uo pipefail
RR_SELF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------
RR_ROOT="$(cd "$AI_DLC_ROOT" 2>/dev/null && pwd)" || RR_ROOT="$AI_DLC_ROOT"
rr_help() { sed -n '2,/^rr_main() {$/p' "$RR_SELF/round-run.sh" | sed '$d' | sed 's/^# \{0,1\}//'; }
rr_usage() {
  [ $# -eq 0 ] || echo "round-run: $*" >&2
  { echo "usage:"; rr_help | sed -n '/^usage:$/,/^  --help/p' | sed 1d; echo "project root: $RR_ROOT"; } >&2
  exit 2
}
rr_rel() { case "$1" in "$RR_ROOT"/*) printf '%s' "${1#"$RR_ROOT"/}" ;; *) printf '%s' "$1" ;; esac; }
# rr_q <words...>: the words as one pasteable command line.
rr_q() {
  local w s="" q="'\\''"
  for w in "$@"; do
    case "$w" in ''|*[!A-Za-z0-9_./:=@%+,-]*) w="'${w//\'/$q}'" ;; esac
    s="$s${s:+ }$w"
  done
  printf '%s' "$s"
}

RR_VERB="${1:-}"
case "$RR_VERB" in
  merge) RR_PROG=merge-adversarial-shards.sh ;;
  join)  RR_PROG=join-remediator-shards.sh ;;
  --help|-h) rr_help; exit 0 ;;
  '') rr_usage ;;
  *) rr_usage "unknown form '$RR_VERB'" ;;
esac
shift
RR_SERIES=""; RR_SNAP="$RR_ROOT/_bmad-output/pipeline-snapshot.md"
while [ $# -gt 0 ]; do
  case "$1" in
    --series)   [ $# -ge 2 ] && [ -n "$2" ] || rr_usage "--series needs a value"; RR_SERIES="$2"; shift 2 ;;
    --snapshot) [ $# -ge 2 ] && [ -n "$2" ] || rr_usage "--snapshot needs a value"; RR_SNAP="$2"; shift 2 ;;
    --help|-h) rr_help; exit 0 ;;
    --) shift; break ;;
    *) rr_usage "'$1' is not an option of this program; the arguments of $RR_PROG follow a --" ;;
  esac
done
[ $# -gt 0 ] || rr_usage "no arguments for $RR_PROG after --"
for rr_a in "$@"; do
  case "$rr_a" in
    --dry-run|--map|--derived-map|--derived-set|--body-counts|--repair-introduced|--batch|--pair-sep|--check-keys|--check-shard|--check-shard-dir|--check-header|--check-part|--escalations|--sources|--agent-writes|--seat-round|--help|-h)
      rr_usage "$RR_PROG $rr_a writes no record, so there is no round to report. Run it directly: $(rr_rel "$RR_SELF")/$(rr_q "$RR_PROG" "$@")" ;;
  esac
  RR_LAST="$rr_a"
done
[ -f "$RR_SELF/$RR_PROG" ] || rr_usage "$RR_PROG is not beside this program ($RR_SELF)"

RR_T="$(mktemp -d "${TMPDIR:-/tmp}/round-run.XXXXXX")" || exit 2
# shellcheck disable=SC2064
trap "rm -rf '$RR_T'" EXIT

# 1. the script itself
bash "$RR_SELF/$RR_PROG" "$@" | tee "$RR_T/run.out"
RR_RC=${PIPESTATUS[0]}
[ "$RR_RC" -eq 0 ] || exit "$RR_RC"

# 2. the record and its shard dir
RR_NEW=1
if [ "$RR_VERB" = merge ]; then
  RR_LINE="$(grep -m1 '^MERGED: ' "$RR_T/run.out")" || RR_LINE=""
  [ -n "$RR_LINE" ] || { RR_LINE="$(grep -m1 '^UNCHANGED: ' "$RR_T/run.out")" || RR_LINE=""; RR_NEW=0; }
else RR_LINE="$(grep -m1 '^JOINED: ' "$RR_T/run.out")" || RR_LINE=""; fi
[ -n "$RR_LINE" ] || { echo "NO-RECORD-LINE $RR_PROG exited 0 without a MERGED:, UNCHANGED: or JOINED: line; no digest, nothing written"; exit 0; }
RR_TAIL="${RR_LINE#*: }"
# A path holding a space ends where the script's own first field after it starts.
case "$RR_TAIL" in
  *" elicitation shards="*) RR_REC="${RR_TAIL%% elicitation shards=*}" ;;
  *" verdict="*) RR_REC="${RR_TAIL%% verdict=*}" ;;
  *.md" ("*) RR_REC="${RR_TAIL%%.md (*}.md" ;;
  *) RR_REC="${RR_TAIL%% *}" ;;
esac
RR_FACTS="${RR_TAIL#"$RR_REC"}"; RR_FACTS="${RR_FACTS# }"
RR_STEM="${RR_REC##*/}"; RR_STEM="${RR_STEM%.md}"
RR_PLAN="$(sed -n 's/^PLAN-FILE: //p' "$RR_T/run.out" | tail -1)"
RR_DIR=""
if [ -n "$RR_PLAN" ]; then RR_DIR="$(dirname "$RR_PLAN")"
elif [ "$RR_VERB" = merge ]; then
  if [ -d "$RR_LAST" ]; then RR_DIR="$RR_LAST"
  elif [ -d "$RR_ROOT/$RR_LAST" ]; then RR_DIR="$RR_ROOT/$RR_LAST"
  else case "$RR_STEM" in *-adversarial-p[0-9]*) RR_STEM="${RR_STEM%-adversarial-p*}-p${RR_STEM##*-adversarial-p}" ;; esac; fi
fi
[ -n "$RR_DIR" ] || RR_DIR="$(dirname "$RR_REC")/shards/$RR_STEM"
RR_DIR="${RR_DIR%/}"; RR_NAME="${RR_DIR##*/}"

# 3. the digest
rr_noplan=""
if [ "$RR_VERB" = join ]; then
  rr_noplan=--no-plan
  [ -n "$RR_PLAN" ] || echo "PLAN-NOT-WRITTEN the join printed no PLAN-FILE: line; its lines above are the plan"
fi
if [ -f "$RR_SELF/look.sh" ]; then
  bash "$RR_SELF/look.sh" --root "$RR_ROOT" round --dir "$RR_DIR" ${rr_noplan:+"$rr_noplan"} > "$RR_T/look.out"; rr_lrc=$?
  cat "$RR_T/look.out"
  [ "$rr_lrc" -eq 0 ] || echo "ABSENT digest (look.sh exit $rr_lrc)"
else : > "$RR_T/look.out"; echo "ABSENT digest (look.sh is not beside this program)"; fi

# 4. the cycle state
if [ -z "$RR_SERIES" ]; then echo "SKIPPED cycle-state (no --series)"
elif case "$RR_TAIL" in *" elicitation shards="*) true ;; *) false ;; esac; then echo "SKIPPED cycle-state (an elicitation round is no convergence pass)"
elif [ ! -f "$RR_SELF/validate-adversarial-convergence.sh" ]; then echo "SKIPPED cycle-state (validate-adversarial-convergence.sh is not beside this program)"
else
  # Its stdout is the one state line; the per-citation notes are on stderr.
  bash "$RR_SELF/validate-adversarial-convergence.sh" --series "$RR_SERIES" --cycle-state > "$RR_T/cs.out" 2> "$RR_T/cs.err"; rr_crc=$?
  [ -s "$RR_T/cs.out" ] || mv "$RR_T/cs.err" "$RR_T/cs.out"
  echo "cycle-state exit=$rr_crc $(tail -1 "$RR_T/cs.out" | tr '\t' ' ')"
fi

# 5. the snapshot
if [ "$RR_NEW" -eq 0 ]; then echo "SNAPSHOT-UNCHANGED (re-run)"; exit 0; fi
rr_disp="$(sed -n 's/^dispositions //p' "$RR_T/look.out" | head -1)"
[ "$RR_VERB" = merge ] && rr_word=merged || rr_word=joined
set -- --snapshot "$RR_SNAP" --activity "$(date -u +%Y-%m-%dT%H:%M:%SZ) $rr_word round $RR_NAME: $(rr_rel "$RR_REC") $RR_FACTS${rr_disp:+ $rr_disp}"
if [ ! -f "$RR_SNAP" ]; then rr_why="no snapshot at $(rr_rel "$RR_SNAP")"; rr_n=0
else
  rr_why=""
  # Open Items bullets' first lines, the lines --close-item matches in.
  awk '/^## /{ on = /^## Open Items/ } on && /^[-*+] / && index($0, "fan-out round ")' "$RR_SNAP" > "$RR_T/items"
  rr_n="$(grep -cF -- "fan-out round $RR_NAME since " "$RR_T/items")" || rr_n=0
  [ "$rr_n" -ne 1 ] || set -- "$@" --close-item "fan-out round $RR_NAME since "
fi
rr_cmd="$(rr_rel "$RR_SELF")/snapshot-update.sh"
if [ -n "$rr_why" ]; then echo "SNAPSHOT-NOT-WRITTEN $rr_why; the command: $rr_cmd $(rr_q "$@")"
elif [ ! -f "$RR_SELF/snapshot-update.sh" ]; then echo "SNAPSHOT-NOT-WRITTEN snapshot-update.sh is not beside this program"
else
  bash "$RR_SELF/snapshot-update.sh" "$@"; rr_src=$?
  if [ "$rr_src" -ne 0 ]; then echo "SNAPSHOT-NOT-WRITTEN snapshot-update.sh exit $rr_src (its reason is above); the command: $rr_cmd $(rr_q "$@")"
  elif [ "$rr_n" -ne 1 ]; then
    echo "OPEN-ITEM-NOT-CLOSED $rr_n Open Items lines name 'fan-out round $RR_NAME since '; the round lines there: $(grep -c . "$RR_T/items")"
    cut -c1-200 "$RR_T/items"
    [ ! -s "$RR_T/items" ] || echo "close the one this round opened: $rr_cmd --snapshot $(rr_q "$RR_SNAP") --close-item '<text of that line>'"
  fi
fi

# 6. what the plan opens
if [ -n "$RR_PLAN" ] && [ -f "$RR_PLAN" ]; then
  if grep -qE '^(LANE-ITEM: [0-9]+ |FANIN: )CROSS: ' "$RR_PLAN"; then
    echo "NEXT $(rr_rel "$RR_SELF")/gen-round-briefs.sh <the arguments of this round's first run> --plan-file $(rr_q "$RR_PLAN")"
  elif grep -qE '^(LANE-ITEM|FANIN): ' "$RR_PLAN"; then
    echo "NEXT dispatch the lanes and fan-in from $(rr_rel "$RR_PLAN"); it names no CROSS: item, so gen-round-briefs.sh --plan-file has no brief to write"
  fi
fi
exit 0
}
# Executed, it runs; sourced, it has defined rr_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
rr_main "$@"
